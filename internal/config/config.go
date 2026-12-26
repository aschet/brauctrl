// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// Package config reads the BRAUCTRL_* environment variables. Nothing has to be set for normal use.
package config

import (
	"context"
	"net"
	"os"
	"slices"
	"strconv"
	"strings"
)

// Config is the process configuration (ports, bind addresses).
type Config struct {
	DataDir string
	Device  struct {
		Host string
		Port int
	}
	Web struct {
		Host string
		Port int
	}
	DNS struct {
		Enabled bool
	}
}

func envStr(name, def string) string {
	if v, ok := os.LookupEnv(name); ok {
		return v
	}
	return def
}

func envInt(name string, def int) int {
	if n, err := strconv.Atoi(strings.TrimSpace(os.Getenv(name))); err == nil {
		return n
	}
	return def
}

// Load reads the environment.
func Load() *Config {
	c := &Config{}
	c.DataDir = envStr("BRAUCTRL_DATA_DIR", "data")
	// The device always talks to port 80.
	c.Device.Host = envStr("BRAUCTRL_DEVICE_HOST", "0.0.0.0")
	c.Device.Port = envInt("BRAUCTRL_DEVICE_PORT", 80)
	c.Web.Host = envStr("BRAUCTRL_HOST", "0.0.0.0")
	c.Web.Port = envInt("BRAUCTRL_PORT", 8080)
	// the DNS server is started whenever port 53 allows it; 0 keeps the port free for another one
	c.DNS.Enabled = os.Getenv("BRAUCTRL_DNS") != "0"
	return c
}

// DeviceHosts are the host names the Braumeister connects to (verified in firmware 1.1.27 and 1.1.31).
var DeviceHosts = []string{"api2.myspeidel.com", "firmware.myspeidel.com"}

// RedirectedHosts are the names the built-in DNS server answers with the address of this computer.
var RedirectedHosts = append(slices.Clone(DeviceHosts), "www.myspeidel.com")

// LanAddress is the address of a network interface of this computer.
type LanAddress struct {
	Name    string
	Address string
	Netmask string
}

// ServerAddress picks the address the Braumeister has to use from the addresses of this computer: the one the computer
// uses for its default route, else the first one.
func ServerAddress(lan []LanAddress) LanAddress {
	// connecting a UDP socket sends nothing, it only selects the source address (192.0.2.1 is a documentation address)
	if c, err := (&net.Dialer{}).DialContext(context.Background(), "udp4", "192.0.2.1:9"); err == nil {
		defer c.Close()
		if a, ok := c.LocalAddr().(*net.UDPAddr); ok {
			for _, l := range lan {
				if l.Address == a.IP.String() {
					return l
				}
			}
		}
	}
	if len(lan) > 0 {
		return lan[0]
	}
	return LanAddress{}
}

// LanAddresses lists the IPv4 addresses of the local network interfaces (without loopback).
func LanAddresses() []LanAddress {
	out := []LanAddress{}
	ifs, err := net.Interfaces()
	if err != nil {
		return out
	}
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagLoopback != 0 || ifc.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok {
				if ip4 := ipn.IP.To4(); ip4 != nil {
					out = append(out, LanAddress{ifc.Name, ip4.String(), net.IP(ipn.Mask[len(ipn.Mask)-net.IPv4len:]).String()})
				}
			}
		}
	}
	return out
}
