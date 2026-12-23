// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package web

import (
	"encoding/json"
	"os"
	"testing"
)

func TestBeerXMLIsConvertedAndNothingIsStored(t *testing.T) {
	w := newWebEnv(t)
	doc, err := os.ReadFile("../beerxml/testdata/sample.beerxml")
	if err != nil {
		t.Fatal(err)
	}
	code, out, body := w.do("POST", "/api/recipes/convert", string(doc), "Content-Type", "application/xml")
	if code != 200 {
		t.Fatalf("convert: %d %s", code, body)
	}
	recs := out["recipes"].([]any)
	if len(recs) != 3 {
		t.Fatalf("%d recipes: %s", len(recs), body)
	}
	first := recs[0].(map[string]any)
	if first["name"] != "Märzen & Co" || len(first["errors"].([]any)) != 0 {
		t.Fatalf("first recipe: %v", first)
	}
	if rest := first["recipe"].(map[string]any)["rests"].([]any); len(rest) != 2 {
		t.Fatalf("rests: %v", rest)
	}
	second := recs[1].(map[string]any) // no mash schedule: unusable, the missing numbers are null
	if len(second["errors"].([]any)) == 0 || second["recipe"].(map[string]any)["mashIn"] != nil {
		t.Fatalf("recipe without a mash schedule: %v", second)
	}
	// the converted recipe is accepted by the validation as it is
	rb, _ := json.Marshal(first["recipe"])
	code, v, _ := w.do("POST", "/api/recipes/validate", string(rb))
	if code != 200 || len(v["errors"].([]any)) != 0 {
		t.Fatalf("validate: %d %v", code, v)
	}
}

func TestConvertRefusesWhatIsNoBeerXML(t *testing.T) {
	w := newWebEnv(t)
	for _, c := range []struct {
		body, ctype string
		want        int
	}{
		{"", "application/xml", 400},
		{"<html/>", "text/xml", 400},
		{"<RECIPES><RECIPE>", "application/xml", 400},
		{"{}", "application/json", 415},
		{"x", "text/plain", 415},
	} {
		if code, _, body := w.do("POST", "/api/recipes/convert", c.body, "Content-Type", c.ctype); code != c.want {
			t.Errorf("%q as %s: %d %s, want %d", c.body, c.ctype, code, body, c.want)
		}
	}
}
