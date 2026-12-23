// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package main

import (
	"os"
	"path/filepath"
)

const maxLogFile = 10 << 20 // bytes; the file before is kept as <name>.old

// logFile is a log in a file that does not grow without end.
type logFile struct {
	path        string
	limit, size int64
	f           *os.File
}

func openLogFile(path string, limit int64) (*logFile, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	l := &logFile{path: path, limit: limit}
	if err := l.open(); err != nil {
		return nil, err
	}
	return l, nil
}

func (l *logFile) open() error {
	f, err := os.OpenFile(l.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return err
	}
	l.f, l.size = f, info.Size()
	return nil
}

// Write is not safe for concurrent use; log.Logger writes one line at a time.
func (l *logFile) Write(p []byte) (int, error) {
	if l.size+int64(len(p)) > l.limit && l.size > 0 {
		if err := l.f.Close(); err != nil {
			return 0, err
		}
		if err := os.Rename(l.path, l.path+".old"); err != nil {
			return 0, err
		}
		if err := l.open(); err != nil {
			return 0, err
		}
	}
	n, err := l.f.Write(p)
	l.size += int64(n)
	return n, err
}

func (l *logFile) Close() error { return l.f.Close() }
