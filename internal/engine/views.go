// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package engine

import (
	"math"
	"slices"
	"time"

	"brauctrl/internal/i18n"
	"brauctrl/internal/protocol"
)

// DevRecipes is the recipe list read from a device.
type DevRecipes struct {
	Unit  string            `json:"unit"` // of the device when it sent the list
	Slots []protocol.Recipe `json:"slots"`
}

// StateSnap describes the state of a device.
type StateSnap struct {
	Text  i18n.Msg `json:"text"`
	Guess bool     `json:"guess"`
}

// HopSnap describes the next hop addition.
type HopSnap struct {
	Index         *int     `json:"index"` // nil: all added
	MinutesToNext *float64 `json:"minutesToNext"`
}

// Waiting tells what the device waits for.
type Waiting struct {
	Title   i18n.Msg `json:"title"`
	Message i18n.Msg `json:"message"`
}

// waiting returns what a connected device waits for, with or without a beep, or nil.
func (d *device) waiting(st *protocol.Status) *Waiting {
	switch info := protocol.LookupState(st.Code); {
	case d.alarm != nil:
		return &Waiting{Title: d.alarm.Title, Message: d.alarm.Message}
	case st.PausedDialog:
		return &Waiting{Title: i18n.M("Program stopped"), Message: i18n.M("Continue or cancel on the Braumeister.")}
	case info.Prompt:
		return &Waiting{Title: info.Text, Message: i18n.M("The Braumeister is waiting for an input.")}
	}
	a := protocol.ScreenAlarm(st.Code)
	if a == nil {
		return nil
	}
	if a.Type == "hop" {
		a.Title = d.hopTitle(st, a.Title)
	}
	return &Waiting{Title: a.Title, Message: a.Message}
}

// Snapshot is the complete picture of one device as the web interface shows it. The fields below Running are only set
// as far as the state of the device gives them.
type Snapshot struct {
	ID        string           `json:"id"`
	Online    bool             `json:"online"`
	LastSeen  int64            `json:"lastSeen,omitempty"`
	Status    *protocol.Status `json:"status"`
	Recipes   *DevRecipes      `json:"recipes"`
	Readiness Readiness        `json:"readiness"`

	State        *StateSnap      `json:"state"`
	Running      bool            `json:"running"`
	ProgressPct  *int            `json:"progressPct"`
	RemainingSec *float64        `json:"remainingSec"`
	RecipeName   string          `json:"recipeName,omitempty"`
	RecipeSlot   *int            `json:"recipeSlot"`
	RestNumber   *int            `json:"restNumber"`
	RestIndex    *int            `json:"restIndex"`
	Hop          *HopSnap        `json:"hop"`
	Alarm        *protocol.Alarm `json:"alarm"`
	Waiting      *Waiting        `json:"waiting"`
	HeatingRate  float64         `json:"heatingRate"` // °C/min, for forecasts
}

// progressEnd is the value of the status field "progress" at the end of the program.
const progressEnd = 318

func (e *Engine) snapshot(dev *device) Snapshot {
	s := Snapshot{ID: dev.id, Online: dev.online && e.since(dev.lastSeen) < onlineFor, LastSeen: dev.lastSeen,
		Status: dev.status, Recipes: dev.recipes, Readiness: e.readiness(dev), Alarm: dev.alarm,
		HeatingRate: math.Round(dev.rate()*100) / 100}
	st := dev.status
	if st == nil {
		return s
	}
	if s.Online {
		s.Waiting = dev.waiting(st)
	}
	info := protocol.LookupState(st.Code)
	s.State = &StateSnap{Text: info.Text, Guess: info.Guess}
	if st.PausedDialog {
		s.State.Text = i18n.M("Program stopped")
	}
	switch {
	case info.Timed:
		left := math.Max(0, st.StepSeconds-st.SinceStateSeconds)
		s.RemainingSec = &left
	case isCode(st.Code, 2120) || isCode(st.Code, 2752): // waiting for the delayed start
		left := st.DelayRemaining
		s.RemainingSec = &left
	}
	if s.Running = protocol.IsProgramRunning(st.Code); s.Running {
		dev.addProgram(&s, st)
	}
	return s
}

// addProgram adds what the state of a running program tells.
func (d *device) addProgram(s *Snapshot, st *protocol.Status) {
	progress := int(math.Max(0, math.Min(100, math.Round(st.ProgressRaw/progressEnd*100))))
	rests := d.restCount
	s.ProgressPct, s.RestNumber = &progress, &rests
	s.RecipeName, s.RecipeSlot = d.recipeName(st), st.RecipeSlot
	code := *st.Code
	if code >= 2800 && code < 2900 && st.RestIndex != nil && *st.RestIndex >= 0 {
		s.RestIndex = st.RestIndex
	}
	if code >= 3070 && code < 3400 && st.HopIndex != nil {
		s.Hop = &HopSnap{}
		if *st.HopIndex >= 0 {
			s.Hop.Index, s.Hop.MinutesToNext = st.HopIndex, minutesToHop(st)
		}
	}
}

// minutesToHop counts a started minute like the other times that are left: the device reports whole minutes and 0 for the
// whole last one. 0 here means that the addition is due.
func minutesToHop(st *protocol.Status) *float64 {
	if st.MinutesToHop == nil {
		return nil
	}
	left := *st.MinutesToHop + 1
	if protocol.LookupState(st.Code).Alarm == "hop" {
		left = 0
	}
	return &left
}

// State returns all devices and the events, both oldest first.
func (e *Engine) State() ([]Snapshot, []Event) {
	e.mu.Lock()
	defer e.mu.Unlock()
	devices := make([]Snapshot, 0, len(e.order))
	for _, id := range e.order {
		devices = append(devices, e.snapshot(e.devices[id]))
	}
	return devices, append([]Event{}, e.events...)
}

// History returns the temperature history of a device for the last span.
func (e *Engine) History(deviceID string, span time.Duration) ([]HistPoint, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	dev, err := e.device(deviceID)
	if err != nil {
		return nil, err
	}
	from := slices.IndexFunc(dev.history, func(p HistPoint) bool { return e.since(p.T) <= span })
	if from < 0 {
		return []HistPoint{}, nil
	}
	return slices.Clone(dev.history[from:]), nil
}
