// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package engine

import (
	"slices"
	"strings"
	"testing"

	"brauctrl/internal/protocol"
)

func TestProgramStoppedAtTheDevice(t *testing.T) {
	e := New(t.TempDir())
	var kinds []string
	e.Listen(Listeners{Event: func(ev Event, _ int) {
		if ev.Type == "program_stop" || ev.Type == "program_continue" {
			kinds = append(kinds, ev.Type)
		}
	}})
	// report sends a status of a rest with the given outputs and notice field
	report := func(outputs, notice string) string {
		e.HandleMessage(&protocol.DeviceMessage{Type: "bm_stat", DeviceID: "D1",
			Payload: "0X18:12XCX2810X350X 30.0X60X121X1X0X0X0X0XAPHTX" + outputs + "X" + notice + "X0X0X0"})
		devices, _ := e.State()
		return devices[0].State.Text.Text
	}
	running := report("PH", "000")
	if text := report("ph", "120"); text != "Program stopped" {
		t.Errorf("state while stopped: %q", text)
	}
	report("ph", "120")
	if text := report("PH", "000"); text != running {
		t.Errorf("state afterwards: %q", text)
	}
	if !slices.Equal(kinds, []string{"program_stop", "program_continue"}) {
		t.Errorf("events: %v", kinds)
	}
}

// Switching the Braumeister off after use in manual mode is normal; with pump or heater at work it is a fault.
func TestLostInManualMode(t *testing.T) {
	for flags, severity := range map[string]string{"phX": "info", "PhX": "alarm", "qiX": "alarm"} {
		e := New(t.TempDir())
		var got []Event
		e.Listen(Listeners{Event: func(ev Event, _ int) {
			if ev.Type == "offline" {
				got = append(got, ev)
			}
		}})
		e.HandleMessage(&protocol.DeviceMessage{Type: "bm_stat", DeviceID: "D1",
			Payload: "0X17:38XCX4006X380X 20.5X3600X0X1X1X0X0X0XAPHTX" + flags + "X000X0X0X0"})
		e.lose(e.devices["D1"])
		if len(got) != 1 || got[0].Severity != severity || got[0].Notify != (severity == "alarm") {
			t.Errorf("%s: %+v", flags, got)
		} else if severity == "alarm" && !strings.Contains(got[0].Message.Text, "pump or the heater") {
			t.Errorf("%s: %s", flags, got[0].Message.Text)
		}
	}
}
