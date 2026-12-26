// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// Package engine keeps the state of the devices, turns their messages into events and writes recipe lists to them.
package engine

import (
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"brauctrl/internal/i18n"
	"brauctrl/internal/protocol"
	"brauctrl/internal/store"
)

const (
	// onlineFor is how long after its last message a device counts as connected.
	onlineFor = 2 * time.Minute
	// offlineAfter is the silence after which a device is reported as lost.
	offlineAfter = 3 * time.Minute
	// alarmRepeat is the time between reminders of an alarm that is not confirmed.
	alarmRepeat = 2 * time.Minute
)

// device is everything the engine knows about one device. It is only touched under the engine's lock.
type device struct {
	id       string
	lastSeen int64 // ms since 1970, like all times of the engine

	status    *protocol.Status
	statusSeq int // counts the status messages

	recipes  *DevRecipes
	replaced []DevRecipes // lists that transfers have overwritten on the device, the newest last

	online        bool
	lostInProgram bool // the device was reported as lost while a program ran

	alarm       *protocol.Alarm
	alarmSince  int64
	alarmNotice int64 // when the alarm was last reported

	wasRunning   bool
	sawFinished  bool
	restCount    int
	lastCode     int    // last state code other than 0
	boilReported bool   // the start of the boil of this program is in the event list
	prompt       string // text of the prompt that was reported last

	history     []HistPoint
	lastHistory int64
	currentRate float64 // heating rate of the running or the last heating, °C/min (0: none)
	keptRate    float64 // the last rate of a long heating, saved for the next brew

	job *uploadJob
}

// Listeners are told what happens; any of them may be nil. They run with the engine locked and must not call it.
type Listeners struct {
	Status func(Snapshot)
	// Event gets every event and the number of known devices.
	Event   func(ev Event, devices int)
	Job     func(JobInfo)
	Recipes func()
	// Command gets each command that is sent to a device.
	Command func(deviceID, command string, label i18n.Msg)
}

// Engine tracks the state of the devices. All exported methods lock e.mu; the others expect a locked mutex.
type Engine struct {
	mu        sync.Mutex
	now       func() time.Time
	listeners []Listeners

	devices map[string]*device
	order   []string // device IDs in the order of their first appearance
	events  []Event
	seq     int // number of the last event
	dirty   bool

	devStore    store.JSONFile
	historyFile string
}

// Option customizes an Engine.
type Option func(*Engine)

// WithClock replaces the time source (tests).
func WithClock(now func() time.Time) Option {
	return func(e *Engine) { e.now = now }
}

// New creates an engine that keeps its files in dataDir.
func New(dataDir string, opts ...Option) *Engine {
	_ = os.MkdirAll(dataDir, 0o750) // a failure shows when the files are written
	e := &Engine{
		now:         time.Now,
		devices:     map[string]*device{},
		devStore:    store.JSONFile{Path: filepath.Join(dataDir, "settings.json")},
		historyFile: filepath.Join(dataDir, "history.jsonl"),
	}
	for _, o := range opts {
		o(e)
	}
	e.loadDevices()
	e.loadHistory()
	return e
}

// Listen registers listeners; do it before the servers start.
func (e *Engine) Listen(l Listeners) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.listeners = append(e.listeners, l)
}

func (e *Engine) millis() int64 { return e.now().UnixMilli() }

// since is the time that has passed since ms.
func (e *Engine) since(ms int64) time.Duration {
	return time.Duration(e.millis()-ms) * time.Millisecond
}

func (e *Engine) add(id string) *device {
	dev := &device{id: id}
	e.devices[id] = dev
	e.order = append(e.order, id)
	return dev
}

func (e *Engine) device(id string) (*device, error) {
	if d := e.devices[id]; d != nil {
		return d, nil
	}
	return nil, engErr("no_device", i18n.M("No Braumeister has reported in yet."))
}

// HandleMessage handles one message of a device and returns the command to answer with ("" = none).
func (e *Engine) HandleMessage(msg *protocol.DeviceMessage) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	dev := e.devices[msg.DeviceID]
	if dev == nil {
		dev = e.add(msg.DeviceID)
		e.dirty = true
	}
	dev.lastSeen = e.millis()
	if !dev.online {
		dev.online = true
		e.event(dev, Event{Type: "online", Severity: "info", Title: i18n.M("Braumeister online"), Notify: dev.lostInProgram})
		dev.lostInProgram = false
	}

	// Other messages are ignored. Above all, the content of "code=" messages is the e-mail address typed into the
	// device menu: it is never kept.
	switch msg.Type {
	case "bm_stat":
		if st := protocol.ParseStatus(msg.Payload); st != nil {
			e.onStatus(dev, st)
		}
	case "rz":
		e.onRecipes(dev, msg.Payload)
	}

	if dev.job == nil {
		return ""
	}
	cmd, label := dev.job.take()
	if cmd != "" {
		for _, l := range e.listeners {
			if l.Command != nil {
				l.Command(dev.id, cmd, label)
			}
		}
	}
	return cmd
}

func (e *Engine) onStatus(dev *device, st *protocol.Status) {
	prev := dev.status
	dev.status = st
	dev.statusSeq++
	e.detectEvents(dev, prev, st)
	e.sampleHistory(dev, st)
	if dev.job != nil {
		dev.job.onStatus()
	}
	e.publish(dev)
}

func (e *Engine) onRecipes(dev *device, payload string) {
	unit := "C"
	if dev.status != nil {
		unit = dev.status.Unit
	}
	_, slots := protocol.ParseRecipeList(payload, unit)
	dev.recipes = &DevRecipes{Unit: unit, Slots: slots}
	e.dirty = true
	if dev.job != nil {
		dev.job.onRecipes(dev.recipes)
	}
	for _, l := range e.listeners {
		if l.Recipes != nil {
			l.Recipes()
		}
	}
}

// publish tells the listeners the new state of a device.
func (e *Engine) publish(dev *device) {
	snap := e.snapshot(dev)
	for _, l := range e.listeners {
		if l.Status != nil {
			l.Status(snap)
		}
	}
}

// Tick is called every few seconds by the host: offline detection, alarm reminders, retries and saving.
func (e *Engine) Tick() {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, id := range e.order {
		dev := e.devices[id]
		if dev.online && e.since(dev.lastSeen) > offlineAfter {
			e.lose(dev)
		}
		if dev.online && dev.alarm != nil && e.since(dev.alarmNotice) >= alarmRepeat {
			dev.alarmNotice = e.millis()
			e.event(dev, Event{Type: "alarm_repeat", Alarm: dev.alarm.Type, Severity: "alarm", Notify: true,
				Title:   i18n.M("Reminder: {title}", i18n.P{"title": dev.alarm.Title}),
				Message: i18n.M("Unconfirmed for {n} min.", i18n.P{"n": int(e.since(dev.alarmSince).Round(time.Minute).Minutes())})})
		}
		if dev.job != nil {
			dev.job.onTick()
		}
	}
	e.flush()
}

// Remove forgets a device that is not connected, with its saved recipe lists.
func (e *Engine) Remove(id string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	dev, err := e.device(id)
	if err != nil {
		return err
	}
	if dev.online && e.since(dev.lastSeen) < onlineFor {
		return engErr("connected", i18n.M("The Braumeister is connected."))
	}
	if dev.job != nil && dev.job.active() {
		dev.job.fail(i18n.M("The Braumeister is no longer reachable"))
	}
	delete(e.devices, id)
	e.order = slices.DeleteFunc(e.order, func(other string) bool { return other == id })
	e.events = slices.DeleteFunc(e.events, func(ev Event) bool { return ev.DeviceID == id })
	e.dirty = true
	e.flush()
	return nil
}

// lose reports a device that sends nothing any more.
func (e *Engine) lose(dev *device) {
	dev.online = false
	active := dev.status != nil && (protocol.IsProgramRunning(dev.status.Code) || protocol.IsManual(dev.status.Code))
	ev := Event{Type: "offline", Severity: "info", Title: i18n.M("Braumeister offline"), Notify: active}
	if active {
		ev.Severity = "alarm"
		ev.Message = i18n.M("No message from the Braumeister any more although a program was running. Check WiFi, power and the server!")
	}
	e.event(dev, ev)
	dev.lostInProgram = active
	if dev.job != nil {
		dev.job.fail(i18n.M("The Braumeister is no longer reachable"))
	}
	e.publish(dev)
}
