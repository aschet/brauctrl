// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package engine

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"brauctrl/internal/protocol"
	"brauctrl/internal/store"
)

const (
	historyEvery = 10 * time.Second
	historyFor   = 24 * time.Hour
	historyMax   = int(historyFor / historyEvery)
)

// HistPoint is one point of the temperature history.
type HistPoint struct {
	D      string   `json:"d"` // device ID
	T      int64    `json:"t"`
	Temp   *float64 `json:"temp"`
	Target *float64 `json:"target"`
	Heat   int      `json:"heat"` // 1: the heater is on
}

// DeviceStore keeps what the engine knows about the devices from one run to the next.
type DeviceStore interface {
	Devices(v any)
	SetDevices(v any) error
}

type savedDevice struct {
	LastSeen int64       `json:"lastSeen"`
	Recipes  *DevRecipes `json:"recipes"`
	// HeatingRate in °C/min was measured in the last long heating.
	HeatingRate float64 `json:"heatingRate,omitempty"`
}

func (e *Engine) loadDevices() {
	var devices map[string]savedDevice
	e.devStore.Devices(&devices)
	for _, id := range slices.Sorted(maps.Keys(devices)) {
		saved, dev := devices[id], e.add(id)
		dev.lastSeen, dev.recipes = saved.LastSeen, saved.Recipes
		dev.keptRate = saved.HeatingRate
	}
}

// loadHistory reads the points of the last day and drops the older ones from the file.
func (e *Engine) loadHistory() {
	e.historySaved = e.millis()
	b, err := os.ReadFile(e.historyFile)
	if err != nil {
		if !os.IsNotExist(err) {
			slog.Warn("history unreadable", "err", err)
		}
		return
	}
	for line := range strings.SplitSeq(string(b), "\n") {
		var p HistPoint
		if json.Unmarshal([]byte(line), &p) != nil {
			continue // empty or broken line
		}
		if dev, ok := e.devices[p.D]; ok {
			dev.history = append(dev.history, p)
		}
	}
	e.saveHistory()
}

// saveHistory rewrites the file with the points of the last day.
func (e *Engine) saveHistory() {
	e.historySaved = e.millis()
	var keep bytes.Buffer
	lines := json.NewEncoder(&keep)
	for _, id := range e.order {
		dev := e.devices[id]
		dev.history = slices.DeleteFunc(dev.history, func(p HistPoint) bool { return e.since(p.T) > historyFor })
		for _, p := range dev.history {
			_ = lines.Encode(p) // cannot fail: the values are finite numbers
		}
	}
	if err := store.WriteFile(e.historyFile, keep.Bytes()); err != nil {
		slog.Warn("history not saved", "err", err)
	}
}

func (e *Engine) sampleHistory(dev *device, st *protocol.Status) {
	if e.since(dev.lastHistory) < historyEvery {
		return
	}
	dev.lastHistory = e.millis()
	p := HistPoint{D: dev.id, T: dev.lastHistory, Temp: st.TempC, Target: st.TargetC}
	if st.Heater == "on" {
		p.Heat = 1
	}
	dev.history = append(dev.history, p)
	if len(dev.history) > historyMax {
		dev.history = dev.history[1:]
	}
	_ = store.AppendLine(e.historyFile, p)
	e.measureRate(dev)
}

// Flush writes pending device data to disk.
func (e *Engine) Flush() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.flush()
}

func (e *Engine) flush() {
	if !e.dirty {
		return
	}
	out := map[string]savedDevice{}
	for id, d := range e.devices {
		out[id] = savedDevice{LastSeen: d.lastSeen, Recipes: d.recipes, HeatingRate: d.keptRate}
	}
	if err := e.devStore.SetDevices(out); err != nil {
		slog.Warn("devices not saved", "err", err)
		return
	}
	e.dirty = false
}
