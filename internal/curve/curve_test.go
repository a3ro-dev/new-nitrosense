package curve

import "testing"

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
