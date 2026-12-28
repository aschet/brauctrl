// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// Package devsrv is the server the device talks to (POST /braumeister/connect on port 80). It is deliberately forgiving about
// the quirks of the device's HTTP client and hands every message to the engine.
package devsrv

import (
	"bytes"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"brauctrl/internal/engine"
	"brauctrl/internal/protocol"
	"brauctrl/internal/textutil"
)

const (
	maxRequest = 64 * 1024
	idleTime   = 8 * time.Second
)

// Server is the minimal, deliberately forgiving HTTP/1.x server for the device side.
//
// Why not net/http? The device's WiFi module is a Redpine RS9110 driven by AT commands. It sends
// `Content-Length: ` + 5 zero-padded digits (firmware 1.1.31; a variant without the space is tolerated too),
// appends "\r\n " after the body and uses `Connection: close`. A strict parser can answer such requests with "400" and
// drop the socket; this one never does. One request per connection, then the socket is closed (like the real server).
//
// The Authorization header the device sends is a static credential for Speidel's cloud; it is ignored and never logged.
type Server struct {
	Engine *engine.Engine
	Log    func(string) // warnings
	Debug  func(string) // the communication with the Braumeister
	mu     sync.Mutex
	ln     net.Listener
}

func (s *Server) logf(format string, a ...any) {
	if s.Log != nil {
		s.Log(fmt.Sprintf(format, a...))
	}
}

// Serve accepts device connections on ln until Close is called.
func (s *Server) Serve(ln net.Listener) {
	s.mu.Lock()
	s.ln = ln
	s.mu.Unlock()
	for {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		go s.handle(c)
	}
}

// Close stops accepting connections.
func (s *Server) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ln != nil {
		_ = s.ln.Close()
	}
}

type devRequest struct {
	method, target, body, remote string
}

var headerEnd = []byte("\r\n\r\n")

func (s *Server) handle(c net.Conn) {
	defer c.Close()
	if tc, ok := c.(*net.TCPConn); ok {
		_ = tc.SetNoDelay(true)
	}
	remote := ""
	if h, _, err := net.SplitHostPort(c.RemoteAddr().String()); err == nil {
		remote = strings.TrimPrefix(h, "::ffff:")
	}
	var buf []byte
	tmp := make([]byte, 4096)
	for {
		_ = c.SetReadDeadline(time.Now().Add(idleTime))
		n, err := c.Read(tmp)
		if n > 0 {
			buf = append(buf, tmp[:n]...)
			if len(buf) > maxRequest*2 || len(buf) > maxRequest && !bytes.Contains(buf, headerEnd) {
				s.debugf("device=- dir=recv type=incomplete ip=%s bytes=%d error=%q", remote, len(buf), "request too long")
				return
			}
			if req, complete := parseRequest(buf); complete {
				req.remote = remote
				s.respond(c, req)
				return
			}
		}
		if err != nil {
			if len(buf) > 0 {
				s.debugf("device=- dir=recv type=incomplete ip=%s bytes=%d error=%q", remote, len(buf), err)
			}
			return
		}
	}
}

// parseRequest reads the request at the start of buf; complete is false while bytes of it are missing.
func parseRequest(buf []byte) (req devRequest, complete bool) {
	head, body, found := bytes.Cut(buf, headerEnd)
	if !found {
		return req, false
	}
	lines := strings.Split(textutil.Latin1ToString(head), "\r\n")
	var rest string
	req.method, rest, _ = strings.Cut(lines[0], " ")
	req.target, _, _ = strings.Cut(rest, " ")
	length := 0 // a missing or malformed length: no body
	for _, l := range lines[1:] {
		if name, value, ok := strings.Cut(l, ":"); ok && strings.EqualFold(strings.TrimSpace(name), "content-length") {
			n, err := strconv.Atoi(strings.TrimSpace(value))
			if err != nil || n < 0 {
				n = 0
			}
			length = n
		}
	}
	if len(body) < length {
		return req, false
	}
	req.body = textutil.Latin1ToString(body[:length])
	return req, true
}

func (s *Server) build(status int, text, body string) []byte {
	payload := textutil.StringToLatin1(body) // the device stores the bytes of a recipe name as they arrive
	var out bytes.Buffer
	fmt.Fprintf(&out, "HTTP/1.1 %d %s\r\nContent-Type: text/plain; charset=ISO-8859-1\r\nConnection: close\r\n", status, text)
	if len(payload) == 0 {
		out.WriteString("Content-Length: 0\r\n\r\n")
	} else {
		out.WriteString("Transfer-Encoding: chunked\r\n\r\n")
		fmt.Fprintf(&out, "%x\r\n", len(payload))
		out.Write(payload)
		out.WriteString("\r\n0\r\n\r\n")
	}
	return out.Bytes()
}

// respond answers one complete request.
func (s *Server) respond(c net.Conn, req devRequest) {
	_ = c.SetWriteDeadline(time.Now().Add(idleTime))
	_, _ = c.Write(s.answer(req))
}

// firmwareReply answers the firmware check. The device expects the name of the newest firmware file and offers an
// update only if that version is newer than its own, so the lowest version fits every device. It has to be a file name:
// a device (V1.1.31) that was given "no update" or an empty body repeated the request every 33 s and never went on to
// its status messages.
const firmwareReply = "BrewControl_V0.0.0.hex\r\n"

// answer is what this server replies to req.
func (s *Server) answer(req devRequest) (out []byte) {
	path := req.target
	if i := strings.Index(path, "?"); i >= 0 {
		path = path[:i]
	}
	defer func() {
		if r := recover(); r != nil {
			s.logf("error: %v", r)
			out = s.build(200, "OK", protocol.BuildAnswerBody(""))
		}
	}()
	if req.method == "POST" && path == "/braumeister/connect" {
		msg := protocol.ParseDeviceMessage(req.body)
		if msg == nil {
			s.logf("invalid message from %s: %s", req.remote, textutil.Truncate(req.body, 80))
			return s.build(200, "OK", protocol.BuildAnswerBody(""))
		}
		s.traceMessage(req.remote, msg)
		cmd, words := s.Engine.HandleMessage(msg), protocol.AnswerWords(msg)
		s.traceReply(msg.DeviceID, cmd, words)
		return s.build(200, "OK", protocol.BuildAnswerBody(cmd, words...))
	}
	switch {
	case req.method == "GET" && path == "/version.txt":
		s.debugf("device=- dir=recv type=http ip=%s request=%q status=200 reply=%q", req.remote, "GET "+path, strings.TrimSpace(firmwareReply))
		return s.build(200, "OK", firmwareReply)
	default:
		s.debugf("device=- dir=recv type=http ip=%s request=%q status=404", req.remote, textutil.Truncate(req.method+" "+path, 80))
		return s.build(404, "Not Found", "Not found\r\n")
	}
}
