// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// Package protocol implements the wire format of the device: its messages, the status line, the recipe lines and the
// commands the server may answer with. The firmware is the reference (see docs/DEVICE-PROTOCOL.md).
package protocol

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Wire protocol of the Braumeister WiFi module (firmware 1.1.27 / 1.1.31); see docs/DEVICE-PROTOCOL.md.
//
// Device -> server:  POST /braumeister/connect   body: <type>=<fw>;<id>;<unixtime>;<payload>;<mail-crc>;<crc>
//
//	type "bm_stat": payload = 19 fields separated by 'X'
//	type "rz":      payload = "<count>\r\n<slot line>\r\n..."   (recipe list)
//
// Server -> device:  "Start\r\n[$cmd\r\n]OK\r\nDone\r\n"       (at most one command per answer)
//
//	$d=A              delete all recipes
//	$rz=<slot line>   write one recipe slot
//
// The device does not verify any signature on the answer (strstr-based parser).

// Limits of the device's recipe format.
const (
	MaxRests   = 5
	MaxHops    = 6
	MaxName    = 15 // the firmware copies at most 15 characters (16-byte buffer incl. terminator)
	MaxRecipes = 10 // firmware 1.1.31/1.1.27: slots 0..9
)

var pctSeq = regexp.MustCompile(`%([0-9a-fA-F]{2})`)

// pctDecode decodes percent escapes without failing on malformed input.
func pctDecode(s string) string {
	if d, err := url.PathUnescape(s); err == nil && utf8.ValidString(d) {
		return d
	}
	return pctSeq.ReplaceAllStringFunc(s, func(m string) string {
		n, _ := strconv.ParseUint(m[1:], 16, 8)
		return string(rune(n))
	})
}

// DeviceMessage is one parsed POST /braumeister/connect body.
type DeviceMessage struct {
	Type     string
	DeviceID string
	Payload  string
}

// ParseDeviceMessage splits a request body of the device ("bm_stat=…" or "code=…"); it returns nil for anything else.
func ParseDeviceMessage(body string) *DeviceMessage {
	typ, rest, found := strings.Cut(strings.TrimSpace(pctDecode(body)), "=")
	parts := strings.Split(rest, ";") // firmware version, device ID, time, payload, two check values
	if !found || typ == "" || len(parts) < 4 {
		return nil
	}
	end := len(parts)
	if end >= 6 {
		end -= 2
	}
	return &DeviceMessage{Type: strings.TrimSpace(typ), DeviceID: strings.TrimSpace(parts[1]), Payload: strings.Join(parts[3:end], ";")}
}
