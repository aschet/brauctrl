// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package web

import (
	"errors"
	"net/http"

	"brauctrl/internal/i18n"
	"brauctrl/internal/library"
)

// libraryConflict answers a change that is based on an old revision; it carries the stored library.
type libraryConflict struct {
	Message i18n.Msg `json:"error"`
	library.Document
}

// Error implements the error interface.
func (c *libraryConflict) Error() string { return c.Message.String() }

func (s *Server) readLibrary(*http.Request) (any, error) { return s.Library.Get(), nil }

func (s *Server) writeLibrary(r *http.Request) (any, error) {
	var in library.Document
	if err := readJSON(r, &in); err != nil {
		return nil, err
	}
	if in.Recipes == nil {
		return nil, &httpError{http.StatusBadRequest, i18n.M("The body needs a list “recipes”.")}
	}
	doc, err := s.Library.Replace(in.Revision, in.Recipes)
	if errors.Is(err, library.ErrConflict) {
		return nil, &libraryConflict{i18n.M("The library was changed elsewhere and reloaded. Repeat your change."), doc}
	}
	return doc, err
}
