// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package main

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"brauctrl/internal/config"
	"brauctrl/internal/web"
)

// urls lists the addresses under which a port of this computer is reached.
func urls(port int) string {
	lan := config.LanAddresses()
	out := make([]string, 0, 1+len(lan))
	out = append(out, fmt.Sprintf("http://localhost:%d", port))
	for _, l := range lan {
		out = append(out, fmt.Sprintf("http://%s:%d", l.Address, port))
	}
	return strings.Join(out, ", ")
}

// serveWeb serves the web interface.
func serveWeb(h *web.Server, ln net.Listener, cfg *config.Config, lg logger) *http.Server {
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute}
	srv.RegisterOnShutdown(h.Close)
	go func() {
		if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
			lg.Errorf("web: %v", err)
		}
	}()
	lg.Printf("Web interface: %s", urls(cfg.Web.Port))
	return srv
}
