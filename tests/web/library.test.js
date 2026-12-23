// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// Tests of the recipe library of the web interface. Run with: node --test tests/web/*.test.js

import assert from 'node:assert/strict';
import test from 'node:test';
import { deviceName, forDevice, nameChars, normalize, recKey, remove, upsert } from '../../web/library.js';

const t = (s, p) => (p ? s.replace(/\{(\w+)\}/g, (_, k) => p[k]) : s);
const pils = { name: ' Pils ', mashIn: 55, rests: [{ temp: 63, min: 35 }, { temp: 72, min: 25 }], boilMin: 70, boilTemp: 100, hops: [10, 60] };

test('recipes are normalized, ordered and replaced by id', () => {
  const list = [];
  const a = upsert(list, pils);
  assert.equal(a.name, 'Pils');
  assert.deepEqual(a.hops, [60, 10]);
  assert.match(a.id, /^[0-9a-f]{24}$/);
  const b = upsert(list, { ...pils, name: 'Hell' });
  assert.notEqual(a.id, b.id);
  upsert(list, { ...a, name: 'Pils 2' }); // same id: replaced in place
  assert.deepEqual(list.map((r) => r.name), ['Pils 2', 'Hell']);
  assert.equal(remove(list, a.id), true);
  assert.equal(remove(list, a.id), false);
});

test('recipes are compared like the device sees them', () => {
  const x = normalize(pils);
  const y = { ...x, name: 'PILS', rests: [...x.rests, { temp: 80, min: 0 }], hops: [60, 10, 0] };
  assert.equal(recKey(x), recKey(y));
  assert.notEqual(recKey(x), recKey({ ...x, boilMin: 71 }));
  assert.equal(recKey({ ...x, name: 'Žatec; 1' }), recKey({ ...x, name: 'zatec 1' }));
});

test('what is sent to the server contains no identifiers', () => {
  assert.deepEqual(Object.keys(forDevice(normalize(pils))).sort(), ['boilMin', 'boilTemp', 'hops', 'mashIn', 'name', 'rests']);
});

test('a device list is moved, compared and converted like the device sees it', async () => {
  const { fromDevice, listKey, move } = await import('../../web/library.js');
  const slots = [
    { slot: 0, name: 'A', mashIn: 55, rests: [{ temp: 63, min: 40 }, { temp: 63, min: 0 }], boilMin: 60, boilTemp: 100, hops: [60, 0, 0] },
    { slot: 1, name: 'B', mashIn: 50, rests: [{ temp: 60, min: 30 }], boilMin: 60, boilTemp: 100, hops: [30] },
    { slot: 2, name: 'C', mashIn: 52, rests: [{ temp: 62, min: 30 }], boilMin: 60, boilTemp: 100, hops: [] },
  ];
  const list = slots.map(fromDevice);
  assert.deepEqual(list[0].rests, [{ temp: 63, min: 40 }]);
  assert.deepEqual(list[0].hops, [60]);
  const before = listKey(list);
  assert.equal(move(list, 0, 2), true);
  assert.deepEqual(list.map((r) => r.name), ['B', 'C', 'A']);
  assert.notEqual(listKey(list), before);
  assert.equal(move(list, 2, 0), true);
  assert.equal(move(list, 1, 1), false);
  assert.equal(move(list, 5, 0), false);
  move(list, 0, 2); move(list, 2, 0);
  assert.equal(listKey(list), listKey([list[0], list[1], list[2]]));
  assert.equal(listKey(list.slice().reverse()) === listKey(list), false);
});

// Same cases as TestSanitizeName of the server: a library recipe must be found again in the list the device reports.
test('names are cleaned like the server does it', () => {
  const cases = [
    ['Ein sehr langer Biername', 'Ein sehr langer'], ['  Hell  ', 'Hell'], ['Märzen; Dkl=1', 'Märzen Dkl=1'],
    ['100% Weißbier <&>', '100% Weißbier <'], ['Žatec Łódź', 'Zatec Lódz'], ['Bier\u00a0„1“\t🍺', 'Bier 1'],
    ['ÄÖÜÄÖÜÄÖÜÄÖÜÄÖÜÄ', 'ÄÖÜÄÖÜÄÖÜÄÖÜÄÖÜ'], ['Ko\u0308lsch', 'Kölsch'],
  ];
  for (const [input, onDevice] of cases) assert.equal(deviceName(input), onDevice, input);
});

test('a name keeps only what the Braumeister takes', () => {
  assert.equal(nameChars('Märzen & Co; 5% '), 'Märzen & Co 5% '); // spaces stay while typing
  assert.equal(normalize({ name: 'Prüfbier mit sehr langem Namen' }).name, 'Prüfbier mit se');
});
