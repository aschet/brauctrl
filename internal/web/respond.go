// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package web

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"brauctrl/internal/engine"
	"brauctrl/internal/i18n"
)

// maxBody limits what a client may send.
const maxBody = 4 << 20

// httpError is a refused request.
type httpError struct {
	status int
	msg    i18n.Msg
}

// Error implements the error interface.
func (e *httpError) Error() string { return e.msg.String() }

// errorBody is the answer to a refused request.
type errorBody struct {
	Error i18n.Msg `json:"error"`
	Code  string   `json:"code,omitempty"`
}

var engineStatus = map[string]int{"no_device": http.StatusNotFound, "not_ready": http.StatusConflict, "connected": http.StatusConflict}

func writeJSON(rw http.ResponseWriter, status int, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		slog.Error("web answer", "err", err)
		b, status = []byte(`{}`), http.StatusInternalServerError
	}
	rw.Header().Set("Content-Type", "application/json; charset=utf-8")
	rw.Header().Set("Cache-Control", "no-store")
	rw.WriteHeader(status)
	_, _ = rw.Write(b)
}

func writeError(rw http.ResponseWriter, status int, msg i18n.Msg) {
	writeJSON(rw, status, errorBody{Error: msg})
}

// answer serves the result of h as JSON.
func answer(h func(*http.Request) (any, error)) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(rw, r.Body, maxBody)
		out, err := h(r)
		if err != nil {
			writeFailure(rw, err)
			return
		}
		writeJSON(rw, http.StatusOK, out)
	})
}

// writeFailure answers a request that failed.
func writeFailure(rw http.ResponseWriter, err error) {
	var refused *httpError
	var failed *engine.Error
	var invalid i18n.Msg
	var conflict *libraryConflict
	switch {
	case errors.As(err, &refused):
		writeError(rw, refused.status, refused.msg)
	case errors.As(err, &failed):
		status, known := engineStatus[failed.Code]
		if !known {
			status = http.StatusUnprocessableEntity
		}
		writeJSON(rw, status, errorBody{failed.Msg, failed.Code})
	case errors.As(err, &conflict):
		writeJSON(rw, http.StatusConflict, conflict)
	case errors.As(err, &invalid):
		writeError(rw, http.StatusBadRequest, invalid)
	default:
		slog.Error("web request failed", "err", err)
		writeError(rw, http.StatusInternalServerError, i18n.M("Internal error"))
	}
}

// readBody reads a request body whose Content-Type is one of types; an empty body needs none.
func readBody(r *http.Request, types ...string) ([]byte, error) {
	b, err := io.ReadAll(r.Body)
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		return nil, &httpError{http.StatusRequestEntityTooLarge, i18n.M("Request too large")}
	case err != nil:
		return nil, &httpError{http.StatusBadRequest, i18n.M("Invalid request")}
	case len(b) == 0:
		return b, nil
	}
	got := strings.ToLower(r.Header.Get("Content-Type"))
	for _, t := range types {
		if strings.HasPrefix(got, t) {
			return b, nil
		}
	}
	return nil, &httpError{http.StatusUnsupportedMediaType, i18n.M("Content-Type {type} expected", i18n.P{"type": strings.Join(types, ", ")})}
}

// readJSON decodes a request body into v; an empty body leaves v as it is, so that a call without parameters is a
// plain curl -X POST.
func readJSON(r *http.Request, v any) error {
	b, err := readBody(r, "application/json")
	if err != nil || len(b) == 0 {
		return err
	}
	if json.Unmarshal(b, v) != nil {
		return &httpError{http.StatusBadRequest, i18n.M("Invalid JSON")}
	}
	return nil
}
