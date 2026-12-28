// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package engine

import (
	"math"
	"slices"
	"strconv"

	"brauctrl/internal/i18n"
	"brauctrl/internal/protocol"
)

// maxEvents is the length of the event list.
const maxEvents = 100

// Event is one entry of the event list.
type Event struct {
	ID       int      `json:"id"`
	T        int64    `json:"t"`
	DeviceID string   `json:"deviceId"`
	Type     string   `json:"type"`
	Alarm    string   `json:"alarm,omitempty"` // kind of alarm
	Severity string   `json:"severity"`        // "info" or "alarm"
	Title    i18n.Msg `json:"title"`
	Message  i18n.Msg `json:"message,omitzero"`
	Notify   bool     `json:"notify"` // the user has to be told
}

func (e *Engine) event(dev *device, ev Event) {
	e.seq++
	ev.ID, ev.T, ev.DeviceID = e.seq, e.millis(), dev.id
	e.events = append(e.events, ev)
	if len(e.events) > maxEvents {
		e.events = e.events[1:]
	}
	for _, l := range e.listeners {
		if l.Event != nil {
			l.Event(ev)
		}
	}
}

// ClearEvents removes the events of a device from the list; without a device all of them.
func (e *Engine) ClearEvents(deviceID string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.events = slices.DeleteFunc(e.events, func(ev Event) bool { return deviceID == "" || ev.DeviceID == deviceID })
}

func (e *Engine) detectEvents(dev *device, prev, st *protocol.Status) {
	e.detectStop(dev, prev, st)
	e.detectAlarm(dev, st)
	e.detectProgram(dev, st)
	if prev == nil || !sameCode(prev.Code, st.Code) {
		e.detectStep(dev, prev, st)
	}
}

// detectAlarm reports that the device is beeping or shows the lid warning.
func (e *Engine) detectAlarm(dev *device, st *protocol.Status) {
	alarm, before := protocol.ActiveAlarm(st), dev.alarm
	if alarm != nil && alarm.Type == "hop" {
		alarm.Title = dev.hopTitle(st, alarm.Title)
	}
	dev.alarm = alarm
	if alarm == nil || (before != nil && before.Type == alarm.Type && sameScreen(before.Code, alarm.Code)) {
		return
	}
	e.event(dev, Event{Type: "alarm", Alarm: alarm.Type, Severity: "alarm", Title: alarm.Title, Message: alarm.Message, Notify: true})
}

// detectProgram reports the start and the end of the automatic program and counts its rests.
func (e *Engine) detectProgram(dev *device, st *protocol.Status) {
	running := protocol.IsProgramRunning(st.Code)
	waiting := protocol.IsDelayedStart(st.Code)
	entered := running && !dev.wasRunning
	ended := !running && dev.wasRunning
	waits := waiting && !dev.wasWaiting
	dev.wasRunning, dev.wasWaiting = running, waiting
	if entered {
		dev.started = false
		dev.restCount = 0
		dev.sawFinished = false
		dev.boilReported = false
	}
	// the screens after the end of the boil; they need no signal to tell that the program is through
	if running && *st.Code >= 3400 {
		dev.sawFinished = true
	}
	switch {
	case waits:
		minutes := int(math.Ceil(st.DelayRemaining / 60))
		msg := i18n.M("Start in {n} min.", i18n.P{"n": minutes})
		if name := dev.recipeName(st); name != "" {
			msg = i18n.M("Recipe “{name}”, start in {n} min.", i18n.P{"name": name, "n": minutes})
		}
		e.event(dev, Event{Type: "delayed_start", Severity: "info", Title: i18n.M("Delayed start"), Message: msg})
	case running && !waiting && !dev.started:
		dev.started = true
		msg := i18n.M("Automatic program running")
		if name := dev.recipeName(st); name != "" {
			msg = i18n.M("Recipe “{name}”", i18n.P{"name": name})
		}
		e.event(dev, Event{Type: "program_start", Severity: "info", Title: i18n.M("Program started"), Message: msg, Notify: true})
	case ended:
		ev := Event{Type: "program_end", Severity: "info", Notify: true,
			Title: i18n.M("Program finished or cancelled"), Message: i18n.M("The program was left before the end (cancelled, or a power cut).")}
		if dev.sawFinished {
			ev.Title, ev.Message = i18n.M("Program finished"), i18n.M("The brew was completed.")
		}
		e.event(dev, ev)
	}
}

// detectStep reports what a new state code means for the user: a prompt without beep or the start of a timed step.
// Each is reported once: a pump pause, a changed time or a hop addition leads back to the same rest or boil.
func (e *Engine) detectStep(dev *device, prev, st *protocol.Status) {
	info := protocol.LookupState(st.Code)
	switch {
	case !info.Prompt:
		dev.prompt = ""
	case dev.prompt != info.Text.Text && dev.alarm == nil && protocol.IsProgramRunning(st.Code):
		dev.prompt = info.Text.Text // one screen has several codes
		e.event(dev, Event{Type: "prompt", Severity: "info", Title: info.Text, Message: i18n.M("The Braumeister is waiting for an input."), Notify: true})
	}
	// the last code that tells where the program is (0 is a transition)
	before := dev.lastCode
	if st.Code != nil && *st.Code != 0 {
		dev.lastCode = *st.Code
	}
	minutes := int(math.Round(st.StepSeconds / 60))
	switch {
	case isCode(st.Code, 2820) && !withinRest(before):
		if prev != nil {
			dev.restCount++
		}
		e.event(dev, Event{Type: "step", Severity: "info", Title: dev.restTitle(st),
			Message: i18n.M("Setpoint {temp}, rest time {n} min.", i18n.P{"temp": temperature(st.TargetC), "n": minutes})})
	case isCode(st.Code, 3070) && !dev.boilReported:
		dev.boilReported = true
		e.event(dev, Event{Type: "step", Severity: "info", Title: i18n.M("Boil started"), Message: i18n.M("Boil time {n} min.", i18n.P{"n": minutes})})
	}
}

// withinRest reports whether a code belongs to a rest that has begun: the rest itself, its pump pause or a change of
// its time.
func withinRest(code int) bool { return code == 2801 || code >= 2820 && code < 2830 }

// detectStop notes that the program was stopped or continued at the device (window "Automatic stopped"). Meanwhile pump
// and heater are off and the step time stands still.
func (e *Engine) detectStop(dev *device, prev, st *protocol.Status) {
	switch {
	case prev == nil || prev.PausedDialog == st.PausedDialog:
	case st.PausedDialog:
		e.event(dev, Event{Type: "program_stop", Severity: "info", Title: i18n.M("Program stopped")})
	// The program goes on in the same group of states (3070 is followed by 3001 or 3010), an abort leaves it.
	case prev.Code != nil && st.Code != nil && *prev.Code/100 == *st.Code/100:
		e.event(dev, Event{Type: "program_continue", Severity: "info", Title: i18n.M("Program continued")})
	}
}

// recipe is the recipe of the running program, nil when the list of the device does not have it.
func (d *device) recipe(st *protocol.Status) *protocol.Recipe {
	if d.recipes != nil && st.RecipeSlot != nil {
		for i := range d.recipes.Slots {
			if d.recipes.Slots[i].Slot == *st.RecipeSlot {
				return &d.recipes.Slots[i]
			}
		}
	}
	return nil
}

func (d *device) recipeName(st *protocol.Status) string {
	if r := d.recipe(st); r != nil {
		return r.Name
	}
	return ""
}

// hopTitle numbers the hop addition that is due: "Add hops 2/3". Without the recipe the title stays as it is.
func (d *device) hopTitle(st *protocol.Status, title i18n.Msg) i18n.Msg {
	if r := d.recipe(st); r != nil && st.HopIndex != nil && *st.HopIndex >= 0 && *st.HopIndex < len(r.Hops) {
		return i18n.M("Add hops {n}/{m}", i18n.P{"n": *st.HopIndex + 1, "m": len(r.Hops)})
	}
	return title
}

// restTitle numbers the rest like the status does: "Rest 2/4".
func (d *device) restTitle(st *protocol.Status) i18n.Msg {
	if r := d.recipe(st); r != nil && st.RestIndex != nil && *st.RestIndex >= 0 && *st.RestIndex < len(r.Rests) {
		return i18n.M("Rest {n}/{m}", i18n.P{"n": *st.RestIndex + 1, "m": len(r.Rests)})
	}
	return i18n.M("Rest")
}

func temperature(c *float64) string {
	if c == nil {
		return ""
	}
	return strconv.FormatFloat(*c, 'f', -1, 64) + " °C"
}

func isCode(code *int, want int) bool { return code != nil && *code == want }

func sameCode(a, b *int) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// sameScreen reports whether two state codes belong to the same screen: the device builds a screen in state …00 and
// waits in …10, so a beep that goes on across 2500 and 2510 is one alarm, not two.
func sameScreen(a, b *int) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a/100 == *b/100
}
