// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package engine

import (
	"math"
	"testing"
)

const rateNow = 10_000_000

// curve has one point every 30 s over the minutes before end.
func curve(end int64, minutes, start, perMinute, target float64, heat int) []HistPoint {
	var out []HistPoint
	for i := 0; i <= int(minutes*2); i++ {
		temp := start + perMinute*float64(i)/2
		out = append(out, HistPoint{T: end - int64((minutes*2-float64(i))*30000), Temp: &temp, Target: &target, Heat: heat})
	}
	return out
}

func TestHeatingRate(t *testing.T) {
	near := func(got, want float64) bool { return math.Abs(got-want) < 0.01 }
	if rate, _, ok := heatingRate(curve(rateNow, 12, 40, 1.5, 70, 1), rateNow, 1); !ok || !near(rate, 1.5) {
		t.Errorf("long run: %v %v", rate, ok)
	}
	// a short run counts together with the rate before
	if rate, _, ok := heatingRate(curve(rateNow, 5, 40, 1.5, 70, 1), rateNow, 1); !ok || !near(rate, 1.25) {
		t.Errorf("short run: %v %v", rate, ok)
	}
	if _, _, ok := heatingRate(curve(rateNow, 12, 63, 0, 63, 0), rateNow, 1); ok {
		t.Error("a rest gives no rate")
	}
	// an interruption of the heating does not lower the rate
	points := append(curve(rateNow-7*60000, 4, 40, 1.5, 90, 1), curve(rateNow, 5, 46, 1.5, 90, 1)...)
	if rate, _, ok := heatingRate(points, rateNow, 1.5); !ok || !near(rate, 1.5) {
		t.Errorf("interrupted: %v %v", rate, ok)
	}
}
