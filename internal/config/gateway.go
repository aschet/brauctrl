// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package config

import (
	"encoding/hex"
	"net"
	"strconv"
	"strings"
)

// parseGateway picks the default route with the lowest metric out of /proc/net/route.
func parseGateway(table, iface string) string {
	const rtfGateway = 0x2
	best, bestMetric := "", 0
	for _, line := range strings.Split(table, "\n") {
		// Iface Destination Gateway Flags RefCnt Use Metric Mask …
		f := strings.Fields(line)
		if len(f) < 8 || f[0] != iface || f[1] != "00000000" || f[7] != "00000000" {
			continue
		}
		addr, errAddr := hex.DecodeString(f[2])
		flags, errFlags := strconv.ParseUint(f[3], 16, 32)
		metric, errMetric := strconv.Atoi(f[6])
		if errAddr != nil || len(addr) != net.IPv4len || errFlags != nil || errMetric != nil || flags&rtfGateway == 0 {
			continue
		}
		if best == "" || metric < bestMetric { // the hexadecimal number has the first byte of the address last
			best, bestMetric = net.IPv4(addr[3], addr[2], addr[1], addr[0]).String(), metric
		}
	}
	return best
}
