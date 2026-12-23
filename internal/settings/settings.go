// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// Package settings stores the user's settings in settings.json.
package settings

import (
	"maps"
	"path/filepath"
	"strings"
	"sync"

	"brauctrl/internal/store"
)

// maxDeviceName is the longest name of a device, in characters.
const maxDeviceName = 30

const namesKey = "deviceNames"

// Store contains the settings: the names the user gave the devices, by device ID.
type Store struct {
	mu    sync.RWMutex
	file  store.JSONFile
	names map[string]string
}

// New loads the settings from dataDir.
func New(dataDir string) *Store {
	s := &Store{file: store.JSONFile{Path: filepath.Join(dataDir, "settings.json")}}
	var saved struct {
		Names map[string]string `json:"deviceNames"`
	}
	s.file.Read(&saved)
	s.names = clean(saved.Names)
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
	if err := s.file.Set(namesKey, next); err != nil {
		return nil, err
	}
	s.names = next
	return maps.Clone(next), nil
}
