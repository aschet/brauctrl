// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package protocol

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

const statLine = "0X18:12XCX101X-1000X 24.5X4800X82X1X0X0X0X0XEMSRXphX000X0X0X0"

func TestParseDeviceMessage(t *testing.T) {
	m := ParseDeviceMessage("bm_stat=V1.1.27%20Sep%2012%202018;1234567890ABCDEF;1793383969;" + statLine + ";0A1B2C3D;4F5E6D7C\r\n ")
	if m == nil {
		t.Fatal("nil")
	}
	if m.Type != "bm_stat" || m.DeviceID != "1234567890ABCDEF" || m.Payload != statLine {
		t.Fatalf("falsch: %+v", m)
	}
	if ParseDeviceMessage("hallo") != nil || ParseDeviceMessage("bm_stat=a;b") != nil {
		t.Fatal("garbage must be rejected")
	}
}

func TestParseStatusMainMenu(t *testing.T) {
	s := ParseStatus(statLine)
	if *s.Code != 101 || *s.TempC != 24.5 || s.TargetC != nil || s.RecipeCount != 1 || s.Buttons != "EMSR" || s.Pump != "off" || s.Heater != "off" {
		t.Fatalf("falsch: %+v", s)
	}
	if !IsMainMenu(s) || ActiveAlarm(s) != nil {
		t.Fatal("main menu without alarm expected")
	}
}

func TestParseStatusAlarmAndLid(t *testing.T) {
	rest := ParseStatus("0X18:40XCX2910X0X 63.0X0X5X5X1X0X0X5XA00SXPiX010X0X0X0")
	if !rest.Beep || ActiveAlarm(rest).Type != "rest_end" || rest.Pump != "on" || rest.Heater != "paused" {
		t.Fatalf("Rastende: %+v", rest)
	}
	lid := ParseStatus("0X19:50XCX3010X1030X 99.5X0X30X5X1X0X0X10XA00SXqHX0D0X0X0X0")
	if !lid.LidAlarm || ActiveAlarm(lid).Type != "lid" || *lid.TargetC != 103 || lid.Pump != "paused" {
		t.Fatalf("Deckel: %+v", lid)
	}
	paused := ParseStatus("0X19:50XCX3010X1030X 99.5X0X30X5X1X0X0X10XA00FXphX120X0X0X0")
	if !paused.PausedDialog || ActiveAlarm(paused) != nil {
		t.Fatalf("Pause: %+v", paused)
	}
}

func TestParseStatusFahrenheit(t *testing.T) {
	s := ParseStatus("0X18:12XFX4006X1040X 91.5X0X0X0X0X0X0X0XAPHTXphX000X0X0X0")
	if s.Unit != "F" || *s.TempC != 33.1 || *s.TargetC != 40 {
		t.Fatalf("falsch: %+v", s)
	}
}

func TestParseStatusIncomplete(t *testing.T) {
	if ParseStatus("0X1X2") != nil {
		t.Fatal("incomplete input must be rejected")
	}
}

func TestParseStatusRestHopFields(t *testing.T) {
	// 1.1.31: field 10 = RAM 0x37B3 (0-based), field 11 = 0x37C7 (-1 = none left), field 18 = remaining minutes - hop time
	rest := ParseStatus("0X18:40XCX2820X650X 65.0X1200X300X2X0X1X0X120XA00SXPhX010X0X0X0")
	if *rest.RestIndex != 1 {
		t.Fatalf("restIndex %v", rest.RestIndex)
	}
	hop := ParseStatus("0X18:40XCX3070X1000X 99.0X3600X600X2X0X0X-1X250XA00SXPhX010X0X0X12")
	if *hop.HopIndex != -1 || *hop.MinutesToHop != 12 {
		t.Fatalf("hop: %v %v", hop.HopIndex, hop.MinutesToHop)
	}
	// older firmware: field 18 is missing → null
	if old := ParseStatus(statLine); old.MinutesToHop == nil || *old.MinutesToHop != 0 {
		t.Fatalf("18 Felder: %v", old.MinutesToHop)
	}
	if short := ParseStatus("0X18:12XCX101X-1000X 24.5X4800X82X1X0X0X0X0XEMSRXph"); short.MinutesToHop != nil || short.Beep {
		t.Fatalf("kurz: %+v", short)
	}
}

func rin(name string, mash Num, rests []RestIn, boilMin, boilTemp Num, hops ...Num) *RecipeIn {
	return &RecipeIn{Name: name, MashIn: mash, Rests: rests, BoilMin: boilMin, BoilTemp: boilTemp, Hops: hops}
}

func TestRecipeLineRoundTrip(t *testing.T) {
	line := "0X40X44X20X52X20X63X35X73X35X78X10X90X103X90X15X0X0X0X0.Weizen"
	r := ParseRecipeLine(line, "C")
	want := &Recipe{Slot: 0, Name: "Weizen", MashIn: 40, Rests: []Rest{{44, 20}, {52, 20}, {63, 35}, {73, 35}, {78, 10}}, BoilMin: 90, BoilTemp: 103, Hops: []int{90, 15}}
	if !reflect.DeepEqual(r, want) {
		t.Fatalf("falsch: %+v", r)
	}
	in := rin(r.Name, 40, nil, 90, 103, 90, 15)
	for _, x := range r.Rests {
		in.Rests = append(in.Rests, RestIn{Num(x.Temp), Num(x.Min)})
	}
	if got := FormatRecipeLine(0, in); got != line {
		t.Fatalf("line: %s", got)
	}
	r2 := ParseRecipeLine("1X55X55X10X63X45X72X25X78X5X0X0X70X103X60X10X10X0X0X0.Belgisches Gol", "C")
	if len(r2.Rests) != 4 || !reflect.DeepEqual(r2.Hops, []int{60, 10, 10}) {
		t.Fatalf("r2: %+v", r2)
	}
	// unused rest: firmware convention (temperature of the previous rest, 0 minutes), not "0X0"
	in2 := rin("Belgisches Gol", 55, []RestIn{{55, 10}, {63, 45}, {72, 25}, {78, 5}}, 70, 103, 60, 10, 10)
	if got := FormatRecipeLine(1, in2); got != "1X55X55X10X63X45X72X25X78X5X78X0X70X103X60X10X10X0X0X0.Belgisches Gol" {
		t.Fatalf("padding: %s", got)
	}
}

func TestParseRecipeList(t *testing.T) {
	slots := ParseRecipeList("2\r\n0X40X44X20X0X0X0X0X0X0X0X0X90X103X90X0X0X0X0X0.A\r\n1X40X44X20X0X0X0X0X0X0X0X0X90X103X90X0X0X0X0X0.B", "C")
	if names(slots) != "A|B" {
		t.Fatalf("list: %v", slots)
	}
}

func TestSanitizeName(t *testing.T) {
	for in, want := range map[string]string{
		"Ein sehr langer Biername": "Ein sehr langer", "  Hell  ": "Hell",
		"Märzen; Dkl=1": "Märzen Dkl=1", "100% Weißbier <&>": "100% Weißbier <", "Žatec Łódź": "Zatec Lódz",
		"Bier\u00a0„1“\t🍺": "Bier 1", "ÄÖÜÄÖÜÄÖÜÄÖÜÄÖÜÄ": "ÄÖÜÄÖÜÄÖÜÄÖÜÄÖÜ",
	} {
		if got := SanitizeName(in); got != want {
			t.Errorf("sanitizeName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestValidateRecipe(t *testing.T) {
	ok := func() *RecipeIn {
		return rin("Pils", 55, []RestIn{{63, 35}, {72, 25}}, 70, 100, 60, 10)
	}
	bad := func(label string, mod func(*RecipeIn)) {
		t.Helper()
		r := ok()
		mod(r)
		if len(ValidateRecipe(r).Errors) == 0 {
			t.Errorf("%s: error expected", label)
		}
	}
	if e := ValidateRecipe(ok()).Errors; len(e) != 0 {
		t.Fatalf("valid recipe rejected: %v", e)
	}
	bad("empty name", func(r *RecipeIn) { r.Name = "" })
	noRest := rin("Test", 40, nil, 90, 100, 60)
	if e := ValidateRecipe(noRest).Errors; len(e) != 0 {
		t.Fatalf("recipe without a rest rejected: %v", e)
	}
	if got, want := FormatRecipeLine(0, noRest), "0X40X40X0X40X0X40X0X40X0X40X0X90X100X60X0X0X0X0X0.Test"; got != want {
		t.Fatalf("recipe without a rest: %q, want %q", got, want)
	}
	bad("6 rests", func(r *RecipeIn) {
		r.Rests = make([]RestIn, 6)
		for i := range r.Rests {
			r.Rests[i] = RestIn{Temp: 60, Min: 5}
		}
	})
	bad("mash-in 106", func(r *RecipeIn) { r.MashIn = 106 })
	bad("boil temperature 250", func(r *RecipeIn) { r.BoilTemp = 250 })
	bad("boil temperature 69", func(r *RecipeIn) { r.BoilTemp = 69 })
	bad("boil time 181", func(r *RecipeIn) { r.BoilMin = 181 })
	bad("boil time 0", func(r *RecipeIn) { r.BoilMin = 0 })
	bad("rest duration 181", func(r *RecipeIn) { r.Rests = []RestIn{{63, 181}} })
	bad("7 hops", func(r *RecipeIn) { r.Hops = []Num{1, 2, 3, 4, 5, 6, 7} })
	bad("hops longer than boil time", func(r *RecipeIn) { r.Hops = []Num{90} })
	bad("falling rest temperature", func(r *RecipeIn) { r.Rests = []RestIn{{72, 25}, {63, 35}} })
	low := ok()
	low.MashIn = 12
	if v := ValidateRecipe(low); len(v.Errors) != 0 || len(v.Warnings) == 0 {
		t.Errorf("mash-in 12: the firmware accepts 0..105, but a warning is expected: %+v", v)
	}
	if v := ValidateRecipe(nil); len(v.Errors) == 0 {
		t.Error("nil must be rejected")
	}
}

func TestCommandsAndAnswerBody(t *testing.T) {
	if CmdDeleteAllRecipes() != "$d=A" {
		t.Fatal("$d=A")
	}
	if BuildAnswerBody("") != "Start\r\nOK\r\nDone\r\n" || BuildAnswerBody("$k=4") != "Start\r\n$k=4\r\nOK\r\nDone\r\n" {
		t.Fatal("reply")
	}
	if BuildAnswerBody("", "Code") != "Start\r\nCode\r\nOK\r\nDone\r\n" {
		t.Fatal("reply with Code")
	}
	menu := &DeviceMessage{Type: "bm_stat", Payload: statLine}
	reg := &DeviceMessage{Type: "bm_stat", Payload: strings.Replace(statLine, "X101X", "X8901X", 1)}
	if len(AnswerWords(menu)) != 0 || len(AnswerWords(&DeviceMessage{Type: "rz", Payload: reg.Payload})) != 0 || len(AnswerWords(nil)) != 0 {
		t.Fatal("\"Code\" only in state 8901")
	}
	if w := AnswerWords(reg); len(w) != 1 || w[0] != "Code" {
		t.Fatalf("state 8901 needs \"Code\": %v", w)
	}
}

func TestStateInfo(t *testing.T) {
	c := func(v int) *int { return &v }
	if LookupState(c(2820)).Text.String() != "Rest" || !strings.Contains(LookupState(c(2999)).Text.String(), "Mashing") || !strings.Contains(LookupState(c(7777)).Text.String(), "7777") {
		t.Fatal("Zustandstexte")
	}
}

func names(slots []Recipe) string {
	out := make([]string, len(slots))
	for i, s := range slots {
		out[i] = s.Name
	}
	return strings.Join(out, "|")
}

func TestOnlyRealNumbersCountInARecipe(t *testing.T) {
	var r RecipeIn
	if err := json.Unmarshal([]byte(`{"name":"X","mashIn":"55","rests":[{"temp":63}],"boilMin":null,"hops":[10]}`), &r); err != nil {
		t.Fatal(err)
	}
	for label, n := range map[string]Num{"mashIn": r.MashIn, "boilMin": r.BoilMin, "boilTemp": r.BoilTemp, "rest minutes": r.Rests[0].Min} {
		if isInt(n) {
			t.Errorf("%s: %v must be missing", label, n)
		}
	}
	if r.Rests[0].Temp != 63 || r.Hops[0] != 10 {
		t.Errorf("numbers: %+v", r)
	}
	b, err := json.Marshal(r.Rests[0])
	if err != nil || string(b) != `{"temp":63,"min":null}` {
		t.Errorf("%s %v", b, err)
	}
}

func TestAHopAdditionThatIsDueHasNoMinutesLeft(t *testing.T) {
	st := ParseStatus("0X18:12XCX3080X1000X 100.0X3600X0X1X0X0X0X225XA00SXPiX010X0X0X65535")
	if st == nil || st.MinutesToHop == nil || *st.MinutesToHop != 0 {
		t.Fatalf("minutes to the hop addition: %+v", st)
	}
}

// A Braumeister set to °F reports whole °F: the setpoint of a recipe comes back as the whole °C it was sent as.
func TestSetpointInFahrenheit(t *testing.T) {
	for c := 20; c <= 105; c++ {
		f := c*9/5 + 32
		s := ParseStatus(fmt.Sprintf("0X20:00XFX2820X%dX 191.5X60X0X1X0X0X0X0XAPHTXPHX000X0X0X0", f*10))
		if s == nil || s.TargetC == nil || *s.TargetC != float64(c) || *s.TempC != 88.6 {
			t.Fatalf("%d °C: %+v", c, s)
		}
	}
}
