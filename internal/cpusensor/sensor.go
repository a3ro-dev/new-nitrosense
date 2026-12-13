package cpusensor

import (
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"
)

// ErrUnavailable wraps every reason the sensor cannot be opened (no driver, not admin, not Intel).
var ErrUnavailable = errors.New("CPU sensor unavailable")

// Reading is one sample. CoreC has one entry per physical core that reported a valid temperature.
type Reading struct {
	PackageC float64
	CoreC    []float64
	PowerW   float64 // 0 until two energy samples exist or when RAPL is unreadable
}

// msrReader reads one MSR on a given logical CPU. Implemented over PawnIO on Windows.
type msrReader interface {
	ReadMSR(cpu int, msr uint32) (uint64, error)
	Cores() []int // one logical CPU per physical core
	Close() error
}

const (
	minInterval = 250 * time.Millisecond // calls closer than this get the cached sample
	minWindow   = 100 * time.Millisecond // shortest energy window worth dividing by
)

type reader interface {
	Read() (Reading, error)
	Close() error
}

type Sensor struct {
	src reader
}

func (s *Sensor) Read() (Reading, error) { return s.src.Read() }
func (s *Sensor) Close() error           { return s.src.Close() }

type msrSource struct {
	m     msrReader
	tjmax float64
	unitJ float64 // 0 when RAPL is unreadable

	mu       sync.Mutex
	lastE    uint32
	lastET   time.Time
	last     Reading
	lastRead time.Time
}

func newSensor(m msrReader) (*Sensor, error) {
	cores := m.Cores()
	if len(cores) == 0 {
		return nil, fmt.Errorf("%w: no CPU cores found", ErrUnavailable)
	}
	s := &msrSource{m: m, tjmax: 100} // 100°C when the MSR reads 0, as other monitors do
	if v, err := m.ReadMSR(cores[0], msrTempTarget); err == nil && TjMax(v) > 0 {
		s.tjmax = TjMax(v)
	}
	if u, err := m.ReadMSR(cores[0], msrRAPLUnit); err == nil && u != 0 {
		if e, err := m.ReadMSR(cores[0], msrPkgEnergy); err == nil {
			s.unitJ, s.lastE, s.lastET = EnergyUnitJ(u), uint32(e), time.Now()
		}
	}
	if _, err := s.sample(); err != nil { // prove the thermal MSRs work before claiming a sensor
		return nil, err
	}
	s.lastRead = time.Time{} // the validation sample has a ms-wide power window; never serve it from cache
	return &Sensor{src: s}, nil
}

// Read returns the latest sample. The first call after open waits ~100 ms so power is known.
func (s *msrSource) Read() (Reading, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.lastRead.IsZero() && time.Since(s.lastRead) < minInterval {
		return s.copy(), nil
	}
	if !s.lastET.IsZero() {
		if w := minWindow - time.Since(s.lastET); w > 0 {
			time.Sleep(w)
		}
	}
	r, err := s.sample()
	if err != nil {
		return Reading{}, err
	}
	return r, nil
}

func (s *msrSource) copy() Reading {
	r := s.last
	r.CoreC = slices.Clone(r.CoreC)
	return r
}

// sample reads everything; s.mu must be held (or the sensor not yet shared).
func (s *msrSource) sample() (Reading, error) {
	cores := s.m.Cores()
	var r Reading
	for _, cpu := range cores {
		if v, err := s.m.ReadMSR(cpu, msrThermStatus); err == nil {
			if t, ok := ThermTemp(s.tjmax, v); ok {
				r.CoreC = append(r.CoreC, t)
			}
		}
	}
	if v, err := s.m.ReadMSR(cores[0], msrPkgThermStatus); err == nil {
		if t, ok := ThermTemp(s.tjmax, v); ok {
			r.PackageC = t
		}
	}
	if r.PackageC == 0 && len(r.CoreC) > 0 {
		r.PackageC = slices.Max(r.CoreC)
	}
	if r.PackageC == 0 {
		return Reading{}, fmt.Errorf("%w: thermal MSRs report no valid reading", ErrUnavailable)
	}
	if s.unitJ != 0 {
		if e, err := s.m.ReadMSR(cores[0], msrPkgEnergy); err == nil {
			now := time.Now()
			r.PowerW = Watts(s.lastE, uint32(e), s.unitJ, now.Sub(s.lastET))
			s.lastE, s.lastET = uint32(e), now
		}
	}
	s.last, s.lastRead = r, time.Now()
	return s.copy(), nil
}

func (s *msrSource) Close() error { return s.m.Close() }
