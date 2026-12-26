// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// Package testenv builds the pieces the integration tests need: an engine, a device server on a free port and
// simulated devices talking to it. It is only imported by tests.
package testenv

import (
	"net"
	"strconv"
	"sync"
	"testing"
	"time"

	"brauctrl/internal/devsrv"
	"brauctrl/internal/engine"
	"brauctrl/internal/settings"
	"brauctrl/internal/sim"
)

// Clock is a time source tests can move forward.
type Clock struct {
	mu     sync.Mutex
	offset time.Duration
}

// Now returns the real time plus everything added with Advance.
func (c *Clock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return time.Now().Add(c.offset) }

// Advance moves the clock forward.
func (c *Clock) Advance(d time.Duration) { c.mu.Lock(); c.offset += d; c.mu.Unlock() }

// Env is an engine with a device server and (unless NoSim) one simulated device.
type Env struct {
	T      *testing.T
	Engine *engine.Engine
	// Settings is what the engine stores the devices in.
	Settings *settings.Store
	Clock    *Clock
	Port     int
	Sim      *sim.Device
	Dir      string

	mu     sync.Mutex
	events []engine.Event
	job    engine.JobInfo
}

// Options configure New.
type Options struct {
	Sim   sim.Config
	NoSim bool
}

// New starts everything and registers the clean-up with t.
func New(t *testing.T, o Options) *Env {
	t.Helper()
	env := &Env{T: t, Clock: &Clock{}, Dir: t.TempDir()}
	env.Settings = settings.New(env.Dir)
	env.Engine = engine.New(env.Dir, env.Settings, engine.WithClock(env.Clock.Now))
	env.Engine.Listen(engine.Listeners{
		Event: func(ev engine.Event) { env.mu.Lock(); env.events = append(env.events, ev); env.mu.Unlock() },
		Job:   func(j engine.JobInfo) { env.mu.Lock(); env.job = j; env.mu.Unlock() },
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	env.Port = ln.Addr().(*net.TCPAddr).Port
	server := &devsrv.Server{Engine: env.Engine}
	go server.Serve(ln)
	t.Cleanup(server.Close)
	if !o.NoSim {
		env.Sim = env.NewSim(o.Sim)
		env.Sim.Start()
	}
	return env
}

// NewSim creates (but does not start) another simulated device talking to the server.
func (env *Env) NewSim(c sim.Config) *sim.Device {
	env.T.Helper()
	c.Port = env.Port
	s, err := sim.New(c)
	if err != nil {
		env.T.Fatal(err)
	}
	env.T.Cleanup(s.Stop)
	return s
}

// Events returns the events the engine has emitted so far.
func (env *Env) Events() []engine.Event {
	env.mu.Lock()
	defer env.mu.Unlock()
	return append([]engine.Event{}, env.events...)
}

// Job returns the state of the latest upload.
func (env *Env) Job() engine.JobInfo {
	env.mu.Lock()
	defer env.mu.Unlock()
	return env.job
}

// Devices returns the snapshots of all devices.
func (env *Env) Devices() []engine.Snapshot {
	devices, _ := env.Engine.State()
	return devices
}

// Snap returns the snapshot of the first device (nil if none has reported yet).
func (env *Env) Snap() *engine.Snapshot {
	if d := env.Devices(); len(d) > 0 {
		return &d[0]
	}
	return nil
}

// Until polls cond until it is true; otherwise the test fails.
func Until(t *testing.T, limit time.Duration, what string, cond func() bool) {
	t.Helper()
	t0 := time.Now()
	for !cond() {
		if time.Since(t0) > limit {
			t.Fatalf("timeout: %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// WaitRecipes waits until a device has reported in with its recipe list.
func (env *Env) WaitRecipes() *engine.Snapshot {
	env.T.Helper()
	var s *engine.Snapshot
	Until(env.T, 5*time.Second, "device + recipes", func() bool { s = env.Snap(); return s != nil && s.Recipes != nil })
	return s
}

// Dial sends a raw request to the device server (optionally split into two packets at chunks[0]) and returns the answer.
func (env *Env) Dial(request string, chunks ...int) string {
	env.T.Helper()
	c, err := net.Dial("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(env.Port)))
	if err != nil {
		env.T.Fatal(err)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	if len(chunks) == 1 {
		_, _ = c.Write([]byte(request[:chunks[0]]))
		time.Sleep(30 * time.Millisecond)
		_, _ = c.Write([]byte(request[chunks[0]:]))
	} else {
		_, _ = c.Write([]byte(request))
	}
	var out []byte
	buf := make([]byte, 4096)
	for {
		n, err := c.Read(buf)
		out = append(out, buf[:n]...)
		if err != nil {
			break
		}
	}
	return string(out)
}
