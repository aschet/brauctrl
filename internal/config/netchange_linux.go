// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package config

import "syscall"

// The netlink groups for IPv4 addresses and routes (linux/rtnetlink.h).
const (
	groupIPv4Address = 0x10
	groupIPv4Route   = 0x40
)

// changeSocket opens a netlink socket that receives the changes of the IPv4 addresses and routes.
func changeSocket() (int, error) {
	fd, err := syscall.Socket(syscall.AF_NETLINK, syscall.SOCK_RAW|syscall.SOCK_CLOEXEC, syscall.NETLINK_ROUTE)
	if err != nil {
		return 0, err
	}
	sa := &syscall.SockaddrNetlink{Family: syscall.AF_NETLINK, Groups: groupIPv4Address | groupIPv4Route}
	if err := syscall.Bind(fd, sa); err != nil {
		_ = syscall.Close(fd)
		return 0, err
	}
	return fd, nil
}
