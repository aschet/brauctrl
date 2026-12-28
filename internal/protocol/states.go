// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package protocol

import "brauctrl/internal/i18n"

const (
	// stateBoiling shows the boil. It raises no signal: one that sounds there is that of the lid notice, which the boil
	// does not wait for.
	stateBoiling = 3070
	// stateHopConfirmed follows a confirmed hop addition, or one whose signal has run out.
	stateHopConfirmed = 3085
)

// StateInfo is the meaning of a state code of the device.
type StateInfo struct {
	Text   i18n.Msg
	Alarm  string // kind of alarm when the device beeps in this state
	Prompt bool   // the device waits for an input
	Timed  bool   // the step has a known duration
	Guess  bool   // the text is not one of the device's screen
}

// LookupState returns the meaning of a state code (nil: not reported).
func LookupState(code *int) StateInfo {
	if code == nil {
		return StateInfo{Text: i18n.M("unknown")}
	}
	c := *code
	if s, ok := states[c]; ok {
		return StateInfo{Text: i18n.M(s.Text), Alarm: s.Alarm, Prompt: s.Prompt, Timed: s.Timed, Guess: s.Guess}
	}
	switch {
	case c >= 8000:
		return StateInfo{Text: i18n.M("Settings")}
	case c >= 4000 && c < 5000:
		return StateInfo{Text: i18n.M("Manual mode")}
	case c >= 3000 && c < 4000:
		return StateInfo{Text: i18n.M("Boiling (state {code})", i18n.P{"code": c})}
	case c >= 2300 && c < 3000:
		return StateInfo{Text: i18n.M("Mashing (state {code})", i18n.P{"code": c})}
	}
	return StateInfo{Text: i18n.M("State {code}", i18n.P{"code": c})}
}

// IsProgramRunning reports whether the automatic program is running, the countdown to a delayed start included.
func IsProgramRunning(code *int) bool {
	return code != nil && (IsDelayedStart(code) || *code >= 2200 && *code < 4000)
}

// IsDelayedStart reports whether the program counts down to its start, before or after adding the malt.
func IsDelayedStart(code *int) bool { return code != nil && (*code == 2120 || *code == 2752) }

// IsManual reports whether the device is in manual mode.
func IsManual(code *int) bool { return code != nil && *code >= 4000 && *code < 5000 }

// IsMainMenu reports whether the device shows its main menu.
func IsMainMenu(st *Status) bool {
	return st != nil && st.Code != nil && *st.Code == 101 && st.Buttons == "EMSR"
}

var alarmText = map[string]struct{ title, message string }{
	"mash_in":  {i18n.N("Mash-in temperature reached"), i18n.N("Malt can be added now.")},
	"rest_end": {i18n.N("Mashing finished"), i18n.N("Please confirm on the Braumeister (remove the malt pipe).")},
	"lid":      {i18n.N("Remove the lid"), i18n.N("The wort is about to boil – take the lid off.")},
	"hop":      {i18n.N("Add hops"), i18n.N("A hop addition is due now.")},
	"finished": {i18n.N("Brew finished"), i18n.N("The brew is done.")},
	"generic":  {i18n.N("Braumeister is waiting"), i18n.N("The Braumeister is waiting for a confirmation.")},
}

// Alarm is what the device waits for while it beeps or warns.
type Alarm struct {
	Type    string   `json:"type"`
	Title   i18n.Msg `json:"title"`
	Message i18n.Msg `json:"message"`
	Code    *int     `json:"-"`
}

// newAlarm is the alarm of a kind, raised in a state.
func newAlarm(typ string, code *int) *Alarm {
	a := alarmText[typ]
	return &Alarm{Type: typ, Title: i18n.M(a.title), Message: i18n.M(a.message), Code: code}
}

// ScreenAlarm returns what the screen of a state waits for, nil for other states. Such a screen is left only by a
// confirmation, also when it does not beep any more: after the program was stopped and continued there, it is silent.
func ScreenAlarm(code *int) *Alarm {
	if typ := LookupState(code).Alarm; typ != "" {
		return newAlarm(typ, code)
	}
	return nil
}

// ActiveAlarm returns the alarm of a status, or nil.
func ActiveAlarm(st *Status) *Alarm {
	switch {
	case st == nil:
		return nil
	case st.LidAlarm || st.Beep && st.Code != nil && *st.Code == stateBoiling:
		return newAlarm("lid", st.Code)
	case !st.Beep || st.Code != nil && *st.Code == stateHopConfirmed: // there the signal of the addition ends
		return nil
	}
	if typ := LookupState(st.Code).Alarm; typ != "" {
		return newAlarm(typ, st.Code)
	}
	return newAlarm("generic", st.Code)
}
