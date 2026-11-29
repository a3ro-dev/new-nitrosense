package curve

import (
	"math"
	"testing"
)

func TestPct(t *testing.T) {
	for _, c := range []struct {
		temp float64
		want int
	}{{20, 25}, {40, 25}, {47.5, 30}, {65, 50}, {80, 85}, {99, 100}} {
		if got := Pct(Default, c.temp); got != c.want {
			t.Errorf("Pct(%v)=%d want %d", c.temp, got, c.want)
		}
	}
}

func TestHysteresis(t *testing.T) {
	if Hysteresis(50, 60, 5) != 60 {
		t.Error("should ramp up immediately")
	}
	if Hysteresis(50, 47, 5) != 50 {
		t.Error("should hold on small drop")
	}
	if Hysteresis(50, 44, 5) != 44 {
		t.Error("should ramp down on big drop")
	}
}

func TestSlew(t *testing.T) {
	for _, c := range []struct{ cur, target, want int }{
		{-1, 80, 80}, // first tick goes straight there
		{30, 90, 45}, // up by at most 15
		{30, 40, 40},
		{90, 30, 87}, // down by at most 3
		{50, 49, 49},
	} {
		if got := Slew(c.cur, c.target, 15, 3); got != c.want {
			t.Errorf("Slew(%d,%d)=%d want %d", c.cur, c.target, got, c.want)
		}
	}
}

func TestSmooth(t *testing.T) {
	if Smooth(0, 70, 0.3, 0.05) != 70 {
		t.Error("first sample should seed the average")
	}
	if got := Smooth(70, 100, 0.3, 0.05); got != 79 {
		t.Errorf("rise: got %v want 79", got)
	}
	if got := Smooth(80, 60, 0.3, 0.05); got != 79 {
		t.Errorf("fall: got %v want 79", got)
	}
}

func TestValidate(t *testing.T) {
	if err := Validate(Default); err != nil {
		t.Fatalf("default curve rejected: %v", err)
	}
	bad := map[string][]Point{
		"one point":       {{50, 100}},
		"too many":        {{20, 0}, {30, 5}, {40, 10}, {50, 20}, {60, 30}, {70, 40}, {80, 50}, {85, 60}, {88, 70}, {89, 80}, {90, 90}},
		"fan slows":       {{40, 30}, {60, 60}, {80, 50}, {85, 100}},
		"same temp":       {{40, 30}, {40, 40}, {85, 100}},
		"cool top":        {{40, 30}, {60, 50}},
		"top too hot":     {{40, 30}, {95, 100}},
		"out of range":    {{10, 30}, {85, 100}},
		"over 100":        {{40, 30}, {85, 120}},
		"NaN":             {{40, 30}, {85, math.NaN()}},
		"duplicate round": {{40.2, 30}, {40.4, 31}, {85, 100}},
	}
	for name, pts := range bad {
		if Validate(pts) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if err := Validate([]Point{{85, 100}, {40, 25}}); err != nil { // order does not matter
		t.Errorf("unsorted valid curve rejected: %v", err)
	}
}

func TestSorted(t *testing.T) {
	got := Sorted([]Point{{85.4, 99.6}, {40.2, 25}})
	if got[0] != (Point{40, 25}) || got[1] != (Point{85, 100}) {
		t.Fatalf("got %v", got)
	}
}
