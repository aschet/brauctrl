// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// Package dnssrv is a DNS server that sends the manufacturer's host names to this computer and forwards all other queries.
package dnssrv

import (
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"os"
	"regexp"
	"strings"
	"time"
)

var nameserverRe = regexp.MustCompile(`^nameserver\s+(\d+\.\d+\.\d+\.\d+)`)

// ReadUpstream returns the system's name server (from /etc/resolv.conf) that is not one of selfIPs, else the router,
// else a public name server.
func ReadUpstream(selfIPs []string, router string) string {
	if b, err := os.ReadFile("/etc/resolv.conf"); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			m := nameserverRe.FindStringSubmatch(l)
			if len(m) < 2 || strings.HasPrefix(m[1], "127.") {
				continue
			}
			self := false
			for _, s := range selfIPs {
				if s == m[1] {
					self = true
				}
			}
			if !self {
				return m[1]
			}
		}
	}
	if router != "" {
		return router
	}
	return "1.1.1.1"
}

// dnsName reads a (possibly compressed) name; returns the lower-case name and the offset after it.
func dnsName(buf []byte, off int) (string, int, bool) {
	var labels []string
	p, end, jumped := off, off, false
	for guard := 0; guard < 64; guard++ {
		if p >= len(buf) {
			return "", 0, false
		}
		l := int(buf[p])
		if l == 0 {
			if !jumped {
				end = p + 1
			}
			return strings.ToLower(strings.Join(labels, ".")), end, true
		}
		if l&0xc0 == 0xc0 {
			if p+1 >= len(buf) {
				return "", 0, false
			}
			if !jumped {
				end = p + 2
			}
			p = (l&0x3f)<<8 | int(buf[p+1])
			jumped = true
			continue
		}
		if p+1+l > len(buf) {
			return "", 0, false
		}
		labels = append(labels, string(buf[p+1:p+1+l]))
		p += l + 1
	}
	return "", 0, false
}

// answerLocal builds the answer for a query we are authoritative for, or nil if we should forward.
func answerLocal(query []byte, overrides map[string]string) []byte {
	if len(query) < 12 || binary.BigEndian.Uint16(query[4:]) != 1 {
		return nil
	}
	name, end, ok := dnsName(query, 12)
	if !ok || end+4 > len(query) {
		return nil
	}
	qtype := binary.BigEndian.Uint16(query[end:])
	qclass := binary.BigEndian.Uint16(query[end+2:])
	ip, found := overrides[name]
	if !found || qclass != 1 {
		return nil
	}
	question := query[12 : end+4]                                       //nolint:gosec // end+4 <= len(query) is checked above
	flags := uint16(0x8180) | binary.BigEndian.Uint16(query[2:])&0x0100 // QR, RD echo, RA
	header := make([]byte, 12)
	copy(header, query[:2])
	binary.BigEndian.PutUint16(header[2:], flags)
	binary.BigEndian.PutUint16(header[4:], 1)
	out := make([]byte, 0, len(header)+len(question)+16)
	out = append(out, header...)
	out = append(out, question...)
	if qtype == 1 { // A
		binary.BigEndian.PutUint16(out[6:], 1)
		parsed := net.ParseIP(ip).To4()
		if parsed == nil {
			return nil
		}
		rr := make([]byte, 16)
		binary.BigEndian.PutUint16(rr[0:], 0xc00c)
		binary.BigEndian.PutUint16(rr[2:], 1)
		binary.BigEndian.PutUint16(rr[4:], 1)
		binary.BigEndian.PutUint32(rr[6:], 60)
		binary.BigEndian.PutUint16(rr[10:], 4)
		copy(rr[12:], parsed)
		return append(out, rr...)
	}
	return out // AAAA etc.: name exists, no data of that type
}

// Server answers the manufacturer's host names with a local address and forwards everything else.
type Server struct {
	Overrides map[string]string
	Upstream  string
	Log       func(string)
	conn      net.PacketConn
}

func (d *Server) logf(f string, a ...any) {
	if d.Log != nil {
		d.Log(fmt.Sprintf(f, a...))
	}
}

// Listen starts answering queries on UDP host:port.
func (d *Server) Listen(host string, port int) error {
	var lc net.ListenConfig
	c, err := lc.ListenPacket(context.Background(), "udp4", net.JoinHostPort(host, fmt.Sprint(port)))
	if err != nil {
		return err
	}
	d.conn = c
	go d.serve()
	return nil
}

// Addr returns the address the server listens on (empty before Listen).
func (d *Server) Addr() string {
	if d.conn == nil {
		return ""
	}
	return d.conn.LocalAddr().String()
}

// Close stops the server.
func (d *Server) Close() {
	if d.conn != nil {
		_ = d.conn.Close()
	}
}

func (d *Server) serve() {
	buf := make([]byte, 4096)
	for {
		n, from, err := d.conn.ReadFrom(buf)
		if err != nil {
			return
		}
		q := append([]byte{}, buf[:n]...)
		go d.handle(q, from)
	}
}

func (d *Server) handle(q []byte, from net.Addr) {
	defer func() {
		if r := recover(); r != nil {
			d.logf("DNS error: %v", r)
		}
	}()
	if ans := answerLocal(q, d.Overrides); ans != nil {
		name, _, _ := dnsName(q, 12)
		d.logf("DNS query from %s: %s resolved to %s", udpIP(from), name, d.Overrides[name])
		_, _ = d.conn.WriteTo(ans, from)
		return
	}
	if len(q) < 12 {
		return
	}
	var dialer net.Dialer
	up, err := dialer.DialContext(context.Background(), "udp4", net.JoinHostPort(d.Upstream, "53"))
	if err != nil {
		d.logf("DNS upstream: %v", err)
		return
	}
	defer up.Close()
	_ = up.SetDeadline(time.Now().Add(4 * time.Second))
	if _, err := up.Write(q); err != nil {
		return
	}
	resp := make([]byte, 4096)
	n, err := up.Read(resp)
	if err != nil {
		return
	}
	_, _ = d.conn.WriteTo(resp[:n], from)
}

// udpIP returns the IP of a UDP peer address for the log.
func udpIP(a net.Addr) net.IP {
	if u, ok := a.(*net.UDPAddr); ok {
		return u.IP
	}
	return nil
}
