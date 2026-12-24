// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

//go:build !linux && !windows

package config

import "syscall"

// changeSocket opens a routing socket, which receives the changes of the addresses and routes on macOS and BSD.
func changeSocket() (int, error) {
	fd, err := syscall.Socket(syscall.AF_ROUTE, syscall.SOCK_RAW, syscall.AF_UNSPEC)
	if err == nil {
		syscall.CloseOnExec(fd)
	}
	return fd, err
}
