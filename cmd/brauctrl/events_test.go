// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package main

import (
	"testing"

	"brauctrl/internal/engine"
	"brauctrl/internal/i18n"
)

func TestAnEventIsALineOfPairsWithTheBraumeisterFirst(t *testing.T) {
	got := eventFields(engine.Event{DeviceID: "0004A30B00000001", Type: "alarm", Alarm: "hop",
		Title: i18n.M("Add hops"), Message: i18n.M("Recipe “{name}”", i18n.P{"name": `A="B"`})})
	want := `device=0004A30B00000001 type=alarm alarm=hop msg="Add hops: Recipe \"A=\"B\"\""`
	if got != want {
		t.Errorf("%s\nwant %s", got, want)
	}
}
