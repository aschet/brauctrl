// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package web

import (
	"bufio"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"brauctrl"
	"brauctrl/internal/library"
	"brauctrl/internal/testenv"
)

var assets = fstest.MapFS{
	"index.html":      {Data: []byte("<!doctype html><title>brauctrl</title>")},
	"app.js":          {Data: []byte("export {}")},
	"locales/de.json": {Data: []byte("{}")},
}

type webEnv struct {
	*testenv.Env
	web *Server
	srv *httptest.Server
}

func newWebEnv(t *testing.T) *webEnv {
	t.Helper()
	return newWebEnvWith(t, testenv.Options{})
}

func newWebEnvWith(t *testing.T, o testenv.Options) *webEnv {
	t.Helper()
	env := testenv.New(t, o)
	lib, err := library.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ws := New(Options{Engine: env.Engine, Settings: env.Settings, Library: lib, Assets: assets, Version: "1.2.3", APIDescription: brauctrl.APIDescription, Licenses: []brauctrl.License{{Name: "brauctrl", Text: "license text"}}})
	t.Cleanup(ws.Close)
	srv := httptest.NewServer(ws)
	t.Cleanup(srv.Close)
	return &webEnv{env, ws, srv}
}

// do sends a request; headers are pairs of name and value. A body is JSON unless a Content-Type is given.
func (w *webEnv) do(method, path, body string, headers ...string) (int, map[string]any, string) {
	w.T.Helper()
	req, _ := http.NewRequest(method, w.srv.URL+path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(headers); i += 2 {
		if headers[i] == "Host" {
			req.Host = headers[i+1]
		} else {
			req.Header.Set(headers[i], headers[i+1])
		}
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		w.T.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	var out map[string]any
	_ = json.Unmarshal(b, &out)
	return resp.StatusCode, out, string(b)
}

// message is the English text of the error of an answer.
func message(out map[string]any) string {
	m, _ := out["error"].(map[string]any)
	s, _ := m["text"].(string)
	return s
}

const goodRecipe = `{"name":"Pils","mashIn":55,"rests":[{"temp":63,"min":35},{"temp":72,"min":25}],"boilMin":70,"boilTemp":100,"hops":[10,60]}`

func TestFilesAreServedWithProtectiveHeaders(t *testing.T) {
	w := newWebEnv(t)
	for path, ct := range map[string]string{"/": "text/html", "/index.html": "text/html", "/app.js": "text/javascript", "/locales/de.json": "application/json"} {
		resp, err := http.Get(w.srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), ct) ||
			resp.Header.Get("Content-Security-Policy") == "" || resp.Header.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s: %d %q %v", path, resp.StatusCode, resp.Header.Get("Content-Type"), resp.Header)
		}
	}
	for _, path := range []string{"/missing.js", "/../go.mod", "/locales", "/api/does-not-exist", "/api/state/x"} {
		if code, _, _ := w.do("GET", path, ""); code != http.StatusNotFound {
			t.Errorf("%s: want 404, got %d", path, code)
		}
	}
	if code, _, _ := w.do("POST", "/index.html", "x"); code != http.StatusMethodNotAllowed {
		t.Errorf("POST on a file: %d", code)
	}
}

func TestLicensesAreServed(t *testing.T) {
	w := newWebEnv(t)
	code, _, body := w.do("GET", "/ui/licenses", "")
	if want := `[{"name":"brauctrl","text":"license text"}]`; code != http.StatusOK || strings.TrimSpace(body) != want {
		t.Errorf("licenses: %d %q", code, body)
	}
}

func TestApiDescriptionIsServed(t *testing.T) {
	w := newWebEnv(t)
	code, out, _ := w.do("GET", "/openapi.json", "")
	paths, _ := out["paths"].(map[string]any)
	if code != http.StatusOK || out["openapi"] == nil || paths["/api/state"] == nil || paths["/openapi.json"] == nil {
		t.Errorf("description: %d, %d paths", code, len(paths))
	}
}

func TestVersionIsReported(t *testing.T) {
	w := newWebEnv(t)
	if _, out, _ := w.do("GET", "/ui/version", ""); out["version"] != "1.2.3" {
		t.Errorf("version: %v", out)
	}
}

func TestForeignOriginsAreRefused(t *testing.T) {
	w := newWebEnv(t)
	for method, path := range map[string]string{"POST": "/api/recipes/validate", "PUT": "/ui/library", "DELETE": "/api/events"} {
		if code, out, _ := w.do(method, path, `{"revision":0,"recipes":[]}`, "Origin", "http://evil.example.com"); code != http.StatusForbidden {
			t.Errorf("%s %s, foreign origin: %d %v", method, path, code, out)
		}
	}
}

func TestBodyRules(t *testing.T) {
	w := newWebEnv(t)
	// without a body no content type is needed
	if code, _, _ := w.do("POST", "/api/recipes/validate", ""); code != http.StatusOK {
		t.Errorf("empty body: %d", code)
	}
	if code, _, _ := w.do("POST", "/api/recipes/validate", goodRecipe, "Content-Type", "text/plain"); code != http.StatusUnsupportedMediaType {
		t.Errorf("text/plain body: %d", code)
	}
	if code, _, _ := w.do("POST", "/api/recipes/validate", "{broken"); code != http.StatusBadRequest {
		t.Errorf("broken JSON: %d", code)
	}
	if code, _, _ := w.do("POST", "/api/recipes/validate", strings.Repeat(" ", maxBody+1)); code != http.StatusRequestEntityTooLarge {
		t.Errorf("large body: %d", code)
	}
}

func TestValidateTakesOnlyNumbersAsNumbers(t *testing.T) {
	w := newWebEnv(t)
	_, v, _ := w.do("POST", "/api/recipes/validate", `{"name":"X","mashIn":"55","rests":[],"boilMin":70,"boilTemp":100}`)
	if len(v["errors"].([]any)) == 0 {
		t.Fatalf("strings are not numbers: %v", v)
	}
}

func TestStateHistoryAndSetup(t *testing.T) {
	w := newWebEnv(t)
	w.WaitRecipes()
	_, st, _ := w.do("GET", "/api/state", "")
	dev := st["devices"].([]any)[0].(map[string]any)
	text := dev["state"].(map[string]any)["text"].(map[string]any)["text"]
	if dev["online"] != true || text != "Main menu" || dev["status"].(map[string]any)["recipeCount"] != float64(3) || len(st["events"].([]any)) == 0 {
		t.Fatalf("state: %v", st)
	}
	if code, out, _ := w.do("GET", "/api/history?minutes=60&device="+w.Sim.ID, ""); code != http.StatusOK || out["points"] == nil {
		t.Errorf("history: %d %v", code, out)
	}
	if code, _, _ := w.do("GET", "/api/history?device=unknown", ""); code != http.StatusNotFound {
		t.Errorf("history of an unknown device: %d", code)
	}
	if code, out, _ := w.do("GET", "/api/setup", ""); code != http.StatusOK || out["hosts"] == nil {
		t.Errorf("setup: %d %v", code, out)
	}
}

func TestTheRecipesOfADeviceAreReplaced(t *testing.T) {
	w := newWebEnv(t)
	w.WaitRecipes()
	path := "/api/devices/" + w.Sim.ID + "/recipes"
	if code, out, _ := w.do("PUT", path, `{}`); code != http.StatusBadRequest {
		t.Errorf("body without list: %d %v", code, out)
	}
	if code, out, _ := w.do("PUT", path, `{"recipes":[{"name":"","mashIn":55}]}`); code != http.StatusUnprocessableEntity || out["code"] != "invalid_recipe" {
		t.Errorf("invalid recipe: %d %v", code, out)
	}
	if code, _, _ := w.do("PUT", "/api/devices/0000000000000000/recipes", `{"recipes":[`+goodRecipe+`]}`); code != http.StatusNotFound {
		t.Errorf("unknown device: %d", code)
	}
	if code, job, _ := w.do("PUT", path, `{"recipes":[`+goodRecipe+`]}`); code != http.StatusOK || job["state"] != "sending" {
		t.Fatalf("transfer: %d %v", code, job)
	}
	testenv.Until(t, 20*time.Second, "transfer finished", func() bool { return w.Job().State == "done" })
	if got := w.Sim.Names(); !slices.Equal(got, []string{"Pils"}) {
		t.Errorf("on the device: %v", got)
	}
}

func TestNothingIsWrittenToABusyDevice(t *testing.T) {
	w := newWebEnv(t)
	w.WaitRecipes()
	w.Sim.Show(4006) // manual mode
	testenv.Until(t, 5*time.Second, "manual mode", func() bool { return !w.Snap().Readiness.Ready })
	code, out, _ := w.do("PUT", "/api/devices/"+w.Sim.ID+"/recipes", `{"recipes":[`+goodRecipe+`]}`)
	if code != http.StatusConflict || out["code"] != "not_ready" || message(out) != "{reasons}" {
		t.Errorf("%d %v", code, out)
	}
}

func TestEventStreamStartsWithTheDevices(t *testing.T) {
	w := newWebEnv(t)
	w.WaitRecipes()
	resp, err := http.Get(w.srv.URL + "/api/stream")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("Content-Type %s", ct)
	}
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(nil, 1<<20)
	got := make(chan bool, 1)
	go func() {
		for sc.Scan() {
			if sc.Text() == "event: status" {
				got <- true
				return
			}
		}
	}()
	select {
	case <-got:
	case <-time.After(3 * time.Second):
		t.Fatal("no status event")
	}
}

func TestCloseEndsTheEventStreams(t *testing.T) {
	w := newWebEnv(t)
	resp, err := http.Get(w.srv.URL + "/api/stream")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	time.AfterFunc(100*time.Millisecond, func() { w.web.Close(); w.web.Close() })
	start := time.Now()
	if _, err := io.ReadAll(resp.Body); err != nil || time.Since(start) > 3*time.Second {
		t.Fatalf("the stream did not end: %v after %s", err, time.Since(start))
	}
}

func TestDeviceNamesAreSaved(t *testing.T) {
	w := newWebEnv(t)
	_, out, _ := w.do("PUT", "/api/settings", `{"deviceNames":{"A":" Keller "}}`)
	if names, _ := out["deviceNames"].(map[string]any); names["A"] != "Keller" {
		t.Fatalf("answer: %v", out)
	}
	if _, st, _ := w.do("GET", "/api/state", ""); st["deviceNames"].(map[string]any)["A"] != "Keller" {
		t.Errorf("state: %v", st["deviceNames"])
	}
}

func TestSettingsWithoutNamesAreRefused(t *testing.T) {
	w := newWebEnv(t)
	w.do("PUT", "/api/settings", `{"deviceNames":{"A":"Keller"}}`)
	for _, body := range []string{"", `{}`, `{"deviceNames":null}`} {
		if code, _, _ := w.do("PUT", "/api/settings", body); code != 400 {
			t.Errorf("body %q: status %d", body, code)
		}
	}
	if _, st, _ := w.do("GET", "/api/state", ""); st["deviceNames"].(map[string]any)["A"] != "Keller" {
		t.Errorf("state: %v", st["deviceNames"])
	}
}

func TestTheEventListCanBeEmptied(t *testing.T) {
	w := newWebEnv(t)
	w.WaitRecipes()
	events := func() int {
		_, st, _ := w.do("GET", "/api/state", "")
		return len(st["events"].([]any))
	}
	if events() == 0 {
		t.Fatal("no events to delete")
	}
	if code, _, _ := w.do("DELETE", "/api/events", ""); code != http.StatusOK || events() != 0 {
		t.Errorf("delete: %d, %d left", code, events())
	}
}

func TestSetupNamesTheRouterWhenDNSFailed(t *testing.T) {
	w := newWebEnv(t)
	w.web.DNS = true
	if _, d, _ := w.do("GET", "/api/setup", ""); d["dns"] != true || d["dnsFailed"] != false {
		t.Errorf("running: %v %v", d["dns"], d["dnsFailed"])
	}
	w.web.DNSFailed(true)
	if _, d, _ := w.do("GET", "/api/setup", ""); d["dns"] != false || d["dnsFailed"] != true {
		t.Errorf("failed: %v %v", d["dns"], d["dnsFailed"])
	}
}

func TestLibraryIsSavedAndReadAndConflictsAreReported(t *testing.T) {
	w := newWebEnv(t)
	put := func(body string) (int, map[string]any) {
		code, out, _ := w.do("PUT", "/ui/library", body)
		return code, out
	}
	if code, out, _ := w.do("GET", "/ui/library", ""); code != http.StatusOK || out["revision"] != float64(0) || len(out["recipes"].([]any)) != 0 {
		t.Fatalf("empty library: %d %v", code, out)
	}
	if code, out := put(`{"revision":0,"recipes":[{"id":"a","name":"Pils"}]}`); code != http.StatusOK || out["revision"] != float64(1) {
		t.Fatalf("save: %d %v", code, out)
	}
	if code, out := put(`{"revision":0,"recipes":[]}`); code != http.StatusConflict || out["revision"] != float64(1) || len(out["recipes"].([]any)) != 1 || message(out) == "" {
		t.Fatalf("conflict: %d %v", code, out)
	}
	for _, body := range []string{`{"revision":1}`, `{"revision":1,"recipes":[{"name":"no id"}]}`} {
		if code, out := put(body); code != http.StatusBadRequest || message(out) == "" {
			t.Errorf("%s: %d %v", body, code, out)
		}
	}
	if code, _, _ := w.do("POST", "/ui/library", `{}`); code != http.StatusNotFound && code != http.StatusMethodNotAllowed {
		t.Errorf("POST: %d", code)
	}
}
