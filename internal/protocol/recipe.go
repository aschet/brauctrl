// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package protocol

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"brauctrl/internal/textutil"
)

// Rest is a mash rest as stored on the device.
type Rest struct {
	Temp int `json:"temp"`
	Min  int `json:"min"`
}

// Recipe is a recipe as the device reports it (whole numbers, °C).
type Recipe struct {
	Slot     int    `json:"slot"`
	Name     string `json:"name"`
	MashIn   int    `json:"mashIn"`
	Rests    []Rest `json:"rests"`
	BoilMin  int    `json:"boilMin"`
	BoilTemp int    `json:"boilTemp"`
	Hops     []int  `json:"hops"`
}

// baseLetters maps the Latin letters outside of ISO-8859-1 to their base letter, one to one.
const baseLettersFrom = "ĀāĂăĄąĆćČčĎďĒēĘęĚěĞğĪīĮįŁłŃńŇňŌōŐőŒœŘřŚśŞşŠšŢţŤťŪūŮůŰűŲųŹźŻżŽž"
const baseLettersTo = "AaAaAaCcCcDdEeEeEeGgIiIiLlNnNnOoOoOoRrSsSsSsTtTtUuUuUuUuZzZzZz"

var baseLetters = func() map[rune]rune {
	m := map[rune]rune{}
	to := []rune(baseLettersTo)
	for i, from := range []rune(baseLettersFrom) {
		m[from] = to[i]
	}
	return m
}()

// nameAllowed reports whether the Braumeister takes a character of a recipe name. It stores the bytes of a name
// unchanged, so every printable character of ISO-8859-1 can be used; ";" would break the structure of its messages.
func nameAllowed(r rune) bool {
	return r >= ' ' && r <= '~' && r != ';' || r >= '¡' && r <= 'ÿ' && r != '\u00ad'
}

// SanitizeName replaces or removes the characters of a recipe name that the device cannot take and shortens it.
func SanitizeName(name string) string {
	var b strings.Builder
	for _, r := range name {
		if base, ok := baseLetters[r]; ok {
			r = base
		} else if r == '\u00a0' {
			r = ' '
		}
		if nameAllowed(r) {
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(textutil.Truncate(strings.TrimSpace(b.String()), MaxName))
}

// Num is a number of a recipe as entered: NaN where it is missing or is no number, so that validation can report it.
type Num float64

// MarshalJSON writes a missing number as null.
func (n Num) MarshalJSON() ([]byte, error) {
	if math.IsNaN(float64(n)) || math.IsInf(float64(n), 0) {
		return []byte("null"), nil
	}
	return strconv.AppendFloat(nil, float64(n), 'f', -1, 64), nil
}

// UnmarshalJSON takes only real numbers as numbers: a string such as "55" is missing, not 55.
func (n *Num) UnmarshalJSON(b []byte) error {
	f, err := strconv.ParseFloat(string(b), 64)
	if err != nil {
		f = math.NaN()
	}
	*n = Num(f)
	return nil
}

// RecipeIn is a library recipe before validation. Temperatures are always °C.
type RecipeIn struct {
	Name     string   `json:"name"`
	MashIn   Num      `json:"mashIn"`
	Rests    []RestIn `json:"rests"`
	BoilMin  Num      `json:"boilMin"`
	BoilTemp Num      `json:"boilTemp"`
	Hops     []Num    `json:"hops"`
}

// UnmarshalJSON decodes a recipe; numbers that are left out are missing, not zero.
func (r *RecipeIn) UnmarshalJSON(b []byte) error {
	type plain RecipeIn
	nan := Num(math.NaN())
	p := plain{MashIn: nan, BoilMin: nan, BoilTemp: nan}
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*r = RecipeIn(p)
	return nil
}

// RestIn is a mash rest as entered by the user (not yet validated).
type RestIn struct {
	Temp Num `json:"temp"`
	Min  Num `json:"min"`
}

// UnmarshalJSON decodes a rest; numbers that are left out are missing, not zero.
func (r *RestIn) UnmarshalJSON(b []byte) error {
	type plain RestIn
	nan := Num(math.NaN())
	p := plain{Temp: nan, Min: nan}
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*r = RestIn(p)
	return nil
}

// FormatRecipeLine encodes a library recipe as the device's slot line (without the leading "$rz=").
//
// Temperatures are ALWAYS sent in °C: both firmwares convert to °F themselves when the device shows °F. Unused rests
// are filled like the firmware's own default recipe does ("temperature of the previous rest, 0 minutes").
func FormatRecipeLine(slot int, r *RecipeIn) string {
	rests := make([]string, 0, MaxRests)
	last := int(r.MashIn)
	for i := range MaxRests {
		if i < len(r.Rests) {
			last = int(r.Rests[i].Temp)
			rests = append(rests, fmt.Sprintf("%dX%d", last, int(r.Rests[i].Min)))
		} else {
			rests = append(rests, fmt.Sprintf("%dX0", last))
		}
	}
	hops := make([]int, 0, MaxHops)
	for _, h := range r.Hops {
		hops = append(hops, int(h))
	}
	slices.Sort(hops)
	slices.Reverse(hops)
	for len(hops) < MaxHops {
		hops = append(hops, 0)
	}
	hs := make([]string, len(hops))
	for i, h := range hops {
		hs[i] = strconv.Itoa(h)
	}
	return fmt.Sprintf("%dX%dX%sX%dX%dX%s.%s", slot, int(r.MashIn), strings.Join(rests, "X"), int(r.BoilMin), int(r.BoilTemp), strings.Join(hs, "X"), SanitizeName(r.Name))
}

// ParseRecipeLine decodes one slot line as sent by the device ("0X40X44X20X...X0.Weizen").
func ParseRecipeLine(line, unit string) *Recipe {
	before, after, ok := strings.Cut(line, ".")
	if !ok {
		return nil
	}
	segs := strings.Split(before, "X")
	if len(segs) < 20 {
		return nil
	}
	nums := make([]float64, len(segs))
	for i, s := range segs {
		n, ok := number(s)
		if !ok {
			return nil
		}
		nums[i] = n
	}
	t := func(v float64) float64 {
		if unit == "F" && v > 0 {
			return fToC(v)
		}
		return v
	}
	r := &Recipe{Rests: []Rest{}, Hops: []int{}}
	for i := range MaxRests {
		temp, mins := nums[2+i*2], nums[3+i*2]
		if mins > 0 {
			r.Rests = append(r.Rests, Rest{Temp: int(math.Round(t(temp))), Min: int(mins)})
		}
	}
	r.Slot = int(nums[0])
	r.Name = strings.TrimRight(after, "\r\n")
	r.MashIn = int(math.Round(t(nums[1])))
	r.BoilMin = int(nums[12])
	r.BoilTemp = int(math.Round(t(nums[13])))
	for _, h := range nums[14:20] {
		if h > 0 {
			r.Hops = append(r.Hops, int(h))
		}
	}
	return r
}

// ParseRecipeList parses an "rz" payload: "<count>\r\n<line>\r\n<line>..."; the lines that are recipes count.
func ParseRecipeList(payload, unit string) []Recipe {
	slots := []Recipe{}
	first := true
	for line := range strings.SplitSeq(payload, "\n") {
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		if first { // the number of recipes
			first = false
			continue
		}
		if r := ParseRecipeLine(line, unit); r != nil {
			slots = append(slots, *r)
		}
	}
	return slots
}

// ---------------------------------------------------------------------------------------------
// Server answers
// ---------------------------------------------------------------------------------------------
