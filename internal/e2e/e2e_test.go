// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package e2e

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"brauctrl/internal/engine"
	"brauctrl/internal/protocol"
	"brauctrl/internal/sim"
	"brauctrl/internal/testenv"
)

const (
	matches  = "Done – the recipe list of the Braumeister matches."
	statLine = "0X18:12XCX101X-1000X 24.5X4800X82X1X0X0X0X0XEMSRXphX000X0X0X0"
)

func names(slots []protocol.Recipe) string {
	out := make([]string, len(slots))
	for i, s := range slots {
		out[i] = s.Name
	}
	return strings.Join(out, "|")
}

func engineCode(err error) string {
	var ee *engine.Error
	if errors.As(err, &ee) {
		return ee.Code
	}
	return ""
}

// upload writes a list to the first simulated device and waits for the end of the job.
func upload(env *testenv.Env, recipes []*protocol.RecipeIn) engine.JobInfo {
	env.T.Helper()
	if _, err := env.Engine.StartUpload(env.Sim.ID, recipes); err != nil {
		env.T.Fatal(err)
	}
	return waitJob(env)
}

func waitJob(env *testenv.Env) engine.JobInfo {
	env.T.Helper()
	var j engine.JobInfo
	testenv.Until(env.T, 30*time.Second, "upload", func() bool {
		j = env.Job()
		return j.State == "done" || j.State == "failed" || j.State == "mismatch"
	})
	return j
}

func twoRecipes() []*protocol.RecipeIn {
	return []*protocol.RecipeIn{
		{Name: "Märzen", MashIn: 55, Rests: []protocol.RestIn{{Temp: 63, Min: 40}, {Temp: 72, Min: 25}}, BoilMin: 70, BoilTemp: 102, Hops: []protocol.Num{60, 15}},
		{Name: "Helles", MashIn: 50, Rests: []protocol.RestIn{{Temp: 62, Min: 45}}, BoilMin: 60, BoilTemp: 100, Hops: []protocol.Num{60}},
	}
}

func oneRecipe(name string) []*protocol.RecipeIn {
	return []*protocol.RecipeIn{{Name: name, MashIn: 55, Rests: []protocol.RestIn{{Temp: 63, Min: 30}}, BoilMin: 60, BoilTemp: 100}}
}

// status hands the engine a status of the device D1, as the device server does.
func status(env *testenv.Env, payload string) {
	env.Engine.HandleMessage(&protocol.DeviceMessage{Type: "bm_stat", DeviceID: "D1", Payload: payload})
}

func TestDeviceAppearsAndRecipesAreTracked(t *testing.T) {
	env := testenv.New(t, testenv.Options{})
	s := env.WaitRecipes()
	if !s.Online || s.State.Text.Text != "Main menu" || s.Status.RecipeCount != 3 || !s.Readiness.Ready {
		t.Fatalf("state: %+v", s)
	}
	if got := names(s.Recipes.Slots); got != "Weizen|Belgisches Gol|Pils" {
		t.Fatalf("recipes: %s", got)
	}
}

func TestRawDeviceServerToleratesModuleQuirks(t *testing.T) {
	env := testenv.New(t, testenv.Options{NoSim: true})
	body := "bm_stat=V1.1.31%20Sep%2016%202026;AAAABBBBCCCCDDDD;1793383969;" + statLine + ";0A1B2C3D;4F5E6D7C\r\n "
	// no space after "Content-Length:", trailing bytes, split packets
	req := fmt.Sprintf("POST /braumeister/connect HTTP/1.1\r\nHost: api2.myspeidel.com\r\nConnection: close\r\nContent-Length:%d\r\n\r\n%s", len(body)-2, body)
	answer := env.Dial(req, 40)
	if !strings.HasPrefix(answer, "HTTP/1.1 200 OK") || !strings.Contains(answer, "Transfer-Encoding: chunked") || !strings.Contains(answer, "Start\r\nOK\r\nDone") {
		t.Fatalf("reply: %q", answer)
	}
	if s := env.Snap(); s == nil || s.ID != "AAAABBBBCCCCDDDD" {
		t.Fatal("device not registered")
	}
	// a length that is no number must not bring the server down
	env.Dial("POST /braumeister/connect HTTP/1.1\r\nContent-Length: -5\r\n\r\n")
	// the version check names a file older than any firmware: no update, also for a device that was never seen
	if v := env.Dial("GET /version.txt HTTP/1.1\r\nHost: firmware.myspeidel.com\r\n\r\n"); !strings.Contains(v, "BrewControl_V0.0.0.hex") {
		t.Fatalf("version check: %q", v)
	}
}

func TestRecipeUploadReplacesListVerifiesAndBacksUp(t *testing.T) {
	env := testenv.New(t, testenv.Options{})
	env.WaitRecipes()
	if done := upload(env, twoRecipes()); done.State != "done" || done.Message.Text != matches {
		t.Fatalf("result: %+v", done)
	}
	if got := strings.Join(env.Sim.Names(), "|"); got != "Märzen|Helles" {
		t.Fatalf("device has: %s", got)
	}
	if n := replacedLists(t, env.Dir); n != 1 {
		t.Fatalf("kept lists: %d", n)
	}
	if r := env.Sim.Received(); len(r) == 0 || r[0] != "$d=A" {
		t.Fatalf("received: %v", r)
	}
	if env.Sim.Recipes()[0].Rests[1].Temp != 72 {
		t.Error("second rest wrong")
	}
}

func TestUploadRefusedUnlessMainMenu(t *testing.T) {
	env := testenv.New(t, testenv.Options{})
	env.WaitRecipes()
	env.Sim.Show(4006) // manual mode
	testenv.Until(t, 5*time.Second, "manual mode in the engine", func() bool { return protocol.IsManual(env.Snap().Status.Code) })
	if _, err := env.Engine.StartUpload(env.Sim.ID, oneRecipe("X")); engineCode(err) != "not_ready" {
		t.Fatalf("want not_ready: %v", err)
	}
	if _, err := env.Engine.StartUpload(env.Sim.ID, nil); engineCode(err) != "bad_request" {
		t.Fatalf("want bad_request: %v", err)
	}
}

// The states of an automatic brew, as the device reports them: state code, outputs and notice field.
func TestAlarmsAndEventsOfABrew(t *testing.T) {
	env := testenv.New(t, testenv.Options{NoSim: true})
	report := func(code int, outputs, notice string) {
		status(env, fmt.Sprintf("0X18:12XCX%dX630X 63.0X60X0X1X0X0X0X0XAPHTX%sX%sX0X0X0", code, outputs, notice))
	}
	report(101, "ph", "000")
	report(2410, "PH", "000")
	report(2500, "Ph", "010") // mash-in temperature reached
	report(2510, "Ph", "010") // the same screen: one alarm
	report(2610, "Ph", "000")
	report(2820, "PH", "000")
	report(2900, "Ph", "010") // rest finished
	report(3000, "PH", "000")
	report(3010, "PH", "0D0") // lid
	report(3070, "PH", "000")
	report(3080, "PH", "010") // hop addition
	report(3070, "PH", "000")
	report(3400, "ph", "010") // finished
	report(101, "ph", "000")

	var alarms, types []string
	var end engine.Event
	for _, ev := range env.Events() {
		types = append(types, ev.Type)
		switch ev.Type {
		case "alarm":
			alarms = append(alarms, ev.Alarm)
			if !ev.Notify {
				t.Errorf("alarm %s without notification", ev.Alarm)
			}
		case "program_end":
			end = ev
		}
	}
	if want := []string{"mash_in", "rest_end", "lid", "hop", "finished"}; !reflect.DeepEqual(alarms, want) {
		t.Errorf("alarms %v, want %v", alarms, want)
	}
	for _, typ := range []string{"program_start", "step"} {
		if !slices.Contains(types, typ) {
			t.Errorf("no event %s: %v", typ, types)
		}
	}
	if end.Title.Text != "Program finished" {
		t.Errorf("end of the program: %+v", end)
	}
}

func TestTheBoilTimeRunsOnWhileHopsAreDue(t *testing.T) {
	env := testenv.New(t, testenv.Options{NoSim: true})
	status(env, "0X18:12XCX3080X1000X 100.0X3600X1800X1X0X0X1X270XA00SXPiX010X0X0X0")
	devices, _ := env.Engine.State()
	if left := devices[0].RemainingSec; left == nil || *left != 1800 {
		t.Errorf("remaining boil time %v, want 1800 s", left)
	}
}

func TestAnAlarmThatIsNotConfirmedIsRepeated(t *testing.T) {
	env := testenv.New(t, testenv.Options{NoSim: true})
	waiting := "0X18:12XCX2910X630X 63.0X60X0X1X0X0X0X0XAPHTXPhX010X0X0X0"
	status(env, waiting)
	env.Clock.Advance(2*time.Minute + time.Second)
	status(env, waiting)
	env.Engine.Tick()
	events := env.Events()
	if last := events[len(events)-1]; last.Type != "alarm_repeat" || last.Message.String() != "Unconfirmed for 2 min." {
		t.Errorf("reminder: %+v", last)
	}
}

func TestOfflineDetectionOnlyNotifiesWhenProgramRan(t *testing.T) {
	for payload, notify := range map[string]bool{statLine: false, strings.Replace(statLine, "X101X", "X2810X", 1): true} {
		env := testenv.New(t, testenv.Options{NoSim: true})
		status(env, payload)
		env.Clock.Advance(10 * time.Minute)
		env.Engine.Tick()
		events := env.Events()
		if last := events[len(events)-1]; last.Type != "offline" || last.Notify != notify {
			t.Errorf("offline, notify %v expected: %+v", notify, last)
		}
		if env.Snap().Online {
			t.Error("still online")
		}
	}
}

func TestSeveralDevicesAreTrackedSeparately(t *testing.T) {
	env := testenv.New(t, testenv.Options{})
	const id2 = "0004A30B00112233"
	sim2 := env.NewSim(sim.Config{ID: id2})
	sim2.Start()
	testenv.Until(t, 5*time.Second, "two devices", func() bool {
		all := env.Devices()
		return len(all) == 2 && all[0].Recipes != nil && all[1].Recipes != nil
	})
	sim2.Show(4006)
	testenv.Until(t, 5*time.Second, "state of device 2", func() bool {
		return slices.ContainsFunc(env.Devices(), func(s engine.Snapshot) bool { return s.ID == id2 && protocol.IsManual(s.Status.Code) })
	})
	if done := upload(env, oneRecipe("Nur Eins")); done.State != "done" {
		t.Fatalf("upload: %+v", done)
	}
	if strings.Join(env.Sim.Names(), "|") != "Nur Eins" || len(sim2.Names()) != 3 {
		t.Fatalf("device 1: %v, device 2: %v", env.Sim.Names(), sim2.Names())
	}
	if _, err := env.Engine.StartUpload("FFFF", oneRecipe("X")); engineCode(err) != "no_device" {
		t.Fatalf("want no_device: %v", err)
	}
}

func TestCodeMessageIsNeverStored(t *testing.T) {
	env := testenv.New(t, testenv.Options{NoSim: true})
	const secret = "typed-into-the-device-menu"
	env.Engine.HandleMessage(&protocol.DeviceMessage{Type: "code", DeviceID: "0123456789ABCDEF", Payload: secret})
	env.Engine.Flush()
	if strings.Contains(fmt.Sprintf("%+v %+v", env.Events(), env.Devices()), secret) {
		t.Fatal("the content appears in the events or the state")
	}
	files, _ := filepath.Glob(filepath.Join(env.Dir, "*"))
	for _, f := range files {
		if b, _ := os.ReadFile(f); strings.Contains(string(b), secret) {
			t.Fatalf("content in %s", f)
		}
	}
}

// Both supported firmware versions (1.1.27 lenient `$rz`, 1.1.31 strict) go through the same flow.
func TestUploadToBothFirmwareVersions(t *testing.T) {
	for _, fw := range []string{"1.1.27", "1.1.31"} {
		t.Run(fw, func(t *testing.T) {
			env := testenv.New(t, testenv.Options{Sim: sim.Config{Firmware: fw}})
			env.WaitRecipes()
			if done := upload(env, twoRecipes()); done.State != "done" || done.Message.Text != matches {
				t.Fatalf("upload: %+v", done)
			}
			if strings.Join(env.Sim.Names(), "|") != "Märzen|Helles" {
				t.Fatalf("device has %v", env.Sim.Names())
			}
			for _, r := range env.Sim.Results() {
				if r != "ok" {
					t.Fatalf("device refused: %s", r)
				}
			}
		})
	}
}

// replacedLists counts the overwritten recipe lists kept in the settings file.
func replacedLists(t *testing.T, dir string) int {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Devices map[string]struct {
			Replaced []json.RawMessage `json:"replacedRecipes"`
		} `json:"devices"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, d := range doc.Devices {
		n += len(d.Replaced)
	}
	return n
}

// The list is replaced again and again: growing, shrinking, the same list twice. Every field must arrive, not only the names.
func TestRecipeUploadRepeatedListsAreIdentical(t *testing.T) {
	env := testenv.New(t, testenv.Options{})
	env.WaitRecipes()
	two := twoRecipes()
	for i, set := range [][]*protocol.RecipeIn{two, two[:1], two, two, {two[1], two[0]}} {
		if done := upload(env, set); done.State != "done" || done.Message.Text != matches {
			t.Fatalf("transfer %d: %+v", i+1, done)
		}
		got := env.Sim.Recipes()
		if len(got) != len(set) {
			t.Fatalf("transfer %d: device has %d recipes, sent %d", i+1, len(got), len(set))
		}
		for k, r := range set {
			want := protocol.ParseRecipeLine(protocol.FormatRecipeLine(k, r), "C")
			if !reflect.DeepEqual(&got[k], want) {
				t.Fatalf("transfer %d, slot %d: device %+v, sent %+v", i+1, k, got[k], *want)
			}
		}
	}
	if n := replacedLists(t, env.Dir); n != 5 {
		t.Fatalf("one kept list per transfer: %d", n)
	}
}

// A key pressed at the device during the transfer leaves the main menu: the transfer stops and says so.
func TestRecipeUploadStopsWhenTheDeviceLeavesTheMainMenu(t *testing.T) {
	env := testenv.New(t, testenv.Options{})
	env.WaitRecipes()
	many := make([]*protocol.RecipeIn, 8)
	for i := range many {
		many[i] = oneRecipe(fmt.Sprintf("Rezept %d", i+1))[0]
	}
	if _, err := env.Engine.StartUpload(env.Sim.ID, many); err != nil {
		t.Fatal(err)
	}
	env.Sim.Show(4006) // manual mode, chosen at the device
	done := waitJob(env)
	if done.State != "failed" || !strings.Contains(done.Message.Text, "left the main menu") {
		t.Fatalf("the transfer must fail: %+v", done)
	}
	if n := len(env.Sim.Recipes()); n >= len(many) {
		t.Errorf("the list is incomplete, but the device has %d of %d", n, len(many))
	}
}

// A device that shows degrees Fahrenheit stores whole degrees there: the transfer is verified within the conversion.
func TestRecipeUploadToFahrenheitDevice(t *testing.T) {
	env := testenv.New(t, testenv.Options{Sim: sim.Config{Unit: "F"}})
	env.WaitRecipes()
	if done := upload(env, twoRecipes()); done.State != "done" || done.Message.Text != matches {
		t.Fatalf("result: %+v", done)
	}
}
