// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// Package brauctrl embeds the web interface with its language files in the program.
package brauctrl

import (
	"embed"
	"io/fs"
)

//go:embed web
var embedded embed.FS

func sub(dir string) fs.FS {
	s, err := fs.Sub(embedded, dir)
	if err != nil {
		panic(err) // the directory is embedded at compile time
	}
	return s
}

// Web is the web interface: index.html, app.js, … and locales/<code>.json.
var Web = sub("web")
