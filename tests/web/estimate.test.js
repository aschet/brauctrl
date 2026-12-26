// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// Tests of the forecasts of the web interface. Run with: node --test tests/web/*.test.js

import assert from 'node:assert/strict';
import test from 'node:test';
import { programRest } from '../../web/estimate.js';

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
