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
)

// brew feeds an engine with the status of one device; beep "1" opens the notice of a beep.
func brew(t *testing.T) (*Engine, func(code int, beep string), *[]string, *time.Time) {
	now := time.Unix(1_800_000_000, 0)
	e := New(t.TempDir(), WithClock(func() time.Time { return now }))
	var events []string
	e.Listen(Listeners{Event: func(ev Event, _ int) {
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
	want := []string{"prompt: Add malt", "step: Rest at 100 °C", "step: Rest at 100 °C", "alarm: Rest finished",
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
