// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package sim

import (
	"regexp"
	"testing"

	"brauctrl/internal/protocol"
)

func rin(name string, mash protocol.Num, rests []protocol.RestIn, boilMin, boilTemp protocol.Num, hops ...protocol.Num) *protocol.RecipeIn {
	return &protocol.RecipeIn{Name: name, MashIn: mash, Rests: rests, BoilMin: boilMin, BoilTemp: boilTemp, Hops: hops}
}

func TestRecipeLinesAreAlwaysCelsius(t *testing.T) {
	line := protocol.FormatRecipeLine(0, rin("Test", 40, []protocol.RestIn{{Temp: 63, Min: 30}}, 60, 100, 60))
	if line != "0X40X63X30X63X0X63X0X63X0X63X0X60X100X60X0X0X0X0X0.Test" {
		t.Fatalf("line: %s", line)
	}
	d, err := New(Config{Unit: "F"})
	if err != nil {
		t.Fatal(err)
	}
	d.handle("Start\r\n$d=A\r\nOK\r\n")
	d.handle("Start\r\n$rz=" + line + "\r\nOK\r\n")
	if r := d.Results(); len(r) != 1 || r[0] != "ok" {
		t.Fatalf("results: %v", r)
	}
	reported := d.list()
	if !regexp.MustCompile(`^1\r\n0X104X145X30X145X0X145X0X145X0X145X0X60X212X60X0X0X0X0X0\.Test$`).MatchString(reported) {
		t.Fatalf("reported: %q", reported)
	}
	_, slots := protocol.ParseRecipeList(reported, "F")
	if back := slots[0]; back.MashIn != 40 || back.Rests[0].Temp != 63 || back.BoilTemp != 100 {
		t.Fatalf("round trip: %+v", back)
	}
}

func TestEveryBuiltLineIsAcceptedByBothFirmwares(t *testing.T) {
	five := []protocol.RestIn{}
	for _, x := range []protocol.Num{44, 52, 63, 73, 78} {
		five = append(five, protocol.RestIn{Temp: x, Min: 10})
	}
	for _, r := range []*protocol.RecipeIn{
		rin("One rest", 55, []protocol.RestIn{{Temp: 67, Min: 60}}, 60, 100),
		rin("Fuenf Rasten", 40, five, 90, 103, 15, 90, 60, 1, 30, 5),
		rin("Grenzwerte", 105, []protocol.RestIn{{Temp: 105, Min: 180}}, 180, 70, 180),
		rin("Gleiche Temperatur", 50, []protocol.RestIn{{Temp: 63, Min: 30}, {Temp: 63, Min: 20}}, 1, 105, 1),
	} {
		if v := protocol.ValidateRecipe(r); len(v.Errors) > 0 {
			t.Fatalf("%s: %v", r.Name, v.Errors)
		}
		line := protocol.FormatRecipeLine(0, r)
		for _, strict := range []bool{true, false} {
			if _, why := acceptRecipe(line, 0, strict); why != "" {
				t.Errorf("%s (strict %v): %s (%s)", r.Name, strict, why, line)
			}
		}
	}
	// unused rests filled with zeros: 1.1.31 rejects them, 1.1.27 accepts them
	old := "0X40X44X20X0X0X0X0X0X0X0X0X90X103X90X0X0X0X0X0.A"
	if _, why := acceptRecipe(old, 0, true); why == "" {
		t.Error("1.1.31 takes falling rest temperatures")
	}
	if _, why := acceptRecipe(old, 0, false); why != "" {
		t.Errorf("1.1.27: %s", why)
	}
}

func TestSlotRules(t *testing.T) {
	line := func(slot int) string {
		return protocol.FormatRecipeLine(slot, rin("X", 40, []protocol.RestIn{{Temp: 63, Min: 30}}, 60, 100))
	}
	for _, c := range []struct{ slot, count, index int }{{1, 3, 1}, {3, 3, 3}, {7, 3, 3}, {9, 10, 9}, {4, 10, 4}} {
		if r, why := acceptRecipe(line(c.slot), c.count, true); why != "" || r.Slot != c.index {
			t.Errorf("slot %d/%d: %+v %s", c.slot, c.count, r, why)
		}
	}
	if _, why := acceptRecipe(line(10), 2, true); why == "" {
		t.Error("slot 10 must be rejected")
	}
}
