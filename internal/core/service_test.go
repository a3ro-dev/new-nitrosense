package core

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/a3ro-dev/new-nitrosense/internal/ades"
)

type call struct {
	mode     ades.FanMode
	cpu, gpu int
}

// fakeBE is a backend with scripted temperatures that records every fan write.
type fakeBE struct {
	mu    sync.Mutex
	r     reading
	err   error
	calls []call
}

func (f *fakeBE) read() (reading, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return reading{}, f.err
	}
	r := f.r
	if n := len(f.calls); n > 0 { // the EC mirrors what was last written
		r.Mode = f.calls[n-1].mode
	}
	return r, nil
}

func (f *fakeBE) setFans(m ades.FanMode, cpu, gpu int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, call{m, cpu, gpu})
	return nil
}

func (f *fakeBE) close() {}

func (f *fakeBE) last() (call, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.calls) == 0 {
		return call{}, 0
	}
	return f.calls[len(f.calls)-1], len(f.calls)
}

// deadADES points at a port nothing listens on, so operating-mode calls fail fast.
func deadADES() *ades.Client {
	return &ades.Client{Addr: "127.0.0.1:1", Timeout: 100 * time.Millisecond}
}

func newTest(be backend) *service {
	s := newService(be, deadADES())
	s.interval = 5 * time.Millisecond
	return s
}

func TestCurveControllerDrivesFansAndCloseRestoresAuto(t *testing.T) {
	be := &fakeBE{r: reading{CPUTemp: 25, GPUTemp: 55, SysTemp: 40, HaveUsage: true}} // CPU sensor stuck at 25
	s := newTest(be)
	if err := s.SetFanMode(FanCurve, 0, 0); err != nil {
		t.Fatal(err)
	}
	if c, _ := be.last(); c.mode != ades.FanCustom || c.cpu != 35 { // hottest is GPU 55°C -> 35%
		t.Fatalf("first write = %+v, want custom 35%%", c)
	}
	if got := s.fanLabel(); got != FanCurve {
		t.Errorf("label = %q", got)
	}
	be.mu.Lock()
	be.r.GPUTemp = 75 // heat up: the loop must follow
	be.mu.Unlock()
	waitFor(t, func() bool { c, _ := be.last(); return c.cpu == 70 })
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if c, _ := be.last(); c.mode != ades.FanAuto {
		t.Errorf("after Close last write = %+v, want auto", c)
	}
	_, n := be.last()
	time.Sleep(30 * time.Millisecond)
	if _, m := be.last(); m != n {
		t.Error("controller kept writing after Close")
	}
}

func TestStaticModeStopsControllerAndCloseKeepsIt(t *testing.T) {
	be := &fakeBE{r: reading{GPUTemp: 50}}
	s := newTest(be)
	if err := s.SetFanMode(FanSmart, 0, 0); err != nil {
		t.Fatal(err)
	}
	if err := s.SetFanMode(FanMax, 0, 0); err != nil {
		t.Fatal(err)
	}
	if s.fanLabel() != "" {
		t.Error("controller label should clear on a static mode")
	}
	_, n := be.last()
	time.Sleep(30 * time.Millisecond)
	if c, m := be.last(); m != n || c.mode != ades.FanMax {
		t.Errorf("controller still writing or wrong mode: %+v (%d -> %d)", c, n, m)
	}
	s.Close()
	if c, _ := be.last(); c.mode != ades.FanMax {
		t.Errorf("Close with no controller must leave max alone, last = %+v", c)
	}
}

func TestSetFanModeValidation(t *testing.T) {
	s := newTest(&fakeBE{})
	if err := s.SetFanMode("turbo-fans", 0, 0); err == nil {
		t.Error("unknown mode accepted")
	}
	if err := s.SetFanMode(FanCustom, 101, 50); err == nil {
		t.Error("101% accepted")
	}
	if err := s.SetFanMode(FanCustom, 40, -1); err == nil {
		t.Error("-1% accepted")
	}
}

func TestControllerStartFailureIsAnErrorAndFallsBackToAuto(t *testing.T) {
	be := &fakeBE{err: errors.New("service down")}
	s := newTest(be)
	if err := s.SetFanMode(FanCurve, 0, 0); err == nil {
		t.Fatal("expected the first read error")
	}
	if s.fanLabel() != "" {
		t.Error("label set despite failed start")
	}
}

func TestControllerGivesUpAfterRepeatedFailures(t *testing.T) {
	be := &fakeBE{r: reading{GPUTemp: 50}}
	s := newTest(be)
	if err := s.SetFanMode(FanCurve, 0, 0); err != nil {
		t.Fatal(err)
	}
	be.mu.Lock()
	be.err = errors.New("service down")
	be.mu.Unlock()
	waitFor(t, func() bool { e, _ := s.ctlErr.Load().(string); return e != "" })
	waitFor(t, func() bool { c, _ := be.last(); return c.mode == ades.FanAuto })
	if s.fanLabel() != "" {
		t.Error("label should clear when the controller gives up")
	}
	s.Close()
}

func TestRewritesWhenECLeavesCustomMode(t *testing.T) {
	be := &fakeBE{r: reading{GPUTemp: 55}}
	s := newTest(be)
	s.SetFanMode(FanCurve, 0, 0)
	_, n := be.last()
	be.mu.Lock()
	be.calls = append(be.calls, call{ades.FanAuto, 50, 50}) // NitroSense flips it back to auto
	be.mu.Unlock()
	waitFor(t, func() bool { c, m := be.last(); return m > n+1 && c.mode == ades.FanCustom })
	s.Close()
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	for i := 0; i < 400; i++ {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("condition not reached in 2s")
}

func TestThrottleReasons(t *testing.T) {
	got := throttleReasons(0x1 | 0x20 | 0x80)
	want := []string{"gpu_idle", "sw_thermal_slowdown", "hw_power_brake_slowdown"}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("got %v want %v", got, want)
		}
	}
	if r := throttleReasons(0); r == nil || len(r) != 0 {
		t.Errorf("zero mask should be an empty non-nil slice, got %#v", r)
	}
}

func TestParseGPUQuery(t *testing.T) {
	// captured from the ANV15-51: power.limit is [N/A], the enforced limit is 75 W
	line := "NVIDIA GeForce RTX 4050 Laptop GPU, 616.56, 34, 1.32, 75.00, 5.00, 75.00, 210, 405, 0, 159, 6141, P8, 0x0000000000000001, [N/A]\n"
	g, err := parseGPUQuery(line)
	if err != nil {
		t.Fatal(err)
	}
	if g.Name != "NVIDIA GeForce RTX 4050 Laptop GPU" || g.Driver != "616.56" || g.TempC != 34 || g.PowerW != 1.32 ||
		g.PowerLimitW != 75 || g.MinLimitW != 5 || g.MaxLimitW != 75 || g.CoreMHz != 210 || g.MemMHz != 405 ||
		g.VRAMUsedMB != 159 || g.VRAMTotalMB != 6141 || g.PState != "P8" || !g.Awake {
		t.Errorf("bad parse: %+v", g)
	}
	if len(g.ThrottleReasons) != 1 || g.ThrottleReasons[0] != "gpu_idle" {
		t.Errorf("throttle = %v", g.ThrottleReasons)
	}
	if _, err := parseGPUQuery("No devices were found"); err == nil {
		t.Error("garbage should be an error")
	}
}

func TestParseProcs(t *testing.T) {
	compute := `17964, C:\Users\x\AppData\Local\Programs\Ollama\lib\ollama\llama-server.exe, [N/A]` + "\n"
	pmon := "# gpu         pid   type     sm    mem    enc    dec    jpg    ofa    command \n" +
		"# Idx           #    C/G      %      %      %      %      %      %    name \n" +
		"    0      17964     C      -      -      -      -      -      -    llama-server.ex\n" +
		"    0       4242     G      -      -      -      -      -      -    chrome.exe\n"
	p := parseProcs(compute, pmon)
	if len(p) != 2 || p[0].PID != 17964 || p[0].Name != "llama-server.exe" || p[1].PID != 4242 || p[1].Name != "chrome.exe" {
		t.Errorf("procs = %+v", p)
	}
	if p := parseProcs("", ""); p == nil || len(p) != 0 {
		t.Errorf("empty should be a non-nil empty slice, got %#v", p)
	}
}

func TestBatteryReportAndHealth(t *testing.T) {
	xml := `<BatteryReport><Batteries><Battery><Chemistry>LION</Chemistry><DesignCapacity>57488</DesignCapacity><FullChargeCapacity>35820</FullChargeCapacity><CycleCount>718</CycleCount></Battery></Batteries></BatteryReport>`
	b, err := parseBatteryReport(xml)
	if err != nil || b != (battery{57488, 35820, 718}) {
		t.Fatalf("got %+v, %v", b, err)
	}
	cs := batteryHealth(b)
	if cs[0].Status != warn || cs[1].Status != ok {
		t.Errorf("62%% battery with 718 cycles should warn on capacity only: %+v", cs)
	}
	if _, err := parseBatteryReport("<x/>"); err == nil {
		t.Error("report without a battery should error")
	}
}

func TestCPUSensorSanity(t *testing.T) {
	stuck := []reading{{CPUTemp: 25, GPUTemp: 50, SysTemp: 40}, {CPUTemp: 25, GPUTemp: 51, SysTemp: 40}}
	if c := cpuSensorSanity(stuck); c.Status != warn {
		t.Errorf("stuck 25 should warn: %+v", c)
	}
	moving := []reading{{CPUTemp: 55, GPUTemp: 50}, {CPUTemp: 58, GPUTemp: 51}}
	if c := cpuSensorSanity(moving); c.Status != ok {
		t.Errorf("moving sensor should be ok: %+v", c)
	}
}

func TestFanChecks(t *testing.T) {
	has := func(cs []Check, name, status string) bool {
		for _, c := range cs {
			if c.Name == name && c.Status == status {
				return true
			}
		}
		return false
	}
	if cs := fanChecks(reading{Mode: ades.FanAuto}, ""); !has(cs, "CPU fan tach", ok) {
		t.Errorf("0 rpm in EC auto is normal: %+v", cs)
	}
	if cs := fanChecks(reading{Mode: ades.FanCustom, CPUFanRPM: 0, GPUFanRPM: 3000}, ""); !has(cs, "CPU fan tach", fail) {
		t.Errorf("0 rpm in custom must fail: %+v", cs)
	}
	if cs := fanChecks(reading{Mode: 7, CPUFanRPM: 100, GPUFanRPM: 100}, ""); !has(cs, "Fan mode", warn) {
		t.Errorf("unknown mode should warn: %+v", cs)
	}
}

func TestSNIDFromSerial(t *testing.T) {
	if got := snidFromSerial("NHQN8SI004411054BD7600"); got != "411054BD760" {
		t.Errorf("snid = %q", got)
	}
	if snidFromSerial("short") != "" {
		t.Error("non-22-char serial must not yield an SNID")
	}
}

func TestOperatingModeNames(t *testing.T) {
	s := newTest(&fakeBE{})
	s.opModes = []int{0, 1, 4, 6} // what the ANV15-51 reports
	names, err := s.OperatingModes()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"whisper", "eco", "quiet", "balanced", "performance", "ultimate"} // no turbo on this model
	for i := range want {
		if i >= len(names) || names[i] != want[i] {
			t.Fatalf("names = %v want %v", names, want)
		}
	}
	if err := s.SetOperatingMode("turbo"); err == nil {
		t.Error("turbo is not supported on this model and must be rejected before any write")
	}
}

func TestProfileName(t *testing.T) {
	cases := []struct {
		acer     int
		last     string
		ultimate bool
		want     string
	}{
		{0, "whisper", false, "whisper"},  // whisper rides on Acer's quiet
		{1, "whisper", false, "balanced"}, // a hotkey moved Acer's mode since: report what is real
		{4, "", true, "ultimate"},         // read back from the plan after a restart
		{4, "", false, "performance"},
		{4, "performance", true, "performance"}, // the profile this process set wins
		{9, "", false, "unknown(9)"},
	}
	for _, c := range cases {
		if got := profileName(c.acer, c.last, c.ultimate); got != c.want {
			t.Errorf("profileName(%d, %q, %v) = %q, want %q", c.acer, c.last, c.ultimate, got, c.want)
		}
	}
}
