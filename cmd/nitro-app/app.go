package main

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/a3ro-dev/new-nitrosense/internal/core"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

var version = "dev"

const (
	pollEvery = 1500 * time.Millisecond
	histMax   = 240 // a little over 5 minutes at pollEvery
)

// App is the Wails-bound object. It only ever talks to core.Service.
// Every service call is serialised: the EC and nvidia-smi don't like parallel callers.
type App struct {
	ctx  context.Context
	svc  core.Service
	fake bool

	mu sync.Mutex // guards svc

	hmu  sync.Mutex // guards hist and cfg
	hist []core.Snapshot
	cfg  Settings
	path string

	emit func(event string, data ...any)
	done chan struct{}
}

func NewApp(svc core.Service, fake bool, path string) *App {
	a := &App{svc: svc, fake: fake, path: path, cfg: loadSettings(path), done: make(chan struct{})}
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
	if !a.fake && a.cfg.FanMode != "" {
		go func() { // put back the fan mode from last time (curve on first run)
			a.mu.Lock() // every service call is serialised
			err := a.svc.SetFanMode(a.cfg.FanMode, a.cfg.FanCPU, a.cfg.FanGPU)
			a.mu.Unlock()
			if err != nil {
				log.Println("restore fan mode:", err)
			}
		}()
	}
	go a.poll()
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

// Quit really exits (closing only hides). shutdown then hands the fans back to the EC if a controller ran.
func (a *App) Quit() {
	if a.ctx != nil {
		runtime.Quit(a.ctx)
	}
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

// tick reads one snapshot, keeps it for History and pushes it to the window.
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
}

type Info struct {
	Version string `json:"version"`
	Fake    bool   `json:"fake"`
	Browser bool   `json:"browser"`
}

// --- bound methods (what the frontend calls) ---

func (a *App) Info() Info { return Info{Version: version, Fake: a.fake} }

func (a *App) History() []core.Snapshot {
	a.hmu.Lock()
	defer a.hmu.Unlock()
	return append([]core.Snapshot(nil), a.hist...)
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

func (a *App) GPU() (core.GPUStatus, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.svc.GPU()
}

func (a *App) SetGPUPowerLimit(watts float64) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.svc.SetGPUPowerLimit(watts)
}

func (a *App) LockGPUClocks(minMHz, maxMHz int) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.svc.LockGPUClocks(minMHz, maxMHz)
}

func (a *App) ResetGPUClocks() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.svc.ResetGPUClocks()
}

func (a *App) SetGPUMode(mode string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.svc.SetGPUMode(mode)
}

func (a *App) KillGPUProcess(pid int) error {
	a.mu.Lock()
	defer a.mu.Unlock()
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
	// The Settings screen may hold a stale copy of the fan fields; SetFanMode owns them.
	s.FanMode, s.FanCPU, s.FanGPU = a.cfg.FanMode, a.cfg.FanCPU, a.cfg.FanGPU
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

func (a *App) Copy(text string) error { return runtime.ClipboardSetText(a.ctx, text) }
