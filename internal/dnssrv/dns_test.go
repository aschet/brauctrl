// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package dnssrv

import (
	"encoding/binary"
	"net"
	"strings"
	"testing"
	"time"
)

func query(name string, qtype uint16) []byte {
	q := []byte{0x12, 0x34, 0x01, 0x00, 0, 1, 0, 0, 0, 0, 0, 0}
	for _, l := range strings.Split(name, ".") {
		q = append(q, byte(len(l)))
		q = append(q, l...)
	}
	q = append(q, 0, 0, 0, 0, 1)
	binary.BigEndian.PutUint16(q[len(q)-4:], qtype)
	return q
}

func TestAnswersOwnNamesOnly(t *testing.T) {
	over := map[string]string{"api2.myspeidel.com": "192.168.1.10"}
	a := answerLocal(query("api2.myspeidel.com", 1), over)
	if a == nil || a[0] != 0x12 || a[1] != 0x34 || binary.BigEndian.Uint16(a[6:]) != 1 {
		t.Fatalf("answer: %x", a)
	}
	if ip := net.IP(a[len(a)-4:]).String(); ip != "192.168.1.10" {
		t.Errorf("address %s", ip)
	}
	if answerLocal(query("example.org", 1), over) != nil {
		t.Error("foreign names must be forwarded")
	}
	if aaaa := answerLocal(query("api2.myspeidel.com", 28), over); aaaa == nil || binary.BigEndian.Uint16(aaaa[6:]) != 0 {
		t.Error("AAAA: name exists, no records")
	}
	if answerLocal([]byte{1, 2, 3}, over) != nil {
		t.Error("garbage must be ignored")
	}
}

func TestServerAnswersOverUDP(t *testing.T) {
	s := &Server{Overrides: map[string]string{"api2.myspeidel.com": "10.0.0.7"}, Upstream: "127.0.0.1"}
	if err := s.Listen("127.0.0.1", 0); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	c, err := net.Dial("udp", s.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := c.Write(query("api2.myspeidel.com", 1)); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 512)
	n, err := c.Read(buf)
	if err != nil {
		t.Fatal(err)
	}
	if net.IP(buf[n-4:n]).String() != "10.0.0.7" {
		t.Errorf("answer %x", buf[:n])
	}
}
