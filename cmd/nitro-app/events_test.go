package main

import (
	"strings"
	"testing"
	"time"

	"github.com/a3ro-dev/new-nitrosense/internal/core"
)

var t0 = time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)

func snap(sec int, mut func(*core.Snapshot)) core.Snapshot {
	s := core.Snapshot{Time: t0.Add(time.Duration(sec) * time.Second), CPUFanRPM: 3000, GPUFanRPM: 2800, GPUTemp: 50, SysTemp: 40,
		FanMode: core.FanCurve, OperatingMode: "balanced"}
	if mut != nil {
		mut(&s)
	}
	return s
}

func titles(evs []Event) string {
	var t []string
	for _, e := range evs {
		t = append(t, e.Title)
	}
	return strings.Join(t, " | ")
}

func TestFansStopAndStartNeedTwoSamples(t *testing.T) {
	l := newEventLog()
	l.onSnapshot(snap(0, nil))
	stop := func(s *core.Snapshot) { s.CPUFanRPM, s.GPUFanRPM = 0, 0 }
	if got := l.onSnapshot(snap(2, stop)); len(got) != 0 {
		t.Fatalf("one zero sample raised %s", titles(got))
	}
	if got := l.onSnapshot(snap(4, nil)); len(got) != 0 { // a flicker, back to normal
		t.Fatalf("flicker raised %s", titles(got))
	}
	l.onSnapshot(snap(6, stop))
	if got := l.onSnapshot(snap(8, stop)); titles(got) != "Fans stopped" {
		t.Fatalf("got %q", titles(got))
	}
	if got := l.onSnapshot(snap(10, stop)); len(got) != 0 {
		t.Fatalf("repeat raised %s", titles(got))
	}
	l.onSnapshot(snap(12, nil))
	if got := l.onSnapshot(snap(14, nil)); titles(got) != "Fans started" {
		t.Fatalf("got %q", titles(got))
	}
}

func TestModeChanges(t *testing.T) {
	l := newEventLog()
	l.onSnapshot(snap(0, nil))
	got := l.onSnapshot(snap(2, func(s *core.Snapshot) { s.FanMode, s.OperatingMode = core.FanMax, "performance" }))
	if titles(got) != "Fan mode: Max | Operating mode: Performance" || got[0].Detail != "was Curve" {
		t.Fatalf("got %q / %q", titles(got), got[0].Detail)
	}
}

func TestTemperatureCrossingsUseHysteresisAndIgnoreInvalidCPU(t *testing.T) {
	l := newEventLog()
	l.onSnapshot(snap(0, nil))
	hot := func(v float64) func(*core.Snapshot) {
		return func(s *core.Snapshot) { s.GPUTemp = v; s.CPUTemp = 25 } // CPUTempValid stays false: the frozen 25
	}
	if got := l.onSnapshot(snap(2, hot(81))); titles(got) != "GPU reached 81 °C" || got[0].Level != "warn" {
		t.Fatalf("got %+v", got)
	}
	if got := l.onSnapshot(snap(4, hot(79))); len(got) != 0 { // inside the 3 °C band: still hot
		t.Fatalf("band: %s", titles(got))
	}
	if got := l.onSnapshot(snap(6, hot(91))); got[0].Level != "crit" {
		t.Fatalf("got %+v", got)
	}
	l.onSnapshot(snap(8, hot(70)))
	got := l.onSnapshot(snap(10, hot(70)))
	if titles(got) != "GPU back under 80 °C" {
		t.Fatalf("cooldown: %q", titles(got))
	}
	// a real CPU sensor counts
	got = l.onSnapshot(snap(12, func(s *core.Snapshot) { s.CPUTempValid, s.CPUTemp = true, 85 }))
	if titles(got) != "CPU reached 85 °C" {
		t.Fatalf("cpu: %q", titles(got))
	}
}

func TestGPUWakeNamesTheProcessAndSleepTheDuration(t *testing.T) {
	l := newEventLog()
	if got := l.onGPU(false, core.GPUStatus{}, t0); len(got) != 0 {
		t.Fatal("baseline raised events")
	}
	g := core.GPUStatus{Awake: true, Processes: []core.GPUProcess{{PID: 1, Name: "chrome.exe"}, {PID: 2, Name: "chrome.exe"}, {PID: 3, Name: "Code.exe"}}}
	got := l.onGPU(true, g, t0.Add(10*time.Second))
	if titles(got) != "dGPU woke up" || got[0].Detail != "used by chrome.exe, Code.exe" {
		t.Fatalf("wake: %+v", got)
	}
	got = l.onGPU(false, core.GPUStatus{}, t0.Add(10*time.Second+125*time.Second))
	if titles(got) != "dGPU went to sleep" || got[0].Detail != "was awake for 2 min 5 s" {
		t.Fatalf("sleep: %+v", got)
	}
	if got := l.onGPU(true, core.GPUStatus{Awake: true}, t0.Add(time.Hour)); got[0].Detail != "used by no process we could name" {
		t.Fatalf("no procs: %+v", got)
	}
}

func TestThrottleEventsSkipIdleReasons(t *testing.T) {
	l := newEventLog()
	l.onGPU(true, core.GPUStatus{ThrottleReasons: []string{"gpu_idle"}}, t0)
	if got := l.onGPU(true, core.GPUStatus{ThrottleReasons: []string{"gpu_idle", "display_clock_setting"}}, t0.Add(6*time.Second)); len(got) != 0 {
		t.Fatalf("idle reasons raised %s", titles(got))
	}
	got := l.onGPU(true, core.GPUStatus{ThrottleReasons: []string{"sw_power_cap"}}, t0.Add(12*time.Second))
	if titles(got) != "GPU throttling" || got[0].Detail != "software power cap" || got[0].Level != "warn" {
		t.Fatalf("got %+v", got)
	}
	if got := l.onGPU(true, core.GPUStatus{ThrottleReasons: []string{"sw_power_cap"}}, t0.Add(18*time.Second)); len(got) != 0 {
		t.Fatal("unchanged throttling repeated")
	}
	if got := l.onGPU(true, core.GPUStatus{}, t0.Add(24*time.Second)); titles(got) != "GPU stopped throttling" {
		t.Fatalf("got %q", titles(got))
	}
}

func TestBatteryEvents(t *testing.T) {
	l := newEventLog()
	l.onBattery(core.Battery{Present: true, ACOnline: true, Percent: 100}, t0)
	if got := l.onBattery(core.Battery{Present: true, ACOnline: false, Percent: 99}, t0); titles(got) != "Running on battery" {
		t.Fatalf("got %q", titles(got))
	}
	if got := l.onBattery(core.Battery{Present: true, Percent: 19}, t0); titles(got) != "Battery under 20%" {
		t.Fatalf("got %q", titles(got))
	}
	if got := l.onBattery(core.Battery{Present: true, Percent: 18}, t0); len(got) != 0 {
		t.Fatal("low battery repeated")
	}
	if got := l.onBattery(core.Battery{Present: true, Percent: 9}, t0); titles(got) != "Battery under 10%" {
		t.Fatalf("got %q", titles(got))
	}
	if got := l.onBattery(core.Battery{Present: true, ACOnline: true, Percent: 9}, t0); titles(got) != "Charger connected" {
		t.Fatalf("got %q", titles(got))
	}
	if got := l.onBattery(core.Battery{}, t0); len(got) != 0 {
		t.Fatal("no battery raised events")
	}
}

func TestLogKeepsTheLatestEvents(t *testing.T) {
	l := newEventLog()
	var out []Event
	for i := 0; i < eventsMax+20; i++ {
		l.push(&out, t0, "app", "info", "e", "")
	}
	if len(l.all()) != eventsMax {
		t.Fatalf("kept %d", len(l.all()))
	}
}
