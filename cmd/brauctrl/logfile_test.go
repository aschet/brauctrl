// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTheLogFileStartsAnewWhenItIsFull(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "debug.log")
	l, err := openLogFile(path, 10)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	for _, line := range []string{"first\n", "second\n"} {
		if _, err := l.Write([]byte(line)); err != nil {
			t.Fatal(err)
		}
	}
	for file, want := range map[string]string{path: "second\n", path + ".old": "first\n"} {
		if got, err := os.ReadFile(file); err != nil || string(got) != want {
			t.Errorf("%s: %q %v, want %q", filepath.Base(file), got, err, want)
		}
	}
}

func TestDebugLinesAreOnlyWrittenWhenAskedFor(t *testing.T) {
	var out bytes.Buffer
	lg := newLogger(&out)
	lg.Debugf("hidden")
	lg.debug = true
	lg.Debugf("shown")
	if got := out.String(); strings.Contains(got, "hidden") || !strings.Contains(got, "DEBUG shown") {
		t.Errorf("%q", got)
	}
}
