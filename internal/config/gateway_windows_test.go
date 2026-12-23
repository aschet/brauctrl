// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package config

import (
	"net"
	"testing"
)

func TestGatewayOfTheAdapters(t *testing.T) {
	for _, iface := range []string{"", "no such adapter"} {
		if got := Gateway(iface); got != "" {
			t.Errorf("%q: %q, want none", iface, got)
		}
	}
	// whether an adapter has a router depends on the computer; what is returned has to be an address
	for _, l := range LanAddresses() {
		got := Gateway(l.Name)
		t.Logf("%s: %q", l.Name, got)
		if got != "" && net.ParseIP(got).To4() == nil {
			t.Errorf("%s: %q is no IPv4 address", l.Name, got)
		}
	}
}
