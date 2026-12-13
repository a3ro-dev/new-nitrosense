package main

import (
	"context"
	"fmt"
	"log"
	goruntime "runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/a3ro-dev/new-nitrosense/internal/core"
	"github.com/a3ro-dev/new-nitrosense/internal/curve"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

var version = "dev"

const (
	pollEvery = 1500 * time.Millisecond
	histMax   = 1200 // 30 minutes at pollEvery

	gpuCheckEvery = 3 * time.Second // PnP power state only: never wakes the dGPU
	gpuFullEvery  = 6 * time.Second // nvidia-smi, only while the dGPU is already awake
	gpuHistMax    = 600
	batEvery      = 10 * time.Second
	batHistMax    = 180
)

// GPUSample is one point of the dGPU history. Asleep samples have zero power and an Awake of false.
type GPUSample struct {
	Time    time.Time `json:"time"`
	Awake   bool      `json:"awake"`
	PowerW  float64   `json:"power_w"`
	UtilPct float64   `json:"util_pct"`
	TempC   float64   `json:"temp_c"`
	CoreMHz int       `json:"core_mhz"`
}

// BatterySample is one point of the battery history.
type BatterySample struct {
	Time    time.Time `json:"time"`
	Percent float64   `json:"percent"`
	RateW   float64   `json:"rate_w"`
}

// App is the Wails-bound object. It only ever talks to core.Service.
// EC calls are serialised on mu and nvidia-smi calls on gmu: neither likes parallel callers.
type App struct {
	ctx context.Context
	svc core.Service
	dev bool // --dev-fake: the demo service, for working on the UI without the hardware

	mu  sync.Mutex // guards EC calls on svc
	gmu sync.Mutex // guards dGPU calls on svc

	hmu  sync.Mutex // guards hist and cfg
	hist []core.Snapshot
	cfg  Settings
	path string

	dmu     sync.Mutex // guards the GPU and battery state below
	gpuHist []GPUSample
	batHist []BatterySample
	lastGPU *core.GPUStatus
	gpuAt   time.Time
	lastBat *core.Battery

	events *eventLog

	cmu    sync.Mutex // guards cpuMon
	cpuMon *core.CPUMonitor

	emit func(event string, data ...any)
	done chan struct{}
}

func NewApp(svc core.Service, dev bool, path string) *App {
	a := &App{svc: svc, dev: dev, path: path, cfg: loadSettings(path), events: newEventLog(), done: make(chan struct{})}
	a.emit = func(event string, data ...any) {
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, event, data...)
		}
	}
	return a
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.applyTheme(a.cfg.Theme)
	if !a.dev && a.cfg.FanMode != "" {
		go func() { // put back the curve and fan mode from last time (curve mode on first run)
			a.mu.Lock()
			if len(a.cfg.Curve) > 0 {
				if err := a.svc.SetFanCurve(a.cfg.Curve); err != nil {
					log.Println("restore fan curve:", err)
				}
			}
			err := a.svc.SetFanMode(a.cfg.FanMode, a.cfg.FanCPU, a.cfg.FanGPU)
			a.mu.Unlock()
			if err != nil {
				log.Println("restore fan mode:", err)
			}
		}()
	}
	go a.poll()
	go a.pollGPU()
	go a.pollBattery()
}

func (a *App) shutdown(context.Context) {
	close(a.done)
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.svc.Close(); err != nil {
		log.Println("close:", err)
	}
}

// onSecondInstance runs when the NitroSense key (or a shortcut) starts us again.
func (a *App) onSecondInstance(options.SecondInstanceData) {
	if a.ctx != nil {
		runtime.WindowUnminimise(a.ctx)
		runtime.Show(a.ctx)
	}
}

// Quit hands the fans back to EC Auto (even from fixed modes like Max or Custom) and exits.
func (a *App) Quit() error {
	if !a.dev {
		a.mu.Lock()
		err := a.svc.SetFanMode(core.FanAuto, 0, 0)
		a.mu.Unlock()
		if err != nil {
			return err
		}
	}
	if a.ctx != nil {
		runtime.Quit(a.ctx)
	}
	return nil
}

func (a *App) poll() {
	a.tick()
	t := time.NewTicker(pollEvery)
	defer t.Stop()
	for {
		select {
		case <-a.done:
			return
		case <-t.C:
			a.tick()
		}
	}
}

// tick reads one snapshot, keeps it for History, logs what changed and pushes it to the window.
func (a *App) tick() {
	defer func() {
		if r := recover(); r != nil {
			log.Println("snapshot panic:", r)
			a.emit("snapshot:error", "the sensor read crashed")
		}
	}()
	a.mu.Lock()
	s, err := a.svc.Snapshot()
	a.mu.Unlock()
	if err != nil {
		a.emit("snapshot:error", err.Error())
		return
	}
	a.hmu.Lock()
	a.hist = append(a.hist, s)
	if len(a.hist) > histMax {
		a.hist = append(a.hist[:0], a.hist[len(a.hist)-histMax:]...)
	}
	a.hmu.Unlock()
	a.emit("snapshot", s)
	a.emitEvents(a.events.onSnapshot(s))
}

func (a *App) emitEvents(evs []Event) {
	for _, e := range evs {
		a.emit("event", e)
	}
}

// pollGPU watches the dGPU. The power state is a cheap PnP read; nvidia-smi only runs while the GPU is already awake.
func (a *App) pollGPU() {
	t := time.NewTicker(gpuCheckEvery)
	defer t.Stop()
	var lastFull time.Time
	wasAwake := false
	for {
		select {
		case <-a.done:
			return
		case <-t.C:
		}
		a.gmu.Lock()
		awake, err := a.svc.GPUAwake()
		a.gmu.Unlock()
		if err != nil {
			continue // no dGPU, or PnP can't tell: nothing to record
		}
		now := time.Now()
		if !awake {
			a.recordGPU(GPUSample{Time: now}, core.GPUStatus{})
			wasAwake = false
			continue
		}
		if wasAwake && now.Sub(lastFull) < gpuFullEvery {
			continue
		}
		a.gmu.Lock()
		g, err := a.svc.GPU()
		a.gmu.Unlock()
		if err != nil {
			continue
		}
		if !g.Awake { // it went back to sleep between the two calls
			a.recordGPU(GPUSample{Time: now}, g)
			wasAwake = false
			continue
		}
		wasAwake, lastFull = true, now
		a.recordGPU(GPUSample{Time: now, Awake: true, PowerW: g.PowerW, UtilPct: g.UtilPct, TempC: g.TempC, CoreMHz: g.CoreMHz}, g)
	}
}

func (a *App) recordGPU(smp GPUSample, g core.GPUStatus) {
	a.dmu.Lock()
	a.gpuHist = append(a.gpuHist, smp)
	if len(a.gpuHist) > gpuHistMax {
		a.gpuHist = append(a.gpuHist[:0], a.gpuHist[len(a.gpuHist)-gpuHistMax:]...)
	}
	if g.Name != "" {
		a.lastGPU, a.gpuAt = &g, smp.Time
	}
	a.dmu.Unlock()
	a.emit("gpu", map[string]any{"sample": smp, "status": g})
	a.emitEvents(a.events.onGPU(smp.Awake, g, smp.Time))
}

func (a *App) pollBattery() {
	a.sampleBattery()
	t := time.NewTicker(batEvery)
	defer t.Stop()
	for {
		select {
		case <-a.done:
			return
		case <-t.C:
			a.sampleBattery()
		}
	}
}

func (a *App) sampleBattery() {
	b, err := a.svc.Battery()
	if err != nil {
		log.Println("battery:", err)
		return
	}
	now := time.Now()
	a.dmu.Lock()
	a.lastBat = &b
	if b.Present {
		a.batHist = append(a.batHist, BatterySample{Time: now, Percent: b.Percent, RateW: b.RateW})
		if len(a.batHist) > batHistMax {
			a.batHist = append(a.batHist[:0], a.batHist[len(a.batHist)-batHistMax:]...)
		}
	}
	a.dmu.Unlock()
	a.emit("battery", b)
	a.emitEvents(a.events.onBattery(b, now))
}

type Info struct {
	Version string `json:"version"`
	Dev     bool   `json:"dev"` // running on the demo service (--dev-fake)
	OS      string `json:"os"`  // runtime.GOOS: "windows", "linux", ...
}

// --- bound methods (what the frontend calls) ---

func (a *App) Info() Info { return Info{Version: version, Dev: a.dev, OS: goruntime.GOOS} }

// History is the last 30 minutes of snapshots, oldest first.
func (a *App) History() []core.Snapshot {
	a.hmu.Lock()
	defer a.hmu.Unlock()
	return append([]core.Snapshot(nil), a.hist...)
}

// GPUHistory is the dGPU power history, oldest first.
func (a *App) GPUHistory() []GPUSample {
	a.dmu.Lock()
	defer a.dmu.Unlock()
	return slices.Clone(a.gpuHist)
}

func (a *App) BatteryHistory() []BatterySample {
	a.dmu.Lock()
	defer a.dmu.Unlock()
	return slices.Clone(a.batHist)
}

// Events is the timeline, oldest first.
func (a *App) Events() []Event { return a.events.all() }

// Battery returns the last sample, or reads one if none exists yet.
func (a *App) Battery() (core.Battery, error) {
	a.dmu.Lock()
	b := a.lastBat
	a.dmu.Unlock()
	if b != nil {
		return *b, nil
	}
	return a.svc.Battery()
}

func (a *App) Snapshot() (core.Snapshot, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.svc.Snapshot()
}

func (a *App) SetFanMode(mode string, cpuPct, gpuPct int) error {
	a.mu.Lock()
	err := a.svc.SetFanMode(mode, cpuPct, gpuPct)
	a.mu.Unlock()
	if err != nil {
		return err
	}
	a.hmu.Lock()
	a.cfg.FanMode, a.cfg.FanCPU, a.cfg.FanGPU = mode, cpuPct, gpuPct
	cfg := a.cfg
	a.hmu.Unlock()
	if err := saveSettings(a.path, cfg); err != nil {
		log.Println("save fan mode:", err) // the mode is applied; only remembering it failed
	}
	return nil
}

func (a *App) FanCurve() ([]curve.Point, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.svc.FanCurve()
}

// DefaultCurve is what Reset puts back.
func (a *App) DefaultCurve() []curve.Point { return slices.Clone(curve.Default) }

// SetFanCurve applies the curve at once (a running controller reads it on its next tick) and remembers it.
func (a *App) SetFanCurve(pts []curve.Point) error {
	a.mu.Lock()
	err := a.svc.SetFanCurve(pts)
	var got []curve.Point
	if err == nil {
		got, _ = a.svc.FanCurve()
	}
	a.mu.Unlock()
	if err != nil {
		return err
	}
	a.hmu.Lock()
	a.cfg.Curve = got
	cfg := a.cfg
	a.hmu.Unlock()
	if err := saveSettings(a.path, cfg); err != nil {
		log.Println("save fan curve:", err) // applied; only remembering it failed
	}
	return nil
}

func (a *App) Toggles() ([]core.Toggle, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.svc.Toggles()
}

func (a *App) SetToggle(id string, on bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.svc.SetToggle(id, on)
}

func (a *App) OperatingModes() ([]string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.svc.OperatingModes()
}

func (a *App) SetOperatingMode(mode string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.svc.SetOperatingMode(mode)
}

// GPU returns the poller's last sample while it is fresh. Asking nvidia-smi on every call would keep a
// dGPU that is about to sleep awake.
func (a *App) GPU() (core.GPUStatus, error) {
	a.dmu.Lock()
	g, at := a.lastGPU, a.gpuAt
	a.dmu.Unlock()
	if g != nil && time.Since(at) < 2*gpuFullEvery {
		return *g, nil
	}
	a.gmu.Lock()
	defer a.gmu.Unlock()
	return a.svc.GPU()
}

func (a *App) SetGPUPowerLimit(watts float64) error {
	a.gmu.Lock()
	defer a.gmu.Unlock()
	return a.svc.SetGPUPowerLimit(watts)
}

func (a *App) LockGPUClocks(minMHz, maxMHz int) error {
	a.gmu.Lock()
	defer a.gmu.Unlock()
	return a.svc.LockGPUClocks(minMHz, maxMHz)
}

func (a *App) ResetGPUClocks() error {
	a.gmu.Lock()
	defer a.gmu.Unlock()
	return a.svc.ResetGPUClocks()
}

func (a *App) SetGPUMode(mode string) error {
	a.gmu.Lock()
	defer a.gmu.Unlock()
	return a.svc.SetGPUMode(mode)
}

func (a *App) KillGPUProcess(pid int) error {
	a.gmu.Lock()
	defer a.gmu.Unlock()
	return a.svc.KillGPUProcess(pid)
}

func (a *App) DeviceInfo() (core.DeviceInfo, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.svc.DeviceInfo()
}

func (a *App) Diagnose() ([]core.Check, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.svc.Diagnose()
}

func (a *App) GetSettings() Settings {
	a.hmu.Lock()
	defer a.hmu.Unlock()
	return a.cfg
}

func (a *App) SaveSettings(s Settings) error {
	a.hmu.Lock()
	defer a.hmu.Unlock()
	// The Settings screen may hold a stale copy of the fan fields; SetFanMode and SetFanCurve own them.
	s.FanMode, s.FanCPU, s.FanGPU, s.Curve = a.cfg.FanMode, a.cfg.FanCPU, a.cfg.FanGPU, a.cfg.Curve
	if err := saveSettings(a.path, s); err != nil {
		return err
	}
	a.cfg = s
	return nil
}

// SetTheme keeps the window frame and the Mica backdrop in step with the in-app theme.
func (a *App) SetTheme(mode string) { a.applyTheme(mode) }

func (a *App) applyTheme(mode string) {
	if a.ctx == nil {
		return
	}
	switch mode {
	case "light":
		runtime.WindowSetLightTheme(a.ctx)
	case "dark":
		runtime.WindowSetDarkTheme(a.ctx)
	default:
		runtime.WindowSetSystemDefaultTheme(a.ctx)
	}
}

// Window controls for the custom title bar. Closing only hides: the fan controller keeps running.
func (a *App) WindowMinimise() {
	if a.ctx != nil {
		runtime.WindowMinimise(a.ctx)
	}
}

func (a *App) WindowToggleMaximise() {
	if a.ctx != nil {
		runtime.WindowToggleMaximise(a.ctx)
	}
}

func (a *App) WindowHide() {
	if a.ctx != nil {
		runtime.WindowHide(a.ctx)
	}
}

func (a *App) Copy(text string) error { return runtime.ClipboardSetText(a.ctx, text) }

// --- hardware pages (CPU, displays, ports, audio): read Windows directly, not the EC ---

func (a *App) CPUTopology() (core.CPUTopology, error) { return core.ReadCPUTopology() }

// CPULive samples per-thread load and clock. The CPU page calls it about once a second while it is open.
func (a *App) CPULive() (core.CPULive, error) {
	t, err := core.ReadCPUTopology()
	if err != nil {
		return core.CPULive{}, err
	}
	a.cmu.Lock()
	defer a.cmu.Unlock()
	if a.cpuMon == nil {
		if a.cpuMon, err = core.NewCPUMonitor(); err != nil {
			return core.CPULive{}, err
		}
	}
	return a.cpuMon.Read(t.Threads)
}

func (a *App) Displays() ([]core.Display, error) { return core.ReadDisplays() }
func (a *App) Panels() ([]core.Panel, error)     { return core.ReadPanels() }
func (a *App) Ports() ([]core.Port, error)       { return core.ReadPorts() }
func (a *App) Audio() (core.AudioStatus, error)  { return core.ReadAudio() }
func (a *App) OpenDTS(appID string) error        { return core.OpenDTS(appID) }

// RestoreAudio asks Windows for elevation and installs Acer's Intel Smart Sound and DTS drivers (see fix-audio.ps1):
// that brings back the built-in mic and DTS:X Ultra.
func (a *App) RestoreAudio() error { return core.RestoreAudio() }

// OpenURL opens an https link in the default browser.
func (a *App) OpenURL(u string) error {
	if !strings.HasPrefix(u, "https://") {
		return fmt.Errorf("refusing to open %q", u)
	}
	runtime.BrowserOpenURL(a.ctx, u)
	return nil
}

// GPULive is each adapter's load and memory from Windows' engine counters (the iGPU included).
func (a *App) GPULive() ([]core.GPULoad, error) {
	if _, err := a.CPULive(); err != nil { // collects the counters both read
		return nil, err
	}
	a.cmu.Lock()
	defer a.cmu.Unlock()
	return a.cpuMon.ReadGPUs(), nil
}

func (a *App) SetRefreshRate(device string, hz int) error { return core.SetRefreshRate(device, hz) }
