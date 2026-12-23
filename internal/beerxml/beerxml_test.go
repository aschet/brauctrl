// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package beerxml

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"brauctrl/internal/i18n"
	"brauctrl/internal/protocol"
)

func TestSampleFileYieldsThreeRecipesWithFindings(t *testing.T) {
	data, err := os.ReadFile("testdata/sample.beerxml") // ISO-8859-1, as declared in its header
	if err != nil {
		t.Fatal(err)
	}
	got, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, g := range got {
		names = append(names, g.Recipe.Name)
	}
	if want := []string{"Märzen & Co", "Extract only", "Falling rests"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("names %q, want %q", names, want)
	}
	first := got[0]
	want := &protocol.RecipeIn{Name: "Märzen & Co", MashIn: 55, Rests: []protocol.RestIn{{Temp: 55, Min: 10}, {Temp: 67, Min: 45}}, BoilMin: 70, BoilTemp: 100, Hops: []protocol.Num{60, 15}}
	if len(first.Errors) != 0 || !reflect.DeepEqual(first.Recipe, want) {
		t.Fatalf("first recipe %+v, errors %q", first.Recipe, first.Errors)
	}
	if !contains(first.Warnings, "Mash-in temperature 55") {
		t.Errorf("no note about the mash-in temperature: %q", first.Warnings)
	}
	if len(got[1].Errors) != 1 || !strings.Contains(got[1].Errors[0].String(), "The file has no mash schedule") {
		t.Errorf("recipe without a mash schedule: %q", got[1].Errors)
	}
}

func contains(list []i18n.Msg, part string) bool {
	for _, s := range list {
		if strings.Contains(s.String(), part) {
			return true
		}
	}
	return false
}

func TestInputThatIsNoBeerXMLIsRejected(t *testing.T) {
	for in, want := range map[string]string{
		"":                            "empty",
		"<html/>":                     "No <RECIPE>",
		"<RECIPES><RECIPE></RECIPES>": "Invalid XML",
		"<RECIPES><RECIPE>":           "Invalid XML",
	} {
		_, err := Parse([]byte(in))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: error %v, want one containing %q", in, err, want)
		}
	}
}

func TestExternalEntitiesAreNotResolved(t *testing.T) {
	in := `<?xml version="1.0"?><!DOCTYPE r [<!ENTITY x SYSTEM "file:///etc/passwd">]><RECIPES><RECIPE><NAME>&x;</NAME></RECIPE></RECIPES>`
	if _, err := Parse([]byte(in)); err == nil {
		t.Fatal("a document with an undefined entity was accepted")
	}
}

func TestHopAdditions(t *testing.T) {
	xml := `<RECIPES><RECIPE><NAME>H</NAME><BOIL_TIME>60</BOIL_TIME>
    <MASH><MASH_STEPS><MASH_STEP><STEP_TEMP>65</STEP_TEMP><STEP_TIME>60</STEP_TIME></MASH_STEP></MASH_STEPS></MASH>
    <HOPS>
      <HOP><USE>Boil</USE><TIME>60</TIME></HOP><HOP><USE>Boil</USE><TIME>15</TIME></HOP><HOP><USE>Boil</USE><TIME>15</TIME></HOP>
      <HOP><USE>First Wort</USE></HOP><HOP><USE>Dry Hop</USE><TIME>7</TIME></HOP><HOP><USE>Boil</USE><TIME>0</TIME></HOP>
      <HOP><USE>Boil</USE><TIME>90</TIME></HOP>
    </HOPS></RECIPE></RECIPES>`
	got, err := Parse([]byte(xml))
	if err != nil {
		t.Fatal(err)
	}
	r := got[0]
	if want := []protocol.Num{60, 15}; !reflect.DeepEqual(r.Recipe.Hops, want) {
		t.Errorf("hops %v, want %v", r.Recipe.Hops, want)
	}
	for _, part := range []string{"merged", "shortened", "“Dry Hop” additions"} {
		if !contains(r.Warnings, part) {
			t.Errorf("no finding containing %q: %q", part, r.Warnings)
		}
	}
}

func TestMoreRestsThanTheDeviceSupportsRejectTheRecipe(t *testing.T) {
	step := `<MASH_STEP><STEP_TEMP>60</STEP_TEMP><STEP_TIME>5</STEP_TIME></MASH_STEP>`
	got, err := Parse([]byte(`<RECIPES><RECIPE><NAME>R</NAME><BOIL_TIME>60</BOIL_TIME><MASH><MASH_STEPS>` + strings.Repeat(step, 6) + `</MASH_STEPS></MASH></RECIPE></RECIPES>`))
	if err != nil {
		t.Fatal(err)
	}
	if len(got[0].Errors) != 1 || !strings.Contains(got[0].Errors[0].String(), "6 rests") {
		t.Errorf("errors %q", got[0].Errors)
	}
}

func TestNestingIsLimited(t *testing.T) {
	deep := strings.Repeat("<A>", 40) + strings.Repeat("</A>", 40)
	if _, err := Parse([]byte("<RECIPES>" + deep + "</RECIPES>")); err == nil || !strings.Contains(err.Error(), "nested") {
		t.Fatalf("error %v", err)
	}
}
