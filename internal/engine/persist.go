// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package engine

import (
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

// devicesKey is the part of settings.json that belongs to the engine.
const devicesKey = "devices"

type savedDevice struct {
	LastSeen int64       `json:"lastSeen"`
	Recipes  *DevRecipes `json:"recipes"`
	// Replaced contains the lists that transfers have overwritten on the device, the newest last.
	Replaced []DevRecipes `json:"replacedRecipes,omitempty"`
	// HeatingRate in °C/min was measured in the last long heating.
	HeatingRate float64 `json:"heatingRate,omitempty"`
}

func (e *Engine) loadDevices() {
	var doc struct {
		Devices map[string]savedDevice `json:"devices"`
	}
	e.devStore.Read(&doc)
	for _, id := range slices.Sorted(maps.Keys(doc.Devices)) {
		saved, dev := doc.Devices[id], e.add(id)
		dev.lastSeen, dev.recipes, dev.replaced = saved.LastSeen, saved.Recipes, saved.Replaced
		dev.keptRate = saved.HeatingRate
	}
}

// loadHistory reads the points of the last day and drops the older ones from the file.
func (e *Engine) loadHistory() {
	b, err := os.ReadFile(e.historyFile)
	if err != nil {
		if !os.IsNotExist(err) {
			slog.Warn("history unreadable", "err", err)
		}
		return
	}
	var keep strings.Builder
	for _, line := range strings.Split(string(b), "\n") {
		var p HistPoint
		if json.Unmarshal([]byte(line), &p) != nil {
			continue // empty or broken line
		}
		if dev, ok := e.devices[p.D]; ok && e.since(p.T) <= historyFor {
			dev.history = append(dev.history, p)
			keep.WriteString(line + "\n")
		}
	}
	if err := store.WriteFile(e.historyFile, []byte(keep.String())); err != nil {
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
		out[id] = savedDevice{LastSeen: d.lastSeen, Recipes: d.recipes, Replaced: d.replaced, HeatingRate: d.keptRate}
	}
	if err := e.devStore.Set(devicesKey, out); err != nil {
		slog.Warn("devices not saved", "err", err)
		return
	}
	e.dirty = false
}
