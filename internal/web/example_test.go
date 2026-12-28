// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package web

import (
	"encoding/json"
	"reflect"
	"testing"

	"brauctrl"
	"brauctrl/internal/protocol"
	"brauctrl/internal/testenv"
)

// The example of GET /api/state is what the server answers to these messages, a boil 330 s after its start after one rest.
func TestTheStateExampleMatchesTheServer(t *testing.T) {
	const id = "0004A30B00112233"
	// without the simulated Braumeister, which would be in the answer as well
	w := newWebEnvWith(t, testenv.Options{NoSim: true})
	for _, m := range []struct{ typ, payload string }{
		{"rz", "1\r\n0X57X63X40X63X0X63X0X63X0X63X0X70X100X60X10X0X0X0X0.Helles"},
		{"bm_stat", "1X12:40XCX2810X630X 58.0X2400X0X1X0X0X0X60XA000XPHX000X0X0X0"},
		{"bm_stat", "1X12:45XCX2820X630X 63.0X2400X1X1X0X0X0X65XA00SXPHX000X0X0X0"},
		{"bm_stat", "1X14:05XCX3010X1000X 99.5X4200X0X1X0X5X0X228XA00SXqHX000X0X0X0"},
		{"bm_stat", "1X14:10XCX3070X1000X100.0X4200X330X1X0X5X0X230XA00SXqHX000X0X0X4"},
	} {
		w.Engine.HandleMessage(&protocol.DeviceMessage{DeviceID: id, Type: m.typ, Payload: m.payload})
	}
	_, answer, _ := w.do("GET", "/api/state", "")

	var description struct {
		Paths map[string]map[string]struct {
			Responses map[string]struct {
				Content map[string]struct {
					Example json.RawMessage
				}
			}
		}
	}
	if err := json.Unmarshal(brauctrl.APIDescription, &description); err != nil {
		t.Fatal(err)
	}
	var example map[string]any
	if err := json.Unmarshal(description.Paths["/api/state"]["get"].Responses["200"].Content["application/json"].Example, &example); err != nil {
		t.Fatal(err)
	}

	// times and event numbers differ from run to run
	first := func(body map[string]any, list string) map[string]any {
		entry := body[list].([]any)[0].(map[string]any)
		delete(entry, "lastSeen")
		return entry
	}
	if want, got := first(example, "devices"), first(answer, "devices"); !reflect.DeepEqual(want, got) {
		a, _ := json.MarshalIndent(got, "", "  ")
		t.Errorf("the example of the device differs from the answer:\n%s", a)
	}
	want := first(example, "events")
	delete(want, "id")
	delete(want, "t")
	for _, e := range answer["events"].([]any) {
		got := e.(map[string]any)
		delete(got, "id")
		delete(got, "t")
		if reflect.DeepEqual(want, got) {
			return
		}
	}
	t.Errorf("the event of the example is not in the answer: %v", answer["events"])
}
