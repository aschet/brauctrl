// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteFileReplacesInOneStep(t *testing.T) {
	file := filepath.Join(t.TempDir(), "sub", "a.json")
	for _, data := range []string{"one", "two"} {
		if err := WriteFile(file, []byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	if b, _ := os.ReadFile(file); string(b) != "two" {
		t.Errorf("got %q", b)
	}
	if left, _ := filepath.Glob(file + ".*.tmp"); len(left) != 0 {
		t.Errorf("temporary files left: %v", left)
	}
}

func TestAppendLine(t *testing.T) {
	file := filepath.Join(t.TempDir(), "l.jsonl")
	for i := range 2 {
		if err := AppendLine(file, map[string]int{"i": i}); err != nil {
			t.Fatal(err)
		}
	}
	b, _ := os.ReadFile(file)
	if strings.TrimSpace(string(b)) != "{\"i\":0}\n{\"i\":1}" {
		t.Errorf("got %q", b)
	}
}
