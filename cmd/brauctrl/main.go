// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// Command brauctrl is the server a Braumeister BM20 with WiFi module connects to, with the web interface to monitor it
// and to manage its recipes.
//
//	brauctrl            start the server
//	brauctrl version    print the version
//
// Settings (environment variables, none is needed): see the README.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"

	"brauctrl"
	"brauctrl/internal/config"
	"brauctrl/internal/devsrv"
	"brauctrl/internal/engine"
	"brauctrl/internal/library"
	"brauctrl/internal/settings"
	"brauctrl/internal/web"
)

// version is shown in the web interface; a release build sets it (-ldflags "-X main.version=…").
var version = "1.0.0"

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		newLogger(os.Stderr).Errorf("%v", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	lg := newLogger(out)
	if len(args) > 0 {
		switch args[0] {
		case "version":
			_, err := fmt.Fprintln(out, "brauctrl", version)
			return err
		case "-debug":
			lg.debug = true
		default:
			return fmt.Errorf("unknown command %q (use: -debug or version)", args[0])
		}
	}
	return runServer(ctx, lg)
}

// listen opens a TCP port and explains the usual failures in plain words.
func listen(name, host string, port int, hint string) (net.Listener, error) {
	var lc net.ListenConfig
	ln, err := lc.Listen(context.Background(), "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err == nil {
		return ln, nil
	}
	why := err.Error()
	switch {
	case denied(err):
		why = fmt.Sprintf("No permission for port %d.", port)
	case inUse(err):
		why = fmt.Sprintf("Port %d is already in use.", port)
	}
	if hint != "" {
		why += "\n   " + hint
	}
	return nil, fmt.Errorf("%s: %s", name, why)
}

func runServer(ctx context.Context, lg logger) error {
	cfg := config.Load()
	lib, err := library.Open(cfg.DataDir)
	if err != nil {
		return fmt.Errorf("recipe library: %w", err)
	}
	if lg.debug { // the log is kept in a file as well, to be looked at later
		file, err := openLogFile(filepath.Join(cfg.DataDir, "debug.log"), maxLogFile)
		if err != nil {
			return fmt.Errorf("debug.log: %w", err)
		}
		defer file.Close()
		lg = lg.alsoTo(file)
	}
	dataDir, err := filepath.Abs(cfg.DataDir)
	if err != nil {
		dataDir = cfg.DataDir
	}
	lg.Printf("brauctrl %s starting, data directory %s", version, dataDir)
	saved := settings.New(cfg.DataDir)
	eng := engine.New(cfg.DataDir, saved)
	wireLogging(eng, lg)

	devSrv := &devsrv.Server{Engine: eng, Log: func(s string) { lg.Warnf("%s", s) }, Debug: func(s string) { lg.Debugf("%s", s) }}
	handler := web.New(web.Options{Engine: eng, Settings: saved, Library: lib, Assets: brauctrl.Web, Version: version, Licenses: brauctrl.Licenses(), APIDescription: brauctrl.APIDescription, DNS: cfg.DNS.Enabled})
	defer handler.Close()

	devLn, err := listen("HTTP", cfg.Device.Host, cfg.Device.Port,
		"The Braumeister always connects to port 80. See the README (setcap or port redirect).")
	if err != nil {
		return err
	}
	webLn, err := listen("Web interface", cfg.Web.Host, cfg.Web.Port, "")
	if err != nil {
		_ = devLn.Close()
		return err
	}
	go devSrv.Serve(devLn)
	defer devSrv.Close()
	webSrv := serveWeb(handler, webLn, cfg, lg)
	lg.Printf("HTTP: port %d (POST /braumeister/connect)", cfg.Device.Port)

	if cfg.DNS.Enabled {
		changes, err := config.Changes(ctx)
		if err != nil {
			lg.Warnf("DNS: changes of the network are not reported: %v", err)
		}
		start := func(t dnsTarget) func() { return startDNS(lg, t) }
		var dns sync.WaitGroup
		defer dns.Wait()
		dns.Add(1)
		go func() {
			defer dns.Done()
			serveDNS(ctx, lg, changes, findDNSTarget, start, handler.DNSFailed)
		}()
	}
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-tick.C:
			eng.Tick()
		case <-ctx.Done():
			eng.Flush()
			return shutdown(webSrv)
		}
	}
}

// shutdown stops the web server, giving running requests two seconds to finish.
func shutdown(srv *http.Server) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err := srv.Shutdown(ctx)
	if errors.Is(err, context.DeadlineExceeded) {
		err = nil
	}
	_ = srv.Close()
	return err
}
