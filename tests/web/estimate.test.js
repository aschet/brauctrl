// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// Tests of the forecasts of the web interface. Run with: node --test tests/web/*.test.js

import assert from 'node:assert/strict';
import test from 'node:test';
import { heatingRate, programRest } from '../../web/estimate.js';

const NOW = 10_000_000;
// one point every 30 s over the last `minutes`
const curve = (minutes, temp, more = {}) => Array.from({ length: minutes * 2 + 1 }, (_, i) => ({ t: NOW - (minutes * 2 - i) * 30000, temp: temp(i / 2), ...more }));

test('the heating rate is measured; a short run counts together with the rate before', () => {
  const long = heatingRate(curve(12, (m) => 40 + 1.5 * m, { heat: 1, target: 70 }), NOW, 1);
  assert.ok(Math.abs(long.value - 1.5) < 0.01, String(long.value));
  const short = heatingRate(curve(5, (m) => 40 + 1.5 * m, { heat: 1, target: 70 }), NOW, 1);
  assert.ok(Math.abs(short.value - 1.25) < 0.01, String(short.value));
  assert.equal(heatingRate(curve(12, () => 63, { heat: 0, target: 63 }), NOW), null);
});

test('an interruption of the heating does not lower the rate', () => {
  const before = curve(12, (m) => 40 + 1.5 * m, { heat: 1, target: 90 }).map((p) => ({ ...p, t: p.t - 8 * 60000 }));
  const after = curve(5, (m) => 58 + 1.5 * m, { heat: 1, target: 90 });
  const rate = heatingRate([...before.filter((p) => p.t < after[0].t - 120000), ...after], NOW, 1.5);
  assert.ok(Math.abs(rate.value - 1.5) < 0.01, String(rate.value));
});

test('the rest of a program contains heating and the timed stages', () => {
  const stages = [{ temp: 50 }, { temp: 63, min: 30 }, {}, { temp: 100 }, { temp: 100, min: 60 }, {}];
  assert.equal(programRest(stages, 0, 20, null, 1), (80 + 30 + 60) * 60);
  assert.equal(programRest(stages, 1, 63, 600, 1), 600 + (37 + 60) * 60);
});
