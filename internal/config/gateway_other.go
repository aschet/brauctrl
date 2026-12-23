// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

//go:build !windows

package config

import "os"

// Gateway is the address of the default router behind the network interface, "" if it cannot be determined. It is read
// from the routing table of Linux; other systems give "".
func Gateway(iface string) string {
	table, err := os.ReadFile("/proc/net/route")
	if err != nil {
		return ""
	}
	return parseGateway(string(table), iface)
}
