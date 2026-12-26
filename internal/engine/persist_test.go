// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package engine

import (
	"bytes"
	"os"
	"testing"
	"time"
)

// The history file is appended to; it is cut back to one day while the program runs, not only at the next start.
func TestHistoryFileDoesNotGrowWithoutEnd(t *testing.T) {
	b := newWebBrew(t)
	lines := func() int {
		data, err := os.ReadFile(b.historyFile)
		if err != nil {
			t.Fatal(err)
		}
		return bytes.Count(data, []byte("\n"))
	}
	b.status("D1", idle, idle, idle)
	b.now = b.now.Add(historyFor + time.Minute)
	b.status("D1", idle)
	if n := lines(); n != 4 {
		t.Fatalf("before: %d lines", n)
	}
	b.Tick()
	if n := lines(); n != 1 {
		t.Errorf("after: %d lines", n)
	}
}
