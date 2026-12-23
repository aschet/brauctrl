// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package main

import (
	"errors"
	"os"
	"syscall"
)

// Windows reports the errors of sockets with numbers of their own, which package syscall does not match with
// EADDRINUSE and os.ErrPermission.
const (
	wsaeAccess    = syscall.Errno(10013)
	wsaeAddrInUse = syscall.Errno(10048)
)

// inUse reports whether a port could not be opened because another program has it.
func inUse(err error) bool { return errors.Is(err, wsaeAddrInUse) }

// denied reports whether a port could not be opened for lack of permission.
func denied(err error) bool { return errors.Is(err, wsaeAccess) || errors.Is(err, os.ErrPermission) }
