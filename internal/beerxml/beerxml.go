// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// Package beerxml converts BeerXML 1.0 documents (https://beerxml.com/beerxml.htm) into recipes of the Braumeister.
// BeerXML 1.0 is the only published version of the format. All temperatures are degrees Celsius, all times
// minutes, tags are written in capitals. NAME becomes the name, MASH_STEP (STEP_TEMP, STEP_TIME) a rest, BOIL_TIME
// the boil time, HOP with USE Boil an addition at TIME and USE First Wort an addition at BOIL_TIME. USE Aroma, Dry
// Hop and Mash are dropped, TYPE Decoction is treated as an ordinary rest and RAMP_TIME is ignored.
//
// The conversion is lossy because a document describes more than the device stores. Nothing is changed silently:
// every loss, rounding and assumption is reported as a finding of that recipe.
//
//   - Every mash step with a duration becomes a rest; steps of 0 min are dropped, more than 5 rests reject the
//     recipe.
//   - The temperature of the first rest becomes the mash-in temperature (the format has none).
//   - The boil temperature is 100 °C (the format has none).
//   - Equal hop times are merged, of more than 6 additions the first 6 are taken, times longer than the boil time
//     are shortened to it.
package beerxml

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"

	"brauctrl/internal/i18n"
	"brauctrl/internal/protocol"
	"brauctrl/internal/textutil"
)

const maxDepth = 24

// node is an element of the document.
type node struct {
	tag      string // upper case
	text     string
	children []*node
}

func (n *node) all(tag string) []*node {
	var out []*node
	for _, c := range n.children {
		if c.tag == tag {
			out = append(out, c)
		}
	}
	return out
}

func (n *node) first(tag string) *node {
	for _, c := range n.children {
		if c.tag == tag {
			return c
		}
	}
	return nil
}

func (n *node) textOf(tag string) string {
	if c := n.first(tag); c != nil {
		return strings.TrimSpace(c.text)
	}
	return ""
}

// numOf reads a number; BeerXML floats use a decimal point ("60.0"), a comma is accepted as well. Missing or invalid
// values are NaN.
func (n *node) numOf(tag string) float64 {
	s := strings.ReplaceAll(n.textOf(tag), ",", ".")
	if s == "" {
		return math.NaN()
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsInf(f, 0) {
		return math.NaN()
	}
	return f
}

// charset turns ISO-8859-1 (and its close relatives) into UTF-8 for the XML decoder.
func charset(label string, input io.Reader) (io.Reader, error) {
	switch strings.ToLower(label) {
	case "iso-8859-1", "latin1", "iso-8859-15", "windows-1252", "cp1252":
		b, err := io.ReadAll(input)
		if err != nil {
			return nil, err
		}
		return strings.NewReader(textutil.Latin1ToString(b)), nil
	}
	return nil, fmt.Errorf("unsupported encoding %q", label)
}

// parseXML reads a document into a tree. The decoder does not resolve external entities or load DTDs.
func parseXML(data []byte) (*node, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.CharsetReader = charset
	root := &node{tag: "#ROOT"}
	stack := []*node{root}
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, i18n.M("Invalid XML")
		}
		top := stack[len(stack)-1]
		switch t := tok.(type) {
		case xml.StartElement:
			if len(stack) > maxDepth {
				return nil, i18n.M("XML is nested too deeply")
			}
			n := &node{tag: strings.ToUpper(t.Name.Local)}
			top.children = append(top.children, n)
			stack = append(stack, n)
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		case xml.CharData:
			top.text += string(t)
		}
	}
	if len(stack) != 1 {
		return nil, i18n.M("Invalid XML")
	}
	return root, nil
}

// Result is one recipe of a document with the findings of the conversion.
type Result struct {
	Recipe   *protocol.RecipeIn
	Errors   []i18n.Msg // the recipe cannot be used
	Warnings []i18n.Msg // what was dropped, rounded or assumed
}

// Parse converts the recipes of a BeerXML document. An error means that the document as a whole cannot be used;
// findings about single recipes are part of the results.
func Parse(data []byte) ([]Result, error) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, i18n.M("The file is empty")
	}
	doc, err := parseXML(data)
	if err != nil {
		return nil, err
	}
	var recipes []*node
	var walk func(n *node)
	walk = func(n *node) {
		for _, c := range n.children {
			if c.tag == "RECIPE" {
				recipes = append(recipes, c)
			} else {
				walk(c)
			}
		}
	}
	walk(doc)
	if len(recipes) == 0 {
		return nil, i18n.M("No <RECIPE> found – is this a BeerXML file?")
	}
	out := make([]Result, 0, len(recipes))
	for _, r := range recipes {
		out = append(out, convert(r))
	}
	return out, nil
}

// plain writes a number for a finding without trailing zeros.
func plain(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

func (r *Result) warn(text string, params ...i18n.P) {
	r.Warnings = append(r.Warnings, i18n.M(text, params...))
}

func (r *Result) fail(text string, params ...i18n.P) {
	r.Errors = append(r.Errors, i18n.M(text, params...))
}

func convert(rec *node) Result {
	res := Result{Recipe: &protocol.RecipeIn{Name: rec.textOf("NAME"), BoilTemp: 100}}
	if res.Recipe.Name == "" {
		res.Recipe.Name = "Unnamed"
	}
	res.mash(rec.first("MASH"))
	boilMin := rec.numOf("BOIL_TIME")
	if math.IsNaN(boilMin) {
		res.fail("The boil time is missing")
	}
	res.warn("Boil temperature assumed to be 100 °C (the recipe format has none)")
	res.Recipe.BoilMin = protocol.Num(math.Round(boilMin))
	res.hops(rec.first("HOPS"), boilMin)
	return res
}

// mash takes over the mash schedule: every step with a duration becomes a rest.
func (r *Result) mash(mash *node) {
	var steps []*node
	if mash != nil {
		if list := mash.first("MASH_STEPS"); list != nil {
			steps = list.all("MASH_STEP")
		}
	}
	if len(steps) == 0 {
		r.fail("The file has no mash schedule")
	}
	decoction, ramp := false, false
	for i, s := range steps {
		temp, dur := s.numOf("STEP_TEMP"), s.numOf("STEP_TIME")
		label := any(s.textOf("NAME"))
		if label == "" {
			label = i18n.M("Step {n}", i18n.P{"n": i + 1})
		}
		switch {
		case math.IsNaN(temp) || math.IsNaN(dur):
			r.fail("Mash step “{label}”: temperature or time is missing", i18n.P{"label": label})
			continue
		case dur <= 0:
			r.warn("Mash step “{label}” ({temp} °C) has 0 min and is skipped", i18n.P{"label": label, "temp": plain(temp)})
			continue
		}
		if temp != math.Trunc(temp) || dur != math.Trunc(dur) {
			r.warn("“{label}”: {temp} °C / {min} min rounded to whole numbers", i18n.P{"label": label, "temp": plain(temp), "min": plain(dur)})
		}
		decoction = decoction || strings.Contains(strings.ToLower(s.textOf("TYPE")), "decoction")
		ramp = ramp || s.numOf("RAMP_TIME") > 0
		r.Recipe.Rests = append(r.Recipe.Rests, protocol.RestIn{Temp: protocol.Num(math.Round(temp)), Min: protocol.Num(math.Round(dur))})
	}
	if decoction {
		r.warn("Decoction steps are treated as ordinary rests (the Braumeister cannot draw off mash)")
	}
	if ramp {
		r.warn("Ramp times (RAMP_TIME) are ignored: the Braumeister heats as fast as it can")
	}
	rests := r.Recipe.Rests
	if len(rests) > protocol.MaxRests {
		r.fail("{n} rests, but the Braumeister supports at most {max}", i18n.P{"n": len(rests), "max": protocol.MaxRests})
	}
	r.Recipe.MashIn = protocol.Num(math.NaN())
	if len(rests) > 0 {
		r.Recipe.MashIn = rests[0].Temp
		r.warn("Mash-in temperature {temp} °C = temperature of the 1st rest (the recipe format has none of its own); change it if needed", i18n.P{"temp": plain(float64(rests[0].Temp))})
	}
}

// hops takes over the additions during the boil, the only ones the device signals.
func (r *Result) hops(list *node, boilMin float64) {
	var times []float64
	var skipped []i18n.Msg
	skip := func(m i18n.Msg) {
		if !slices.ContainsFunc(skipped, func(x i18n.Msg) bool { return x.String() == m.String() }) {
			skipped = append(skipped, m)
		}
	}
	if list != nil {
		for _, hop := range list.all("HOP") {
			minutes := math.Round(hop.numOf("TIME"))
			switch use := hop.textOf("USE"); strings.ToLower(use) {
			case "boil":
				switch {
				case math.IsNaN(minutes):
					name := any(hop.textOf("NAME"))
					if name == "" {
						name = i18n.M("Hops")
					}
					r.warn("Hop “{name}” has no time and is skipped", i18n.P{"name": name})
				case minutes < 1:
					skip(i18n.M("additions at 0 min (flameout)"))
				default:
					times = append(times, minutes)
				}
			case "first wort": // added at the start of the boil
				if !math.IsNaN(boilMin) {
					times = append(times, math.Round(boilMin))
				}
			default:
				if use == "" {
					use = "?"
				}
				skip(i18n.M("“{use}” additions", i18n.P{"use": use}))
			}
		}
	}
	if len(skipped) > 0 {
		r.warn("Not imported (the Braumeister only reports additions during the boil): {list}", i18n.P{"list": skipped})
	}

	hops := distinctDescending(times)
	if len(hops) < len(times) {
		r.warn("Additions at the same minute merged (the Braumeister beeps only once)")
	}
	if len(hops) > protocol.MaxHops {
		r.warn("Only the first {max} of {n} hop additions imported", i18n.P{"max": protocol.MaxHops, "n": len(hops)})
		hops = hops[:protocol.MaxHops]
	}
	var over []string
	for i, x := range hops {
		if x > boilMin {
			over = append(over, plain(x))
			hops[i] = math.Round(boilMin)
		}
	}
	if len(over) > 0 {
		r.warn("Additions longer than the boil time ({list} min) shortened to {b} min", i18n.P{"list": strings.Join(over, ", "), "b": plain(boilMin)})
		hops = distinctDescending(hops)
	}
	for _, x := range hops {
		r.Recipe.Hops = append(r.Recipe.Hops, protocol.Num(x))
	}
}

// distinctDescending returns the values without duplicates, the largest first.
func distinctDescending(in []float64) []float64 {
	out := slices.Clone(in)
	slices.Sort(out)
	slices.Reverse(out)
	return slices.Compact(out)
}
