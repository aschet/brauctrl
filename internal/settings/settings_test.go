// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package settings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDeviceNamesAreTrimmedAndKept(t *testing.T) {
	dir := t.TempDir()
	if _, err := New(dir).SetDeviceNames(map[string]string{"A": "  Keller ", "B": "   ", "D": strings.Repeat("ä", 40)}); err != nil {
		t.Fatal(err)
	}
	got := New(dir).DeviceNames()
	if len(got) != 2 || got["A"] != "Keller" || got["D"] != strings.Repeat("ä", 30) {
		t.Errorf("names: %q", got)
	}
}

func TestOtherKeysOfTheFileAreKept(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(file, []byte(`{"devices":{"X":{}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := New(dir).SetDeviceNames(map[string]string{"X": "Keller"}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(file); !strings.Contains(string(b), `"devices"`) {
		t.Errorf("lost: %s", b)
	}
}

func TestDevicesAndNamesShareTheFile(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	if err := s.SetDevices(map[string]int{"X": 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetDeviceNames(map[string]string{"X": "Keller"}); err != nil {
		t.Fatal(err)
	}
	var devices map[string]int
	again := New(dir)
	again.Devices(&devices)
	if devices["X"] != 1 || again.DeviceNames()["X"] != "Keller" {
		t.Errorf("devices %v, names %v", devices, again.DeviceNames())
	}
}

func TestABrokenFileKeepsTheDefaults(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte("{nope"), 0o600); err != nil {
		t.Fatal(err)
	}
	devices := map[string]int{"keep": 1}
	New(dir).Devices(&devices)
	if devices["keep"] != 1 || len(New(dir).DeviceNames()) != 0 {
		t.Errorf("devices %v", devices)
	}
}
