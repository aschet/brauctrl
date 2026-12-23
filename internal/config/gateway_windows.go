// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package config

import (
	"bytes"
	"errors"
	"net"
	"syscall"
	"unsafe"
)

// Gateway is the address of the default router behind the network interface, "" if it cannot be determined. Windows
// lists it with the adapters.
func Gateway(iface string) string {
	ifc, err := net.InterfaceByName(iface)
	if err != nil {
		return ""
	}
	size := uint32(16 << 10)
	for range 3 { // the list can grow between two calls
		buf := make([]byte, size)
		first := (*syscall.IpAdapterInfo)(unsafe.Pointer(&buf[0])) //nolint:gosec // the documented way to pass the buffer
		err := syscall.GetAdaptersInfo(first, &size)
		if errors.Is(err, syscall.ERROR_BUFFER_OVERFLOW) {
			continue // size now holds what is needed
		}
		if err != nil {
			return ""
		}
		for a := first; a != nil; a = a.Next {
			if int(a.Index) != ifc.Index {
				continue
			}
			text, _, _ := bytes.Cut(a.GatewayList.IpAddress.String[:], []byte{0})
			if ip := net.ParseIP(string(text)).To4(); ip != nil && !ip.IsUnspecified() {
				return ip.String()
			}
		}
		break
	}
	return ""
}
