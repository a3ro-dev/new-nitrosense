package core

import (
	"runtime"
	"time"

	"github.com/a3ro-dev/new-nitrosense/internal/cpusensor"
)

// cpuSource is the real CPU sensor (MSRs via PawnIO); *cpusensor.Sensor implements it.
type cpuSource interface {
	Read() (cpusensor.Reading, error)
	Close() error
}

const cpuRetry = 30 * time.Second // how often to retry opening the driver after a failure

type cpuInfo struct {
	temp   float64
	valid  bool
	cores  []float64
	powerW float64
}

// cpuNow returns the CPU temperature to trust. With the MSR sensor it is the real package temperature;
// without it, the EC's reported value, valid only if it demonstrably moves (the ANV15-51 reports a frozen 25°C).
func (s *service) cpuNow(r reading) cpuInfo {
	s.cpuMu.Lock()
	defer s.cpuMu.Unlock()
	if s.cpu == nil && s.openCPU != nil && time.Since(s.cpuTried) >= cpuRetry {
		s.cpuTried = time.Now()
		if c, err := s.openCPU(); err != nil {
			s.cpuErr = err
		} else {
			s.cpu, s.cpuErr = c, nil
		}
	}
	if s.cpu != nil {
		c, err := s.cpu.Read()
		if err == nil {
			s.cpuErr = nil
			return cpuInfo{c.PackageC, true, c.CoreC, c.PowerW}
		}
		s.cpuErr = err
	}
	return cpuInfo{temp: r.CPUTemp, valid: s.frozen.valid(time.Now(), r.CPUTemp, r.CPUUsage, r.HaveUsage)}
}

// frozenAfter is how long an unchanged reading, while CPU load varies, proves the sensor is stuck.
const frozenAfter = 60 * time.Second

// frozenTracker judges a temperature that has no MSR behind it. A sensor counts as real only after it
// has changed at least once, and stops counting if it then sits on one value for frozenAfter while the
// CPU usage swings by more than 10 points.
type frozenTracker struct {
	last       float64
	since      time.Time
	seenChange bool
	minU, maxU float64
}

func (f *frozenTracker) valid(now time.Time, temp, usage float64, haveUsage bool) bool {
	if temp <= 0 {
		return false
	}
	if !haveUsage {
		usage = 0
	}
	if f.since.IsZero() || temp != f.last {
		f.seenChange = f.seenChange || !f.since.IsZero()
		f.last, f.since, f.minU, f.maxU = temp, now, usage, usage
		return f.seenChange
	}
	f.minU, f.maxU = min(f.minU, usage), max(f.maxU, usage)
	frozen := now.Sub(f.since) > frozenAfter && f.maxU-f.minU > 10
	return f.seenChange && !frozen
}

// cpuSourceCheck is the Diagnose entry for where the CPU temperature comes from.
func (s *service) cpuSourceCheck(r reading) Check {
	s.cpuMu.Lock()
	s.cpuTried = time.Time{} // diagnose should retry the driver now, not in 30 s
	s.cpuMu.Unlock()
	if c := s.cpuNow(r); c.valid && s.cpuActive() {
		if runtime.GOOS == "linux" {
			return chk("thermals", "CPU temp source", ok, "real package temperature from coretemp: %.0f°C, %d cores, %.1f W", c.temp, len(c.cores), c.powerW)
		}
		return chk("thermals", "CPU temp source", ok, "real package temperature from MSRs via PawnIO: %.0f°C, %d cores, %.1f W", c.temp, len(c.cores), c.powerW)
	}
	s.cpuMu.Lock()
	err := s.cpuErr
	s.cpuMu.Unlock()
	switch {
	case err == nil:
		return chk("thermals", "CPU temp source", warn, "no MSR sensor; using the EC value (%.0f°C), which is not trusted until it is seen moving", r.CPUTemp)
	case runtime.GOOS == "linux":
		return chk("thermals", "CPU temp source", warn, "%v; fan control uses GPU/system sensors", err)
	case !isAdmin():
		return chk("thermals", "CPU temp source", warn, "not elevated, so PawnIO cannot be opened (%v); fan control ignores the EC's frozen CPU temperature and uses GPU/system sensors", err)
	}
	return chk("thermals", "CPU temp source", warn, "%v; install PawnIO (scripts/install.ps1 does) for the real CPU temperature. Until then fan control ignores the EC's frozen CPU temperature and uses GPU/system sensors", err)
}

func (s *service) cpuActive() bool {
	s.cpuMu.Lock()
	defer s.cpuMu.Unlock()
	return s.cpu != nil && s.cpuErr == nil
}
