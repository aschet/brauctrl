// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package engine

import (
	"slices"
	"testing"
	"time"

	"brauctrl/internal/protocol"
)

// The reason why recipes cannot be written names what the device is doing.
func TestUploadReasonNamesWhatTheDeviceDoes(t *testing.T) {
	for _, c := range []struct{ code, outputs, want string }{
		{"101", "ph", ""},
		{"101", "Ph", "actuators_on"},
		{"2015", "ph", "not_idle"},
		{"2810", "PH", "program_running"},
		{"4006", "Ph", "manual_mode"},
	} {
		now := time.Unix(1_800_000_000, 0)
		e := newEngine(t.TempDir(), WithClock(func() time.Time { return now }))
		e.HandleMessage(&protocol.DeviceMessage{Type: "bm_stat", DeviceID: "D1",
			Payload: "0X18:12XCX" + c.code + "X-1000X 20.5X4800X82X1X0X0X0X0XEMSRX" + c.outputs + "X000X0X0X0"})
		devices, _ := e.State()
		var got, want []string
		for _, r := range devices[0].Readiness.Reasons {
			got = append(got, r.Code)
		}
		if c.want != "" {
			want = []string{c.want}
		}
		if !slices.Equal(got, want) {
			t.Errorf("state %s, outputs %s: %v, want %v", c.code, c.outputs, got, want)
		}
	}
}
