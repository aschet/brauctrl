// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

//go:build debugkeys

package engine

import (
	"testing"
	"time"

	"brauctrl/internal/protocol"
)

// A key press goes out once, with the next answer; one that waited too long is dropped.
func TestPressKey(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	e := newEngine(t.TempDir(), WithClock(func() time.Time { return now }))
	msg := &protocol.DeviceMessage{Type: "bm_stat", DeviceID: "D1",
		Payload: "0X14:25XCX101X300X34.0X3600X1X3X0X0X0X0XEMSRXphX000X0X0X0"}
	if e.PressKey("D1", 4) == nil {
		t.Error("accepted for an unknown Braumeister")
	}
	e.HandleMessage(msg)
	if e.PressKey("D1", 5) == nil {
		t.Error("accepted key 5")
	}
	if err := e.PressKey("D1", 4); err != nil {
		t.Fatal(err)
	}
	if e.PressKey("D1", 1) == nil {
		t.Error("accepted a second key while one waits")
	}
	if first, second := e.HandleMessage(msg), e.HandleMessage(msg); first != "$k=4" || second != "" {
		t.Errorf("answers %q and %q", first, second)
	}
	if err := e.PressKey("D1", 2); err != nil {
		t.Fatal(err)
	}
	now = now.Add(keyLife + time.Second)
	if got := e.HandleMessage(msg); got != "" {
		t.Errorf("late key sent: %q", got)
	}
}
