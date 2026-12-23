// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package engine

import (
	"testing"

	"brauctrl/internal/protocol"
)

func TestSameRecipeComparesEveryField(t *testing.T) {
	in := &protocol.RecipeIn{Name: "Altbier", MashIn: 52, Rests: []protocol.RestIn{{Temp: 52, Min: 10}, {Temp: 62, Min: 30}}, BoilMin: 60, BoilTemp: 100, Hops: []protocol.Num{10, 60}}
	line := protocol.FormatRecipeLine(0, in)
	got := *protocol.ParseRecipeLine(line, "C")
	if !sameRecipe(line, got, "C") {
		t.Fatal("the recipe as sent must match")
	}
	for name, mod := range map[string]func(r *protocol.Recipe){
		"name":      func(r *protocol.Recipe) { r.Name = "Altbie" },
		"mash-in":   func(r *protocol.Recipe) { r.MashIn++ },
		"rest temp": func(r *protocol.Recipe) { r.Rests[1].Temp++ },
		"rest time": func(r *protocol.Recipe) { r.Rests[0].Min-- },
		"rest gone": func(r *protocol.Recipe) { r.Rests = r.Rests[:1] },
		"boil time": func(r *protocol.Recipe) { r.BoilMin++ },
		"boil temp": func(r *protocol.Recipe) { r.BoilTemp-- },
		"hops":      func(r *protocol.Recipe) { r.Hops = []int{60} },
	} {
		g := got
		g.Rests = append([]protocol.Rest(nil), got.Rests...)
		g.Hops = append([]int(nil), got.Hops...)
		mod(&g)
		if sameRecipe(line, g, "C") {
			t.Errorf("a different %s must not match", name)
		}
	}
	// a device in degrees Fahrenheit stores whole degrees: one degree Celsius of difference is the conversion
	g := got
	g.MashIn++
	if !sameRecipe(line, g, "F") {
		t.Error("one degree of rounding must be accepted in degrees Fahrenheit")
	}
}
