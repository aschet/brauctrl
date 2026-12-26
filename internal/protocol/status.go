// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package protocol

import (
	"math"
	"strconv"
	"strings"
)

// number reads a number of a message; ok is false for anything else.
func number(s string) (float64, bool) {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
}

func fToC(f float64) float64 { return math.Round((f-32)*5/9*10) / 10 }

// Status is a parsed bm_stat payload. Field meanings: docs/DEVICE-PROTOCOL.md.
type Status struct {
	Unit              string   `json:"unit"`
	Code              *int     `json:"code"`
	TargetC           *float64 `json:"targetC"`
	TempC             *float64 `json:"tempC"`
	StepSeconds       float64  `json:"stepSeconds"`
	SinceStateSeconds float64  `json:"sinceStateSeconds"`
	RecipeCount       int      `json:"recipeCount"`
	RecipeSlot        *int     `json:"recipeSlot"`
	RestIndex         *int     `json:"restIndex"`
	HopIndex          *int     `json:"hopIndex"`
	MinutesToHop      *float64 `json:"minutesToHop"`
	ProgressRaw       float64  `json:"progressRaw"`
	Buttons           string   `json:"buttons"`
	Pump              string   `json:"pump"`
	Heater            string   `json:"heater"`
	Beep              bool     `json:"beep"`
	LidAlarm          bool     `json:"lidAlarm"`
	PausedDialog      bool     `json:"pausedDialog"`
	DelayRemaining    float64  `json:"delayRemaining"`
}

// output is the state of the pump or the heater, told by its letter of the flags field.
func output(flags string, i int, on, paused byte) string {
	switch {
	case i >= len(flags):
		return "off"
	case flags[i] == on:
		return "on"
	case flags[i] == paused:
		return "paused"
	}
	return "off"
}

// ParseStatus parses "0X18:12XCX101X-1000X 24.5X4800X82X1X0X0X0X0XEMSRXphX000X0X0X0".
func ParseStatus(payload string) *Status {
	f := strings.Split(strings.TrimSpace(payload), "X")
	if len(f) < 15 {
		return nil
	}
	at := func(i int) string {
		if i < len(f) {
			return f[i]
		}
		return ""
	}
	optional := func(i int) *float64 {
		if v, ok := number(at(i)); ok {
			return &v
		}
		return nil
	}
	num := func(i int) float64 { v, _ := number(at(i)); return v }
	whole := func(i int) *int {
		if v, ok := number(at(i)); ok {
			n := int(v)
			return &n
		}
		return nil
	}

	st := &Status{Unit: "C", Code: whole(3), TempC: optional(5)}
	if v, ok := number(at(4)); ok && v > -1000 { // value*10, -1000 means "none"
		v /= 10
		st.TargetC = &v
	}
	if at(2) == "F" {
		st.Unit = "F"
		if st.TempC != nil {
			*st.TempC = fToC(*st.TempC)
		}
		if st.TargetC != nil { // recipes are whole °C: a Braumeister in °F holds the same setpoint in whole °F
			*st.TargetC = math.Round(fToC(*st.TargetC))
		}
	}
	st.StepSeconds = num(6)
	st.SinceStateSeconds = num(7)
	st.RecipeCount = int(num(8))
	st.RecipeSlot = whole(9)
	// firmware 1.1.31: rest number (0-based), index of the next hop addition (0-based, -1 = none left)
	// and minutes until that hop; all three are 0 outside the states where the firmware sets them
	st.RestIndex = whole(10)
	st.HopIndex = whole(11)
	st.MinutesToHop = optional(18)
	if m := st.MinutesToHop; m != nil && *m > math.MaxInt16 {
		*m = 0 // a negative number sent as unsigned 16 bit: the addition is due
	}
	st.ProgressRaw = num(12)
	st.Buttons = at(13)
	st.Pump = output(at(14), 0, 'P', 'q')
	st.Heater = output(at(14), 1, 'H', 'i')
	if indicator := at(15); len(indicator) > 1 {
		st.Beep = indicator[1] == '1'
		st.LidAlarm = indicator[1] == 'D'
		st.PausedDialog = indicator[1] == '2'
	}
	st.DelayRemaining = num(17)
	return st
}

// ---------------------------------------------------------------------------------------------
// Recipes
// ---------------------------------------------------------------------------------------------
