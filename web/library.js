// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// Recipe library of the web interface: the functions that change a list of recipes. The list itself is stored by brauctrl (GET and PUT /ui/library, see app.js). The functions here do
// not touch the DOM.

// limits of the device (see RecipeInput in docs/openapi.yaml)
export const MAX_RESTS = 5;
export const MAX_HOPS = 6;
export const MAX_NAME = 15; // characters of a recipe name
export const MAX_SLOTS = 10; // recipes the device stores

/** random identifier; crypto.randomUUID needs a secure context, which a plain-HTTP LAN address is not */
function newId() {
  const b = crypto.getRandomValues(new Uint8Array(12));
  return [...b].map((x) => x.toString(16).padStart(2, '0')).join('');
}

const intOrNaN = (v) => (v === '' || v === null || v === undefined ? NaN : Number(v));

/** a recipe as it is stored: the name the device can show, whole numbers, hops in descending order */
export function normalize(r) {
  return {
    id: r.id || newId(),
    name: deviceName(r.name),
    mashIn: intOrNaN(r.mashIn),
    rests: (r.rests ?? []).map((x) => ({ temp: intOrNaN(x.temp), min: intOrNaN(x.min) })),
    boilMin: intOrNaN(r.boilMin),
    boilTemp: intOrNaN(r.boilTemp),
    hops: (r.hops ?? []).map(intOrNaN).sort((a, b) => b - a),
    created: r.created || new Date().toISOString(),
    updated: new Date().toISOString(),
  };
}

/** the part of a recipe that is sent to the server for checking and transfer */
export const forDevice = (r) => ({ name: r.name, mashIn: r.mashIn, rests: r.rests, boilMin: r.boilMin, boilTemp: r.boilTemp, hops: r.hops });

// compare recipes the way the device sees them: the name as the device stores it, the program without unused steps
// The name as the device stores it: the same cleaning as the server (SanitizeName), so that a recipe of the library is found again
// in the list the device reports. The device takes every printable character of ISO-8859-1 except ";"; letters outside of it
// become plain letters, other characters are removed, the name is cut at 15 characters.
const BASE_FROM = 'ĀāĂăĄąĆćČčĎďĒēĘęĚěĞğĪīĮįŁłŃńŇňŌōŐőŒœŘřŚśŞşŠšŢţŤťŪūŮůŰűŲųŹźŻżŽž';
const BASE_TO = 'AaAaAaCcCcDdEeEeEeGgIiIiLlNnNnOoOoOoRrSsSsSsTtTtUuUuUuUuZzZzZz';
const BASE = new Map([...BASE_FROM].map((c, i) => [c, BASE_TO[i]]));
BASE.set('\u00a0', ' ');
/** the text with the characters the device takes only; spaces stay where they are, so it can be used while typing */
export const nameChars = (text) => [...String(text ?? '').normalize('NFC')].map((c) => BASE.get(c) ?? c).join('').replace(/[^\x20-\x3a\x3c-\x7e\xa1-\xac\xae-\xff]/g, '');
export const deviceName = (n) => nameChars(n).trim().slice(0, MAX_NAME).trim();
const normName = (n) => deviceName(n).toLowerCase();
export const recKey = (r) => JSON.stringify([normName(r.name), r.mashIn, (r.rests ?? []).filter((x) => x.min > 0).map((x) => [x.temp, x.min]), r.boilMin, r.boilTemp, (r.hops ?? []).filter((x) => x > 0).sort((a, b) => b - a)]);

/** adds a recipe or replaces the one with the same id; returns the stored recipe */
export function upsert(list, r) {
  const rec = normalize(r);
  const i = list.findIndex((x) => x.id === rec.id);
  if (i >= 0) { rec.created = list[i].created; list[i] = rec; } else list.push(rec);
  return rec;
}

export function remove(list, id) {
  const i = list.findIndex((x) => x.id === id);
  if (i >= 0) list.splice(i, 1);
  return i >= 0;
}

/** a recipe of the device list in the form of the library (unused rests and hops left out) */
export const fromDevice = (r) => ({
  name: r.name, mashIn: r.mashIn, rests: (r.rests ?? []).filter((x) => x.min > 0).map((x) => ({ temp: x.temp, min: x.min })),
  boilMin: r.boilMin, boilTemp: r.boilTemp, hops: (r.hops ?? []).filter((x) => x > 0),
});

/** moves the entry at index from to index to (the place it should have afterwards); returns whether anything changed */
export function move(list, from, to) {
  if (from === to || from < 0 || from >= list.length) return false;
  const at = Math.max(0, Math.min(list.length - 1, to));
  const [x] = list.splice(from, 1);
  list.splice(at, 0, x);
  return true;
}

/** the key of a list of recipes in the order of the slots: equal keys = the device would have the same list */
export const listKey = (list) => JSON.stringify(list.map(recKey));
