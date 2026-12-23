// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package config

import "testing"

func TestGatewayOfTheRoutingTable(t *testing.T) {
	const table = "Iface\tDestination\tGateway\tFlags\tRefCnt\tUse\tMetric\tMask\tMTU\tWindow\tIRTT\n" +
		"wlan0\t00000000\t0102A8C0\t0003\t0\t0\t600\t00000000\t0\t0\t0\n" +
		"eno1\t00000000\tFE00A8C0\t0003\t0\t0\t200\t00000000\t0\t0\t0\n" +
		"eno1\t00000000\t0100A8C0\t0003\t0\t0\t100\t00000000\t0\t0\t0\n" +
		"eno1\t0000A8C0\t00000000\t0001\t0\t0\t100\t00FFFFFF\t0\t0\t0\n"
	for iface, want := range map[string]string{"eno1": "192.168.0.1", "wlan0": "192.168.2.1", "docker0": "", "": ""} {
		if got := parseGateway(table, iface); got != want {
			t.Errorf("%q: %q, want %q", iface, got, want)
		}
	}
}
