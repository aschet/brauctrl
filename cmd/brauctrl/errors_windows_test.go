// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package main

import (
	"net"
	"os"
	"syscall"
	"testing"
)

func TestSocketErrorsOfWindowsAreRecognized(t *testing.T) {
	bind := func(number syscall.Errno) error {
		return &net.OpError{Op: "listen", Net: "tcp", Err: os.NewSyscallError("bind", number)}
	}
	if !denied(bind(10013)) || inUse(bind(10013)) {
		t.Error("10013 is a lack of permission")
	}
	if !inUse(bind(10048)) || denied(bind(10048)) {
		t.Error("10048 is a port in use")
	}
}
