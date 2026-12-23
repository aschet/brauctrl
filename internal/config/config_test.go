// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package config

import "testing"

func TestDefaultsWorkWithoutAnySetting(t *testing.T) {
	c := Load()
	if c.Device.Port != 80 || c.Web.Port != 8080 || !c.DNS.Enabled {
		t.Errorf("defaults: %+v", c)
	}
	if c.DataDir != "data" {
		t.Errorf("data dir %s", c.DataDir)
	}
}

func TestServerAddressFallsBackToTheFirst(t *testing.T) {
	// an address that no route of this computer uses
	lan := []LanAddress{{Name: "a", Address: "203.0.113.5"}, {Name: "b", Address: "203.0.113.6"}}
	if got := ServerAddress(lan); got.Name != "a" {
		t.Errorf("got %+v", got)
	}
	if got := ServerAddress(nil); got.Address != "" {
		t.Errorf("no interface: %+v", got)
	}
}

func TestEnvironment(t *testing.T) {
	t.Setenv("BRAUCTRL_PORT", "9100")
	t.Setenv("BRAUCTRL_DNS", "0")
	c := Load()
	if c.Web.Port != 9100 || c.DNS.Enabled {
		t.Fatalf("from environment: %+v", c)
	}
}
