// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package engine

import (
	"slices"
	"testing"

	"brauctrl/internal/protocol"
)

// The program counts from the countdown on, and is reported as started when the countdown is over.
func TestDelayedStart(t *testing.T) {
	e := newEngine(t.TempDir())
	var got []string
	e.Listen(Listeners{Event: func(ev Event) {
		if ev.Type != "online" {
			got = append(got, ev.Type)
		}
	}})
	send := func(code, delay string) Snapshot {
		e.HandleMessage(&protocol.DeviceMessage{Type: "bm_stat", DeviceID: "D1",
			Payload: "0X14:25XCX" + code + "X300X34.0X3600X1X3X0X0X0X0XA00SXphX000X0X" + delay + "X0"})
		devices, _ := e.State()
		return devices[0]
	}
	send("2111", "0")
	s := send("2120", "1798")
	send("2120", "1797")
	if !s.Running || s.RemainingSec == nil || *s.RemainingSec != 1798 {
		t.Errorf("during the countdown: running %v, remaining %v", s.Running, s.RemainingSec)
	}
	send("2300", "0")
	send("2310", "0")
	if want := []string{"delayed_start", "program_start"}; !slices.Equal(got, want) {
		t.Errorf("events %v, want %v", got, want)
	}
}
