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
