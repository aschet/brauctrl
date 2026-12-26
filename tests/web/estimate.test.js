// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// Tests of the forecasts of the web interface. Run with: node --test tests/web/*.test.js

import assert from 'node:assert/strict';
import test from 'node:test';
import { programRest, sameSubject, hopAdded } from '../../web/estimate.js';

test('the rest of a program contains heating and the timed stages', () => {
  const stages = [{ temp: 50 }, { temp: 63, min: 30 }, {}, { temp: 100 }, { temp: 100, min: 60 }, {}];
  assert.equal(programRest(stages, 0, 20, null, 1), (80 + 30 + 60) * 60);
  assert.equal(programRest(stages, 1, 63, 600, 1), 600 + (37 + 60) * 60);
});

test('the running stage is heated to the setpoint of the device', () => {
  const stages = [{ temp: 100 }, { temp: 100, min: 60 }];
  assert.equal(programRest(stages, 0, 90, null, 1, 98), (8 + 2 + 60) * 60);
  assert.equal(programRest(stages, 0, 90, null, 1, null), (10 + 60) * 60);
});

test('the status names the step when the bar already says what the state says', () => {
  assert.ok(sameSubject('Add hops {n}/{m}', 'Add hops'));
  assert.ok(sameSubject('Mash-in temperature reached', 'Mash-in temperature reached – add malt'));
  assert.ok(!sameSubject('Program stopped', 'Heating to the boil'));
});

test('a hop addition counts as made when the Braumeister names a later one', () => {
  assert.ok(!hopAdded(0, null)); // not yet boiling
  assert.ok(!hopAdded(0, { index: 0 })); // due, not yet confirmed
  assert.ok(hopAdded(0, { index: 1 }) && !hopAdded(1, { index: 1 }));
  assert.ok(hopAdded(2, { index: null }));
});
