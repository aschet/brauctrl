// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package web

import (
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
)

const csp = "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'"

var mimeTypes = map[string]string{
	".html":        "text/html; charset=utf-8",
	".js":          "text/javascript; charset=utf-8",
	".css":         "text/css; charset=utf-8",
	".json":        "application/json; charset=utf-8",
	".svg":         "image/svg+xml",
	".webmanifest": "application/manifest+json",
}

// asset serves a file of the web interface.
func (s *Server) asset(rw http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(rw, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	rel := path.Clean("/" + r.URL.Path)
	if rel == "/" {
		rel = "/index.html"
	}
	data, err := fs.ReadFile(s.Assets, strings.TrimPrefix(rel, "/"))
	if err != nil {
		http.NotFound(rw, r)
		return
	}
	ct := mimeTypes[path.Ext(rel)]
	if ct == "" {
		if ct = mime.TypeByExtension(path.Ext(rel)); ct == "" {
			ct = "application/octet-stream"
		}
	}
	h := rw.Header()
	h.Set("Content-Type", ct)
	h.Set("Cache-Control", "no-cache")
	h.Set("Content-Security-Policy", csp)
	h.Set("X-Content-Type-Options", "nosniff")
	rw.WriteHeader(http.StatusOK)
	if r.Method == http.MethodGet {
		_, _ = rw.Write(data) //nolint:gosec // embedded static files, not user input
	}
}

// apiDescription serves the OpenAPI description of the HTTP API.
func (s *Server) apiDescription(rw http.ResponseWriter, _ *http.Request) {
	h := rw.Header()
	h.Set("Content-Type", "application/json")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Content-Type-Options", "nosniff")
	_, _ = rw.Write(s.APIDescription)
}
