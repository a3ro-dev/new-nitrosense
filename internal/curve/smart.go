package curve

import (
	"math"
	"slices"
	"time"
)

type sample struct {
	t    time.Time
	temp float64
}

// Smart is the curve plus two corrections, so the fans move before the heat shows up:
//   - load feed-forward: CPU/GPU usage above LoadStart adds up to LoadBoost percent
//   - temperature slope: a rise faster than MinSlope °C/s over Window is extrapolated
//     Horizon ahead and looked up on the curve (falling temps never lower the target)
//
// Output never drops below Floor, ramps up at once and down only by Band or more.
// Not safe for concurrent use: one controller goroutine owns it.
type Smart struct {
	Points             []Point
	Floor, Band        int
	Window, Horizon    time.Duration
	MinSlope           float64 // °C/s below which the slope is treated as noise
	MaxLead            float64 // °C cap on the slope extrapolation
	LoadStart          float64 // % usage where feed-forward begins
	LoadBoost          float64 // percent added at 100% usage

	hist []sample
	cur  int
}

func NewSmart() *Smart {
	return &Smart{
		Points: slices.Clone(Default), Floor: 25, Band: 5,
		Window: 10 * time.Second, Horizon: 8 * time.Second, MinSlope: 0.15, MaxLead: 15,
		LoadStart: 40, LoadBoost: 20, cur: -1,
	}
}

// Step feeds one reading (temp = hottest real sensor, loads in %) and returns the fan percent.
func (s *Smart) Step(now time.Time, temp, cpuLoad, gpuLoad float64) int {
	s.hist = append(s.hist, sample{now, temp})
	for len(s.hist) > 0 && now.Sub(s.hist[0].t) > s.Window {
		s.hist = s.hist[1:]
	}
	eff := temp
	if sl := s.slope(); sl > s.MinSlope {
		eff += math.Min(sl*s.Horizon.Seconds(), s.MaxLead)
	}
	target := Pct(s.Points, eff)
	if load := math.Min(math.Max(cpuLoad, gpuLoad), 100); load > s.LoadStart {
		target += int((load-s.LoadStart)/(100-s.LoadStart)*s.LoadBoost + 0.5)
	}
	target = min(max(target, s.Floor), 100)
	s.cur = Hysteresis(s.cur, target, s.Band)
	return s.cur
}

// slope is the least-squares °C/s over the window; 0 until there are 3 samples spanning 2s.
func (s *Smart) slope() float64 {
	n := len(s.hist)
	if n < 3 || s.hist[n-1].t.Sub(s.hist[0].t) < 2*time.Second {
		return 0
	}
	t0 := s.hist[0].t
	var sx, sy, sxx, sxy float64
	for _, p := range s.hist {
		x := p.t.Sub(t0).Seconds()
		sx, sy, sxx, sxy = sx+x, sy+p.temp, sxx+x*x, sxy+x*p.temp
	}
	d := float64(n)*sxx - sx*sx
	if d == 0 {
		return 0
	}
	return (float64(n)*sxy - sx*sy) / d
}
