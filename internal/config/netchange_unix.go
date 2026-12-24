// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

//go:build !windows

package config

import (
	"context"
	"errors"
	"os"
	"syscall"
)

// Changes sends whenever the system reports a change of the network addresses or routes, until ctx ends.
func Changes(ctx context.Context) (<-chan struct{}, error) {
	fd, err := changeSocket()
	if err != nil {
		return nil, err
	}
	// non-blocking, so that closing the file ends a waiting read
	if err := syscall.SetNonblock(fd, true); err != nil {
		_ = syscall.Close(fd)
		return nil, err
	}
	f := os.NewFile(uintptr(fd), "network changes")
	context.AfterFunc(ctx, func() { _ = f.Close() })
	ch := make(chan struct{}, 1)
	go func() {
		buf := make([]byte, 8192)
		for {
			// only the arrival of a message counts; ENOBUFS says that messages were lost, so something changed
			if _, err := f.Read(buf); err != nil && !errors.Is(err, syscall.ENOBUFS) {
				return
			}
			signal(ch)
		}
	}()
	return ch, nil
}
