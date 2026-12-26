// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"fmt"
	"strings"

	"brauctrl/internal/config"
	"brauctrl/internal/dnssrv"
)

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
