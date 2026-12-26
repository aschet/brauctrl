// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package web

import (
	"encoding/csv"
	"net/http"
	"strconv"
	"time"

	"brauctrl/internal/config"
	"brauctrl/internal/engine"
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

// points returns the part of the history a request asks for; without "minutes" the last span.
func (s *Server) points(r *http.Request, span time.Duration) ([]engine.HistPoint, error) {
	if m, err := strconv.Atoi(r.URL.Query().Get("minutes")); err == nil {
		span = min(maxHistory, max(minHistory, time.Duration(m)*time.Minute))
	}
	return s.Engine.History(r.URL.Query().Get("device"), span)
}

func (s *Server) history(r *http.Request) (any, error) {
	points, err := s.points(r, defaultHistory)
	if err != nil {
		return nil, err
	}
	return map[string]any{"points": points}, nil
}

// historyCSV serves the history as a file for a spreadsheet; without "minutes" everything that is kept.
func (s *Server) historyCSV(rw http.ResponseWriter, r *http.Request) {
	points, err := s.points(r, maxHistory)
	if err != nil {
		answer(func(*http.Request) (any, error) { return nil, err }).ServeHTTP(rw, r)
		return
	}
	h := rw.Header()
	h.Set("Content-Type", "text/csv; charset=utf-8")
	h.Set("Content-Disposition", `attachment; filename="brauctrl-`+time.Now().Format("2006-01-02")+`.csv"`)
	h.Set("Cache-Control", "no-store")
	number := func(v *float64) string {
		if v == nil {
			return ""
		}
		return strconv.FormatFloat(*v, 'f', -1, 64)
	}
	out := csv.NewWriter(rw)
	_ = out.Write([]string{"time", "temperature_c", "setpoint_c", "heater"})
	for _, p := range points {
		_ = out.Write([]string{time.UnixMilli(p.T).Format("2006-01-02 15:04:05"), number(p.Temp), number(p.Target), strconv.Itoa(p.Heat)})
	}
	out.Flush()
}

// removeDevice forgets a Braumeister that is not connected, with its name and saved recipe lists.
func (s *Server) removeDevice(r *http.Request) (any, error) {
	id := r.PathValue("id")
	if err := s.Engine.Remove(id); err != nil {
		return nil, err
	}
	names := s.Settings.DeviceNames()
	if _, named := names[id]; named {
		delete(names, id)
		if _, err := s.Settings.SetDeviceNames(names); err != nil {
			return nil, err
		}
	}
	s.send("removed", map[string]string{"device": id}) // the other open pages drop it as well
	return struct{}{}, nil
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
