// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package web

import (
	"net/http"
	"slices"

	"brauctrl/internal/beerxml"
	"brauctrl/internal/i18n"
	"brauctrl/internal/protocol"
)

func validateRecipe(r *http.Request) (any, error) {
	var recipe *protocol.RecipeIn
	if err := readJSON(r, &recipe); err != nil {
		return nil, err
	}
	return protocol.ValidateRecipe(recipe), nil
}

// converted is one recipe of a document with the findings of the conversion and of the check against the limits of
// the device.
type converted struct {
	Name     string             `json:"name"`
	Recipe   *protocol.RecipeIn `json:"recipe"`
	Errors   []i18n.Msg         `json:"errors"`
	Warnings []i18n.Msg         `json:"warnings"`
}

// convertRecipes turns a BeerXML document into recipes of the device. Nothing is stored.
func convertRecipes(r *http.Request) (any, error) {
	doc, err := readBody(r, "application/xml", "text/xml")
	if err != nil {
		return nil, err
	}
	found, err := beerxml.Parse(doc)
	if err != nil {
		return nil, err
	}
	out := make([]converted, 0, len(found))
	for _, f := range found {
		c := converted{Name: f.Recipe.Name, Recipe: f.Recipe, Errors: append([]i18n.Msg{}, f.Errors...), Warnings: append([]i18n.Msg{}, f.Warnings...)}
		if len(c.Errors) == 0 {
			v := protocol.ValidateRecipe(f.Recipe)
			c.Errors = v.Errors
			for _, w := range v.Warnings {
				if !slices.ContainsFunc(c.Warnings, func(x i18n.Msg) bool { return x.String() == w.String() }) {
					c.Warnings = append(c.Warnings, w)
				}
			}
		}
		out = append(out, c)
	}
	return map[string]any{"recipes": out}, nil
}

// writeRecipes replaces the whole list on a device; the old list is kept. The answer is the job, whose progress
// follows on the event stream.
func (s *Server) writeRecipes(r *http.Request) (any, error) {
	var in struct {
		Recipes []*protocol.RecipeIn `json:"recipes"`
	}
	if err := readJSON(r, &in); err != nil {
		return nil, err
	}
	if in.Recipes == nil {
		return nil, &httpError{http.StatusBadRequest, i18n.M("The body needs a list “recipes”.")}
	}
	return s.Engine.StartUpload(r.PathValue("id"), in.Recipes)
}
