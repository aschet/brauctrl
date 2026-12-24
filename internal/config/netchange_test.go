// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package config

import (
	"context"
	"testing"
)

func TestChangesCanBeWatched(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ch, err := Changes(ctx)
	if err != nil || ch == nil {
		t.Fatal(ch, err)
	}
}
