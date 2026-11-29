// Package curve maps temperature to fan percent. It replaces the EC's Auto
// mode, which stops the fans entirely (0 RPM) below its idle threshold.
package curve

import "sort"

type Point struct{ Temp, Pct float64 }

// Default never drops below 25%, so the fans keep moving air at idle.
var Default = []Point{{40, 25}, {55, 35}, {65, 50}, {75, 70}, {85, 100}}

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
