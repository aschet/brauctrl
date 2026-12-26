// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package engine

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"brauctrl/internal/protocol"
	"brauctrl/internal/settings"
)

// newEngine creates an engine on the files of dir, as the program does.
func newEngine(dir string, opts ...Option) *Engine { return New(dir, settings.New(dir), opts...) }

// brew feeds an engine with the status of one device; beep "1" opens the notice of a beep.
func brew(t *testing.T) (*Engine, func(code int, beep string), *[]string, *time.Time) {
	now := time.Unix(1_800_000_000, 0)
	e := newEngine(t.TempDir(), WithClock(func() time.Time { return now }))
	var events []string
	e.Listen(Listeners{Event: func(ev Event) {
		if ev.Type == "prompt" || ev.Type == "step" || ev.Type == "alarm" {
			events = append(events, ev.Type+": "+ev.Title.String())
		}
	}})
	report := func(code int, beep string) {
		now = now.Add(time.Second)
		e.HandleMessage(&protocol.DeviceMessage{Type: "bm_stat", DeviceID: "D1",
			Payload: fmt.Sprintf("0X18:12XCX%dX1000X 30.0X3600X121X1X0X0X0X0XAPHTXPHX%s%s0X0X0X0", code, beep, beep)})
	}
	return e, report, &events, &now
}

func TestOneEventPerScreenRestAndBoil(t *testing.T) {
	_, report, events, _ := brew(t)
	for _, code := range []int{2600, 2601, 2610, 2810, 2820, 2801, 2820, 2822, 2820, 2810, 2820} {
		report(code, "0")
	}
	for _, code := range []int{2910, 2901, 2910} { // one screen, one alarm
		report(code, "1")
	}
	report(3070, "0")
	report(3080, "1")
	report(3070, "0")
	want := []string{"prompt: Add malt", "step: Rest", "step: Rest", "alarm: Mashing finished",
		"step: Boil started", "alarm: Add hops"}
	if !slices.Equal(*events, want) {
		t.Errorf("events: %q", *events)
	}
}

func TestWaiting(t *testing.T) {
	e, report, _, _ := brew(t)
	waiting := func() string {
		devices, _ := e.State()
		if w := devices[0].Waiting; w != nil {
			return w.Title.String()
		}
		return ""
	}
	for _, c := range []struct {
		code int
		beep string
		want string
	}{{2030, "0", "Automatic: confirm start (water filled in?)"}, {2410, "0", ""}, {2510, "1", "Mash-in temperature reached"},
		{2610, "0", "Add malt"}, {2930, "0", "Remove the malt pipe"}, {3070, "0", ""}, {101, "0", ""}} {
		report(c.code, c.beep)
		if got := waiting(); got != c.want {
			t.Errorf("state %d: waiting for %q, want %q", c.code, got, c.want)
		}
	}
}

func TestRemove(t *testing.T) {
	e, report, _, now := brew(t)
	report(101, "0")
	if err := e.Remove("D1"); err == nil {
		t.Fatal("a connected Braumeister was removed")
	}
	*now = now.Add(time.Hour)
	if err := e.Remove("D1"); err != nil {
		t.Fatal(err)
	}
	if devices, events := e.State(); len(devices) != 0 || len(events) != 0 {
		t.Errorf("left over: %v %v", devices, events)
	}
}

// The event of a rest is numbered like the status: rest and count of rests of the running recipe.
func TestRestEventIsNumbered(t *testing.T) {
	e, _, _, now := brew(t)
	var got []string
	e.Listen(Listeners{Event: func(ev Event) {
		if ev.Type == "step" {
			got = append(got, ev.Title.String()+" | "+ev.Message.String())
		}
	}})
	send := func(typ, payload string) {
		*now = now.Add(time.Second)
		e.HandleMessage(&protocol.DeviceMessage{Type: typ, DeviceID: "D1", Payload: payload})
	}
	send("rz", "1\r\n1X52X52X10X62X30X70X15X76X5X76X0X60X100X60X30X10X0X0X0.Altbier")
	send("bm_stat", "0X10:31XCX2810X520X 49.0X600X1X1X1X0X0X57XA00SXPiX000X0X0X0")
	send("bm_stat", "0X10:32XCX2820X520X 52.0X600X1X1X1X0X0X57XA00SXPiX000X0X0X0")
	want := []string{"Rest 1/4 | Setpoint 52 °C, rest time 10 min."}
	if !slices.Equal(got, want) {
		t.Errorf("events: %q", got)
	}
}

// The alarm of a hop addition is numbered like the status: the due addition and the count of the recipe.
func TestHopAlarmIsNumbered(t *testing.T) {
	e, _, _, now := brew(t)
	var got []string
	e.Listen(Listeners{Event: func(ev Event) {
		if ev.Type == "alarm" {
			got = append(got, ev.Title.String())
		}
	}})
	send := func(typ, payload string) {
		*now = now.Add(time.Second)
		e.HandleMessage(&protocol.DeviceMessage{Type: typ, DeviceID: "D1", Payload: payload})
	}
	send("rz", "1\r\n1X52X52X10X62X30X70X15X76X5X76X0X60X100X60X30X10X0X0X0.Altbier")
	send("bm_stat", "0X13:38XCX3080X1000X 98.0X3600X1801X1X1X5X1X270XA00SXqHX010X0X0X65535")
	if want := []string{"Add hops 2/3"}; !slices.Equal(got, want) {
		t.Errorf("events: %q", got)
	}
}
