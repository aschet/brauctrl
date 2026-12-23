// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// Package library stores the recipe library of the web interface in a file.
//
// The library is one document: a list of recipes and a revision number that counts the changes. A client replaces
// the document and names the revision it has read; when another client has saved in between, the revision differs
// and the change is refused, so no client overwrites changes it has not seen.
package library

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"brauctrl/internal/i18n"
	"brauctrl/internal/store"
)

const (
	// MaxRecipes is the largest number of recipes in a library.
	MaxRecipes = 2000
	// MaxBytes is the largest size of the stored list of recipes.
	MaxBytes = 2 << 20
)

// ErrConflict means that the stored library has a different revision than the one the client has read.
var ErrConflict = errors.New("the library was changed in the meantime")

// Document is the library as it is stored and exchanged.
type Document struct {
	Revision int               `json:"revision"`
	Recipes  []json.RawMessage `json:"recipes"`
}

// Store is the library file.
type Store struct {
	mu   sync.Mutex
	path string
	doc  Document
}

// Open reads the library in dir (it is empty when the file does not exist yet).
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, err
	}
	s := &Store{path: filepath.Join(dir, "library.json"), doc: Document{Recipes: []json.RawMessage{}}}
	b, err := os.ReadFile(s.path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return s, nil
	case err != nil:
		return nil, err
	}
	if err := json.Unmarshal(b, &s.doc); err != nil {
		return nil, fmt.Errorf("%s: %w", s.path, err)
	}
	if s.doc.Recipes == nil {
		s.doc.Recipes = []json.RawMessage{}
	}
	return s, nil
}

// Get returns the library.
func (s *Store) Get() Document {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.doc
}

// Replace stores recipes as the new library if revision is the stored one. It returns the new document, or the
// stored document and ErrConflict.
func (s *Store) Replace(revision int, recipes []json.RawMessage) (Document, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if revision != s.doc.Revision {
		return s.doc, ErrConflict
	}
	if err := check(recipes); err != nil {
		return s.doc, err
	}
	next := Document{Revision: s.doc.Revision + 1, Recipes: recipes}
	b, err := json.Marshal(next)
	if err != nil {
		return s.doc, err
	}
	if err := store.WriteFile(s.path, b); err != nil {
		return s.doc, err
	}
	s.doc = next
	return next, nil
}

// check accepts a list of objects with an id and a limited size. What it refuses is returned as an i18n.Msg.
func check(recipes []json.RawMessage) error {
	if len(recipes) > MaxRecipes {
		return i18n.M("The library takes at most {max} recipes.", i18n.P{"max": MaxRecipes})
	}
	size := 0
	for _, r := range recipes {
		size += len(r)
		var rec struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(r, &rec) != nil || rec.ID == "" {
			return i18n.M("Every recipe must be an object with an id.")
		}
	}
	if size > MaxBytes {
		return i18n.M("The library is too large.")
	}
	return nil
}
