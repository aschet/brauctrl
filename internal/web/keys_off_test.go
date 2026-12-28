// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

//go:build !debugkeys

package web

import (
	"net/http"
	"testing"
)

// A normal build cannot press keys.
func TestNoKeyRoute(t *testing.T) {
	w := newWebEnv(t)
	if status, _, _ := w.do("POST", "/api/debug/devices/D1/keys/4", ""); status != http.StatusNotFound {
		t.Errorf("status %d", status)
	}
}
