// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

//go:build !debugkeys

package web

// keyRoutes adds nothing: only a build with the tag debugkeys can press keys.
func (s *Server) keyRoutes() {}
