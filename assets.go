// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// Package brauctrl embeds the web interface with its language files in the program.
package brauctrl

import (
	"embed"
	"io/fs"
	"strings"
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

//go:embed LICENSE third_party/go/LICENSE LICENSES/Apache-2.0.txt
var licenseFiles embed.FS

// License is a license that has to go with a copy of the program.
type License struct {
	Name string `json:"name"` // what it covers
	Text string `json:"text"`
}

// Licenses are the license of the program and those of what it contains.
func Licenses() []License {
	read := func(file string) string {
		text, err := licenseFiles.ReadFile(file)
		if err != nil {
			panic(err) // the file is embedded at compile time
		}
		return strings.Trim(string(text), "\n")
	}
	return []License{
		{"brauctrl", read("LICENSE")},
		{"Go", read("third_party/go/LICENSE")},
		{"Roboto Slab", "Copyright 2018 The Roboto Slab Project Authors (https://github.com/googlefonts/robotoslab)\n\n" + read("LICENSES/Apache-2.0.txt")},
	}
}

// APIDescription is the OpenAPI description of the HTTP API, served at /openapi.json.
//
//go:embed docs/openapi.json
var APIDescription []byte
