// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// Package i18n describes and translates the program's texts. English is the original and the key.
//
//	i18n.M("Recipe “{name}”", i18n.P{"name": name})   // a message for the web interface
//	i18n.N("Text")                                    // marks a text that is made a message later
//
// The web interface translates the messages in the language of its browser with the files web/locales/<code>.json,
// which map English text to the translation. The program itself writes its output and its log in English.
package i18n

import (
	"fmt"
	"regexp"
	"strings"
)

// P contains the values for the placeholders {name} of a text. A value may itself be a message or a list of messages.
type P map[string]any

// Msg is a message for the user.
type Msg struct {
	Text   string `json:"text"`
	Params P      `json:"params,omitempty"`
}

// M makes a message of an English text and the values of its placeholders.
func M(text string, params ...P) Msg {
	m := Msg{Text: text}
	if len(params) > 0 {
		m.Params = params[0]
	}
	return m
}

// IsZero reports whether there is no message; such a field is left out of the JSON form (omitzero).
func (m Msg) IsZero() bool { return m.Text == "" }

var placeholder = regexp.MustCompile(`\{(\w+)\}`)

// String returns the message in English with its placeholders filled in.
func (m Msg) String() string {
	return placeholder.ReplaceAllStringFunc(m.Text, func(ph string) string {
		switch v := m.Params[ph[1:len(ph)-1]].(type) {
		case nil:
			return ph
		case []Msg:
			return Join(v)
		default:
			return fmt.Sprint(v)
		}
	})
}

// Error makes a message usable as an error.
func (m Msg) Error() string { return m.String() }

// Join writes a list of messages as one text: sentences follow each other, other items are separated by semicolons.
func Join(list []Msg) string {
	var b strings.Builder
	for i, m := range list {
		if i > 0 {
			if !strings.HasSuffix(b.String(), ".") {
				b.WriteByte(';')
			}
			b.WriteByte(' ')
		}
		b.WriteString(m.String())
	}
	return b.String()
}

// N only marks a text for extraction.
func N(text string) string { return text }
