// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package engine

import (
	"slices"
	"time"
)

// The heating rate is measured here, so that every page forecasts the same times.

const (
	// defaultRate in °C/min is used until a rate has been measured.
	defaultRate = 1.2
	rateWindow  = 12 * time.Minute // the latest heating that counts
	rateGap     = 45 * time.Second // a longer gap ends a run: a flat part would lower the rate
	rateTrusted = 10 * time.Minute // a run of this length is kept for the next brew
)

// heatingRate measures the rate in °C/min of the latest run with the heater on and the temperature below its target.
// prior is the rate measured before; it counts in while the run is shorter than rateTrusted. ok is false without a run
// that tells enough.
func heatingRate(points []HistPoint, now int64, prior float64) (rate float64, span time.Duration, ok bool) {
	var run []HistPoint // newest first
	for i := len(points) - 1; i >= 0; i-- {
		p := points[i]
		if time.Duration(now-p.T)*time.Millisecond >= rateWindow {
			break
		}
		if p.Temp == nil || p.Target == nil || p.Heat == 0 || *p.Temp >= *p.Target-0.5 {
			continue
		}
		if len(run) > 0 && time.Duration(run[len(run)-1].T-p.T)*time.Millisecond > rateGap {
			break
		}
		run = append(run, p)
	}
	if len(run) < 4 {
		return 0, 0, false
	}
	slices.Reverse(run)
	span = time.Duration(run[len(run)-1].T-run[0].T) * time.Millisecond
	if span < 2*time.Minute {
		return 0, 0, false
	}
	measured := slope(run)
	if !(measured > 0.05 && measured < 5) {
		return 0, 0, false
	}
	w := min(1, float64(span)/float64(rateTrusted))
	return w*measured + (1-w)*prior, span, true
}

// slope of the least squares line through the temperatures, in °C/min.
func slope(run []HistPoint) float64 {
	var sx, sy float64
	for _, p := range run {
		sx += float64(p.T-run[0].T) / 60000
		sy += *p.Temp
	}
	mx, my := sx/float64(len(run)), sy/float64(len(run))
	var sxx, sxy float64
	for _, p := range run {
		dx := float64(p.T-run[0].T)/60000 - mx
		sxx += dx * dx
		sxy += dx * (*p.Temp - my)
	}
	if sxx == 0 {
		return 0
	}
	return sxy / sxx
}

// rate of a device: of the running or the last heating, else the kept one, else the default.
func (d *device) rate() float64 {
	switch {
	case d.currentRate > 0:
		return d.currentRate
	case d.keptRate > 0:
		return d.keptRate
	}
	return defaultRate
}

// measureRate updates the rate of a device after a new point of its history.
func (e *Engine) measureRate(d *device) {
	prior := d.keptRate
	if prior == 0 {
		prior = defaultRate
	}
	rate, span, ok := heatingRate(d.history, e.millis(), prior)
	if !ok {
		return
	}
	d.currentRate = rate
	if span >= rateTrusted {
		d.keptRate, e.dirty = rate, true
	}
}
