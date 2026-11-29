package main

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/a3ro-dev/new-nitrosense/internal/core"
)

// Event is one line of the timeline: something that changed, not a reading.
type Event struct {
	Time   time.Time `json:"time"`
	Kind   string    `json:"kind"`  // app, fan, mode, thermal, gpu, throttle, power
	Level  string    `json:"level"` // info, warn, crit
	Title  string    `json:"title"`
	Detail string    `json:"detail,omitempty"`
}

const eventsMax = 300

// Temperature steps that raise an event, and how far a sensor must fall back before it can raise it again.
const (
	tempWarn  = 80.0
	tempCrit  = 90.0
	tempReset = 3.0
)

// eventLog turns the stream of snapshots, GPU samples and battery samples into events. Keeping it
// separate from App makes it testable with scripted input.
type eventLog struct {
	mu   sync.Mutex
	list []Event

	seen        bool // the first snapshot has set the baseline
	fanMode, op string
	fansRunning bool
	fanFlip     int
	level       map[string]int // per sensor: 0 normal, 1 warn, 2 crit

	gpuSeen    bool
	gpuAwake   bool
	gpuSince   time.Time
	throttle   []string
	batSeen    bool
	acOnline   bool
	lowBattery int // 0 none, 1 under 20%, 2 under 10%
}

func newEventLog() *eventLog { return &eventLog{level: map[string]int{}} }

func (l *eventLog) all() []Event {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.list)
}

func (l *eventLog) push(out *[]Event, t time.Time, kind, level, title, detail string) {
	e := Event{Time: t, Kind: kind, Level: level, Title: title, Detail: detail}
	l.list = append(l.list, e)
	if len(l.list) > eventsMax {
		l.list = l.list[len(l.list)-eventsMax:]
	}
	*out = append(*out, e)
}

var fanModeLabel = map[string]string{core.FanAuto: "Auto", core.FanMax: "Max", core.FanCustom: "Custom", core.FanCurve: "Curve", core.FanSmart: "Smart"}

func label(m string) string {
	if v, ok := fanModeLabel[m]; ok {
		return v
	}
	if m == "" {
		return "unknown"
	}
	return strings.ToUpper(m[:1]) + m[1:]
}

// onSnapshot returns the events this snapshot caused. The CPU temperature only counts when it is real.
func (l *eventLog) onSnapshot(s core.Snapshot) []Event {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []Event
	t := s.Time
	running := s.CPUFanRPM > 0 || s.GPUFanRPM > 0
	if !l.seen {
		l.seen, l.fanMode, l.op, l.fansRunning = true, s.FanMode, s.OperatingMode, running
		l.push(&out, t, "app", "info", "Started watching", fmt.Sprintf("%s fans, %s mode", label(s.FanMode), label(s.OperatingMode)))
		return out
	}
	if s.FanMode != l.fanMode {
		l.push(&out, t, "mode", "info", "Fan mode: "+label(s.FanMode), "was "+label(l.fanMode))
		l.fanMode = s.FanMode
	}
	if s.OperatingMode != l.op && s.OperatingMode != "" {
		l.push(&out, t, "mode", "info", "Operating mode: "+label(s.OperatingMode), "was "+label(l.op))
		l.op = s.OperatingMode
	}
	// The tach flickers through 0 while a fan spins up, so a change has to hold for two samples.
	if running != l.fansRunning {
		if l.fanFlip++; l.fanFlip >= 2 {
			l.fansRunning, l.fanFlip = running, 0
			if running {
				l.push(&out, t, "fan", "info", "Fans started", fmt.Sprintf("CPU %d rpm, GPU %d rpm", s.CPUFanRPM, s.GPUFanRPM))
			} else {
				l.push(&out, t, "fan", "info", "Fans stopped", fmt.Sprintf("%s fans, hottest sensor %.0f °C", label(s.FanMode), hottest(s)))
			}
		}
	} else {
		l.fanFlip = 0
	}
	sensors := []struct {
		name string
		v    float64
		ok   bool
	}{{"GPU", s.GPUTemp, s.GPUTemp > 0}, {"System", s.SysTemp, s.SysTemp > 0}, {"CPU", s.CPUTemp, s.CPUTempValid}}
	for _, x := range sensors {
		if !x.ok {
			continue
		}
		cur := l.level[x.name]
		switch {
		case x.v >= tempCrit && cur < 2:
			l.level[x.name] = 2
			l.push(&out, t, "thermal", "crit", fmt.Sprintf("%s reached %.0f °C", x.name, x.v), fmt.Sprintf("above %.0f °C", tempCrit))
		case x.v >= tempWarn && cur < 1:
			l.level[x.name] = 1
			l.push(&out, t, "thermal", "warn", fmt.Sprintf("%s reached %.0f °C", x.name, x.v), fmt.Sprintf("above %.0f °C", tempWarn))
		case cur == 2 && x.v < tempCrit-tempReset:
			l.level[x.name] = 1
		case cur == 1 && x.v < tempWarn-tempReset:
			l.level[x.name] = 0
			l.push(&out, t, "thermal", "info", fmt.Sprintf("%s back under %.0f °C", x.name, tempWarn), fmt.Sprintf("now %.0f °C", x.v))
		}
	}
	return out
}

func hottest(s core.Snapshot) float64 {
	h := max(s.GPUTemp, s.SysTemp)
	if s.CPUTempValid {
		h = max(h, s.CPUTemp)
	}
	return h
}

// Readable names for NVML clock event reasons. gpu_idle and the display clock are normal and stay quiet.
var throttleName = map[string]string{
	"sw_power_cap": "software power cap", "hw_slowdown": "hardware slowdown", "sw_thermal_slowdown": "software thermal limit",
	"hw_thermal_slowdown": "hardware thermal limit", "hw_power_brake_slowdown": "power brake", "applications_clocks_setting": "locked clocks",
	"sync_boost": "sync boost",
}

func throttling(reasons []string) []string {
	var r []string
	for _, x := range reasons {
		if n, ok := throttleName[x]; ok {
			r = append(r, n)
		}
	}
	slices.Sort(r)
	return r
}

// onGPU takes one GPU sample. g is only read when awake; its process list says who woke the GPU.
func (l *eventLog) onGPU(awake bool, g core.GPUStatus, t time.Time) []Event {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []Event
	if !l.gpuSeen {
		l.gpuSeen, l.gpuAwake, l.gpuSince = true, awake, t
		if awake {
			l.throttle = throttling(g.ThrottleReasons)
		}
		return out
	}
	if awake != l.gpuAwake {
		if awake {
			l.push(&out, t, "gpu", "info", "dGPU woke up", "used by "+procList(g.Processes))
			l.throttle = nil
		} else {
			l.push(&out, t, "gpu", "info", "dGPU went to sleep", "was awake for "+dur(t.Sub(l.gpuSince)))
		}
		l.gpuAwake, l.gpuSince = awake, t
	}
	if !awake {
		return out
	}
	now := throttling(g.ThrottleReasons)
	if added := without(now, l.throttle); len(added) > 0 {
		l.push(&out, t, "throttle", "warn", "GPU throttling", strings.Join(added, ", "))
	} else if len(now) == 0 && len(l.throttle) > 0 {
		l.push(&out, t, "throttle", "info", "GPU stopped throttling", "was "+strings.Join(l.throttle, ", "))
	}
	l.throttle = now
	return out
}

func without(a, b []string) []string {
	var r []string
	for _, x := range a {
		if !slices.Contains(b, x) {
			r = append(r, x)
		}
	}
	return r
}

func procList(ps []core.GPUProcess) string {
	var names []string
	for _, p := range ps {
		if p.Name != "" && !slices.Contains(names, p.Name) {
			names = append(names, p.Name)
		}
	}
	switch len(names) {
	case 0:
		return "no process we could name"
	case 1, 2, 3:
		return strings.Join(names, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(names[:3], ", "), len(names)-3)
}

func dur(d time.Duration) string {
	d = d.Round(time.Second)
	if d < time.Minute {
		return fmt.Sprintf("%d s", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%d min %d s", int(d.Minutes()), int(d.Seconds())%60)
	}
	return fmt.Sprintf("%d h %d min", int(d.Hours()), int(d.Minutes())%60)
}

// onBattery notes charger changes and low charge.
func (l *eventLog) onBattery(b core.Battery, t time.Time) []Event {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []Event
	if !b.Present {
		return out
	}
	if !l.batSeen {
		l.batSeen, l.acOnline = true, b.ACOnline
	} else if b.ACOnline != l.acOnline {
		l.acOnline = b.ACOnline
		if b.ACOnline {
			l.push(&out, t, "power", "info", "Charger connected", fmt.Sprintf("battery at %.0f%%", b.Percent))
		} else {
			l.push(&out, t, "power", "info", "Running on battery", fmt.Sprintf("battery at %.0f%%", b.Percent))
		}
	}
	switch {
	case b.ACOnline || b.Percent > 20:
		l.lowBattery = 0
	case b.Percent <= 10 && l.lowBattery < 2:
		l.lowBattery = 2
		l.push(&out, t, "power", "crit", "Battery under 10%", fmt.Sprintf("%.0f%% left", b.Percent))
	case b.Percent <= 20 && l.lowBattery < 1:
		l.lowBattery = 1
		l.push(&out, t, "power", "warn", "Battery under 20%", fmt.Sprintf("%.0f%% left", b.Percent))
	}
	return out
}
