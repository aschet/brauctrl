// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// Package quality checks the coding standard of the whole module with the standard library only: documentation of
// exported names, no init functions, no printing from libraries and gofmt-clean sources. It complements the linters
// configured in .golangci.yml, which need to be installed separately.
package quality
