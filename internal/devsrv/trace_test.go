// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package devsrv

import (
	"strings"
	"testing"

	"brauctrl/internal/engine"
	"brauctrl/internal/settings"
)

func TestTheCommunicationIsTracedWithoutTheEmailAddress(t *testing.T) {
	var lines []string
	dir := t.TempDir()
	s := &Server{Engine: engine.New(dir, settings.New(dir)), Debug: func(l string) { lines = append(lines, l) }}
	send := func(method, target, body string) {
		s.answer(devRequest{method: method, target: target, body: body, remote: "192.0.2.7"})
	}
	status := "bm_stat=V1.1.31;0004A30B00000001;1;0X18:12XCX2820X520X 52.0X600X240X1X0X0X0X0XAPHTXPHX000X0X0X0;aaaa;bbbb"
	send("POST", "/braumeister/connect", status)
	send("POST", "/braumeister/connect", status) // repeated: traced again
	send("POST", "/braumeister/connect", "code=V1.1.31;0004A30B00000001;1;someone%40example.org;aaaa;bbbb")
	send("GET", "/version.txt", "")

	all := strings.Join(lines, "\n")
	if len(lines) != 7 {
		t.Errorf("want 7 lines (status and reply twice, code and reply, version):\n%s", all)
	}
	if n := strings.Count(all, "dir=recv type=bm_stat"); n != 2 {
		t.Errorf("the repeated status is traced %d times, want 2:\n%s", n, all)
	}
	for _, want := range []string{
		`device=0004A30B00000001 dir=recv type=bm_stat ip=192.0.2.7 code=2820 state="Rest" target_c=52.0 temp_c=52.0 step_s=600 elapsed_s=240`,
		"rest=1 hop=- hop_min=- pump=on heater=on",
		"device=0004A30B00000001 dir=recv type=code ip=192.0.2.7 raw=-",
		`device=- dir=recv type=http ip=192.0.2.7 request="GET /version.txt"`,
	} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q:\n%s", want, all)
		}
	}
	if strings.Contains(all, "example.org") {
		t.Errorf("the e-mail address is in the log:\n%s", all)
	}
}
