// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

//go:build debugkeys

package web

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"brauctrl/internal/protocol"
)

func TestKeyRoute(t *testing.T) {
	w := newWebEnv(t)
	msg := &protocol.DeviceMessage{Type: "bm_stat", DeviceID: "D1",
		Payload: "0X14:25XCX101X300X34.0X3600X1X3X0X0X0X0XEMSRXphX000X0X0X0"}
	w.Engine.HandleMessage(msg)
	const path = "/api/debug/devices/D1/keys/4"

	for _, headers := range [][]string{{"Origin", "http://example.com"}, {"Host", "example.com"}} {
		if status, _, _ := w.do("POST", path, "", headers...); status != http.StatusForbidden {
			t.Errorf("%v: status %d", headers, status)
		}
	}
	other := httptest.NewRequest(http.MethodPost, "http://localhost"+path, nil)
	other.RemoteAddr = "192.168.0.5:40000"
	rec := httptest.NewRecorder()
	w.web.ServeHTTP(rec, other)
	if rec.Code != http.StatusForbidden {
		t.Errorf("from another computer: status %d", rec.Code)
	}
	if got := w.Engine.HandleMessage(msg); got != "" {
		t.Fatalf("a refused request pressed a key: %q", got)
	}

	if status, _, body := w.do("POST", path, ""); status != http.StatusAccepted {
		t.Fatalf("status %d: %s", status, body)
	}
	if got := w.Engine.HandleMessage(msg); got != "$k=4" {
		t.Errorf("answer %q", got)
	}
}
