// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package i18n

import (
	"encoding/json"
	"testing"
)

func TestMessagesAreWrittenInEnglish(t *testing.T) {
	nested := M("Failed: {list}", P{"list": []Msg{M("Step {n}", P{"n": 1}), M("Step {n}", P{"n": 2})}})
	if got, want := nested.String(), "Failed: Step 1; Step 2"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
}

func TestSentencesAreJoinedWithoutSemicolon(t *testing.T) {
	if got := Join([]Msg{M("A."), M("B."), M("c"), M("d")}); got != "A. B. c; d" {
		t.Errorf("got %q", got)
	}
}

func TestMessagesKeepTheirKeyInJSON(t *testing.T) {
	b, err := json.Marshal(struct {
		A Msg `json:"a"`
		B Msg `json:"b,omitzero"`
	}{A: M("Step {n}", P{"n": 3})})
	if err != nil {
		t.Fatal(err)
	}
	if got := string(b); got != `{"a":{"text":"Step {n}","params":{"n":3}}}` {
		t.Errorf("got %s", got)
	}
}
