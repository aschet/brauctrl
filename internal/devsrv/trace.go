// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package devsrv

import (
	"fmt"
	"strconv"
	"strings"

	"brauctrl/internal/protocol"
	"brauctrl/internal/textutil"
)

// The communication with the Braumeister is traced for debugging, one line per message as key=value pairs for later
// evaluation: device first ("-" when a request names none), then dir (recv or send) and type. A message is traced when
// it differs from the one of its type before. Request headers and the e-mail address are never traced.

func (s *Server) debugf(format string, a ...any) {
	if s.Debug != nil {
		s.Debug(fmt.Sprintf(format, a...))
	}
}

// changed reports whether value differs from the one seen last under key, and remembers it.
func (s *Server) changed(key, value string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if old, ok := s.seen[key]; ok && old == value {
		return false
	}
	if s.seen == nil {
		s.seen = map[string]string{}
	}
	s.seen[key] = value
	return true
}

func (s *Server) traceMessage(remote string, msg *protocol.DeviceMessage) {
	if !s.changed(msg.DeviceID+" "+msg.Type, msg.Payload) {
		return
	}
	line := fmt.Sprintf("device=%s dir=recv type=%s ip=%s", textutil.LogValue(msg.DeviceID), textutil.LogValue(msg.Type), remote)
	raw := strconv.Quote(strings.TrimSpace(msg.Payload))
	switch msg.Type {
	case "bm_stat":
		if st := protocol.ParseStatus(msg.Payload); st != nil {
			line += " " + statusFields(st)
		}
	case "rz":
	default: // "code" contains the e-mail address typed into the Braumeister
		raw = "-"
	}
	s.debugf("%s raw=%s", line, raw)
}

func (s *Server) traceReply(deviceID, command string, words []string) {
	if command != "" || len(words) > 0 {
		s.debugf("device=%s dir=send type=reply raw=%q", textutil.LogValue(deviceID), strings.TrimSpace(command+" "+strings.Join(words, " ")))
	}
}

// statusFields is a status as key=value pairs, always the same keys; "-" where there is no value.
func statusFields(st *protocol.Status) string {
	decimal := func(v *float64) string {
		if v == nil {
			return "-"
		}
		return strconv.FormatFloat(*v, 'f', 1, 64)
	}
	code, state, rest, hop, hopMin, slot := "-", "-", "-", "-", "-", "-"
	if c := st.Code; c != nil {
		code, state = strconv.Itoa(*c), strconv.Quote(protocol.LookupState(c).Text.String())
		if st.RestIndex != nil && *c >= 2800 && *c < 2900 { // counted from 1, as shown
			rest = strconv.Itoa(*st.RestIndex + 1)
		}
		if st.HopIndex != nil && *st.HopIndex >= 0 && *c >= 3070 && *c < 3400 { // the next addition
			hop, hopMin = strconv.Itoa(*st.HopIndex+1), decimal(st.MinutesToHop)
		}
	}
	if st.RecipeSlot != nil {
		slot = strconv.Itoa(*st.RecipeSlot)
	}
	return fmt.Sprintf("code=%s state=%s target_c=%s temp_c=%s step_s=%.0f elapsed_s=%.0f slot=%s rest=%s hop=%s hop_min=%s pump=%s heater=%s beep=%t lid=%t stopped=%t",
		code, state, decimal(st.TargetC), decimal(st.TempC), st.StepSeconds, st.SinceStateSeconds, slot, rest, hop, hopMin,
		textutil.LogValue(st.Pump), textutil.LogValue(st.Heater), st.Beep, st.LidAlarm, st.PausedDialog)
}
