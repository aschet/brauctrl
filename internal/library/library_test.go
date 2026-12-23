// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package library

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"brauctrl/internal/i18n"
)

func recipes(ids ...string) []json.RawMessage {
	out := []json.RawMessage{}
	for _, id := range ids {
		out = append(out, json.RawMessage(`{"id":"`+id+`","name":"Pils"}`))
	}
	return out
}

func TestLibrarySurvivesRestartAndCountsRevisions(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data") // does not exist yet
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if d := s.Get(); d.Revision != 0 || len(d.Recipes) != 0 || d.Recipes == nil {
		t.Fatalf("new library: %+v", d)
	}
	d, err := s.Replace(0, recipes("a", "b"))
	if err != nil || d.Revision != 1 {
		t.Fatalf("first save: %+v %v", d, err)
	}
	if d, err = s.Replace(1, recipes("a")); err != nil || d.Revision != 2 {
		t.Fatalf("second save: %+v %v", d, err)
	}
	again, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if d := again.Get(); d.Revision != 2 || len(d.Recipes) != 1 {
		t.Errorf("after restart: %+v", d)
	}
}

func TestChangeBasedOnAnOldRevisionIsRefused(t *testing.T) {
	s, _ := Open(t.TempDir())
	if _, err := s.Replace(0, recipes("a")); err != nil {
		t.Fatal(err)
	}
	d, err := s.Replace(0, recipes("x")) // a second client that has not seen the first save
	if !errors.Is(err, ErrConflict) || d.Revision != 1 || string(d.Recipes[0]) != `{"id":"a","name":"Pils"}` {
		t.Errorf("conflict: %+v %v", d, err)
	}
}

func TestInvalidLibrariesAreRefused(t *testing.T) {
	s, _ := Open(t.TempDir())
	for name, in := range map[string][]json.RawMessage{
		"no id":     {json.RawMessage(`{"name":"x"}`)},
		"no object": {json.RawMessage(`"x"`)},
		"too many":  recipes(strings.Split(strings.Repeat("r,", MaxRecipes+1), ",")...),
		"too large": {json.RawMessage(`{"id":"a","x":"` + strings.Repeat("y", MaxBytes) + `"}`)},
	} {
		var invalid i18n.Msg
		if _, err := s.Replace(0, in); !errors.As(err, &invalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if s.Get().Revision != 0 {
		t.Error("an invalid library changed the revision")
	}
}

func TestBrokenFileIsReported(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "library.json"), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(dir); err == nil {
		t.Error("a broken library file was accepted")
	}
}
