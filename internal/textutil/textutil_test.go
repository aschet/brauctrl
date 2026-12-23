// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package textutil

import "testing"

func TestLatin1ToString(t *testing.T) {
	if got := Latin1ToString([]byte{'M', 0xe4, 'r', 'z', 'e', 'n'}); got != "Märzen" {
		t.Errorf("got %q", got)
	}
}

func TestTruncateCountsCharacters(t *testing.T) {
	if got := Truncate("Märzenbier", 6); got != "Märzen" {
		t.Errorf("got %q", got)
	}
	if got := Truncate("kurz", 10); got != "kurz" {
		t.Errorf("got %q", got)
	}
}

func TestStringToLatin1(t *testing.T) {
	if got := string(StringToLatin1("Märzen €")); got != "M\xe4rzen ?" {
		t.Errorf("StringToLatin1 = %q", got)
	}
}
