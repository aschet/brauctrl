// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package protocol

import (
	"math"
	"strings"

	"brauctrl/internal/i18n"
)

// isInt reports whether v is a finite whole number.
func isInt(v Num) bool {
	f := float64(v)
	return !math.IsNaN(f) && !math.IsInf(f, 0) && f == math.Trunc(f)
}

// Validation is the result of ValidateRecipe: blocking errors and warnings.
type Validation struct {
	Errors   []i18n.Msg `json:"errors"`
	Warnings []i18n.Msg `json:"warnings"`
}

// ValidateRecipe applies the limits of the firmware (firmware 1.1.31, see docs/DEVICE-PROTOCOL.md).
func ValidateRecipe(r *RecipeIn) Validation {
	v := Validation{Errors: []i18n.Msg{}, Warnings: []i18n.Msg{}}
	if r == nil {
		v.Errors = append(v.Errors, i18n.M("No recipe"))
		return v
	}
	v.checkName(r.Name)
	v.checkMash(r)
	v.checkBoil(r)
	return v
}

func (v *Validation) checkName(entered string) {
	name := SanitizeName(entered)
	if name == "" {
		v.Errors = append(v.Errors, i18n.M("Name is missing"))
	}
	trimmed := []rune(strings.TrimSpace(entered))
	if len(trimmed) > MaxName {
		v.Warnings = append(v.Warnings, i18n.M("The name is shortened to {n} characters: “{name}”", i18n.P{"n": MaxName, "name": name}))
	}
	if name != "" && name != strings.TrimSpace(string(trimmed[:min(len(trimmed), MaxName)])) {
		v.Warnings = append(v.Warnings, i18n.M("Special characters replaced: “{name}”", i18n.P{"name": name}))
	}
}

// checkMash checks the mash-in temperature and the rests.
func (v *Validation) checkMash(r *RecipeIn) {
	if !isInt(r.MashIn) || r.MashIn < 0 || r.MashIn > 105 {
		v.Errors = append(v.Errors, i18n.M("Mash-in temperature: whole number 0–105 °C"))
	} else if r.MashIn < 30 {
		v.Warnings = append(v.Warnings, i18n.M("A mash-in temperature below 30 °C is unusual"))
	}
	if len(r.Rests) > MaxRests {
		v.Errors = append(v.Errors, i18n.M("At most {n} rests", i18n.P{"n": MaxRests}))
	}
	for i, x := range r.Rests {
		if !isInt(x.Temp) || x.Temp < 0 || x.Temp > 105 {
			v.Errors = append(v.Errors, i18n.M("Rest {n}: temperature must be a whole number 0–105 °C", i18n.P{"n": i + 1}))
		}
		if !isInt(x.Min) || x.Min < 1 || x.Min > 180 {
			v.Errors = append(v.Errors, i18n.M("Rest {n}: duration must be a whole number 1–180 min", i18n.P{"n": i + 1}))
		}
	}
	if len(r.Rests) == 0 {
		v.Errors = append(v.Errors, i18n.M("At least one rest is required"))
	}
	for i := 1; i < len(r.Rests); i++ {
		if r.Rests[i].Temp < r.Rests[i-1].Temp {
			v.Errors = append(v.Errors, i18n.M("Rest {n} is colder than rest {m}: the Braumeister rejects falling rest temperatures (it can only heat)", i18n.P{"n": i + 1, "m": i}))
		}
	}
}

// checkBoil checks the boil and the hop additions.
func (v *Validation) checkBoil(r *RecipeIn) {
	if !isInt(r.BoilMin) || r.BoilMin < 1 || r.BoilMin > 180 {
		v.Errors = append(v.Errors, i18n.M("Boil time: whole number 1–180 min"))
	}
	if !isInt(r.BoilTemp) || r.BoilTemp < 70 || r.BoilTemp > 105 {
		v.Errors = append(v.Errors, i18n.M("Boil temperature: whole number 70–105 °C (usually 100–103)"))
	}
	if len(r.Hops) > MaxHops {
		v.Errors = append(v.Errors, i18n.M("At most {n} hop additions", i18n.P{"n": MaxHops}))
	}
	for i, h := range r.Hops {
		if !isInt(h) || h < 1 || h > 180 {
			v.Errors = append(v.Errors, i18n.M("Hop addition {n}: whole number 1–180 min before the end of the boil", i18n.P{"n": i + 1}))
		} else if isInt(r.BoilMin) && h > r.BoilMin {
			v.Errors = append(v.Errors, i18n.M("Hop addition {n} ({h} min) is longer than the boil time ({b} min): the Braumeister rejects that", i18n.P{"n": i + 1, "h": int(h), "b": int(r.BoilMin)}))
		}
	}
}
