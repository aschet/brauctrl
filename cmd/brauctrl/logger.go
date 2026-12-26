// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package main

import (
	"fmt"
	"io"
	"log"
	"strconv"
	"strings"
	"time"

	"brauctrl/internal/engine"
	"brauctrl/internal/i18n"
	"brauctrl/internal/textutil"
)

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
func (l logger) Warnf(format string, a ...any)  { l.line("WARN", format, a...) }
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
