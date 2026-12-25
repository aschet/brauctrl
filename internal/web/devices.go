// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package web

import (
	"net/http"
	"strconv"
	"time"

	"brauctrl/internal/config"
	"brauctrl/internal/i18n"
)

func (s *Server) state(*http.Request) (any, error) {
	devices, events := s.Engine.State()
	return map[string]any{"devices": devices, "events": events, "deviceNames": s.Settings.DeviceNames()}, nil
}

// The history covers a few hours; more than a day is not kept.
const (
	defaultHistory = 3 * time.Hour
	minHistory     = 5 * time.Minute
	maxHistory     = 24 * time.Hour
)

func (s *Server) history(r *http.Request) (any, error) {
	span := defaultHistory
	if m, err := strconv.Atoi(r.URL.Query().Get("minutes")); err == nil {
		span = min(maxHistory, max(minHistory, time.Duration(m)*time.Minute))
	}
	points, err := s.Engine.History(r.URL.Query().Get("device"), span)
	if err != nil {
		return nil, err
	}
	return map[string]any{"points": points}, nil
}

func (s *Server) clearEvents(r *http.Request) (any, error) {
	device := r.URL.Query().Get("device")
	s.Engine.ClearEvents(device)
	s.send("cleared", map[string]string{"device": device}) // the other open pages empty their list as well
	return struct{}{}, nil
}

// setup tells what has to be entered so that a Braumeister reaches this server.
func (s *Server) setup(*http.Request) (any, error) {
	own := config.ServerAddress(config.LanAddresses())
	failed := s.dnsFailed.Load()
	return map[string]any{"address": own.Address, "netmask": own.Netmask, "gateway": config.Gateway(own.Name),
		"hosts": config.SpeidelHosts[:2], "dns": s.DNS && !failed, "dnsFailed": failed}, nil
}

func (s *Server) setSettings(r *http.Request) (any, error) {
	var in struct {
		DeviceNames map[string]string `json:"deviceNames"`
	}
	if err := readJSON(r, &in); err != nil {
		return nil, err
	}
	// a body without the names would remove all of them
	if in.DeviceNames == nil {
		return nil, &httpError{http.StatusBadRequest, i18n.M("The body needs an object “deviceNames”.")}
	}
	names, err := s.Settings.SetDeviceNames(in.DeviceNames)
	if err != nil {
		return nil, err
	}
	return map[string]any{"deviceNames": names}, nil
}
