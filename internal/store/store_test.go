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

func TestJSONFileRoundTripIsAtomic(t *testing.T) {
	f := JSONFile{Path: filepath.Join(t.TempDir(), "sub", "a.json")}
	if f.Read(&struct{}{}) {
		t.Fatal("a missing file must not be read")
	}
	if err := f.Set("n", 3); err != nil {
		t.Fatal(err)
	}
	if err := f.Set("m", 4); err != nil { // the other keys stay
		t.Fatal(err)
	}
	var got map[string]int
	if !f.Read(&got) || got["n"] != 3 || got["m"] != 4 {
		t.Fatalf("got %v", got)
	}
	if left, _ := filepath.Glob(f.Path + ".*.tmp"); len(left) != 0 {
		t.Errorf("temporary files left: %v", left)
	}
}

func TestBrokenFileKeepsDefaults(t *testing.T) {
	f := JSONFile{Path: filepath.Join(t.TempDir(), "b.json")}
	if err := os.WriteFile(f.Path, []byte("{nope"), 0o600); err != nil {
		t.Fatal(err)
	}
	v := map[string]int{"keep": 1}
	if f.Read(&v) || v["keep"] != 1 {
		t.Fatalf("v = %v", v)
	}
}

func TestAppendLine(t *testing.T) {
	file := filepath.Join(t.TempDir(), "l.jsonl")
	for i := 0; i < 2; i++ {
		if err := AppendLine(file, map[string]int{"i": i}); err != nil {
			t.Fatal(err)
		}
	}
	b, _ := os.ReadFile(file)
	if strings.TrimSpace(string(b)) != "{\"i\":0}\n{\"i\":1}" {
		t.Errorf("got %q", b)
	}
}
