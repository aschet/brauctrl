// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

//go:build !windows

package main

import (
	"errors"
	"os"
	"syscall"
)

// inUse reports whether a port could not be opened because another program has it.
func inUse(err error) bool { return errors.Is(err, syscall.EADDRINUSE) }

// denied reports whether a port could not be opened for lack of permission.
func denied(err error) bool { return errors.Is(err, os.ErrPermission) }
