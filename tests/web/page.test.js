// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// Tests of the pages of the web interface. Run with: node --test tests/web/*.test.js

import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import { openPage, states, fire, walk, text } from './page.js';

const one = (page, id, className) => page.find(id, (e) => e.className.split(' ').includes(className))[0];
const timeline = (page) => page.find('tab-live', (e) => e.tagName === 'li' && ['done', 'now', 'next'].includes(e.className));
const tagged = (page, id, tag) => page.find(id, (e) => e.tagName === tag);

test('index.html has the elements the page works with', () => {
  const html = readFileSync(new URL('../../web/index.html', import.meta.url), 'utf8');
  for (const id of ['devsel', 'conn', 'alarm', 'page-title', 'tab-live', 'tab-recipes', 'tab-settings', 'toasts', 'dlg']) {
    assert.ok(html.includes(`id="${id}"`), id);
  }
});

// ------------------------------------------------------------------------------------ brew

test('without a Braumeister the page tells how to connect one', async () => {
  const page = await openPage();
  assert.match(page.text('tab-live'), /No Braumeister has connected yet\./);
  assert.match(page.text('tab-live'), /192\.0\.2\.10/);
  assert.equal(page.$('alarm').hidden, true);
});

test('the status and the steps of a rest', async () => {
  const page = await openPage({ state: states.resting });
  const hero = page.text('tab-live');
  assert.match(hero, /Rest 1\/2/);
  assert.match(hero, /Setpoint 63 °C/);
  assert.match(hero, /Rest time left 50 min/);
  assert.match(hero, /Altbier/);
  const steps = timeline(page);
  assert.deepEqual(steps.map((li) => li.className), ['done', 'now', 'next', 'next', 'next', 'next']);
  assert.equal(steps[1].getAttribute('aria-current'), 'step');
  assert.match(page.text('tab-live'), /earliest end \d\d:\d\d/);
  assert.equal(page.$('conn').className, 'conn on');
  assert.equal(page.$('alarm').hidden, true);
  assert.equal(page.$('csv').href, '/api/history.csv?device=D1');
});

test('the boil names the next hop addition and marks the one that was made', async () => {
  const page = await openPage({ state: states.boiling });
  assert.match(page.text('tab-live'), /Boil time left 50 min/);
  assert.match(page.text('tab-live'), /Hops 2\/2 in 50 min/);
  const hops = one(page, 'tab-live', 'thops').children[1].children;
  assert.deepEqual(hops.map((e) => [e.textContent, e.className]), [['60', 'done'], ['10 min', '']]);
});

test('what the Braumeister waits for stands in the band, without anything to close', async () => {
  const page = await openPage({ state: states.mashed });
  assert.equal(page.$('alarm').hidden, false);
  assert.match(page.text('alarm'), /Mashing finished/);
  assert.equal(page.$('alarm').children[0].tagName, 'div'); // nothing to press
  assert.ok(!page.$('dlg').open);
  await page.emit('status', states.resting.devices[0]);
  assert.equal(page.$('alarm').hidden, true);
});

test('a program stopped at the Braumeister', async () => {
  const page = await openPage({ state: states.stopped });
  assert.match(page.text('alarm'), /Program stopped Continue or cancel on the Braumeister\./);
  assert.doesNotMatch(page.text('tab-live'), /earliest end/);
});

test('a connection lost during a program is shown until the Braumeister reports again', async () => {
  const page = await openPage({ state: states.lost });
  assert.equal(page.$('alarm').children[0].className, 'wait lost');
  assert.match(page.text('alarm'), /Braumeister offline .*program was running/);
  assert.equal(page.$('conn').className, 'conn warn');
  assert.match(page.text('tab-live'), /Last data \d\d:\d\d|Last data \d\d\/\d\d/);
  await page.emit('event', { id: 99, t: Date.now(), deviceId: 'D1', type: 'online', severity: 'info', title: { text: 'Braumeister online' } });
  await page.emit('status', states.resting.devices[0]);
  assert.equal(page.$('alarm').hidden, true);
});

test('switching the Braumeister off in manual mode is no alarm', async () => {
  const page = await openPage({ state: states.switchedOff });
  assert.equal(page.$('alarm').hidden, true);
});

test('while the server is not reachable nothing is claimed about the Braumeister', async () => {
  const page = await openPage({ state: states.resting });
  page.stream.onerror();
  assert.equal(page.$('conn').className, 'conn off');
  assert.match(one(page, 'tab-live', 'hero').className, /stale/);
  page.stream.onopen();
  await page.settle();
  assert.equal(page.$('conn').className, 'conn on');
});

test('events are listed newest first and can be cleared', async () => {
  const page = await openPage({ state: states.resting, routes: { 'DELETE /api/events': () => ({}) } });
  const entries = () => tagged(page, 'live-events', 'li').map((li) => li.children[1].children[0].textContent);
  assert.equal(entries()[0], 'Rest 1/2');
  assert.equal(entries().at(-1), 'Braumeister online');
  await page.click(page.button('tab-live', 'Clear'));
  assert.equal(page.sent('DELETE', '/api/events')[0].url, '/api/events?device=D1');
  assert.match(page.text('tab-live'), /No events yet\./);
});

test('an alarm beeps and, if wanted, reaches the system', async () => {
  const alarm = { id: 50, t: Date.now(), deviceId: 'D1', type: 'alarm', alarm: 'hop', severity: 'alarm', title: { text: 'Add hops {n}/{m}', params: { n: 1, m: 2 } }, notify: true };
  const quiet = await openPage({ state: states.boiling });
  await quiet.emit('event', alarm);
  assert.equal(quiet.beeps, 3);
  assert.deepEqual(quiet.notifications, []);
  const told = await openPage({ state: states.boiling, notification: 'granted', storage: { notif: '1', sound: '0' } });
  await told.emit('event', alarm);
  assert.equal(told.beeps, 0);
  assert.equal(told.notifications[0].title, 'Add hops 1/2');
});

test('the chart shows the history', async () => {
  const page = await openPage({ state: states.resting });
  assert.ok(page.$('chart').drawn.some(([call]) => call === 'stroke'));
  const empty = await openPage({ state: { ...states.idle, history: [] } });
  assert.ok(empty.$('chart').drawn.some(([call, value]) => call === 'fillText' && value === 'No measurements yet'));
});

test('the page speaks the language of the browser', async () => {
  const page = await openPage({ state: states.resting, language: 'de-DE' });
  assert.match(page.text('tab-live'), /Rast 1\/2/);
  assert.match(page.text('tab-live'), /Sollwert 63 °C/);
});

// ------------------------------------------------------------------------------------ several Braumeisters

test('with two Braumeisters the band leads to the one that waits', async () => {
  const page = await openPage({ state: states.two, names: { D2: 'Keller' }, storage: { dev: 'D1' } });
  assert.equal(page.$('devsel').hidden, false);
  assert.deepEqual(page.$('devsel').children.map((o) => o.textContent), ['⚠ Keller', 'D1']);
  assert.match(page.text('alarm'), /^Keller: Mashing finished/);
  await page.click(page.$('alarm').children[0]);
  assert.equal(page.$('devsel').children[0].selected, true);
  assert.doesNotMatch(page.text('alarm'), /Keller:/);
});

// ------------------------------------------------------------------------------------ recipes

const saved = { id: 'a1', name: 'Pils', mashIn: 55, rests: [{ temp: 63, min: 40 }], boilMin: 70, boilTemp: 100, hops: [60, 10] };

async function recipes(options = {}) {
  const page = await openPage({ state: states.idle, library: [saved], ...options });
  await page.tab('recipes');
  return page;
}
const slotNames = (page) => tagged(page, 'tab-recipes', 'ol').flatMap((ol) => ol.children.map((li) => li.children[1].children[0].textContent));
const libraryRows = (page) => tagged(page, 'tab-recipes', 'ul').flatMap((ul) => ul.children);
const send = (page) => page.find('tab-recipes', (e) => e.tagName === 'button' && e.textContent === 'Send to Braumeister')[0];

test('the recipes of the Braumeister and of the library', async () => {
  const page = await recipes();
  assert.deepEqual(slotNames(page), ['Altbier', 'Weizen']);
  assert.match(page.text('tab-recipes'), /Mashing 75 min 2 rests Boiling 60 min 2 hop additions/);
  assert.match(page.text('tab-recipes'), /Pils Mashing 40 min 1 rest/);
  assert.equal(send(page), undefined); // nothing to send
});

test('adding, moving and removing change a copy that is sent on request', async () => {
  const job = { state: 'sending', message: { text: 'Clear the recipe list' } };
  const page = await recipes({ routes: { 'PUT /api/devices/D1/recipes': () => job } });
  await page.click(page.button('tab-recipes', 'Add to the Braumeister'));
  assert.deepEqual(slotNames(page), ['Altbier', 'Weizen', 'Pils']);
  await page.click(page.find('tab-recipes', (e) => e.getAttribute('aria-label') === 'Move up')[2]);
  await page.click(page.button('tab-recipes', 'Remove'));
  assert.deepEqual(slotNames(page), ['Pils', 'Weizen']);
  assert.deepEqual(page.sent('PUT', '/api/devices/D1/recipes'), []);
  await page.click(send(page));
  assert.ok(page.$('dlg').open);
  assert.match(page.text('dlg'), /Replace the Recipes on the Braumeister\?.*Pils Weizen/);
  await page.click(page.button('dlg', 'Replace'));
  assert.deepEqual(page.sent('PUT', '/api/devices/D1/recipes')[0].body.recipes.map((r) => r.name), ['Pils', 'Weizen']);
  // the list is still not on the Braumeister: the failure must be said all the same
  await page.emit('job', { state: 'failed', message: { text: 'The Braumeister is no longer reachable' } });
  assert.match(page.text('tab-recipes'), /The Braumeister is no longer reachable/);
  await page.emit('job', { state: 'done', message: { text: 'Transferred' } });
  assert.doesNotMatch(page.text('tab-recipes'), /Transferred/);
});

test('a recipe dragged from the Braumeister into the library is copied there once', async () => {
  const page = await recipes();
  const dragIntoLibrary = async () => {
    const data = {};
    const dataTransfer = { setData: (type, v) => { data[type] = v; }, getData: (type) => data[type], get types() { return Object.keys(data); } };
    await fire(tagged(page, 'tab-recipes', 'ol')[0].children[0], 'dragstart', { dataTransfer });
    await fire(page.find('tab-recipes', (e) => e.tagName === 'section')[0], 'drop', { dataTransfer });
    await page.settle();
  };
  await dragIntoLibrary();
  await dragIntoLibrary();
  assert.equal(page.sent('PUT', '/ui/library').length, 1);
  assert.deepEqual(page.sent('PUT', '/ui/library')[0].body.recipes.map((r) => r.name), ['Pils', 'Altbier']);
  assert.deepEqual(slotNames(page), ['Altbier', 'Weizen']); // the list of the Braumeister is as before
});

test('without a connection the list of the Braumeister is not shown, changes to it are kept', async () => {
  const page = await recipes();
  await page.click(page.button('tab-recipes', 'Remove'));
  await page.emit('status', { ...states.idle.devices[0], online: false });
  assert.deepEqual(slotNames(page), []);
  assert.match(page.text('tab-recipes'), /The Braumeister is not connected\./);
  assert.equal(page.button('tab-recipes', 'Add to the Braumeister').disabled, true);
  assert.equal(send(page), undefined);
  await page.emit('status', states.idle.devices[0]);
  assert.deepEqual(slotNames(page), ['Weizen']);
});

test('discarding restores the list of the Braumeister', async () => {
  const page = await recipes();
  await page.click(page.button('tab-recipes', 'Remove'));
  await page.click(page.button('tab-recipes', 'Discard'));
  assert.deepEqual(slotNames(page), ['Altbier', 'Weizen']);
});

test('nothing is sent while the Braumeister is not ready', async () => {
  const page = await recipes({ state: states.resting });
  assert.match(page.text('tab-recipes'), /Synchronization currently not possible:/);
  await page.click(page.button('tab-recipes', 'Remove'));
  assert.equal(send(page).disabled, true);
});

test('a new recipe starts empty and is saved with a name the Braumeister can show', async () => {
  const page = await recipes({ library: [] });
  await page.click(page.button('tab-recipes', 'New recipe'));
  const inputs = () => tagged(page, 'dlg', 'input');
  assert.ok(inputs().every((i) => i.value === ''));
  const [name, mashIn, boilTemp, boilMin] = inputs();
  await page.input(name, 'Märzen; Ž');
  assert.equal(name.value, 'Märzen Z');
  await page.input(mashIn, '55');
  await page.input(boilTemp, '100');
  await page.input(boilMin, '60');
  await page.click(page.button('dlg', 'Save'));
  const sent = page.sent('PUT', '/ui/library')[0].body;
  assert.equal(sent.revision, 1);
  assert.equal(sent.recipes[0].name, 'Märzen Z');
  assert.ok(!page.$('dlg').open);
  assert.match(page.text('toasts'), /Saved/);
  assert.equal(libraryRows(page).length, 1);
});

test('a recipe the server rejects cannot be saved', async () => {
  const errors = [{ text: 'Boil: temperature missing.' }];
  const page = await recipes({ routes: { 'POST /api/recipes/validate': () => ({ errors, warnings: [] }) } });
  await page.click(page.button('tab-recipes', 'New recipe'));
  await page.click(page.button('dlg', 'Save'));
  assert.ok(page.$('dlg').open);
  assert.match(page.text('dlg'), /Boil: temperature missing\./);
  assert.deepEqual(page.sent('PUT', '/ui/library'), []);
});

test('a recipe of the library is duplicated or, after a question, deleted', async () => {
  const page = await recipes();
  await page.click(one(page, 'tab-recipes', 'rowmain'));
  await page.click(page.button('dlg', 'Duplicate'));
  assert.equal(page.sent('PUT', '/ui/library')[0].body.recipes[1].name, 'Pils 2');
  page.$('dlg').close();
  page.confirm = false;
  await page.click(page.button('tab-recipes', 'Delete'));
  assert.equal(libraryRows(page).length, 2);
  page.confirm = true;
  await page.click(page.button('tab-recipes', 'Delete'));
  assert.equal(libraryRows(page).length, 1);
});

test('a library changed elsewhere is taken over', async () => {
  const other = { ...saved, id: 'b2', name: 'Stout' };
  const page = await recipes({ routes: { 'PUT /ui/library': () => [409, { recipes: [other], revision: 7 }] } });
  await page.click(page.button('tab-recipes', 'Delete'));
  assert.match(page.text('toasts'), /changed elsewhere and reloaded/);
  assert.match(page.text('tab-recipes'), /Stout/);
});

test('the BeerXML import tells what became of each recipe', async () => {
  const found = [
    { name: 'Kölsch', recipe: { ...saved, id: undefined, name: 'Koelsch' }, errors: [], warnings: [{ text: 'Sparging is not stored on the Braumeister.' }] },
    { name: 'Pils', recipe: { ...saved, id: undefined }, errors: [], warnings: [] },
    { name: 'Bock', recipe: saved, errors: [{ text: 'Too many rests.' }], warnings: [] },
  ];
  const page = await recipes({ routes: { 'POST /api/recipes/convert': () => ({ recipes: found }) } });
  const input = tagged(page, 'tab-recipes', 'input').find((i) => i.type === 'file');
  input.files = [{ arrayBuffer: async () => new ArrayBuffer(4) }];
  await fire(input, 'change');
  await page.settle();
  assert.match(page.text('dlg'), /Kölsch imported 1 note .*Pils already there Bock not imported Too many rests\./);
  assert.equal(libraryRows(page).length, 2);
});

test('the search narrows the library', async () => {
  const page = await recipes({ library: [saved, { ...saved, id: 'b2', name: 'Stout' }] });
  const search = tagged(page, 'tab-recipes', 'input').find((i) => i.type === 'search');
  await page.input(search, 'sto');
  assert.equal(libraryRows(page).length, 1);
  await page.input(search, 'xy');
  assert.match(page.text('tab-recipes'), /Nothing found\./);
});

// ------------------------------------------------------------------------------------ settings

async function settings(options) {
  const page = await openPage(options);
  await page.tab('settings');
  return page;
}

test('a single Braumeister needs no name', async () => {
  const page = await settings({ state: states.idle });
  assert.doesNotMatch(page.text('tab-settings'), /Braumeisters/);
  assert.match(page.text('tab-settings'), /Braumeister Setup/);
  assert.match(page.text('tab-settings'), /Version 1\.2\.3/);
});

test('the licenses are listed, their texts joined into paragraphs', async () => {
  const page = await settings({ state: states.idle });
  assert.ok(!page.$('dlg').open);
  await page.click(page.button('tab-settings', 'Licenses'));
  assert.ok(page.$('dlg').open);
  assert.match(page.text('dlg'), /Licenses brauctrl/);
  const texts = page.find('dlg', (e) => e.tagName === 'p' && e.parentNode.tagName === 'details').map((e) => e.textContent);
  assert.deepEqual(texts, ['Permission is hereby granted.', '* one', '* two']);
  await page.click(page.button('dlg', 'Close'));
  assert.ok(!page.$('dlg').open);
});

test('with two Braumeisters each can be named and a lost one removed', async () => {
  const page = await settings({ state: states.twoOneGone, routes: {
    'PUT /api/settings': (body) => body,
    'DELETE /api/devices/D2': () => ({}),
  } });
  const names = tagged(page, 'tab-settings', 'input').filter((i) => i.type === 'text');
  assert.equal(names.length, 2);
  await page.input(names[0], 'Keller', 'change');
  assert.deepEqual(page.sent('PUT', '/api/settings')[0].body.deviceNames, { D1: 'Keller' });
  const bins = page.find('tab-settings', (e) => e.dataset.remove);
  assert.deepEqual(bins.map((b) => [b.dataset.remove, b.hidden]), [['D1', true], ['D2', false]]);
  await page.click(bins[1]);
  assert.equal(page.sent('DELETE', '/api/devices/D2').length, 1);
  assert.equal(page.$('devsel').hidden, true);
});

test('appearance and sound are remembered by the browser', async () => {
  const page = await settings({ state: states.idle });
  const theme = tagged(page, 'tab-settings', 'select')[0];
  await page.input(theme, 'dark', 'change');
  assert.equal(document.documentElement.dataset.theme, 'dark');
  assert.equal(localStorage.getItem('theme'), 'dark');
  const sound = tagged(page, 'tab-settings', 'input').find((i) => i.type === 'checkbox');
  sound.checked = false;
  await fire(sound, 'change');
  assert.equal(localStorage.getItem('sound'), '0');
});

test('background messages are offered in a secure context only', async () => {
  const plain = await settings({ state: states.idle });
  assert.doesNotMatch(plain.text('tab-settings'), /in the background/);
  const secure = await settings({ state: states.idle, secure: true, notification: 'denied' });
  assert.match(secure.text('tab-settings'), /in the background.*Blocked in the browser settings\./);
});

test('the test alarm shows in the band for a moment', async () => {
  const page = await settings({ state: states.idle });
  await page.click(page.button('tab-settings', 'Test alarm'));
  assert.equal(page.beeps, 3);
  assert.match(page.text('alarm'), /Test alarm/);
  await page.runTimers();
  assert.equal(page.$('alarm').hidden, true);
});

test('a countdown to a delayed start shows the steps, and they begin after it', async () => {
  const state = structuredClone(states.resting);
  const [device] = state.devices;
  Object.assign(device.status, { code: 2120, tempC: 34, targetC: 63 });
  device.remainingSec = 1800;
  const page = await openPage({ state });
  const steps = timeline(page);
  assert.equal(steps.length, 6);
  assert.match(page.text('tab-live'), /earliest end \d\d:\d\d/);
});

test('only what went wrong is colored in the event list', async () => {
  const state = structuredClone(states.resting);
  const event = (id, type, severity) => ({ id, device: state.devices[0].id, t: 0, type, severity, title: { text: type } });
  state.events = [event(1, 'alarm', 'alarm'), event(2, 'prompt', 'info'), event(3, 'program_stop', 'info'),
    event(4, 'recipes_failed', 'alarm'), event(5, 'offline', 'alarm')];
  const page = await openPage({ state });
  const colored = [...walk(page.$('tab-live'))].filter((e) => e.className === 'sev-alarm').map((e) => text(e));
  assert.deepEqual(colored.map((line) => line.split(' ').at(-1)).sort(), ['offline', 'recipes_failed']);
});
