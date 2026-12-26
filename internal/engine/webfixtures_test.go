// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package engine

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"
	"time"

	"brauctrl/internal/protocol"
)

// The tests of the web interface work on states the engine has produced itself, so that they cannot drift apart from
// what the server really sends. After a change of those states: go test ./internal/engine -run WebFixtures -update

var update = flag.Bool("update", false, "write the states used by the tests of the web interface")

const webFixtures = "../../tests/web/testdata/states.json"

// two recipes, in slot 0 with two rests and two hop additions
const fixtureRecipes = "2\r\n" +
	"0X60X63X60X73X15X72X0X72X0X72X0X60X100X60X10X0X0X0X0.Altbier\r\n" +
	"1X57X64X45X72X30X72X0X72X0X72X0X90X100X75X0X0X0X0X0.Weizen\r\n"

type fixtureState struct {
	Devices []Snapshot  `json:"devices"`
	Events  []Event     `json:"events"`
	History []HistPoint `json:"history"` // of the first device
}

// webBrew is an engine whose clock only advances when a message arrives.
type webBrew struct {
	*Engine
	now time.Time
}

func newWebBrew(t *testing.T) *webBrew {
	b := &webBrew{now: time.Date(2026, 3, 14, 10, 0, 0, 0, time.UTC)}
	b.Engine = newEngine(t.TempDir(), WithClock(func() time.Time { return b.now }))
	return b
}

func (b *webBrew) send(id, kind, payload string) {
	b.now = b.now.Add(15 * time.Second)
	b.HandleMessage(&protocol.DeviceMessage{Type: kind, DeviceID: id, Payload: payload})
}

// status sends a status in °C; fields are the fields after the unit, as in docs/DEVICE-PROTOCOL.md.
func (b *webBrew) status(id string, fields ...string) {
	for _, f := range fields {
		b.send(id, "bm_stat", "0X18:12XCX"+f)
	}
}

func (b *webBrew) lose() {
	b.now = b.now.Add(offlineAfter + time.Second)
	b.Tick()
}

func (b *webBrew) state(t *testing.T) fixtureState {
	devices, events := b.State()
	history, err := b.History(devices[0].ID, 6*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return fixtureState{devices, events, history}
}

// The fields of a status: code, setpoint ×10, temperature, step seconds, seconds in the state, recipes, slot, rest,
// hop, progress, keys, pump and heater, notice, 0, delay, minutes to the hop addition.
const (
	idle    = "101X-1000X 20.0X0X0X2X0X0X0X0XEMSRXphX000X0X0X0"
	heating = "2410X600X 40.0X0X30X2X0X0X0X20XAPHTXPHX000X0X0X0"
	mashIn  = "2500X600X 60.0X0X0X2X0X0X0X40XAPHTXPHX010X0X0X0"
	toRest  = "2810X630X 61.0X3600X0X2X0X0X0X80XAPHTXPHX000X0X0X0"
	resting = "2820X630X 63.0X3600X600X2X0X0X0X120XAPHTXPHX000X0X0X0"
	mashed  = "2910X730X 73.0X900X900X2X0X0X0X180XAPHTXPHX010X0X0X0"
	boiling = "3070X1000X 99.0X3600X600X2X0X0X1X260XAPHTXPHX000X0X0X49"
	manual  = "4006X300X 25.0X0X0X2X0X0X0X0XAPHTXphX000X0X0X0"
)

func TestWebFixtures(t *testing.T) {
	scenarios := map[string]func(b *webBrew){
		"idle": func(b *webBrew) {
			b.status("D1", idle)
			b.send("D1", "rz", fixtureRecipes)
		},
		"resting": func(b *webBrew) {
			b.status("D1", idle)
			b.send("D1", "rz", fixtureRecipes)
			b.status("D1", heating, mashIn, toRest, resting, resting)
		},
		"mashed": func(b *webBrew) {
			b.status("D1", idle)
			b.send("D1", "rz", fixtureRecipes)
			b.status("D1", heating, mashIn, toRest, resting, mashed)
		},
		"boiling": func(b *webBrew) {
			b.status("D1", idle)
			b.send("D1", "rz", fixtureRecipes)
			b.status("D1", heating, mashIn, toRest, resting, boiling, boiling)
		},
		"stopped": func(b *webBrew) {
			b.status("D1", idle)
			b.send("D1", "rz", fixtureRecipes)
			b.status("D1", resting, "2820X630X 63.0X3600X600X2X0X0X0X120XAPHTXphX020X0X0X0")
		},
		"lost": func(b *webBrew) {
			b.status("D1", idle)
			b.send("D1", "rz", fixtureRecipes)
			b.status("D1", resting)
			b.lose()
		},
		"switchedOff": func(b *webBrew) {
			b.status("D1", manual)
			b.lose()
		},
		"two": func(b *webBrew) {
			b.status("D2", mashed)
			b.status("D1", idle)
		},
		"twoOneGone": func(b *webBrew) {
			b.status("D2", idle)
			b.lose()
			b.status("D1", idle)
		},
	}
	states := map[string]fixtureState{}
	for name, run := range scenarios {
		b := newWebBrew(t)
		run(b)
		states[name] = b.state(t)
	}
	got, err := json.MarshalIndent(states, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	if *update {
		if err := os.MkdirAll(filepath.Dir(webFixtures), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(webFixtures, got, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(webFixtures)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n")), got) {
		t.Errorf("%s no longer matches the engine; run the test with -update", webFixtures)
	}
}
