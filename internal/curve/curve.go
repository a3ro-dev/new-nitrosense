// Package curve maps temperature to fan percent. It replaces the EC's Auto
// mode, which stops the fans entirely (0 RPM) below its idle threshold.
package curve

import (
	"fmt"
	"math"
	"slices"
	"sort"
)

type Point struct {
	Temp float64 `json:"temp"`
	Pct  float64 `json:"pct"`
}

// Default never drops below 25%, so the fans keep moving air at idle.
var Default = []Point{{40, 25}, {55, 35}, {65, 50}, {75, 70}, {85, 100}}

// Limits for a user-edited curve (see Validate).
const (
	MinPoints   = 2
	MaxPoints   = 10
	MinTemp     = 20.0
	MaxTemp     = 100.0
	TopMinPct   = 70 // the hottest point must be at least this: a curve may not leave the fans slow when hot
	TopMaxStart = 90 // ...and it must sit at or below this temperature
)

// Pct linearly interpolates; clamps to the first/last point outside the range.
func Pct(pts []Point, temp float64) int {
	sort.Slice(pts, func(i, j int) bool { return pts[i].Temp < pts[j].Temp })
	if temp <= pts[0].Temp {
		return int(pts[0].Pct)
	}
	for i := 1; i < len(pts); i++ {
		if temp <= pts[i].Temp {
			a, b := pts[i-1], pts[i]
			return int(a.Pct + (temp-a.Temp)*(b.Pct-a.Pct)/(b.Temp-a.Temp) + 0.5)
		}
	}
	return int(pts[len(pts)-1].Pct)
}

// Hysteresis keeps the fan from hunting: only ramp down once the target has
// fallen by at least band percent; ramp up immediately.
func Hysteresis(current, target, band int) int {
	if target > current || current-target >= band {
		return target
	}
	return current
}

// Slew limits how far the fan percent moves per tick: up to up points rising, down points falling.
// Fast up keeps the CPU safe; slow down stops the fans from surging and dropping with every load burst.
func Slew(current, target, up, down int) int {
	if current < 0 { // first tick: no previous speed to limit against
		return target
	}
	return max(current-down, min(target, current+up))
}

// Smooth is an asymmetric moving average: it follows a rising temperature at rise and a falling one at fall
// (fractions of the gap closed per tick), so heat is seen quickly but a cooling spike lets go slowly.
func Smooth(prev, x, rise, fall float64) float64 {
	if prev == 0 {
		return x
	}
	if x > prev {
		return prev + rise*(x-prev)
	}
	return prev + fall*(x-prev)
}

// Sorted returns a copy ordered by temperature, rounded to whole degrees and percents.
func Sorted(pts []Point) []Point {
	s := slices.Clone(pts)
	for i := range s {
		s[i].Temp, s[i].Pct = math.Round(s[i].Temp), math.Round(s[i].Pct)
	}
	sort.Slice(s, func(i, j int) bool { return s[i].Temp < s[j].Temp })
	return s
}

// Validate checks a curve before it drives the fans. Points may come in any order; after rounding they
// must be distinct in temperature, never get slower as it gets hotter, and the hottest point must be
// at least TopMinPct and no hotter than TopMaxStart.
func Validate(pts []Point) error {
	if len(pts) < MinPoints || len(pts) > MaxPoints {
		return fmt.Errorf("a fan curve needs %d to %d points, got %d", MinPoints, MaxPoints, len(pts))
	}
	for _, p := range pts {
		if math.IsNaN(p.Temp) || math.IsNaN(p.Pct) || math.IsInf(p.Temp, 0) || math.IsInf(p.Pct, 0) {
			return fmt.Errorf("a fan curve point is not a number")
		}
	}
	s := Sorted(pts)
	for i, p := range s {
		if p.Temp < MinTemp || p.Temp > MaxTemp || p.Pct < 0 || p.Pct > 100 {
			return fmt.Errorf("point %.0f°C %.0f%% is outside %.0f-%.0f°C and 0-100%%", p.Temp, p.Pct, MinTemp, MaxTemp)
		}
		if i > 0 && p.Temp == s[i-1].Temp {
			return fmt.Errorf("two points at %.0f°C", p.Temp)
		}
		if i > 0 && p.Pct < s[i-1].Pct {
			return fmt.Errorf("the fan would slow down from %.0f%% at %.0f°C to %.0f%% at %.0f°C", s[i-1].Pct, s[i-1].Temp, p.Pct, p.Temp)
		}
	}
	if last := s[len(s)-1]; last.Pct < TopMinPct || last.Temp > TopMaxStart {
		return fmt.Errorf("the curve must reach at least %d%% by %d°C", TopMinPct, TopMaxStart)
	}
	return nil
}
