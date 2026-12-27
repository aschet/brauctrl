// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// What the pages show, shared by all of them.

// the functions of app.js and the pages that the modules below them call
export const ui = { updateAll() {}, updateHeader() {}, renderRecipes() {} };

// everything the pages show
export const S = {
  tab: 'live',
  devs: {}, names: {}, dev: null, sel: localStorage.getItem('dev'), // the snapshot of each device and the one shown
  lost: false, // the server is not reachable
  events: [], history: [], histDev: null, // the history and the device it belongs to
  recipes: [], libRevision: 0, query: '', // the library and what is searched in it
  plan: null, job: null, // the edited list of the device and the last transfer
  setup: null, version: null, licenses: null, testAlarm: null,
  recipesKey: '', settingsKey: '', // what the pages were drawn from
};
// several devices: S.devs contains the latest snapshot per device id, S.dev is the one shown
export const devName = (d) => S.names[d.id] || d.id;
export function pick() {
  // keep showing the same device; only the very first pick (or a vanished device) takes the most recently seen one
  if (S.sel && S.devs[S.sel]) S.dev = S.devs[S.sel];
  else if (S.dev && S.devs[S.dev.id]) S.dev = S.devs[S.dev.id];
  else S.dev = Object.values(S.devs).sort((a, b) => (b.lastSeen ?? 0) - (a.lastSeen ?? 0))[0] ?? null;
}
export function setSnap(snap) {
  S.devs[snap.id] = snap;
  pick();
}
/** forgets a device that was removed */
export function dropDevice(id) {
  delete S.devs[id];
  delete S.names[id];
  S.events = S.events.filter((e) => e.deviceId !== id);
  if (S.sel === id) { S.sel = null; localStorage.removeItem('dev'); }
  if (S.dev?.id === id) { S.dev = null; S.job = null; }
  pick();
  ui.updateAll();
}

// without a device everything goes
export function dropEvents(id) {
  S.events = S.events.filter((e) => id && e.deviceId && e.deviceId !== id);
  ui.updateAll();
}
