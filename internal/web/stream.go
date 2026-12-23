// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package web

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"brauctrl/internal/engine"
)

// The event stream (server-sent events) tells the open pages what changes.

// pingEvery keeps proxies from closing idle streams.
const pingEvery = 20 * time.Second

func (s *Server) subscribe() {
	s.Engine.Listen(engine.Listeners{
		Status:  func(snap engine.Snapshot) { s.send("status", snap) },
		Event:   func(ev engine.Event, _ int) { s.send("event", ev) },
		Job:     func(job engine.JobInfo) { s.send("job", job) },
		Recipes: func() { s.send("recipes", struct{}{}) },
	})
}

// frame is one event of the stream.
func frame(event string, data any) []byte {
	b, err := json.Marshal(data)
	if err != nil {
		slog.Error("web event", "event", event, "err", err)
		return nil
	}
	return fmt.Appendf(nil, "event: %s\ndata: %s\n\n", event, b)
}

func (s *Server) send(event string, data any) { s.broadcast(frame(event, data)) }

func (s *Server) broadcast(msg []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for ch := range s.streams {
		select {
		case ch <- msg:
		default: // slow client: drop it, the browser reconnects
			delete(s.streams, ch)
			close(ch)
		}
	}
}

func (s *Server) keepAlive() {
	t := time.NewTicker(pingEvery)
	defer t.Stop()
	for {
		select {
		case <-t.C:
			s.broadcast([]byte(": ping\n\n"))
		case <-s.done:
			return
		}
	}
}

func (s *Server) open() chan []byte {
	ch := make(chan []byte, 64)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.streams[ch] = struct{}{}
	return ch
}

func (s *Server) drop(ch chan []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, open := s.streams[ch]; open {
		delete(s.streams, ch)
		close(ch)
	}
}

func (s *Server) stream(rw http.ResponseWriter, r *http.Request) {
	out := http.NewResponseController(rw)
	h := rw.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no")
	write := func(b []byte) bool {
		if _, err := rw.Write(b); err != nil {
			return false
		}
		return out.Flush() == nil
	}
	first := []byte("retry: 3000\n\n")
	devices, _ := s.Engine.State()
	for _, d := range devices {
		first = append(first, frame("status", d)...)
	}
	ch := s.open()
	defer s.drop(ch)
	for ok := write(first); ok; {
		select {
		case msg, open := <-ch:
			ok = open && write(msg)
		case <-r.Context().Done():
			return
		}
	}
}
