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
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"brauctrl"
	"brauctrl/internal/config"
	"brauctrl/internal/devsrv"
	"brauctrl/internal/dnssrv"
	"brauctrl/internal/engine"
	"brauctrl/internal/i18n"
	"brauctrl/internal/library"
	"brauctrl/internal/settings"
	"brauctrl/internal/textutil"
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

// logger prints lines with date, time to the millisecond and level.
type logger struct {
	l     *log.Logger
	debug bool // write the lines at level DEBUG as well
}

// timeLayout is written by the logger itself: the log package knows seconds and microseconds only.
const timeLayout = "2006/01/02 15:04:05.000"

func newLogger(w io.Writer) logger { return logger{l: log.New(w, "", 0)} }

// plain replaces the typographic characters of the messages, which belong to the web interface, not to a log.
var plain = strings.NewReplacer("“", `"`, "”", `"`, "–", "-", "…", "...")

func (l logger) line(level, format string, a ...any) {
	l.l.Println(time.Now().Format(timeLayout), level, plain.Replace(fmt.Sprintf(format, a...)))
}

func (l logger) Printf(format string, a ...any) { l.line("INFO", format, a...) }

func (l logger) Warnf(format string, a ...any) { l.line("WARN", format, a...) }

func (l logger) Errorf(format string, a ...any) { l.line("ERROR", format, a...) }

func (l logger) Debugf(format string, a ...any) {
	if l.debug {
		l.line("DEBUG", format, a...)
	}
}

// alsoTo writes the lines to w as well.
func (l logger) alsoTo(w io.Writer) logger {
	l.l = newLogger(io.MultiWriter(l.l.Writer(), w)).l
	return l
}

func (l logger) Println(s string) { l.Printf("%s", s) }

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
	saved := settings.New(cfg.DataDir)
	eng := engine.New(cfg.DataDir, saved)
	wireLogging(eng, lg)

	devSrv := &devsrv.Server{Engine: eng, Log: func(s string) { lg.Warnf("%s", s) }, Debug: func(s string) { lg.Debugf("%s", s) }}
	handler := web.New(web.Options{Engine: eng, Settings: saved, Library: lib, Assets: brauctrl.Web, Version: version, DNS: cfg.DNS.Enabled})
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
		dns.Go(func() { serveDNS(ctx, lg, changes, findDNSTarget, start, handler.DNSFailed) })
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

// wireLogging connects the engine to the log. The web interface is told the same.
func wireLogging(eng *engine.Engine, lg logger) {
	eng.Listen(engine.Listeners{
		Event: func(ev engine.Event) {
			if ev.Severity == "alarm" {
				lg.Warnf("%s", eventFields(ev))
				return
			}
			lg.Printf("%s", eventFields(ev))
		},
		Command: func(id string, label i18n.Msg) {
			lg.Printf("device=%s dir=send type=job msg=%s", textutil.LogValue(id), quoted("Sending to Braumeister: "+label.String()))
		},
	})
}

// eventFields is an event as key=value pairs, the Braumeister first as in the DEBUG lines.
func eventFields(ev engine.Event) string {
	line := fmt.Sprintf("device=%s type=%s", textutil.LogValue(ev.DeviceID), textutil.LogValue(ev.Type))
	if ev.Alarm != "" {
		line += " alarm=" + textutil.LogValue(ev.Alarm)
	}
	text := ev.Title.String()
	if !ev.Message.IsZero() {
		text += ": " + ev.Message.String()
	}
	return line + " msg=" + quoted(text)
}

// quoted is a text in quotation marks; the typographic ones are replaced before, so that they are escaped as well.
func quoted(text string) string { return strconv.Quote(plain.Replace(text)) }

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

const dnsPort = 53

// dnsTarget is the address the DNS server answers on and names, and the name server it forwards to.
type dnsTarget struct{ address, upstream string }

// findDNSTarget reads the current target from the system; the address is empty while there is no network.
func findDNSTarget() dnsTarget {
	lan := config.LanAddresses()
	own := config.ServerAddress(lan)
	if own.Address == "" {
		return dnsTarget{}
	}
	ips := make([]string, len(lan))
	for i, l := range lan {
		ips[i] = l.Address
	}
	return dnsTarget{own.Address, dnssrv.ReadUpstream(ips, config.Gateway(own.Name))}
}

// serveDNS runs the DNS server until ctx ends. It follows the network: every change the system reports can start it,
// if there was no address yet, or move it to the new one.
func serveDNS(ctx context.Context, lg logger, changes <-chan struct{}, look func() dnsTarget,
	start func(dnsTarget) (stop func()), failed func(bool)) {
	var stop func()
	var serving dnsTarget
	for first := true; ; first = false {
		switch t := look(); {
		case t.address == "":
			if first {
				lg.Warnf("DNS: no network address yet, the server starts when there is one.")
			}
		case stop == nil || t != serving:
			if stop != nil {
				stop()
			}
			serving, stop = t, start(t)
			failed(stop == nil)
		}
		select {
		case <-ctx.Done():
			if stop != nil {
				stop()
			}
			return
		case <-changes:
		}
	}
}

// startDNS starts the DNS server and returns how to stop it, or nil if it cannot be started.
func startDNS(lg logger, t dnsTarget) func() {
	overrides := map[string]string{}
	for _, h := range config.RedirectedHosts {
		overrides[h] = t.address
	}
	d := &dnssrv.Server{Overrides: overrides, Upstream: t.upstream, Log: lg.Println}
	// only on the network address: a resolver of the system may already listen on port 53 of the loopback addresses
	if err := d.Listen(t.address, dnsPort); err != nil {
		why := err.Error()
		if denied(err) {
			why = fmt.Sprintf("No permission for port %d.", dnsPort)
		}
		lg.Warnf("DNS: %s", why)
		return nil
	}
	lg.Printf("DNS server: port %d, %s resolve to %s, everything else forwarded to %s",
		dnsPort, strings.Join(config.DeviceHosts, " & "), t.address, t.upstream)
	return d.Close
}
