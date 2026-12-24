// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func TestServerStartsServesAndStops(t *testing.T) {
	web, dev := freePort(t), freePort(t)
	t.Setenv("BRAUCTRL_DATA_DIR", t.TempDir())
	t.Setenv("BRAUCTRL_HOST", "127.0.0.1")
	t.Setenv("BRAUCTRL_PORT", fmt.Sprint(web))
	t.Setenv("BRAUCTRL_DEVICE_HOST", "127.0.0.1")
	t.Setenv("BRAUCTRL_DEVICE_PORT", fmt.Sprint(dev))
	t.Setenv("BRAUCTRL_DNS", "0")

	ctx, cancel := context.WithCancel(context.Background())
	var out bytes.Buffer
	done := make(chan error, 1)
	go func() { done <- runServer(ctx, newLogger(&syncWriter{w: &out})) }()

	url := fmt.Sprintf("http://127.0.0.1:%d/api/state", web)
	var resp *http.Response
	var err error
	for i := 0; i < 100; i++ {
		if resp, err = http.Get(url); err == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err != nil {
		cancel()
		t.Fatalf("web interface did not come up: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("status %d", resp.StatusCode)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("shutdown: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("server did not stop")
	}
}

func TestPortInUseIsExplained(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	_, err = listen("Web", "127.0.0.1", port, "")
	if err == nil || !strings.Contains(err.Error(), "already in use") {
		t.Fatalf("got %v", err)
	}
}

func TestVersionAndUnknownCommand(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"version"}, &out); err != nil || !strings.HasPrefix(out.String(), "brauctrl ") {
		t.Fatalf("version: %q, %v", out.String(), err)
	}
	if err := run([]string{"bogus"}, &out); err == nil {
		t.Fatal("unknown command must fail")
	}
}

func TestDNSServerFollowsTheNetwork(t *testing.T) {
	var out bytes.Buffer
	seen := []dnsTarget{
		{}, // the program starts before the network
		{"192.0.2.10", "192.0.2.1"},
		{"192.0.2.10", "192.0.2.1"}, // a change that does not concern the server
		{},                          // cable unplugged: the server stays
		{"192.0.2.20", "192.0.2.1"},
	}
	changes := make(chan struct{}, len(seen))
	ctx, cancel := context.WithCancel(t.Context())
	var did []string
	look := func() dnsTarget {
		next := seen[0]
		if seen = seen[1:]; len(seen) > 0 {
			changes <- struct{}{}
		} else {
			defer cancel()
		}
		return next
	}
	start := func(target dnsTarget) func() {
		did = append(did, "start "+target.address)
		return func() { did = append(did, "stop "+target.address) }
	}
	// the last look cancels: the loop then stops the server and returns
	serveDNS(ctx, newLogger(&out), changes, look, start, func(bool) {})
	want := "start 192.0.2.10, stop 192.0.2.10, start 192.0.2.20, stop 192.0.2.20"
	if got := strings.Join(did, ", "); got != want || strings.Count(out.String(), "no network address yet") != 1 {
		t.Fatalf("did %q, log %q", got, out.String())
	}
}
