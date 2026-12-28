// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

//go:build !debugkeys

package engine

import "time"

// keyPress is a key press waiting for the next answer. Only a build with the tag debugkeys has one.
type keyPress struct{}

func (*keyPress) take(time.Time) string { return "" }
