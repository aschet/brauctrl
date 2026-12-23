// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// Package store persists small JSON files and JSON-lines logs.
package store

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
)

// WriteFile replaces path with data in one step; its directory is created if needed. Files are readable by the owner
// only.
func WriteFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	tmp := fmt.Sprintf("%s.%d.tmp", path, os.Getpid())
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// JSONFile is a JSON file that several parts of the program share, each with its own top-level keys.
type JSONFile struct{ Path string }

// Read decodes the file into v; a missing or unreadable file leaves v untouched and returns false.
func (f JSONFile) Read(v any) bool {
	b, err := os.ReadFile(f.Path)
	if err != nil {
		if !os.IsNotExist(err) {
			slog.Warn("store: file unreadable, using defaults", "path", f.Path, "err", err)
		}
		return false
	}
	if err := json.Unmarshal(b, v); err != nil {
		slog.Warn("store: file unreadable, using defaults", "path", f.Path, "err", err)
		return false
	}
	return true
}

// setMu keeps two writers of one file from losing each other's keys.
var setMu sync.Mutex

// Set writes one top-level key into the file and keeps all others.
func (f JSONFile) Set(key string, value any) error {
	setMu.Lock()
	defer setMu.Unlock()
	doc := map[string]json.RawMessage{}
	f.Read(&doc)
	b, err := json.Marshal(value)
	if err != nil {
		return err
	}
	doc[key] = b
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return WriteFile(f.Path, out)
}

// AppendLine appends v as one JSON line to file.
func AppendLine(file string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	fh, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer fh.Close()
	_, err = fh.Write(append(b, '\n'))
	return err
}
