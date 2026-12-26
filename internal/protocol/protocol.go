// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// Package protocol implements the wire format of the device: its messages, the status line, the recipe lines and the
// commands the server may answer with. The firmware is the reference (see docs/DEVICE-PROTOCOL.md).
package protocol

import (
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"brauctrl/internal/i18n"
	"brauctrl/internal/textutil"
)

// Wire protocol of the Braumeister WiFi module (firmware 1.1.27 / 1.1.31); see docs/DEVICE-PROTOCOL.md.
//
// Device -> server:  POST /braumeister/connect   body: <type>=<fw>;<id>;<unixtime>;<payload>;<mail-crc>;<crc>
//
//	type "bm_stat": payload = 19 fields separated by 'X'
//	type "rz":      payload = "<count>\r\n<slot line>\r\n..."   (recipe list)
//
// Server -> device:  "Start\r\n[$cmd\r\n]OK\r\nDone\r\n"       (at most one command per answer)
//
//	$d=A              delete all recipes
//	$rz=<slot line>   write one recipe slot
//
// The device does not verify any signature on the answer (strstr-based parser).

// Limits of the device's recipe format.
const (
	MaxRests   = 5
	MaxHops    = 6
	MaxName    = 15 // the firmware copies at most 15 characters (16-byte buffer incl. terminator)
	MaxRecipes = 10 // firmware 1.1.31/1.1.27: slots 0..9
)

var pctSeq = regexp.MustCompile(`%([0-9a-fA-F]{2})`)

// pctDecode decodes percent escapes without failing on malformed input.
func pctDecode(s string) string {
	if d, err := url.PathUnescape(s); err == nil && utf8.ValidString(d) {
		return d
	}
	return pctSeq.ReplaceAllStringFunc(s, func(m string) string {
		n, _ := strconv.ParseUint(m[1:], 16, 8)
		return string(rune(n))
	})
}

// DeviceMessage is one parsed POST /braumeister/connect body.
type DeviceMessage struct {
	Type     string
	DeviceID string
	Payload  string
}

// ParseDeviceMessage splits a request body of the device ("bm_stat=…" or "code=…"); it returns nil for anything else.
func ParseDeviceMessage(body string) *DeviceMessage {
	typ, rest, found := strings.Cut(strings.TrimSpace(pctDecode(body)), "=")
	parts := strings.Split(rest, ";") // firmware version, device ID, time, payload, two check values
	if !found || typ == "" || len(parts) < 4 {
		return nil
	}
	end := len(parts)
	if end >= 6 {
		end -= 2
	}
	return &DeviceMessage{Type: strings.TrimSpace(typ), DeviceID: strings.TrimSpace(parts[1]), Payload: strings.Join(parts[3:end], ";")}
}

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

// CmdDeleteAllRecipes is the command that clears the device's recipe memory.
func CmdDeleteAllRecipes() string { return "$d=A" }

// CmdWriteRecipe is the command that writes one recipe line.
func CmdWriteRecipe(line string) string { return "$rz=" + line }

// Registration states of the device menu (docs/DEVICE-PROTOCOL.md, section 4.3).
const stateRegistration = 8901

// BuildAnswerBody returns the body of the HTTP answer; words are additional keywords for the device
// (see AnswerWords).
func BuildAnswerBody(command string, words ...string) string {
	if command != "" {
		command += "\r\n"
	}
	for _, w := range words {
		command += w + "\r\n"
	}
	return "Start\r\n" + command + "OK\r\nDone\r\n"
}

// AnswerWords returns the extra keywords the device expects in the answer to msg. In the registration
// menu (state 8901) the device sends a normal bm_stat and advances to the e-mail entry (8902) only if the
// answer contains "Code"; without it a device that was never registered cannot enable the cloud mode.
// "OK" (needed in state 8920 to complete the registration) is part of every answer anyway.
func AnswerWords(msg *DeviceMessage) []string {
	if msg == nil || msg.Type != "bm_stat" {
		return nil
	}
	st := ParseStatus(msg.Payload)
	if st != nil && st.Code != nil && *st.Code == stateRegistration {
		return []string{"Code"}
	}
	return nil
}
