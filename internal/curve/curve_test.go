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
