// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// Package settings owns settings.json in the data directory: the names the user gave the devices and what the engine
// knows about them.
package settings

import (
	"encoding/json"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"brauctrl/internal/store"
)

// maxDeviceName is the longest name of a device, in characters.
const maxDeviceName = 30

// the top-level keys of the file
const (
	namesKey   = "deviceNames"
	devicesKey = "devices"
)

// Store is the one place that reads and writes settings.json; its keys are kept apart from each other.
type Store struct {
	mu    sync.RWMutex
	path  string
	names map[string]string // by device ID
}

// New loads the settings from dataDir.
func New(dataDir string) *Store {
	s := &Store{path: filepath.Join(dataDir, "settings.json")}
	var names map[string]string
	s.get(namesKey, &names)
	s.names = clean(names)
	return s
}

// clean keeps the non-empty names, trimmed and shortened.
func clean(in map[string]string) map[string]string {
	out := map[string]string{}
	for id, name := range in {
		if r := []rune(strings.TrimSpace(name)); len(r) > 0 {
			out[id] = string(r[:min(len(r), maxDeviceName)])
		}
	}
	return out
}

// DeviceNames returns the names of the devices.
func (s *Store) DeviceNames() map[string]string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return maps.Clone(s.names)
}

// SetDeviceNames replaces and stores the names of the devices; it returns them as stored.
func (s *Store) SetDeviceNames(names map[string]string) (map[string]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := clean(names)
	if err := s.set(namesKey, next); err != nil {
		return nil, err
	}
	s.names = next
	return maps.Clone(next), nil
}

// Devices decodes what SetDevices has stored into v; without it v stays untouched.
func (s *Store) Devices(v any) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	s.get(devicesKey, v)
}

// SetDevices stores what is known about the devices.
func (s *Store) SetDevices(v any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.set(devicesKey, v)
}

// document returns the top-level keys of the file; a missing or unreadable file has none.
func (s *Store) document() map[string]json.RawMessage {
	doc := map[string]json.RawMessage{}
	b, err := os.ReadFile(s.path)
	if err == nil {
		err = json.Unmarshal(b, &doc)
	}
	if err != nil && !os.IsNotExist(err) {
		slog.Warn("settings unreadable, using defaults", "path", s.path, "err", err)
		return map[string]json.RawMessage{}
	}
	return doc
}

// get decodes one key into v; a missing key leaves v untouched.
func (s *Store) get(key string, v any) {
	raw, ok := s.document()[key]
	if !ok {
		return
	}
	if err := json.Unmarshal(raw, v); err != nil {
		slog.Warn("settings unreadable, using defaults", "path", s.path, "key", key, "err", err)
	}
}

// set writes one key into the file and keeps all others.
func (s *Store) set(key string, value any) error {
	b, err := json.Marshal(value)
	if err != nil {
		return err
	}
	doc := s.document()
	doc[key] = b
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return store.WriteFile(s.path, out)
}
