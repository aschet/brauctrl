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
	e := newEngine(t.TempDir())
	var kinds []string
	e.Listen(Listeners{Event: func(ev Event) {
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

// After a cancelled program the Braumeister still reports the last setpoint in the main menu.
func TestNoSetpointOutsideOfAProgram(t *testing.T) {
	e := newEngine(t.TempDir())
	report := func(code string) *float64 {
		e.HandleMessage(&protocol.DeviceMessage{Type: "bm_stat", DeviceID: "D1",
			Payload: "0X12:21XCX" + code + "X300X 20.0X0X506X1X0X0X0X0XEMSRXphX000X0X0X0"})
		devices, _ := e.State()
		return devices[0].Status.TargetC
	}
	for _, code := range []string{"2410", "4006"} {
		if target := report(code); target == nil || *target != 30 {
			t.Errorf("state %s: setpoint %v", code, target)
		}
	}
	if target := report("101"); target != nil {
		t.Errorf("main menu: setpoint %v", *target)
	}
}

// Stopped and continued on a screen that waits for a confirmation, the Braumeister stays there without beeping.
func TestConfirmationIsShownAfterStopAndContinue(t *testing.T) {
	e := newEngine(t.TempDir())
	var alarms int
	e.Listen(Listeners{Event: func(ev Event) {
		if ev.Type == "alarm" {
			alarms++
		}
	}})
	report := func(beep string) *Waiting {
		e.HandleMessage(&protocol.DeviceMessage{Type: "bm_stat", DeviceID: "D1",
			Payload: "0X18:12XCX2910X260X 26.0X600X60X1X0X1X0X0XAPHTXPHX" + beep + "X0X0X0"})
		devices, _ := e.State()
		return devices[0].Waiting
	}
	for _, step := range []struct{ notice, title string }{
		{"010", "Mashing finished"}, {"020", "Program stopped"}, {"000", "Mashing finished"},
	} {
		if w := report(step.notice); w == nil || w.Title.Text != step.title {
			t.Errorf("notice %s: waiting for %v", step.notice, w)
		}
	}
	if alarms != 1 {
		t.Errorf("alarms: %d", alarms)
	}
}

// The signal of a hop addition goes on for a moment in the state that follows it.
func TestNoSecondAlarmAfterAHopAddition(t *testing.T) {
	e := newEngine(t.TempDir())
	var got []string
	e.Listen(Listeners{Event: func(ev Event) {
		if ev.Type == "alarm" {
			got = append(got, ev.Alarm)
		}
	}})
	for _, code := range []string{"3080", "3085"} {
		e.HandleMessage(&protocol.DeviceMessage{Type: "bm_stat", DeviceID: "D1",
			Payload: "0X14:25XCX" + code + "X720X 88.0X1620X420X1X0X5X1X270XA00SXPHX010X0X0X0"})
	}
	if !slices.Equal(got, []string{"hop"}) {
		t.Errorf("alarms: %v", got)
	}
}

// The boil does not wait for the lid notice: its signal goes on into state 3070 and is still the same alarm.
func TestOneAlarmForTheLidSignalIntoTheBoil(t *testing.T) {
	e := newEngine(t.TempDir())
	var got []string
	e.Listen(Listeners{Event: func(ev Event) {
		if ev.Type == "alarm" {
			got = append(got, ev.Alarm)
		}
	}})
	for _, m := range []struct{ code, notice string }{{"3010", "0D0"}, {"3070", "010"}} {
		e.HandleMessage(&protocol.DeviceMessage{Type: "bm_stat", DeviceID: "D1",
			Payload: "0X14:25XCX" + m.code + "X1000X100.0X3600X1X1X0X5X0X274XA00SXqHX" + m.notice + "X0X0X10"})
	}
	if !slices.Equal(got, []string{"lid"}) {
		t.Errorf("alarms: %v", got)
	}
	devices, _ := e.State()
	if w := devices[0].Waiting; w == nil || w.Title.Text != "Remove the lid" {
		t.Errorf("waiting for %v", w)
	}
}

// A server that starts while the Braumeister shows the silent end of a brew must not call that brew cancelled.
func TestFinishedWithoutASignal(t *testing.T) {
	e := newEngine(t.TempDir())
	var title string
	e.Listen(Listeners{Event: func(ev Event) {
		if ev.Type == "program_end" {
			title = ev.Title.Text
		}
	}})
	for _, code := range []string{"3510", "101"} {
		e.HandleMessage(&protocol.DeviceMessage{Type: "bm_stat", DeviceID: "D1",
			Payload: "0X14:56XCX" + code + "X720X 99.0X0X5X1X0X0X0X0XEMSRXphX000X0X0X0"})
	}
	if title != "Program finished" {
		t.Errorf("end of the program: %q", title)
	}
}

// Switching the Braumeister off after use in manual mode is normal; with pump or heater at work it is a fault.
func TestLostInManualMode(t *testing.T) {
	for flags, severity := range map[string]string{"phX": "info", "PhX": "alarm", "qiX": "alarm"} {
		e := newEngine(t.TempDir())
		var got []Event
		e.Listen(Listeners{Event: func(ev Event) {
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

// Continuing may lead to another state of the same step, as in the boil below 89 °C; an abort does not.
func TestContinueInAnotherState(t *testing.T) {
	status := func(code, notice string) *protocol.DeviceMessage {
		return &protocol.DeviceMessage{Type: "bm_stat", DeviceID: "D1",
			Payload: "0X20:00XCX" + code + "X720X 88.0X1800X300X1X0X5X0X180XA00SXphX" + notice + "0X0X0X0"}
	}
	for next, want := range map[string]int{"3070": 1, "3010": 1, "3999": 0} {
		e := newEngine(t.TempDir())
		got := 0
		e.Listen(Listeners{Event: func(ev Event) {
			if ev.Type == "program_continue" {
				got++
			}
		}})
		e.HandleMessage(status("3070", "00"))
		e.HandleMessage(status("3070", "12"))
		e.HandleMessage(status(next, "00"))
		if got != want {
			t.Errorf("%s: %d times continued", next, got)
		}
	}
}
