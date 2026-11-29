package core

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/a3ro-dev/new-nitrosense/internal/ades"
	"github.com/a3ro-dev/new-nitrosense/internal/cpusensor"
	"github.com/a3ro-dev/new-nitrosense/internal/curve"
)

// service is the real Service. Fans go through a backend (ades or wmi); operating
// modes and GPU mode only exist in Acer's service, so those always use ades.
type service struct {
	be   backend
	ades *ades.Client

	mu       sync.Mutex // serialises SetFanMode/Close; guards ctl
	ctl      *controller
	closed   bool
	interval time.Duration

	modeLabel atomic.Value // "curve" / "smart" while the controller runs, else ""
	pct       atomic.Int32 // percent the controller last commanded
	ctlErr    atomic.Value // string: why the controller gave up, if it did

	opMu    sync.Mutex
	opModes []int // supported operating modes, cached

	curveMu sync.RWMutex
	pts     []curve.Point // the editable fan curve; curve and smart modes both read it every tick

	gpuMu     sync.Mutex
	gpuMux    int // 0 unknown, 1 supported, -1 not supported
	gpuDriver string

	infoMu sync.Mutex
	info   *DeviceInfo

	cpuMu    sync.Mutex // guards the CPU sensor state below (see cpu.go)
	cpu      cpuSource  // MSR sensor via PawnIO, nil until it opens
	cpuErr   error      // why it is not open or last failed
	cpuTried time.Time
	openCPU  func() (cpuSource, error) // nil in tests: never touch the driver
	frozen   frozenTracker             // judges the EC's CPU temperature when there is no MSR sensor
	sysFrozen frozenTracker            // same for the EC's system sensor, which has no real source at all
	bat      batteryCache
}

// New connects a Service to the hardware. backend is "ades" (default) or "wmi" (needs admin).
func New(backend string) (Service, error) {
	be, err := newBackend(backend)
	if err != nil {
		return nil, err
	}
	s := newService(be, ades.New())
	s.openCPU = func() (cpuSource, error) {
		c, err := cpusensor.Open()
		if err != nil {
			return nil, err // not a typed-nil *Sensor in the interface
		}
		return c, nil
	}
	return s, nil
}

func newService(be backend, a *ades.Client) *service {
	s := &service{be: be, ades: a, interval: 2 * time.Second, pts: slices.Clone(curve.Default)}
	s.modeLabel.Store("")
	s.ctlErr.Store("")
	return s
}

func fanModeName(m ades.FanMode) string {
	if m < 0 || m > 2 {
		return fmt.Sprintf("unknown(%d)", m)
	}
	return [...]string{FanAuto, FanMax, FanCustom}[m]
}

// Operating modes by NitroSense's OPERATING_MODE value (see docs/reverse-engineering.md).
var opNames = map[int]string{ades.OpQuiet: "quiet", ades.OpDefault: "balanced", ades.OpExtreme: "performance", ades.OpTurbo: "turbo", ades.OpEco: "eco"}

func (s *service) Snapshot() (Snapshot, error) {
	r, err := s.be.read()
	if err != nil {
		return Snapshot{}, err
	}
	if !r.HaveUsage { // the wmi backend has no load numbers; borrow them from the service if it is up
		if m, err := s.ades.Monitor(); err == nil {
			r.CPUUsage, r.GPUUsage, r.RAMUsage, r.HaveUsage = m.CPUUsage, m.GPUUsage, m.RAMUsage, true
		}
	}
	cpu := s.cpuNow(r)
	s.cpuMu.Lock()
	sysValid := s.sysFrozen.valid(time.Now(), r.SysTemp, r.CPUUsage, r.HaveUsage)
	s.cpuMu.Unlock()
	snap := Snapshot{Time: time.Now(), CPUTemp: cpu.temp, CPUTempValid: cpu.valid, CPUCoreTemps: cpu.cores, CPUPowerW: cpu.powerW,
		GPUTemp: r.GPUTemp, SysTemp: r.SysTemp, SysTempValid: sysValid,
		CPUFanRPM: r.CPUFanRPM, GPUFanRPM: r.GPUFanRPM, CPUUsage: r.CPUUsage, GPUUsage: r.GPUUsage, RAMUsage: r.RAMUsage,
		FanMode: fanModeName(r.Mode)}
	if l := s.fanLabel(); l != "" {
		snap.FanMode, snap.FanPct = l, int(s.pct.Load())
	} else if r.Mode == ades.FanCustom {
		snap.FanPct = r.CPUPct
	}
	if m, err := s.ades.OperatingMode(); err == nil {
		snap.OperatingMode = opNames[m]
		if snap.OperatingMode == "" {
			snap.OperatingMode = fmt.Sprintf("unknown(%d)", m)
		}
	}
	return snap, nil
}

func pctOK(n int) bool { return n >= 0 && n <= 100 }

func (s *service) SetFanMode(mode string, cpu, gpu int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errors.New("service is closed")
	}
	switch mode {
	case FanCurve, FanSmart:
		s.stopController()
		s.ctlErr.Store("")
		if err := s.startController(mode); err != nil {
			s.be.setFans(ades.FanAuto, 50, 50) // never leave the fans pinned at the last custom speed
			return err
		}
		return nil
	case FanAuto:
		s.stopController()
		return s.be.setFans(ades.FanAuto, 50, 50)
	case FanMax:
		s.stopController()
		return s.be.setFans(ades.FanMax, 100, 100)
	case FanCustom:
		if !pctOK(cpu) || !pctOK(gpu) {
			return fmt.Errorf("fan percent must be 0-100, got CPU %d GPU %d", cpu, gpu)
		}
		s.stopController()
		return s.be.setFans(ades.FanCustom, cpu, gpu)
	}
	return fmt.Errorf("unknown fan mode %q (want auto, max, custom, curve or smart)", mode)
}

// OperatingModes lists the modes this model accepts, in NitroSense order. The ANV15-51 has
// quiet, balanced and performance on AC plus eco on battery; it has no turbo.
func (s *service) OperatingModes() ([]string, error) {
	vals, err := s.supportedOps()
	if err != nil {
		return nil, err
	}
	names := []string{}
	for _, v := range vals {
		if n, ok := opNames[v]; ok {
			names = append(names, n)
		}
	}
	return names, nil
}

func (s *service) supportedOps() ([]int, error) {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	if s.opModes == nil {
		v, err := s.ades.SupportedOperatingModes()
		if err != nil {
			return nil, err
		}
		s.opModes = v
	}
	return s.opModes, nil
}

func (s *service) SetOperatingMode(mode string) error {
	mode = strings.ToLower(strings.TrimSpace(mode))
	vals, err := s.supportedOps()
	if err != nil {
		return err
	}
	for v, n := range opNames {
		if n == mode && slices.Contains(vals, v) {
			return s.ades.SetOperatingMode(v)
		}
	}
	names, _ := s.OperatingModes()
	return fmt.Errorf("operating mode %q is not supported on this model (supported: %s)", mode, strings.Join(names, ", "))
}

// Close stops the controller and, if one was running, hands the fans back to the EC.
// A fixed mode (max, custom) set earlier is left alone so one-shot CLI calls keep working.
func (s *service) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	var err error
	if s.ctl != nil {
		s.stopController()
		err = s.be.setFans(ades.FanAuto, 50, 50)
	}
	s.be.close()
	s.cpuMu.Lock()
	if s.cpu != nil {
		s.cpu.Close()
		s.cpu = nil
	}
	s.openCPU = nil
	s.cpuMu.Unlock()
	return err
}

// ---- editable fan curve ----

func (s *service) curvePoints() []curve.Point {
	s.curveMu.RLock()
	defer s.curveMu.RUnlock()
	return slices.Clone(s.pts)
}

func (s *service) FanCurve() ([]curve.Point, error) { return s.curvePoints(), nil }

// SetFanCurve replaces the curve used by the curve and smart modes. A running controller picks it up on its next tick.
func (s *service) SetFanCurve(pts []curve.Point) error {
	if err := curve.Validate(pts); err != nil {
		return err
	}
	s.curveMu.Lock()
	s.pts = curve.Sorted(pts)
	s.curveMu.Unlock()
	return nil
}

// ---- software fan controller (curve / smart) ----

type controller struct{ stop, done chan struct{} }

type ctlState struct {
	pts   []curve.Point // refreshed from the service every tick, so edits apply live
	smart *curve.Smart  // nil for plain curve
	cur   int
	cpu   float64 // smoothed CPU package temperature, 0 until the first real reading
}

// CPU package temps jump 20-30°C within seconds on load bursts (measured 68<->100°C at ~40% load).
// Follow heat quickly but let go slowly (~40 s), and limit how fast the fan percent may change, so the
// fans ramp up promptly and come down smoothly instead of surging with every burst. Laptop CPUs are built
// to run ~10°C hotter than the GPU/system sensors the shared curve was tuned for, so the CPU counts 10°C cooler.
const (
	cpuRise, cpuFall = 0.3, 0.05
	cpuOffset        = 10.0
	slewUp, slewDown = 15, 3 // fan percent per 2 s tick
)

// tick reads the EC, picks a percent from the hottest real sensor and writes it if it changed.
func (s *service) tick(c *ctlState) error {
	r, err := s.be.read()
	if err != nil {
		return err
	}
	// the EC's CPU temperature is stuck at 25°C on the ANV15-51: use it only if it is real (MSR sensor)
	hot := max(r.GPUTemp, r.SysTemp)
	if cpu := s.cpuNow(r); cpu.valid {
		c.cpu = curve.Smooth(c.cpu, cpu.temp, cpuRise, cpuFall)
		hot = max(hot, c.cpu-cpuOffset)
	}
	c.pts = s.curvePoints()
	var target int
	if c.smart != nil {
		c.smart.Points = c.pts
		target = c.smart.Step(time.Now(), hot, r.CPUUsage, r.GPUUsage)
	} else {
		target = curve.Hysteresis(c.cur, curve.Pct(c.pts, hot), 5)
	}
	target = curve.Slew(c.cur, target, slewUp, slewDown)
	// rewrite if the EC left custom mode behind our back (NitroSense, a hotkey)
	if target != c.cur || r.Mode != ades.FanCustom {
		if err := s.be.setFans(ades.FanCustom, target, target); err != nil {
			return err
		}
		c.cur = target
	}
	s.pct.Store(int32(target))
	return nil
}

// startController runs the first tick synchronously so a dead backend is an error, not a silent no-op.
func (s *service) startController(mode string) error {
	c := &ctlState{pts: s.curvePoints(), cur: -1}
	if mode == FanSmart {
		c.smart = curve.NewSmart()
	}
	if err := s.tick(c); err != nil {
		return err
	}
	s.modeLabel.Store(mode)
	ctl := &controller{make(chan struct{}), make(chan struct{})}
	s.ctl = ctl
	go s.loop(c, ctl)
	return nil
}

func (s *service) loop(c *ctlState, ctl *controller) {
	defer close(ctl.done)
	t := time.NewTicker(s.interval)
	defer t.Stop()
	fails := 0
	for {
		select {
		case <-ctl.stop:
			return
		case <-t.C:
		}
		if err := s.tick(c); err == nil {
			fails = 0
		} else if fails++; fails >= 5 {
			// 5 failures in a row: stop driving blind and let the EC take over
			s.ctlErr.Store(fmt.Sprintf("fan controller stopped after %d failures, EC auto restored: %v", fails, err))
			s.modeLabel.Store("")
			s.be.setFans(ades.FanAuto, 50, 50)
			return
		}
	}
}

// stopController must be called with s.mu held.
func (s *service) stopController() {
	if s.ctl == nil {
		return
	}
	close(s.ctl.stop)
	<-s.ctl.done
	s.ctl = nil
	s.modeLabel.Store("")
}

var _ Service = (*service)(nil)
