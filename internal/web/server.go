// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// Package web serves the web interface: its files, the data of the devices below /api/ and the recipe library below
// /ui/. Messages are sent with their English text as key (i18n.Msg); the interface translates them.
package web

import (
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"brauctrl/internal/engine"
	"brauctrl/internal/i18n"
	"brauctrl/internal/library"
	"brauctrl/internal/settings"
)

// Options are the parts the server is built from.
type Options struct {
	Engine   *engine.Engine
	Settings *settings.Store
	// Library stores the recipe library of the web interface.
	Library *library.Store
	// Assets are the files of the web interface.
	Assets fs.FS
	// Version is shown in the web interface.
	Version string
	// DNS is set when the built-in DNS server is switched on.
	DNS bool
}

// Server is the handler of the web interface.
type Server struct {
	Options
	mux *http.ServeMux

	mu      sync.Mutex
	streams map[chan []byte]struct{}
	done    chan struct{}
	closing sync.Once

	dnsFailed atomic.Bool // the DNS server is switched on but could not be started
}

// New builds the server and subscribes it to the engine.
func New(o Options) *Server {
	s := &Server{Options: o, mux: http.NewServeMux(), streams: map[chan []byte]struct{}{}, done: make(chan struct{})}

	s.mux.Handle("GET /api/state", answer(s.state))
	s.mux.HandleFunc("GET /api/stream", s.stream)
	s.mux.Handle("GET /api/history", answer(s.history))
	s.mux.HandleFunc("GET /api/history.csv", s.historyCSV)
	s.mux.Handle("DELETE /api/events", answer(s.clearEvents))
	s.mux.Handle("GET /api/setup", answer(s.setup))
	s.mux.Handle("PUT /api/settings", answer(s.setSettings))
	s.mux.Handle("POST /api/recipes/validate", answer(validateRecipe))
	s.mux.Handle("POST /api/recipes/convert", answer(convertRecipes))
	s.mux.Handle("PUT /api/devices/{id}/recipes", answer(s.writeRecipes))
	s.mux.Handle("DELETE /api/devices/{id}", answer(s.removeDevice))
	s.mux.Handle("/api/", answer(func(*http.Request) (any, error) {
		return nil, &httpError{http.StatusNotFound, i18n.M("Unknown endpoint")}
	}))
	s.mux.Handle("GET /ui/version", answer(func(*http.Request) (any, error) { return map[string]string{"version": o.Version}, nil }))
	s.mux.Handle("GET /ui/library", answer(s.readLibrary))
	s.mux.Handle("PUT /ui/library", answer(s.writeLibrary))
	s.mux.HandleFunc("/", s.asset)

	s.subscribe()
	go s.keepAlive()
	return s
}

// Close ends the event streams, which never end by themselves. It may be called more than once.
func (s *Server) Close() {
	s.closing.Do(func() {
		close(s.done)
		s.mu.Lock()
		defer s.mu.Unlock()
		for ch := range s.streams {
			delete(s.streams, ch)
			close(ch)
		}
	})
}

// DNSFailed records whether the DNS server could not be started: the setup information then names the router instead.
func (s *Server) DNSFailed(failed bool) { s.dnsFailed.Store(failed) }

// ServeHTTP guards the data against foreign web pages and passes the request on.
func (s *Server) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/ui/") {
		if !hostAllowed(r.Host) {
			writeError(rw, http.StatusMisdirectedRequest, i18n.M("Misdirected host"))
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && !sameOrigin(r) {
			writeError(rw, http.StatusForbidden, i18n.M("Foreign origin"))
			return
		}
	}
	s.mux.ServeHTTP(rw, r)
}

var homeZones = []string{".local", ".lan", ".home", ".home.arpa", ".internal", ".fritz.box"}

// hostAllowed reports whether the Host header names this computer in the home network: an address, a name without
// dots or a name of a local zone. A foreign page that resolves its own name to this computer is refused that way.
func hostAllowed(host string) bool {
	host = strings.ToLower(host)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if host == "" {
		return false
	}
	return net.ParseIP(host) != nil || !strings.Contains(host, ".") ||
		slices.ContainsFunc(homeZones, func(zone string) bool { return strings.HasSuffix(host, zone) })
}

// sameOrigin reports whether a request comes from a page of this server (or from no page at all).
func sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	return err == nil && u.Host == r.Host
}
