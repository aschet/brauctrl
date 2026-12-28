// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

//go:build debugkeys

package engine

import (
	"errors"
	"strconv"
	"time"
)

// keyLife limits how long a key press waits for a message: a late key would act on another screen.
const keyLife = 10 * time.Second

// keyPress is a key press waiting for the next answer.
type keyPress struct {
	command string
	at      time.Time
}

func (k *keyPress) take(now time.Time) string {
	command := k.command
	k.command = ""
	if now.Sub(k.at) > keyLife {
		return ""
	}
	return command
}

// PressKey sends key 1 to 4 to a Braumeister with the next answer, for tests on a real one.
func (e *Engine) PressKey(id string, key int) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	dev := e.devices[id]
	switch {
	case key < 1 || key > 4:
		return errors.New("the keys are 1 to 4")
	case dev == nil || !dev.online || e.since(dev.lastSeen) >= onlineFor:
		return errors.New("this Braumeister is not connected")
	case dev.job != nil && dev.job.active():
		return errors.New("a recipe transfer is running")
	case dev.key.command != "" && e.now().Sub(dev.key.at) <= keyLife:
		return errors.New("a key press is still waiting")
	}
	dev.key = keyPress{"$k=" + strconv.Itoa(key), e.now()}
	return nil
}
