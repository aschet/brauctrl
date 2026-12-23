// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// Package sim is a stand-in for a Braumeister with WiFi module for the tests: it talks to the server like the module,
// shows the screen state it is told to and keeps a recipe list, which it changes as the firmware does
// (docs/DEVICE-PROTOCOL.md). It does not brew.
package sim

import (
	"bytes"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"net"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"brauctrl/internal/protocol"
	"brauctrl/internal/textutil"
)

// Config contains the settings of a simulated device; only Port is required.
type Config struct {
	Port     int // of the device server on this computer
	ID       string
	Firmware string // "1.1.31" (checks a written recipe) or "1.1.27" (stores it as it is)
	Unit     string // "C" or "F"
	Interval time.Duration
}

var firmwares = map[string]struct {
	version string
	strict  bool
}{
	"1.1.31": {"V1.1.31 Sep 16 2026", true},
	"1.1.27": {"V1.1.27 Sep 12 2018", false},
}

var defaultRecipes = []string{
	"0X40X44X20X52X20X63X35X73X35X78X10X90X103X90X15X0X0X0X0.Weizen",
	"1X55X55X10X63X45X72X25X78X5X0X0X70X103X60X10X10X0X0X0.Belgisches Gol",
	"2X50X50X10X63X40X72X20X72X0X72X0X60X102X60X30X5X0X0X0.Pils",
}

// Device is the simulated Braumeister.
type Device struct {
	Config

	mu       sync.Mutex
	code     int
	recipes  []protocol.Recipe
	changed  bool // the list has to be sent
	quiet    bool // the last answer had no command
	received []string
	results  []string

	stop     chan struct{}
	stopOnce sync.Once
}

// New creates a device in the main menu; call Start to let it talk to the server.
func New(c Config) (*Device, error) {
	if c.ID == "" {
		c.ID = "0004A30B003FA809"
	}
	if c.Firmware == "" {
		c.Firmware = "1.1.31"
	}
	if c.Unit == "" {
		c.Unit = "C"
	}
	if c.Interval == 0 {
		c.Interval = 40 * time.Millisecond
	}
	if _, ok := firmwares[c.Firmware]; !ok {
		return nil, errors.New("unknown firmware " + c.Firmware)
	}
	d := &Device{Config: c, code: 101, changed: true, stop: make(chan struct{})}
	for _, line := range defaultRecipes {
		d.recipes = append(d.recipes, *protocol.ParseRecipeLine(line, "C"))
	}
	return d, nil
}

// Show puts the device into another screen state, as its user does with the keys (101: main menu).
func (d *Device) Show(code int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.code = code
}

// Recipes returns the stored recipes.
func (d *Device) Recipes() []protocol.Recipe {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]protocol.Recipe{}, d.recipes...)
}

// Names returns the names of the stored recipes.
func (d *Device) Names() []string {
	recipes := d.Recipes()
	out := make([]string, 0, len(recipes))
	for _, r := range recipes {
		out = append(out, r.Name)
	}
	return out
}

// Received returns the commands received so far.
func (d *Device) Received() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string{}, d.received...)
}

// Results returns the outcome of every written recipe ("ok" or why it was refused).
func (d *Device) Results() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string{}, d.results...)
}

// Start lets the device report to the server until Stop.
func (d *Device) Start() {
	go func() {
		for {
			d.poll()
			select {
			case <-d.stop:
				return
			case <-time.After(d.Interval):
			}
		}
	}()
}

// Stop ends the conversation with the server.
func (d *Device) Stop() { d.stopOnce.Do(func() { close(d.stop) }) }

// shown is a temperature as the device stores and shows it.
func (d *Device) shown(celsius int) int {
	if d.Unit == "F" {
		return celsius*9/5 + 32
	}
	return celsius
}

func (d *Device) status() string {
	buttons := "XXXX"
	if d.code == 101 {
		buttons = "EMSR"
	}
	return fmt.Sprintf("0X18:12X%sX%dX-1000X %dX0X0X%dX0X0X0X0X%sXphX000X0X0X0", d.Unit, d.code, d.shown(22), len(d.recipes), buttons)
}

func (d *Device) list() string {
	lines := append(make([]string, 0, 1+len(d.recipes)), strconv.Itoa(len(d.recipes)))
	for i, r := range d.recipes {
		f := append(make([]string, 0, 20), strconv.Itoa(i), strconv.Itoa(d.shown(r.MashIn)))
		last := r.MashIn
		for k := range protocol.MaxRests {
			minutes := 0
			if k < len(r.Rests) {
				last, minutes = r.Rests[k].Temp, r.Rests[k].Min
			}
			f = append(f, strconv.Itoa(d.shown(last)), strconv.Itoa(minutes))
		}
		f = append(f, strconv.Itoa(r.BoilMin), strconv.Itoa(d.shown(r.BoilTemp)))
		hops := make([]int, protocol.MaxHops)
		copy(hops, r.Hops)
		for _, h := range hops {
			f = append(f, strconv.Itoa(h))
		}
		lines = append(lines, strings.Join(f, "X")+"."+r.Name)
	}
	return strings.Join(lines, "\r\n")
}

// message builds the next request body: the recipe list after a change, else the status. The check values are the
// CRC-32 of the default e-mail address of the module and of the text before it.
func (d *Device) message() string {
	typ, payload := "bm_stat", d.status()
	if d.changed && d.quiet {
		typ, payload, d.changed = "rz", d.list(), false
	}
	// the device sends the bytes of the names as it stores them
	body := string(textutil.StringToLatin1(fmt.Sprintf("%s=%s;%s;%d;%s;%08x", typ, escape(firmwares[d.Firmware].version), d.ID, time.Now().Unix(), escape(payload), crc32.ChecksumIEEE([]byte("a@b.c")))))
	return fmt.Sprintf("%s;%08x\r\n ", body, crc32.ChecksumIEEE([]byte(body)))
}

// escape writes the characters space, %, &, + and = as %XX like the device does.
func escape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case ' ', '%', '&', '+', '=':
			fmt.Fprintf(&b, "%%%02X", c)
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// poll is one request and response.
func (d *Device) poll() {
	d.mu.Lock()
	body := d.message()
	d.mu.Unlock()
	answer, err := d.exchange(body)
	if err != nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.handle(answer)
}

func (d *Device) exchange(body string) (string, error) {
	// Content-Length is written with 5 digits, zero-padded, as the firmware does
	request := "POST /braumeister/connect HTTP/1.1\r\nHost: api2.myspeidel.com\r\nConnection: close\r\nContent-Type: application/x-www-form-urlencoded\r\n" +
		fmt.Sprintf("Content-Length: %05d\r\n\r\n%s", len(body), body)
	c, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(d.Port)), 5*time.Second)
	if err != nil {
		return "", err
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := c.Write([]byte(request)); err != nil {
		return "", err
	}
	data, err := io.ReadAll(c)
	_, answer, found := bytes.Cut(data, []byte("\r\n\r\n"))
	if err != nil || !found {
		return "", errors.New("no answer")
	}
	return textutil.Latin1ToString(answer), nil
}

// handle executes the command of an answer.
func (d *Device) handle(answer string) {
	d.quiet = true
	for _, line := range strings.Split(answer, "\r\n") {
		switch {
		case line == "$d=A":
			d.recipes = []protocol.Recipe{}
		case strings.HasPrefix(line, "$rz="):
			d.write(strings.TrimPrefix(line, "$rz="))
		default:
			continue
		}
		d.received = append(d.received, line)
		d.changed, d.quiet = true, false
	}
}

// write stores a slot line if the firmware takes it.
func (d *Device) write(line string) {
	recipe, why := acceptRecipe(line, len(d.recipes), firmwares[d.Firmware].strict)
	switch {
	case why != "":
		d.results = append(d.results, why)
		return
	case recipe.Slot < len(d.recipes):
		d.recipes[recipe.Slot] = recipe
	default:
		d.recipes = append(d.recipes, recipe)
	}
	d.results = append(d.results, "ok")
}

var slotLine = regexp.MustCompile(`^((?:\d{1,5}X){19}\d{1,5})\.([^\r\n\x00]*)`)

// acceptRecipe models how the device takes a written slot line; why is empty when it does. Rules of firmware 1.1.31
// and 1.1.27, see docs/DEVICE-PROTOCOL.md.
//   - strict (1.1.31): 20 numbers (1–5 digits each), 19x "X", then "."; name up to CR/LF/NUL, max. 15 characters;
//     slot < 10 | mash-in ≤ 105 | boil time 1..180 | boil temperature 70..105;
//     per rest: temperature ≤ 105, duration ≤ 180, temperature not lower than the previous rest;
//     per hop: ≤ boil time and not larger than the previous one;
//     slot ≥ count appends at the end; rejected when 10 recipes are stored.
//   - not strict (1.1.27): stores without checking; rest temperatures are raised to the previous one and durations
//     > 180 set to 0 only when loading.
func acceptRecipe(line string, count int, strict bool) (r protocol.Recipe, why string) {
	m := slotLine.FindStringSubmatch(line)
	if m == nil {
		return r, "format"
	}
	var v [20]int
	for i, s := range strings.Split(m[1], "X") {
		v[i], _ = strconv.Atoi(s)
	}
	r = protocol.Recipe{Slot: v[0], MashIn: v[1], BoilMin: v[12], BoilTemp: v[13], Rests: []protocol.Rest{}, Hops: []int{}}
	rests := make([]protocol.Rest, protocol.MaxRests)
	for i := range rests {
		rests[i] = protocol.Rest{Temp: v[2+2*i], Min: v[3+2*i]}
	}
	hops := v[14:20]
	if strict {
		if why = refusal(r, rests, hops); why != "" {
			return r, why
		}
	} else {
		load(rests)
	}
	if r.Slot >= count && count >= protocol.MaxRecipes {
		return r, "full"
	}
	r.Slot = min(r.Slot, count)
	name := []rune(m[2])
	r.Name = string(name[:min(len(name), protocol.MaxName)])
	for _, x := range rests {
		if x.Min > 0 {
			r.Rests = append(r.Rests, x)
		}
	}
	for _, h := range hops {
		if h > 0 {
			r.Hops = append(r.Hops, h)
		}
	}
	return r, ""
}

// refusal is what firmware 1.1.31 checks.
func refusal(r protocol.Recipe, rests []protocol.Rest, hops []int) string {
	switch {
	case r.Slot >= protocol.MaxRecipes:
		return "slot"
	case r.MashIn > 105:
		return "mash-in"
	case r.BoilMin < 1 || r.BoilMin > 180:
		return "boil time"
	case r.BoilTemp < 70 || r.BoilTemp > 105:
		return "boil temperature"
	}
	for i, x := range rests {
		if x.Temp > 105 || x.Min > 180 || (i > 0 && x.Temp < rests[i-1].Temp) {
			return fmt.Sprintf("rest %d", i+1)
		}
	}
	for i, h := range hops {
		if h > r.BoilMin || (i > 0 && hops[i-1] < h) {
			return fmt.Sprintf("hop %d", i+1)
		}
	}
	return ""
}

// load is what firmware 1.1.27 changes when it loads a recipe.
func load(rests []protocol.Rest) {
	for i := range rests {
		if rests[i].Min > 180 {
			rests[i].Min = 0
		}
		if i > 0 {
			rests[i].Temp = max(rests[i].Temp, rests[i-1].Temp)
		}
	}
}
