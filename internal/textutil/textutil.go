// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// Package textutil provides small string helpers used by several packages.
package textutil

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// Latin1ToString interprets b as ISO-8859-1 (every byte is the code point of the same number).
func Latin1ToString(b []byte) string {
	r := make([]rune, len(b))
	for i, c := range b {
		r[i] = rune(c)
	}
	return string(r)
}

// StringToLatin1 encodes s as ISO-8859-1; a character outside of it becomes "?".
func StringToLatin1(s string) []byte {
	b := make([]byte, 0, len(s))
	for _, r := range s {
		if r > 0xff {
			r = '?'
		}
		b = append(b, byte(r))
	}
	return b
}

// Truncate shortens s to at most n characters (not bytes).
func Truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// LogValue is v as the value of a key=value pair of a log line, quoted if it would not stay one value.
func LogValue(v string) string {
	if v == "" || strings.ContainsFunc(v, func(r rune) bool { return r <= ' ' || r == '=' || r == '"' }) {
		return strconv.Quote(v)
	}
	return v
}
