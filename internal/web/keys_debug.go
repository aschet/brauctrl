// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

//go:build debugkeys

package web

import (
	"log/slog"
	"net"
	"net/http"
	"strconv"
)

// keyRoutes lets this computer press the keys of a Braumeister.
func (s *Server) keyRoutes() {
	slog.Warn("built with the tag debugkeys: this computer can press the keys of a Braumeister over HTTP")
	s.mux.HandleFunc("POST /api/debug/devices/{id}/keys/{key}", s.pressKey)
}

func (s *Server) pressKey(rw http.ResponseWriter, r *http.Request) {
	if !fromThisComputer(r) {
		http.Error(rw, "only from this computer", http.StatusForbidden)
		return
	}
	key, _ := strconv.Atoi(r.PathValue("key"))
	if err := s.Engine.PressKey(r.PathValue("id"), key); err != nil {
		http.Error(rw, err.Error(), http.StatusConflict)
		return
	}
	rw.WriteHeader(http.StatusAccepted)
}

// fromThisComputer also checks the host name: a foreign page can point a name of its own at this computer.
func fromThisComputer(r *http.Request) bool {
	remote, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || !net.ParseIP(remote).IsLoopback() {
		return false
	}
	host := r.Host
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	return host == "localhost" || net.ParseIP(host).IsLoopback()
}
