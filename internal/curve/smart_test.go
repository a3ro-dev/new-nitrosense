package curve

import (
	"testing"
	"time"
)

var t0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// run feeds temp(i) once a second for n seconds and returns the last output.
func run(s *Smart, n int, temp func(i int) float64, cpu, gpu float64) int {
	out := 0
	for i := 0; i < n; i++ {
		out = s.Step(t0.Add(time.Duration(i)*time.Second), temp(i), cpu, gpu)
	}
	return out
}

func TestSmartFloorWhenIdle(t *testing.T) {
	if got := run(NewSmart(), 12, func(int) float64 { return 35 }, 2, 0); got != 25 {
		t.Errorf("idle = %d, want the 25%% floor", got)
	}
}

func TestSmartFloorBeatsLowCurve(t *testing.T) {
	s := NewSmart()
	s.Points = []Point{{40, 0}, {80, 100}}
	if got := run(s, 5, func(int) float64 { return 30 }, 0, 0); got != 25 {
		t.Errorf("got %d, want floor 25", got)
	}
}

func TestSmartLoadFeedForward(t *testing.T) {
	flat := func(int) float64 { return 40 }
	if got := run(NewSmart(), 5, flat, 100, 0); got != 45 {
		t.Errorf("full CPU load at 40C = %d, want 25+20", got)
	}
	if got := run(NewSmart(), 5, flat, 0, 100); got != 45 {
		t.Errorf("full GPU load at 40C = %d, want 25+20", got)
	}
	if got := run(NewSmart(), 5, flat, 40, 40); got != 25 {
		t.Errorf("load at the start threshold = %d, want no boost", got)
	}
}

func TestSmartPreRampOnRisingTemp(t *testing.T) {
	rising := func(i int) float64 { return 50 + float64(i) } // +1 C/s
	s := NewSmart()
	got := run(s, 8, rising, 0, 0)
	if base := Pct(Default, 57); got <= base {
		t.Errorf("rising 1C/s gave %d, want more than the plain curve's %d", got, base)
	}
}

func TestSmartFallingTempFollowsCurve(t *testing.T) {
	falling := func(i int) float64 { return 70 - float64(i) }
	got := run(NewSmart(), 8, falling, 0, 0)
	// Hysteresis holds the earlier higher value for a while but it must never exceed the curve at the start temp.
	if max := Pct(Default, 70); got > max {
		t.Errorf("falling temp gave %d, above the curve at the start (%d)", got, max)
	}
}

func TestSmartNoisyFlatTempIgnoresSlope(t *testing.T) {
	noisy := func(i int) float64 { return 60 + float64(i%2)*0.2 }
	if got, want := run(NewSmart(), 10, noisy, 0, 0), Pct(Default, 60.2); got != want {
		t.Errorf("noise changed target: %d, want %d", got, want)
	}
}

func TestSmartHysteresisHoldsSmallDrop(t *testing.T) {
	s := NewSmart()
	up := s.Step(t0, 75, 0, 0) // 70%
	down := s.Step(t0.Add(time.Second), 73, 0, 0)
	if down != up {
		t.Errorf("small drop moved %d -> %d, want hold", up, down)
	}
}

func TestSmartCapsAt100(t *testing.T) {
	if got := run(NewSmart(), 5, func(int) float64 { return 95 }, 100, 100); got != 100 {
		t.Errorf("got %d, want 100", got)
	}
}
