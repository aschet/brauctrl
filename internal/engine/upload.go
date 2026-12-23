// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

package engine

import (
	"slices"
	"strings"
	"time"

	"brauctrl/internal/i18n"
	"brauctrl/internal/protocol"
)

const (
	commandTTL  = 20 * time.Second // a command the device does not fetch in this time is dropped
	stepRetry   = 9 * time.Second  // an unconfirmed command is sent again after this time
	stepTries   = 4
	verifyWait  = 20 * time.Second // the time the device has to send the new list back
	maxSilence  = 15 * time.Second // a device that was silent longer is not written to
	maxReplaced = 5                // overwritten recipe lists kept per device
)

// Error is a refused operation; Code names the reason for the web layer.
type Error struct {
	Code string
	Msg  i18n.Msg
}

// Error implements the error interface.
func (e *Error) Error() string { return e.Msg.String() }

func engErr(code string, msg i18n.Msg) *Error { return &Error{Code: code, Msg: msg} }

// Reason explains why recipes cannot be written right now.
type Reason struct {
	Code string   `json:"code"`
	Text i18n.Msg `json:"text"`
}

// Readiness tells whether recipes can be written to the device and, if not, why.
type Readiness struct {
	Ready   bool     `json:"ready"`
	Reasons []Reason `json:"reasons"`
}

func (e *Engine) readiness(dev *device) Readiness {
	reasons := []Reason{}
	add := func(code string, text i18n.Msg) { reasons = append(reasons, Reason{code, text}) }
	switch st := dev.status; {
	case !dev.online || e.since(dev.lastSeen) > maxSilence:
		add("offline", i18n.M("The Braumeister does not report in (any more)."))
	case st == nil:
		add("no_status", i18n.M("No status received yet."))
	default:
		// name what the device is doing; "main menu" alone could be taken for a menu of the web interface
		switch {
		case protocol.IsProgramRunning(st.Code):
			add("program_running", i18n.M("A program is running."))
		case protocol.IsManual(st.Code):
			add("manual_mode", i18n.M("The Braumeister is in manual mode."))
		case !protocol.IsMainMenu(st):
			add("not_idle", i18n.M("Open the main menu on the Braumeister."))
		case st.Pump != "off" || st.Heater != "off":
			add("actuators_on", i18n.M("The Braumeister is not ready."))
		}
		if st.Beep || st.LidAlarm {
			add("alarm", i18n.M("The Braumeister is waiting for a confirmation."))
		}
	}
	if dev.job != nil && dev.job.active() {
		add("busy", i18n.M("A transfer is already running."))
	}
	return Readiness{Ready: len(reasons) == 0, Reasons: reasons}
}

// The states of an upload job.
const (
	jobSending   = "sending"
	jobVerifying = "verifying"
	jobDone      = "done"
	jobMismatch  = "mismatch"
	jobFailed    = "failed"
)

// JobInfo is the state of a recipe upload.
type JobInfo struct {
	State   string   `json:"state"`
	Message i18n.Msg `json:"message"`
}

type jobStep struct {
	command string
	count   int // recipes on the device when the step is done
	label   i18n.Msg
}

// uploadJob writes a recipe list to a device, one command per step: first $d=A clears the list, then one $rz per
// recipe. The device confirms a step by the number of recipes in its status.
type uploadJob struct {
	e   *Engine
	dev *device

	steps []jobStep
	lines []string // the recipes as sent
	step  int
	tries int

	state   string
	message i18n.Msg

	pending  bool  // the command of the step waits for the next message of the device
	queuedAt int64 // when it was put there
	sentAt   int64
	sentSeq  int   // number of the last status before the command left
	verifyAt int64 // when the check of the list began
}

// StartUpload replaces ALL recipes on the device, as the manufacturer's service did.
func (e *Engine) StartUpload(deviceID string, recipes []*protocol.RecipeIn) (JobInfo, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	dev, err := e.device(deviceID)
	if err != nil {
		return JobInfo{}, err
	}
	if len(recipes) < 1 || len(recipes) > protocol.MaxRecipes {
		return JobInfo{}, engErr("bad_request", i18n.M("Between 1 and {max} recipes must be transferred.", i18n.P{"max": protocol.MaxRecipes}))
	}
	for i, r := range recipes {
		if v := protocol.ValidateRecipe(r); len(v.Errors) > 0 {
			return JobInfo{}, engErr("invalid_recipe", i18n.M("Recipe {n} (“{name}”): {errors}", i18n.P{"n": i + 1, "name": r.Name, "errors": v.Errors}))
		}
	}
	if ready := e.readiness(dev); !ready.Ready {
		texts := make([]i18n.Msg, len(ready.Reasons))
		for i, r := range ready.Reasons {
			texts[i] = r.Text
		}
		return JobInfo{}, engErr("not_ready", i18n.M("{reasons}", i18n.P{"reasons": texts}))
	}
	if dev.recipes == nil {
		return JobInfo{}, engErr("no_backup", i18n.M("The current recipe list of the Braumeister is not known yet, so no backup is possible. Wait until the Braumeister sends it."))
	}
	// keep what the transfer overwrites
	dev.replaced = append(dev.replaced, *dev.recipes)
	dev.replaced = dev.replaced[max(0, len(dev.replaced)-maxReplaced):]
	e.dirty = true
	e.flush()

	job := &uploadJob{e: e, dev: dev, state: jobSending, steps: []jobStep{{protocol.CmdDeleteAllRecipes(), 0, i18n.M("Clear the recipe list")}}}
	for i, r := range recipes {
		line := protocol.FormatRecipeLine(i, r)
		job.lines = append(job.lines, line)
		job.steps = append(job.steps, jobStep{protocol.CmdWriteRecipe(line), i + 1, i18n.M("Recipe {n}: {name}", i18n.P{"n": i + 1, "name": protocol.SanitizeName(r.Name)})})
	}
	dev.job = job
	job.queue()
	job.emit()
	return job.info(), nil
}

func (j *uploadJob) info() JobInfo { return JobInfo{State: j.state, Message: j.message} }

func (j *uploadJob) active() bool { return j.state == jobSending || j.state == jobVerifying }

func (j *uploadJob) emit() {
	for _, l := range j.e.listeners {
		if l.Job != nil {
			l.Job(j.info())
		}
	}
}

// queue puts the command of the current step up for the next message of the device.
func (j *uploadJob) queue() {
	j.tries++
	j.pending, j.queuedAt, j.sentAt = true, j.e.millis(), 0
	j.message = j.steps[j.step].label
}

// take returns the command to send now ("" = none).
func (j *uploadJob) take() (string, i18n.Msg) {
	if !j.pending || !j.active() || j.e.since(j.queuedAt) > commandTTL {
		return "", i18n.Msg{}
	}
	j.pending, j.sentAt, j.sentSeq = false, j.e.millis(), j.dev.statusSeq
	return j.steps[j.step].command, j.steps[j.step].label
}

// onStatus checks whether the device has done the step.
func (j *uploadJob) onStatus() {
	// only statuses received after the command left count
	if j.state != jobSending || j.sentAt == 0 || j.dev.statusSeq <= j.sentSeq {
		return
	}
	st := j.dev.status
	if !protocol.IsMainMenu(st) {
		j.fail(i18n.M("The Braumeister left the main menu (key pressed on the Braumeister?). The recipe list may be incomplete – please transfer again."))
		return
	}
	if st.RecipeCount != j.steps[j.step].count {
		return
	}
	j.step++
	j.tries = 0
	if j.step < len(j.steps) {
		j.queue()
	} else {
		j.state, j.verifyAt = jobVerifying, j.e.millis()
		j.message = i18n.M("Transferred – checking the recipe list of the Braumeister …")
	}
	j.emit()
}

// onTick repeats or gives up commands that have had no effect.
func (j *uploadJob) onTick() {
	switch {
	case j.state == jobSending && j.sentAt != 0 && j.e.since(j.sentAt) > stepRetry:
		if j.tries >= stepTries {
			j.fail(i18n.M("The Braumeister did not confirm the step “{label}”.", i18n.P{"label": j.steps[j.step].label}))
			return
		}
		j.queue()
	case j.state == jobSending && j.pending && j.e.since(j.queuedAt) > commandTTL:
		j.fail(i18n.M("The Braumeister did not pick up the command (command expired)."))
	case j.state == jobVerifying && j.e.since(j.verifyAt) > verifyWait:
		j.state = jobDone
		j.message = i18n.M("Done (the Braumeister did not report the list back – the count matches).")
		j.emit()
		j.e.event(j.dev, Event{Type: "recipes_synced", Severity: "info", Title: i18n.M("Recipes transferred"), Message: i18n.M("{n} recipes written to the Braumeister.", i18n.P{"n": len(j.lines)})})
	}
}

// onRecipes compares the list the device sends back with the one that was written.
func (j *uploadJob) onRecipes(list *DevRecipes) {
	if j.state != jobVerifying {
		return
	}
	names := make([]string, len(list.Slots))
	for i, s := range list.Slots {
		names[i] = s.Name
	}
	ev := Event{Type: "recipes_synced", Severity: "info", Title: i18n.M("Recipes transferred")}
	if slices.EqualFunc(j.lines, list.Slots, func(line string, got protocol.Recipe) bool { return sameRecipe(line, got, list.Unit) }) {
		j.state = jobDone
		j.message = i18n.M("Done – the recipe list of the Braumeister matches.")
	} else {
		j.state = jobMismatch
		j.message = i18n.M("Mismatch: the Braumeister reports {n} recipes ({list}).", i18n.P{"n": len(names), "list": strings.Join(names, ", ")})
		ev.Severity, ev.Title, ev.Notify = "alarm", i18n.M("Recipe transfer differs"), true
	}
	j.emit()
	ev.Message = j.message
	j.e.event(j.dev, ev)
}

// sameRecipe reports whether the device has the recipe of a sent slot line: name, mash-in, rests, boil and hops. A
// device that displays degrees Fahrenheit stores whole degrees there, so temperatures may differ by one degree Celsius
// after the conversion.
func sameRecipe(line string, got protocol.Recipe, unit string) bool {
	want := protocol.ParseRecipeLine(line, "C")
	if want == nil {
		return false
	}
	tol := 0
	if unit == "F" {
		tol = 1
	}
	near := func(a, b int) bool { return a-b <= tol && b-a <= tol }
	return want.Name == got.Name && want.BoilMin == got.BoilMin && near(want.MashIn, got.MashIn) && near(want.BoilTemp, got.BoilTemp) &&
		slices.Equal(want.Hops, got.Hops) &&
		slices.EqualFunc(want.Rests, got.Rests, func(a, b protocol.Rest) bool { return a.Min == b.Min && near(a.Temp, b.Temp) })
}

func (j *uploadJob) fail(message i18n.Msg) {
	if !j.active() {
		return
	}
	j.state, j.message, j.pending = jobFailed, message, false
	j.emit()
	j.e.event(j.dev, Event{Type: "recipes_failed", Severity: "alarm", Title: i18n.M("Recipe transfer failed"), Message: message, Notify: true})
}
