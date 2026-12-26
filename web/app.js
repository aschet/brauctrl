// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// Web interface of the Braumeister – plain ES modules, no build step. All dynamic text is set via textContent.
// English is the original language: every visible text is written in English and passed through t(); the page is shown
// in the language of the browser when there is a translation for it (locales/<code>.json).

import { upsert, remove, normalize, nameChars, deviceName, recKey, forDevice, fromDevice, move, listKey } from './library.js';
import { programRest } from './estimate.js';

const $ = (sel, root = document) => root.querySelector(sel);

let DICT = {};
let LANG = 'en';
const t = (text, params) => {
  const s = DICT[text] ?? text;
  return params ? s.replace(/\{(\w+)\}/g, (_, k) => tr(params[k] ?? `{${k}}`)) : s;
};
const N_ = (text) => text; // marks a text for extraction; translate it later with t()

// A message of the server is { text, params }: the English text with {placeholders}; a parameter can be a message or a
// list of messages. Anything else is returned as it is.
const tr = (v) => (Array.isArray(v) ? joinMessages(v) : v?.text === undefined ? v : t(v.text, v.params));
// sentences follow each other, other entries are separated by semicolons (like the console output of the program)
const joinMessages = (list) => list.map(tr).reduce((all, s) => (all ? `${all}${all.endsWith('.') ? '' : ';'} ${s}` : s), '');

/** takes the first language of the browser that there is a translation for; English needs none */
async function loadLanguage() {
  for (const tag of navigator.languages) {
    const code = tag.slice(0, 2).toLowerCase();
    if (code !== 'en') {
      const res = await fetch(`locales/${encodeURIComponent(code)}.json`, { cache: 'no-cache' });
      if (!res.ok) continue;
      DICT = await res.json();
    }
    LANG = tag; // numbers and times follow the region as well
    return;
  }
}

function h(tag, props = {}, ...kids) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(props ?? {})) {
    if (v === undefined || v === null || v === false) continue;
    if (k === 'class') el.className = v;
    else if (k.startsWith('on')) el.addEventListener(k.slice(2), v);
    else if (k === 'value') el.value = v;
    else if (k in el && k !== 'list' && k !== 'form') el[k] = v;
    else el.setAttribute(k, v === true ? '' : v);
  }
  for (const kid of kids.flat()) {
    if (kid === null || kid === undefined || kid === false) continue;
    el.append(kid.nodeType ? kid : document.createTextNode(String(kid)));
  }
  return el;
}

// content of an element: skip empty entries (native replaceChildren would print “null”)
const fill = (el, ...kids) => el.replaceChildren(...kids.flat().filter((k) => k !== null && k !== undefined && k !== false));

async function api(path, { method = 'GET', body, raw } = {}) {
  // raw: a document that is sent as it is, { type: Content-Type, data: bytes }
  let res;
  try {
    res = await fetch(path, {
      method,
      headers: raw ? { 'Content-Type': raw.type } : body !== undefined ? { 'Content-Type': 'application/json' } : undefined,
      body: raw ? raw.data : body !== undefined ? JSON.stringify(body) : undefined,
      cache: 'no-store',
    });
  } catch { // the browser's own message ("Failed to fetch") says nothing to the user
    throw Object.assign(new Error(t('Server not reachable')), { data: {}, status: 0 });
  }
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    const code = res.status;
    const message = data.error ? tr(data.error) : t('Server error ({code})', { code });
    throw Object.assign(new Error(message), { data, status: code });
  }
  return data;
}

function toast(text, err = false) {
  const el = h('div', { class: 'toast' + (err ? ' err' : '') }, text);
  $('#toasts').append(el);
  setTimeout(() => el.remove(), err ? 7000 : 3500);
}

const num = (v, d = 1) => (v === null || v === undefined ? '–' : new Intl.NumberFormat(LANG, { minimumFractionDigits: d, maximumFractionDigits: d }).format(v));
const degrees = (v) => `${num(v, Number.isInteger(v) ? 0 : 1)} °C`;
const fmtMin = (m) => (m < 60 ? `${m} min` : `${Math.floor(m / 60)} h ${String(m % 60).padStart(2, '0')} min`);
// a time that is left, in whole minutes; a started minute counts
const fmtDur = (s) => (s === null || s === undefined ? '–' : fmtMin(Math.max(0, Math.ceil(s / 60))));
// always 24 hours: a page does not learn the time format set in the system, only the language of the browser
const fmtClock = (ms) => new Date(ms).toLocaleTimeString(LANG, { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' });
const has = (v) => v !== null && v !== undefined;
// time of an event, with the date for earlier days
const fmtStamp = (ms) => (new Date(ms).toDateString() === new Date().toDateString() ? fmtClock(ms)
  : `${new Date(ms).toLocaleDateString(LANG, { day: '2-digit', month: '2-digit' })} ${fmtClock(ms)}`);

// ------------------------------------------------------------------------------------ state

const MAX_SLOTS = 10; // recipe slots of the device
const MAX_NAME = 15; // characters of a recipe name on the device
const S = { libRevision: 0, dev: null, devs: {}, names: {}, sel: localStorage.getItem('dev'), recipes: [], events: [], history: [], setup: null, seenEvent: null, job: null, tab: 'live' };
// several devices: S.devs contains the latest snapshot per device id, S.dev is the one shown
const devName = (d) => S.names[d.id] || d.id;
function pick() {
  // keep showing the same device; only the very first pick (or a vanished device) takes the most recently seen one
  if (S.sel && S.devs[S.sel]) S.dev = S.devs[S.sel];
  else if (S.dev && S.devs[S.dev.id]) S.dev = S.devs[S.dev.id];
  else S.dev = Object.values(S.devs).sort((a, b) => (b.lastSeen ?? 0) - (a.lastSeen ?? 0))[0] ?? null;
}
function setSnap(snap) {
  S.devs[snap.id] = snap;
  pick();
}
/** forgets a device that was removed */
function dropDevice(id) {
  delete S.devs[id];
  delete S.names[id];
  S.events = S.events.filter((e) => e.deviceId !== id);
  for (const [key, ev] of notices) if (ev.deviceId === id) notices.delete(key);
  renderPopup();
  if (S.sel === id) { S.sel = null; localStorage.removeItem('dev'); }
  if (S.dev?.id === id) { S.dev = null; S.job = null; }
  pick();
  updateAll();
}
const prefs = {
  get sound() { return localStorage.getItem('sound') !== '0'; },
  set sound(v) { localStorage.setItem('sound', v ? '1' : '0'); },
  get theme() { return localStorage.getItem('theme') ?? 'system'; },
  set theme(v) { localStorage.setItem('theme', v); },
  get notif() { return localStorage.getItem('notif') === '1'; },
  set notif(v) { localStorage.setItem('notif', v ? '1' : '0'); },
};

// ------------------------------------------------------------------------------------ light / dark

const darkSystem = window.matchMedia('(prefers-color-scheme: dark)');
function applyTheme() {
  const theme = prefs.theme === 'system' ? (darkSystem.matches ? 'dark' : 'light') : prefs.theme;
  document.documentElement.dataset.theme = theme;
  drawChart(); // the chart takes its colors when it is drawn
}

// ------------------------------------------------------------------------------------ alarm sound / notifications

// A browser plays sound only after the page was touched once; until then the context stays suspended.
let audio = null;
function unlockSound() {
  if (!prefs.sound) return;
  try {
    audio ??= new AudioContext();
    if (audio.state !== 'running') audio.resume().then(updateAll).catch(() => {});
  } catch { /* no audio */ }
}

function beep() {
  if (navigator.userActivation?.hasBeenActive ?? true) navigator.vibrate?.([300, 150, 300]); // refused before the first tap
  if (!prefs.sound || audio?.state !== 'running') return;
  for (let i = 0; i < 3; i++) {
    const o = audio.createOscillator(), g = audio.createGain();
    o.frequency.value = 880; o.connect(g); g.connect(audio.destination);
    const t0 = audio.currentTime + i * 0.35;
    g.gain.setValueAtTime(0.0001, t0); g.gain.exponentialRampToValueAtTime(0.5, t0 + 0.02); g.gain.exponentialRampToValueAtTime(0.0001, t0 + 0.28);
    o.start(t0); o.stop(t0 + 0.3);
  }
}

function systemNotify(ev) {
  if (!prefs.notif || !('Notification' in window) || Notification.permission !== 'granted') return;
  try { new Notification(tr(ev.title), { body: tr(ev.message) ?? '', icon: 'icon.svg', tag: 'bm-' + (ev.alarm ?? ev.type), silent: !prefs.sound }); } catch { /* this browser does not allow it */ }
}

// ------------------------------------------------------------------------------------ popup

// What went wrong stays on the screen until it is closed: one entry per device and kind, the newest first. What the device
// waits for is shown by the bar below the header until it is confirmed at the device; start and end of a program are only
// entries of the event list.
const notices = new Map();
const WAITING = ['alarm', 'alarm_repeat', 'prompt'];
const NO_POPUP = [...WAITING, 'program_start', 'program_end'];
function showNotice(ev) {
  if (NO_POPUP.includes(ev.type)) return;
  const key = `${ev.type === 'online' ? 'offline' : ev.type} ${ev.deviceId}`;
  notices.delete(key);
  notices.set(key, ev);
  renderPopup();
}

// what waits for the user looks different from what went wrong
const toneOf = (ev) => ([...WAITING, 'program_stop'].includes(ev.type) ? 'ev-wait' : 'sev-' + ev.severity);

// a notice about a device that is not on screen names it
const otherDevice = (id) => (id && id !== S.dev?.id && S.devs[id] ? `${devName(S.devs[id])}: ` : '');

function renderPopup() {
  const dlg = $('#popup');
  if (!notices.size) { if (dlg.open) dlg.close(); return; }
  fill(dlg,
    ...[...notices.values()].reverse().map((ev) => h('div', { class: `notice ${toneOf(ev)}` },
      h('time', {}, fmtStamp(ev.t)), h('strong', {}, otherDevice(ev.deviceId) + tr(ev.title)), ev.message ? h('p', {}, tr(ev.message)) : null)),
    h('div', { class: 'dlg-actions' }, h('button', { class: 'btn', autofocus: true, onclick: () => dlg.close() }, t('OK'))));
  if (!dlg.open) dlg.showModal();
}

/** shows what happened while the page had no connection, for example with the screen of the phone off */
function showMissed(events) {
  const last = Math.max(0, ...events.map((ev) => ev.id));
  if (S.seenEvent !== null) for (const ev of events) if (ev.id > S.seenEvent && ev.notify) showNotice(ev);
  S.seenEvent = last;
}

// ------------------------------------------------------------------------------------ page: brew (live)

// Rebuilding a page empties it for a moment, which makes the browser jump to the top. The page keeps its height while it is
// rebuilt and the scroll position is set again afterwards.
function keepScroll(fn) {
  const y = window.scrollY, el = document.documentElement;
  el.style.minHeight = `${el.scrollHeight}px`;
  try { return fn(); } finally {
    window.scrollTo(0, y);
    requestAnimationFrame(() => { window.scrollTo(0, y); el.style.minHeight = ''; });
  }
}

const slot = (id, cls = '') => h('div', { id: `live-${id}`, class: `slot-${id} ${cls}` });

// The page is built once; afterwards each part is replaced only when what it shows has changed, so that fields keep
// their value and the page does not move.
function part(id, key, build) {
  const el = $(`#live-${id}`);
  if (!el) return;
  if (key !== null && el.dataset.key === key) return;
  el.dataset.key = key ?? '';
  fill(el, build());
}

function skeleton(root) {
  if (root.dataset.built) return;
  root.dataset.built = '1';
  const chart = h('section', { class: 'panel slot-chart' },
    h('div', { class: 'panel-head' }, h('h2', {}, t('Temperature History')), h('a', { id: 'csv', class: 'linkbtn', download: '', title: t('Download CSV'), 'aria-label': t('Download CSV'), innerHTML: ICON_DOWNLOAD })),
    h('canvas', { id: 'chart', class: 'chart' }),
    h('div', { class: 'legend' }, h('span', {}, h('i', { class: 'key temp' }), t('Actual value')), h('span', {}, h('i', { class: 'key target' }), t('Setpoint'))));
  root.replaceChildren(
    h('div', { class: 'col' }, slot('hero'), chart),
    h('div', { class: 'col' }, slot('steps'), slot('events')));
}

function renderLive() {
  const root = $('#tab-live');
  const d = S.dev;
  if (!d) {
    delete root.dataset.built;
    fill(root, setupPanel(t('No Braumeister has connected yet.')));
    return;
  }
  skeleton(root);
  $('#csv').href = `/api/history.csv?device=${encodeURIComponent(d.id)}`;
  part('hero', null, () => hero(d));
  part('steps', null, () => timeline(d));
  const events = S.events.filter((e) => !e.deviceId || e.deviceId === d.id); // the page belongs to one device
  part('events', [d.id, events.length, events[0]?.id].join('|'), () => h('section', { class: 'panel' },
    h('div', { class: 'panel-head' }, h('h2', {}, t('Events')), events.length ? h('button', { class: 'linkbtn', onclick: clearEvents }, t('Clear')) : null),
    h('div', { class: 'events' }, eventList(events.slice(0, 30)))));
  drawChart();
}

function hero(d) {
  const st = d.status;
  const target = has(st?.targetC) && st.targetC !== 0 ? st.targetC : null;
  // while the boil timer runs the device regulates only slightly: the setpoint may never be reached
  const boiling = st?.code >= 3020 && st.code < 3400;
  const heating = !boiling && st?.heater === 'on' && target !== null && has(st.tempC) && target > st.tempC + 0.5;
  // pump and heater: a lamp and the name; the state in words only for screen readers and as a tooltip
  const word = { on: t('on'), paused: t('pause'), off: t('off') };
  const out = (label, state) => h('span', { class: `out ${state ?? ''}`, role: 'img', title: `${label}: ${word[state] ?? '–'}`, 'aria-label': `${label}: ${word[state] ?? '–'}` }, label);
  // three fields that keep their places, from near to far: the setpoint, the running step, what comes after it.
  // A field without a value shows a dash, so that nothing moves.
  const field = ([label, value], more) => h('div', {}, h('dt', {}, label ?? '\u00a0'), h('dd', {}, value ?? '–'),
    h('dd', { class: 'more' }, more ?? '\u00a0'));
  const step = has(d.remainingSec) ? [remainingLabel(st?.code), fmtDur(d.remainingSec)]
    : heating ? [t('Setpoint in'), fmtSpan(((target - st.tempC) / d.heatingRate) * 60)] : [];
  const mashSec = forecast(d)?.mashSec;
  const after = d.hop ? nextHop(d) : has(mashSec) ? [t('Mash time left'), fmtSpan(mashSec)] : [];
  return h('section', { class: 'hero' + (d.online && !S.lost ? '' : ' stale') },
    h('h2', {}, d.state ? stateTitle(d) : '–', d.state?.guess ? ' ?' : null),
    h('div', { class: 'reading' },
      h('div', { class: 'big' }, num(st?.tempC), h('small', {}, '°C')),
      h('dl', {},
        field([t('Setpoint'), target !== null ? degrees(target) : null], heating ? `${num(d.heatingRate)} °C/min` : null),
        field(step),
        field(after))),
    has(d.progressPct) ? h('div', { class: 'bar', title: `${d.progressPct} %` }, h('i', { style: `width:${d.progressPct}%` })) : null,
    // the recipe on the left, pump and heater on the right
    h('div', { class: 'hero-foot' },
      h('span', { class: 'info' }, [(S.lost || !d.online) && d.lastSeen ? t('Last data {time}', { time: fmtStamp(d.lastSeen) }) : null,
        d.recipeName].filter(Boolean).map((part) => h('span', {}, part))),
      h('div', { class: 'outs' }, out(t('Pump'), st?.pump), out(t('Heater'), st?.heater))));
}

/** label and value of the next hop addition, shown like the time that is left */
function nextHop(d) {
  if (d.hop.index === null) return [t('Hop additions'), t('all added')];
  const m = (d.recipes?.slots?.find((x) => x.slot === d.recipeSlot)?.hops ?? []).length;
  const which = { n: d.hop.index + 1, m: m || '?' };
  const min = d.hop.minutesToNext ?? 0;
  return [t('Hops {n}/{m}', which), min > 0 ? t('in {time}', { time: fmtMin(min) }) : t('now')];
}

const remainingLabel = (code) => (code >= 2800 && code < 2900 ? t('Rest time left') : code >= 3000 && code < 3400 ? t('Boil time left') : t('Time left'));

// ---- brew timeline: the stages of the running recipe, derived from the state code (see docs/DEVICE-PROTOCOL.md)

const fmtSpan = (sec) => fmtMin(Math.max(1, Math.round(sec / 60)));

function brewStages(r) {
  const rests = (r.rests ?? []).filter((x) => x.min > 0);
  const hops = (r.hops ?? []).filter((x) => x > 0).sort((a, b) => b - a);
  return [
    { id: 'heat', label: t('Mash-in'), deg: `${r.mashIn} °C`, temp: r.mashIn },
    ...rests.map((x, i) => ({ id: `rest${i}`, label: t('Rest {n}', { n: i + 1 }), deg: `${x.temp} °C`, dur: `${x.min} min`, min: x.min, rest: i, temp: x.temp })),
    { id: 'malt', label: t('Lautering') },
    { id: 'boil', label: t('Boil'), deg: `${r.boilTemp} °C`, dur: `${r.boilMin} min`, min: r.boilMin, hops, temp: r.boilTemp },
    { id: 'end', label: t('Done') },
  ];
}

/** the title of the status: the rest counted like the hop additions; while the alarm above says what to do, the step */
function stateTitle(d) {
  const rec = d.recipes?.slots?.find((x) => x.slot === d.recipeSlot);
  const stages = d.running && rec ? brewStages(rec) : [];
  const step = stages[currentStage(d, stages)];
  if (step?.rest !== undefined) {
    const which = { n: step.rest + 1, m: stages.filter((x) => x.rest !== undefined).length };
    if (d.status.code === 2820) return t('Rest {n}/{m}', which);
    if (d.status.code === 2810) return t('Heating to rest {n}/{m}', which);
  }
  // the bar below the header names what the device waits for (a hop addition with its number), the status the stage
  return step && d.waiting?.title.text.startsWith(d.state.text.text) ? step.label : tr(d.state.text);
}

/** index of the stage the device is in now (or -1 when it cannot be told) */
function currentStage(d, stages) {
  const code = d.status?.code;
  const restIdx = stages.filter((x) => x.rest !== undefined);
  const at = (id) => stages.findIndex((x) => x.id === id);
  if (code >= 2300 && code < 2800) return at('heat');
  if (code >= 2800 && code < 2900) {
    if (!restIdx.length) return -1;
    let n = Math.max(0, (d.restNumber ?? 0) - (code === 2820 || code === 2801 ? 1 : 0));
    if (Number.isInteger(d.restIndex)) return at(`rest${Math.min(d.restIndex, restIdx.length - 1)}`); // exact: the device tells which rest
    if (code === 2820) { // the step length is known: prefer the one rest that matches it
      const m = restIdx.filter((x) => x.min * 60 === d.status.stepSeconds);
      if (m.length === 1) n = m[0].rest;
    }
    return at(`rest${Math.min(n, restIdx.length - 1)}`);
  }
  if (code >= 2900 && code < 3000) return at('malt');
  if (code >= 3000 && code < 3400) return at('boil'); // heating to the boil and boiling
  if (code >= 3400) return at('end');
  return -1;
}

// Where the running program stands in its recipe and how long its parts take at least.
function forecast(d) {
  const rec = d.recipes?.slots?.find((x) => x.slot === d.recipeSlot);
  if (!d.running || !rec) return null;
  const stages = brewStages(rec);
  const cur = currentStage(d, stages);
  if (cur < 0) return null;
  const left = d.remainingSec;
  const secondsTo = (part) => programRest(part, cur, d.status.tempC, left, d.heatingRate, d.status.targetC || null);
  // the program waits at every confirmation, so these are the shortest times; none while it is stopped at the device
  const timed = !d.status.pausedDialog && stages[cur].id !== 'end';
  const lastRest = stages.map((x) => x.rest !== undefined).lastIndexOf(true);
  return { stages, cur, left,
    mashSec: timed && cur <= lastRest ? secondsTo(stages.slice(0, lastRest + 1)) : null,
    sec: timed ? secondsTo(stages) : null };
}

function timeline(d) {
  const f = forecast(d);
  if (!f) return null;
  const { stages, cur, left } = f;
  const boilLeft = stages[cur].id === 'boil' ? left : null;
  const eta = has(f.sec) ? h('span', { class: 'note eta' }, t('earliest end {clock}', { clock: fmtClock(Date.now() + f.sec * 1000) })) : null;
  return h('section', { class: 'panel' },
    h('div', { class: 'panel-head' }, h('h2', {}, t('Steps')), eta),
    h('ol', { class: 'tl' }, stages.map((x, i) => {
      const state = i < cur ? 'done' : i === cur ? 'now' : 'next';
      return h('li', { class: state, 'aria-current': state === 'now' ? 'step' : undefined },
        h('span', { class: 't' }, x.label),
        h('span', { class: 'd' }, x.deg ?? ''),
        h('span', { class: 'd' }, x.dur ?? ''), // as in the recipe: what is left stands with the setpoint
        x.hops?.length ? h('span', { class: 'thops' }, h('span', {}, t('Hop additions')),
          h('span', {}, x.hops.flatMap((m, j) => [j ? ', ' : null,
            h('span', { class: state === 'done' || (has(boilLeft) && boilLeft < m * 60) ? 'done' : '' }, j < x.hops.length - 1 ? m : t('{n} min', { n: m }))]))) : null);
    })));
}

// one brew day: the chart starts with the first value of this span, at least half an hour wide
const HISTORY_MINUTES = 360;
function drawChart() {
  const cv = $('#chart');
  if (!cv) return;
  const cssW = cv.clientWidth, cssH = cv.clientHeight;
  if (!cssW || !cssH) return;
  const dpr = window.devicePixelRatio || 1;
  if (cv.width !== Math.round(cssW * dpr) || cv.height !== Math.round(cssH * dpr)) { cv.width = Math.round(cssW * dpr); cv.height = Math.round(cssH * dpr); }
  const ctx = cv.getContext('2d');
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  const css = getComputedStyle(document.documentElement);
  const v = (n) => css.getPropertyValue(n).trim();
  const W = cssW, H = cssH, padL = 36, padR = 10, padT = 10, padB = 24;
  ctx.clearRect(0, 0, W, H);
  const pts = S.history;
  ctx.font = `12px ${css.getPropertyValue('--font')}`; ctx.fillStyle = v('--muted'); ctx.textBaseline = 'middle';
  if (pts.length < 2) { ctx.textAlign = 'center'; ctx.fillText(t('No measurements yet'), W / 2, H / 2); return; }
  const t1 = Date.now(), t0 = Math.min(pts[0].t, t1 - 30 * 60000);
  const temps = pts.flatMap((p) => [p.temp, p.target]).filter((x) => has(x) && x > 0);
  const step = 10;
  const lo = Math.floor(Math.min(20, ...temps) / step) * step, hi = Math.ceil(Math.max(50, ...temps) / step) * step;
  const X = (ms) => padL + ((ms - t0) / (t1 - t0)) * (W - padL - padR);
  const Y = (val) => H - padB - ((val - lo) / (hi - lo)) * (H - padB - padT);
  // grid and value axis: at most six labels
  const every = Math.max(step, Math.ceil((hi - lo) / 5 / step) * step);
  ctx.strokeStyle = v('--line'); ctx.lineWidth = 1; ctx.textAlign = 'right';
  for (let g = lo; g <= hi; g += every) {
    const y = Math.round(Y(g)) + .5;
    ctx.beginPath(); ctx.moveTo(padL, y); ctx.lineTo(W - padR, y); ctx.stroke();
    ctx.fillText(`${g}°`, padL - 6, y);
  }
  // time axis: whole hours or half hours, as many as fit
  const spans = [10, 15, 30, 60, 120, 180, 360, 720].map((m) => m * 60000);
  const wanted = Math.max(2, Math.floor((W - padL - padR) / 90));
  const tick = spans.find((s) => (t1 - t0) / s <= wanted) ?? spans.at(-1);
  ctx.textAlign = 'center'; ctx.textBaseline = 'alphabetic';
  const off = new Date(t0).getTimezoneOffset() * 60000;
  for (let ms = Math.ceil((t0 - off) / tick) * tick + off; ms <= t1; ms += tick) {
    const x = X(ms);
    if (x < padL + 14 || x > W - padR - 14) continue;
    ctx.fillText(fmtClock(ms), x, H - 6);
  }
  const path = (key, stepped) => {
    ctx.beginPath();
    let pen = false, lastY = 0;
    for (const p of pts) {
      const val = p[key];
      if (!has(val) || (key === 'target' && val <= 0)) { pen = false; continue; }
      const x = X(p.t), y = Y(val);
      if (!pen) ctx.moveTo(x, y); else { if (stepped) ctx.lineTo(x, lastY); ctx.lineTo(x, y); }
      pen = true; lastY = y;
    }
  };
  ctx.lineJoin = 'round'; ctx.lineCap = 'round';
  path('target', true); ctx.strokeStyle = v('--c-target'); ctx.lineWidth = 2; ctx.setLineDash([6, 5]); ctx.stroke(); ctx.setLineDash([]);
  path('temp', false); ctx.strokeStyle = v('--c-temp'); ctx.lineWidth = 2.5; ctx.stroke();
  const last = [...pts].reverse().find((p) => has(p.temp));
  if (last) { ctx.fillStyle = v('--c-temp'); ctx.beginPath(); ctx.arc(X(last.t), Y(last.temp), 4, 0, Math.PI * 2); ctx.fill(); }
}
window.addEventListener('resize', () => drawChart());

async function loadHistory() {
  S.histDev = S.dev?.id;
  try { S.history = S.dev ? (await api(`/api/history?minutes=${HISTORY_MINUTES}&device=${encodeURIComponent(S.dev.id)}`)).points : []; } catch { S.history = []; }
  drawChart();
}

// without a device everything goes
function dropEvents(id) {
  S.events = S.events.filter((e) => id && e.deviceId && e.deviceId !== id);
  updateAll();
}
async function clearEvents() {
  const id = S.dev.id;
  try { await api(`/api/events?device=${encodeURIComponent(id)}`, { method: 'DELETE' }); dropEvents(id); } catch (e) { toast(e.message, true); }
}

function eventList(list) {
  if (!list.length) return h('p', { class: 'note' }, t('No events yet.'));
  return h('ul', {}, list.map((e) => h('li', { class: toneOf(e) },
    h('time', {}, fmtStamp(e.t)),
    h('div', {}, h('b', {}, tr(e.title)), e.message ? h('span', {}, tr(e.message)) : null))));
}

// ------------------------------------------------------------------------------------ recipes: shared helpers

const emptyRecipe = () => ({ name: '', mashIn: NaN, rests: [], boilMin: NaN, boilTemp: NaN, hops: [] }); // NaN: not filled in

/** whether every field of the editor has a value */
const isFilled = (r) => !!r.name.trim() && [r.mashIn, r.boilMin, r.boilTemp, ...r.rests.flatMap((x) => [x.temp, x.min]), ...r.hops].every(Number.isFinite);

/** whether the library contains this recipe of the device */
const inLibrary = (r) => S.recipes.some((x) => recKey(x) === recKey(r));

// The library is stored by brauctrl (/ui/library). The list is kept in S.recipes; a change is saved with the revision
// that was read. When another browser has saved in between, the server refuses the change and sends its library.
async function fetchLibrary() {
  const doc = await api('/ui/library');
  S.recipes = doc.recipes; S.libRevision = doc.revision;
}

let saving = Promise.resolve(); // saves run one after the other, each with the revision of the one before
function persist() {
  const recipes = JSON.parse(JSON.stringify(S.recipes));
  saving = saving.then(async () => {
    try {
      const doc = await api('/ui/library', { method: 'PUT', body: { revision: S.libRevision, recipes } });
      S.libRevision = doc.revision;
    } catch (e) {
      if (e.status === 409) {
        S.recipes = e.data.recipes; S.libRevision = e.data.revision; rerenderRecipePages();
        toast(t('The library was changed elsewhere and reloaded. Repeat your change.'), true);
      } else {
        toast(e.message, true);
        try { await fetchLibrary(); rerenderRecipePages(); } catch { /* the server is not reachable */ }
      }
    }
  });
  return saving;
}

const rerenderRecipePages = () => { if (S.tab === 'recipes') renderRecipes(); };

/** total duration of mashing and boiling, without heating up; '' while the values are incomplete */
function totalText(r) {
  const mins = [...(r.rests ?? []).filter((x) => x.min > 0).map((x) => x.min), r.boilMin];
  if (mins.some((m) => !Number.isFinite(m))) return '';
  const total = mins.reduce((a, m) => a + m, 0);
  return total ? fmtSpan(total * 60) : '';
}

const svg = (d) => `<svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${d}</svg>`;
const ICON_ADD = svg('<path d="M12 5v14M5 12h14"/>');
const ICON_UP = svg('<path d="m6 15 6-6 6 6"/>');
const ICON_DOWN = svg('<path d="m6 9 6 6 6-6"/>');
const ICON_X = svg('<path d="M6 6l12 12M18 6 6 18"/>');
const ICON_CHECK = svg('<path d="m5 13 4 4L19 7"/>');
const ICON_DOWNLOAD = svg('<path d="M12 4v11M7 10l5 5 5-5M5 20h14"/>');
function iconBtn(icon, label, onclick, disabled = false, cls = '') {
  return h('button', { class: `icon ${cls}`, title: label, 'aria-label': label, onclick, disabled, innerHTML: icon }); // static markup defined above
}

/** checks a recipe against the limits of the device; resolves to { errors, warnings } */
const validate = (r) => api('/api/recipes/validate', { method: 'POST', body: forDevice(r) });

function copyToLibrary(r) {
  upsert(S.recipes, { ...fromDevice(r) });
  persist();
  toast(t('Copied to the library'));
  rerenderRecipePages();
}

// The editor, for a recipe of the library or, with toSlot, for one in a slot of the device (kept in the working copy of the
// device list until it is sent).
function editRecipe(rec, toSlot) {
  const r = structuredClone(rec ?? emptyRecipe());
  r.name = deviceName(r.name);
  const dlg = $('#dlg');
  const msgs = h('div', {});
  let timer;
  const total = h('p', { class: 'note' });
  const check = () => {
    total.textContent = totalText(r);
    clearTimeout(timer);
    if (!isFilled(r)) { msgs.replaceChildren(); save.disabled = false; return; }
    timer = setTimeout(async () => {
      try {
        const v = await validate(r);
        msgs.replaceChildren(...v.errors.map((m) => h('p', { class: 'msg err' }, tr(m))), ...v.warnings.map((m) => h('p', { class: 'msg warn' }, tr(m))));
        save.disabled = v.errors.length > 0;
      } catch { /* ignore */ }
    }, 250);
  };
  const field = (get, set, label) => h('input', { type: 'number', inputMode: 'numeric', step: 1, value: Number.isFinite(get()) ? get() : '', 'aria-label': label, oninput: (e) => { set(e.target.value === '' ? NaN : Number(e.target.value)); check(); } });
  const restsBox = h('div', {});
  const hopsBox = h('div', {});
  // what the device cannot show does not get into the field: umlauts are written out, other characters are left out
  const typeName = (e) => {
    const el = e.target;
    const clean = nameChars(el.value).slice(0, MAX_NAME);
    if (clean !== el.value) {
      const at = nameChars(el.value.slice(0, el.selectionStart)).length; // the cursor stays behind what was typed
      el.value = clean;
      el.setSelectionRange(at, at);
    }
    r.name = clean;
    check();
  };
  // one line per value, all below each other: label | input unit [| input unit] | remove
  const unit = (text) => h('span', { class: 'unit' }, text);
  const line = (label, ...cells) => h('div', { class: 'eline' }, h('span', { class: 'elabel' }, label), h('span', { class: 'cells' }, ...cells));
  const del = (fn) => h('button', { class: 'icon', type: 'button', 'aria-label': t('Remove'), title: t('Remove'), onclick: fn, innerHTML: ICON_X });
  const drawRests = () => {
    restsBox.replaceChildren(...r.rests.map((x, i) => line(t('Rest {n}', { n: i + 1 }),
      field(() => x.temp, (v) => { x.temp = v; }, t('Rest {n} temperature', { n: i + 1 })), unit('°C'),
      field(() => x.min, (v) => { x.min = v; }, t('Rest {n} minutes', { n: i + 1 })), unit('min'),
      del(() => { r.rests.splice(i, 1); drawRests(); check(); }))));
    if (r.rests.length < 5) restsBox.append(h('button', { class: 'linkbtn addbtn', onclick: () => { r.rests.push({ temp: NaN, min: NaN }); drawRests(); check(); } }, t('+ Rest')));
  };
  const drawHops = () => {
    hopsBox.replaceChildren(...r.hops.map((x, i) => line(t('Hops {n}', { n: i + 1 }),
      field(() => x, (v) => { r.hops[i] = v; }, t('Hops {n}', { n: i + 1 })), unit(t('min before the end')),
      del(() => { r.hops.splice(i, 1); drawHops(); check(); }))));
    if (r.hops.length < 6) hopsBox.append(h('button', { class: 'linkbtn addbtn', onclick: () => { r.hops.push(NaN); drawHops(); check(); } }, t('+ Hops')));
  };
  const save = h('button', { class: 'btn', onclick: async () => {
    try {
      const v = await validate(r);
      if (v.errors.length) { msgs.replaceChildren(...v.errors.map((m) => h('p', { class: 'msg err' }, tr(m)))); return; }
      dlg.close();
      if (toSlot) {
        toSlot(forDevice(normalize(r)));
        if (v.warnings.length) toast(tr(v.warnings[0]));
      } else {
        upsert(S.recipes, r); persist();
        toast(v.warnings.length ? tr(v.warnings[0]) : t('Saved'));
      }
      rerenderRecipePages();
    } catch (e) { msgs.replaceChildren(h('p', { class: 'msg err' }, e.message)); }
  } }, t('Save'));
  drawRests(); drawHops();
  fill(dlg,
    h('h3', { tabIndex: -1, autofocus: !!rec }, rec ? t('Edit Recipe') : t('New Recipe')),
    line(t('Name'), h('input', { type: 'text', value: r.name, maxLength: MAX_NAME, placeholder: t('Up to {max} characters', { max: MAX_NAME }), autofocus: !rec, 'aria-label': t('Name'), oninput: typeName })),
    line(t('Mash-in'), field(() => r.mashIn, (v) => { r.mashIn = v; }, t('Mash-in')), unit('°C')),
    restsBox,
    line(t('Boil'), field(() => r.boilTemp, (v) => { r.boilTemp = v; }, t('Boil temperature')), unit('°C'), field(() => r.boilMin, (v) => { r.boilMin = v; }, t('Boil time')), unit('min')),
    hopsBox,
    total,
    msgs,
    h('div', { class: 'dlg-actions' },
      toSlot && !inLibrary(rec) ? h('button', { class: 'btn secondary first', onclick: () => { dlg.close(); copyToLibrary(rec); } }, t('Copy to library')) : null,
      rec && !toSlot ? h('button', { class: 'btn secondary first', onclick: () => {
        const { id, created, updated, ...copy } = rec;
        const dup = upsert(S.recipes, { ...copy, name: `${rec.name.slice(0, MAX_NAME - 2)} 2` });
        persist(); dlg.close(); rerenderRecipePages(); editRecipe(dup);
      } }, t('Duplicate')) : null,
      // the two stay together when the line is too narrow for all buttons
      h('span', { class: 'pair' }, h('button', { class: 'btn secondary', onclick: () => dlg.close() }, t('Cancel')), save)));
  dlg.showModal();
  check();
}

// ------------------------------------------------------------------------------------ page: recipes

/** adds the recipes that passed the check of the server and are not in the library yet; returns one result per recipe */
function addToLibrary(found) {
  const results = found.map((f) => {
    const status = f.errors.length ? 'invalid' : inLibrary(f.recipe) ? 'duplicate' : 'added';
    if (status === 'added') upsert(S.recipes, f.recipe);
    return { ...f, status };
  });
  persist();
  return results;
}

/** reads a BeerXML document; the server converts it */
const readRecipeFile = async (bytes) => (await api('/api/recipes/convert', { method: 'POST', raw: { type: 'application/xml', data: bytes } })).recipes;

async function importFile(e) {
  const f = e.target.files[0];
  e.target.value = '';
  if (!f) return;
  try {
    const results = addToLibrary(await readRecipeFile(new Uint8Array(await f.arrayBuffer())));
    renderRecipes();
    showImportResult(results);
  } catch (err) { toast(err.message, true); }
}

const STATUS_TEXT = { added: N_('imported'), duplicate: N_('already there'), invalid: N_('not imported') };
function showImportResult(results) {
  const dlg = $('#dlg');
  fill(dlg,
    h('h3', {}, t('Import')),
    h('ul', { class: 'importlist' }, results.map((r) => h('li', {},
      h('div', { class: 'row between' }, h('strong', {}, r.name), h('span', { class: `tag ${r.status}` }, t(STATUS_TEXT[r.status]))),
      r.errors.map((m) => h('p', { class: 'msg err' }, tr(m))),
      r.warnings.length ? h('details', {}, h('summary', {}, r.warnings.length === 1 ? t('1 note') : t('{n} notes', { n: r.warnings.length })), r.warnings.map((m) => h('p', { class: 'note' }, tr(m)))) : null))),
    h('div', { class: 'dlg-actions' }, h('button', { class: 'btn', onclick: () => dlg.close() }, t('Close'))));
  dlg.showModal();
}

/**
 * The recipe list of the device is edited here as a working copy (S.plan) and only sent when asked for: the library on
 * one side, the slots of the device on the other.
 */
function syncPlan() {
  const slots = S.dev?.recipes?.slots;
  if (!slots) { S.plan = null; return null; }
  const base = slots.map(fromDevice), key = listKey(base);
  const dirty = S.plan && S.plan.devId === S.dev.id && listKey(S.plan.items) !== S.plan.baseKey;
  if (!S.plan || S.plan.devId !== S.dev.id || !dirty) S.plan = { devId: S.dev.id, items: structuredClone(base) };
  // the list of the device changed (at the device or by another client) while the working copy was edited: sending would replace it
  else if (S.plan.baseKey !== key) S.plan.changed = listKey(S.plan.items) !== key;
  S.plan.baseKey = key;
  return S.plan;
}

const canDrag = matchMedia('(pointer: fine)').matches; // on a touch screen dragging disturbs scrolling

/** a recipe in two lines: duration of the mash (the rests, without heating) and of the boil, with the number of rests and hops */
function brief(r) {
  const rests = (r.rests ?? []).filter((x) => x.min > 0);
  const hops = (r.hops ?? []).filter((x) => x > 0).length;
  const count = (n, one, many) => (n === 1 ? t(one) : t(many, { n }));
  // two rows in columns: what, how long, how many
  return h('span', { class: 'brief' }, [
    [t('Mashing'), `${rests.reduce((sum, x) => sum + x.min, 0)} min`, count(rests.length, N_('1 rest'), N_('{n} rests'))],
    [t('Boiling'), `${r.boilMin} min`, count(hops, N_('1 hop addition'), N_('{n} hop additions'))],
  ].flatMap(([label, time, n]) => [h('em', {}, label), h('span', {}, time), h('span', {}, n)]));
}

const recipesKey = () => JSON.stringify([S.dev?.id, S.dev?.recipes?.slots, S.dev?.readiness, S.job, S.libRevision, S.recipes.length]);
function renderRecipes() { S.recipesKey = recipesKey(); keepScroll(renderRecipesNow); }
function renderRecipesNow() {
  const root = $('#tab-recipes');
  const d = S.dev;
  const plan = syncPlan();
  const ready = d?.readiness;
  const job = S.job;
  const busy = job && ['sending', 'queued', 'verifying'].includes(job.state);
  const problem = !d ? t('No Braumeister') : ready && !ready.ready ? joinMessages(ready.reasons.map((r) => r.text)) : null;
  const items = plan?.items ?? [];
  const onDevice = (r) => items.some((x) => recKey(x) === recKey(r));
  const full = items.length >= MAX_SLOTS;
  const dirty = !!plan && listKey(plan.items) !== plan.baseKey;

  const addToPlan = (r, at = items.length) => {
    if (!plan) return;
    if (full) { toast(t('At most {max} recipes.', { max: MAX_SLOTS }), true); return; }
    plan.items.splice(at, 0, { ...forDevice(r), id: undefined });
    renderRecipes();
  };

  // ----- the library
  const fileInput = h('input', { type: 'file', accept: '.xml,.beerxml,text/xml,application/xml', hidden: true, onchange: importFile });
  const libList = h('div', {});
  const drawLibrary = () => {
    const query = (S.query ?? '').trim().toLowerCase();
    const lib = S.recipes.filter((r) => !query || r.name.toLowerCase().includes(query));
    fill(libList, lib.length ? h('ul', { class: 'list' }, lib.map((r) => h('li', { draggable: canDrag, ondragstart: (e) => { e.dataTransfer.setData('text/plain', `lib:${r.id}`); e.dataTransfer.effectAllowed = 'copy'; } },
      h('button', { class: 'rowmain', onclick: () => editRecipe(r) }, h('b', {}, r.name), brief(r)),
      onDevice(r) ? h('span', { class: 'there', title: t('On the Braumeister'), 'aria-label': t('On the Braumeister'), innerHTML: ICON_CHECK })
        : iconBtn(ICON_ADD, t('Add to the Braumeister'), () => addToPlan(r), !plan || full),
      iconBtn(ICON_X, t('Delete'), () => {
        if (!confirm(t('Delete “{name}”?', { name: r.name }))) return;
        remove(S.recipes, r.id); persist(); renderRecipes();
      }))))
      : h('p', { class: 'note' }, S.recipes.length ? t('Nothing found.') : t('No recipes yet.')));
  };
  drawLibrary();
  const libPanel = h('section', { class: 'panel' },
    h('div', { class: 'panel-head' }, h('h2', {}, t('Library')),
      h('span', { class: 'actions' },
        h('button', { class: 'linkbtn', onclick: () => editRecipe(null) }, t('New recipe')),
        h('button', { class: 'linkbtn', onclick: () => fileInput.click() }, t('Import BeerXML')))),
    S.recipes.length ? h('input', { type: 'search', value: S.query ?? '', placeholder: t('Search'), 'aria-label': t('Search'),
      oninput: (e) => { S.query = e.target.value; drawLibrary(); } }) : null,
    libList,
    fileInput);

  // ----- the device: slots in order, dragged or moved with the arrows
  const mark = (ul, i) => { [...ul.children].forEach((li, n) => li.classList.toggle('drop-before', n === i)); };
  const drop = (e, ul, at) => {
    e.preventDefault();
    const data = e.dataTransfer.getData('text/plain');
    mark(ul, -1);
    if (data.startsWith('dev:')) { const from = Number(data.slice(4)); if (move(plan.items, from, at > from ? at - 1 : at)) renderRecipes(); }
    else if (data.startsWith('lib:')) { const r = S.recipes.find((x) => x.id === data.slice(4)); if (r && !onDevice(r)) addToPlan(r, at); }
  };
  const slotList = h('ol', { class: 'list slots' }, items.map((r, i) => {
    const isNew = !(d?.recipes?.slots ?? []).some((x) => recKey(x) === recKey(r));
    return h('li', { draggable: canDrag, class: isNew ? 'new' : '',
      ondragstart: (e) => { e.dataTransfer.setData('text/plain', `dev:${i}`); e.dataTransfer.effectAllowed = 'move'; },
      ondragover: (e) => { e.preventDefault(); mark(e.currentTarget.parentNode, i); },
      ondrop: (e) => drop(e, e.currentTarget.parentNode, i) },
      h('span', { class: 'slotno' }, String(i + 1)),
      h('button', { class: 'rowmain', onclick: () => editRecipe(r, (x) => { plan.items[i] = { ...x, id: undefined }; }) }, h('b', {}, r.name), brief(r)),
      iconBtn(ICON_UP, t('Move up'), () => { move(plan.items, i, i - 1); renderRecipes(); }, i === 0),
      iconBtn(ICON_DOWN, t('Move down'), () => { move(plan.items, i, i + 1); renderRecipes(); }, i === items.length - 1),
      iconBtn(ICON_X, t('Remove'), () => { plan.items.splice(i, 1); renderRecipes(); }));
  }));
  const devPanel = h('section', { class: 'panel', ondragover: (e) => { e.preventDefault(); }, ondrop: (e) => { if (!e.defaultPrevented) drop(e, slotList, items.length); } },
    h('div', { class: 'panel-head' }, h('h2', {}, t('On the Braumeister')), plan ? h('span', { class: 'note' }, `${items.length}/${MAX_SLOTS}`) : null),
    plan ? (items.length ? slotList : h('p', { class: 'note' }, t('The list on the Braumeister is empty.'))) : h('p', { class: 'note' }, d ? t('Recipe list not received yet.') : t('No Braumeister')),
    plan?.changed && dirty ? h('p', { class: 'msg warn' }, t('The list on the Braumeister has changed. Sending overwrites it.')) : null,
    // said at once, not only after a change to the list
    problem && !busy ? h('p', { class: 'msg warn' }, t('Synchronization currently not possible: {reason}', { reason: problem })) : null,
    job && (busy || !dirty) ? jobView(job) : null,
    dirty ? h('div', { class: 'sendbar' },
      h('button', { class: 'btn secondary', onclick: () => { S.plan = null; renderRecipes(); } }, t('Discard')),
      h('button', { class: 'btn', disabled: !!problem || busy || !items.length, onclick: () => confirmUpload(items) }, t('Send to Braumeister'))) : null);

  root.replaceChildren(libPanel, devPanel);
}

const JOB_STATE = { queued: N_('Waiting'), sending: N_('Transferring'), verifying: N_('Checking'), done: N_('Done'), failed: N_('Failed'), mismatch: N_('Mismatch') };
function jobView(j) {
  const cls = j.state === 'done' ? 'ok' : ['failed', 'mismatch'].includes(j.state) ? 'err' : 'warn';
  return h('p', { class: 'msg ' + cls }, tr(j.message) || (JOB_STATE[j.state] ? t(JOB_STATE[j.state]) : j.state));
}

function confirmUpload(picked) {
  const dlg = $('#dlg');
  fill(dlg, h('h3', {}, t('Replace the Recipes on the Braumeister?')),
    S.plan?.changed ? h('p', { class: 'msg warn' }, t('The list on the Braumeister has changed. Sending overwrites it.')) : null,
    h('ol', {}, picked.map((r) => h('li', {}, r.name))),
    h('p', { class: 'note' }, t('Do not use the Braumeister during the transfer. The old list is backed up.')),
    h('div', { class: 'dlg-actions' },
      h('button', { class: 'btn secondary', onclick: () => dlg.close() }, t('Cancel')),
      h('button', { class: 'btn', onclick: async () => {
        dlg.close();
        try { S.job = await api(`/api/devices/${encodeURIComponent(S.dev.id)}/recipes`, { method: 'PUT', body: { recipes: picked.map(forDevice) } }); renderRecipes(); } catch (e) { toast(e.message, true); }
      } }, t('Replace'))));
  dlg.showModal();
}

// ------------------------------------------------------------------------------------ page: settings

const deviceKey = () => Object.keys(S.devs).sort().join();

async function removeDevice(id) {
  if (!confirm(t('Delete “{name}” with its saved recipe lists?', { name: devName(S.devs[id]) }))) return;
  try { await api(`/api/devices/${encodeURIComponent(id)}`, { method: 'DELETE' }); dropDevice(id); } catch (e) { toast(e.message, true); }
}
function renderSettings() {
  S.settingsKey = deviceKey();
  const check = (label, get, set, disabled = false) => h('label', { class: 'check' }, label, h('input', { type: 'checkbox', checked: get(), disabled, onchange: (e) => set(e.target.checked) }));
  const notify = 'Notification' in window && window.isSecureContext;
  const alarm = h('section', { class: 'panel' }, h('h2', {}, t('Alarm')),
    check(t('Sound'), () => prefs.sound, (v) => { prefs.sound = v; unlockSound(); }),
    notify ? check(t('Message while the browser is in the background'), () => prefs.notif && Notification.permission === 'granted', async (v) => {
      prefs.notif = v && (Notification.permission === 'granted' || (await Notification.requestPermission()) === 'granted');
      renderSettings();
    }, Notification.permission === 'denied') : null,
    notify && Notification.permission === 'denied' ? h('p', { class: 'note' }, t('Blocked in the browser settings.')) : null,
    h('button', { class: 'btn secondary', onclick: async () => {
      if (prefs.sound) { audio ??= new AudioContext(); await audio.resume(); }
      beep();
      clearTimeout(S.testAlarm);
      S.testAlarm = setTimeout(() => { S.testAlarm = null; updateHeader(); }, 8000);
      updateHeader();
      systemNotify({ title: t('Test alarm'), type: 'test' });
    } }, t('Test alarm')),
    h('p', { class: 'note' }, t('Alarm output requires an open page.')));
  // one line per setting of the view: name on the left, choice on the right
  const choice = (label, onchange, options, chosen) => h('label', { class: 'choice' }, label,
    h('select', { onchange: (e) => onchange(e.target.value) }, options.map(([value, text]) => h('option', { value, selected: value === chosen }, text))));
  const view = h('section', { class: 'panel' }, h('h2', {}, t('Display')),
    choice(t('Appearance'), (v) => { prefs.theme = v; applyTheme(); }, [['system', t('As the system')], ['light', t('Light')], ['dark', t('Dark')]], prefs.theme));
  // one name per device; without one the device ID is shown. A single Braumeister needs no name: it is shown nowhere.
  const ids = Object.keys(S.devs).sort();
  const devices = ids.length > 1 ? h('section', { class: 'panel' }, h('h2', {}, t('Braumeisters')), ids.map((id) => {
    const bin = iconBtn(ICON_X, t('Delete'), () => removeDevice(id));
    Object.assign(bin, { hidden: S.devs[id].online });
    bin.dataset.remove = id;
    return h('div', { class: 'choice device' }, h('span', {}, id),
    h('input', { type: 'text', maxLength: 30, placeholder: t('Name'), 'aria-label': `${t('Name')} ${id}`, value: S.names[id] ?? '', onchange: async (e) => {
      try {
        S.names = (await api('/api/settings', { method: 'PUT', body: { deviceNames: { ...S.names, [id]: e.target.value } } })).deviceNames;
        updateHeader();
      } catch (err) { toast(err.message, true); }
    } }),
    bin);
  })) : null;
  // two columns that fill from the top, so that no gap is left beside a high panel
  $('#tab-settings').replaceChildren(h('div', { class: 'col' }, alarm, view), h('div', { class: 'col' }, devices, setupPanel()),
    h('p', { class: 'version' },
      S.version ? h('a', { href: 'https://github.com/aschet/brauctrl', target: '_blank', rel: 'noopener noreferrer' }, t('Version {v}', { v: S.version })) : null,
      h('a', { href: 'https://github.com/aschet/brauctrl/blob/main/LICENSE', target: '_blank', rel: 'noopener noreferrer' }, t('License: {name}', { name: 'MIT' }))));
}

// What has to be entered so that the device reaches this server: with the built-in DNS server on the device, else in the router.
function setupPanel(intro) {
  const x = S.setup;
  const rows = (list) => h('dl', { class: 'sum' }, list.flatMap(([label, value]) => [h('dt', {}, label), h('dd', {}, value)]));
  return h('section', { class: 'panel' }, h('h2', {}, t('Braumeister Setup')), intro ? h('p', { class: 'note' }, intro) : null,
    !x?.address ? null : [
      x.dnsFailed ? h('p', { class: 'msg warn' }, t('DNS server not started: port 53 is in use or not permitted.')) : null,
      h('p', {}, x.dns ? t('On the Braumeister: “Settings”, “WiFi”, if connected “Disconnect” first, then “Manual” instead of “DHCP”') : t('Name entries in the router')),
      // the names are the ones on the device's screen and are therefore not translated
      x.dns ? rows([['IP-Adr.', t('unused address in the network')], ['Subnet Mask', x.netmask || '–'], ['GateWay', x.gateway || t('address of the router')], ['DNS', x.address]]) : null,
      x.dns ? h('p', {}, t('Or name entries in the router')) : null,
      rows(x.hosts.map((host) => [host, x.address])),
      h('p', { class: 'note' }, x.dns ? t('Server firewall: open port 80 (TCP) and port 53 (UDP).') : t('Server firewall: open port 80 (TCP).'))]);
}
async function loadSetup() {
  try { S.version ??= (await api('/ui/version')).version; } catch { /* the line stays empty */ }
  try { S.setup = await api('/api/setup'); } catch { return; }
  if (S.tab === 'settings') renderSettings(); else updateAll();
}

// ------------------------------------------------------------------------------------ plumbing

/** the lamp beside “Connection”: green when the device reports, red when it or the server is not reachable */
function setConnection(kind, state) {
  const el = $('#conn');
  el.className = `conn ${kind}`;
  el.textContent = t('Connection');
  el.title = state;
  el.setAttribute('aria-label', `${t('Connection')}: ${state}`);
}

function updateHeader() {
  const d = S.dev;
  // the indicator is about the device; while the server cannot be reached, nothing is known about it (grey)
  if (S.lost) setConnection('off', '–');
  else setConnection(!d ? 'off' : d.online ? 'on' : 'warn', !d ? t('No Braumeister') : d.online ? t('Connected') : t('Offline'));

  const all = Object.values(S.devs);
  const sel = $('#devsel');
  sel.hidden = all.length < 2;
  if (all.length > 1) {
    const options = all.map((x) => [x.id, `${x.waiting ? '⚠ ' : ''}${devName(x)}`]);
    const key = JSON.stringify([options, d?.id]);
    if (sel.dataset.key !== key) { // an open selection list closes when its options are replaced
      sel.dataset.key = key;
      sel.replaceChildren(...options.map(([id, label]) => h('option', { value: id, selected: id === d?.id }, label)));
    }
  }

  // What a device waits for: one bar below the header, the same on every page, until it is confirmed on the device.
  // A line that is about another device or page leads there.
  const waiting = all.filter((x) => x.waiting).sort((a, b) => (a.id === d?.id ? -1 : b.id === d?.id ? 1 : 0));
  const rows = waiting.map((x) => ({ id: x.id, name: x.id !== d?.id ? `${devName(x)}: ` : '', title: tr(x.waiting.title), text: tr(x.waiting.message) ?? '', go: x.id !== d?.id || S.tab !== 'live' }));
  if (S.testAlarm) rows.push({ id: null, name: '', title: t('Test alarm'), text: '', go: false });
  const banner = $('#alarm');
  banner.hidden = !rows.length;
  const key = JSON.stringify(rows);
  if (banner.dataset.key !== key) {
    banner.dataset.key = key;
    fill(banner, rows.map((row) => h(row.go ? 'button' : 'div', { class: 'wait', onclick: row.go ? () => goTo(row.id) : null },
      h('span', { class: 'wait-text' }, h('strong', {}, row.name + row.title), h('span', {}, row.text)),
      row.go ? h('span', { class: 'wait-go', 'aria-hidden': 'true' }, '›') : null)));
  }
}

/** shows the brew page of a device */
function goTo(id) {
  if (S.dev?.id !== id) { S.sel = id; localStorage.setItem('dev', id); S.job = null; pick(); }
  showTab('live');
}

function updateAll() {
  updateHeader();
  // a Braumeister that appears is listed at once; not drawn again otherwise, that would clear a name being typed
  if (S.tab === 'settings' && deviceKey() !== S.settingsKey) renderSettings();
  // only a Braumeister that is not connected can be removed
  for (const b of document.querySelectorAll('[data-remove]')) b.hidden = !!S.devs[b.dataset.remove]?.online;
  if (S.tab !== 'live') return;
  renderLive();
  if (S.dev && S.histDev !== S.dev.id) loadHistory();
}

const PAGES = ['live', 'recipes', 'settings'];
const TAB_TITLES = { live: N_('Brew'), recipes: N_('Recipes'), settings: N_('Settings') };

function showTab(name) {
  S.tab = name;
  location.hash = name === 'live' ? '' : name;
  document.querySelectorAll('.tabs button').forEach((b) => b.setAttribute('aria-selected', String(b.dataset.tab === name)));
  $('#page-title').textContent = t(TAB_TITLES[name]);
  for (const p of PAGES) $(`#tab-${p}`).hidden = p !== name;
  updateHeader();
  if (name === 'live') {
    renderLive(); loadHistory();
    if (!S.dev) loadSetup(); // without a Braumeister the page shows what to enter to connect one
  }
  if (name === 'recipes') {
    renderRecipes();
    fetchLibrary().then(rerenderRecipePages).catch((e) => toast(e.message, true));
  }
  if (name === 'settings') { renderSettings(); loadSetup(); }
  window.scrollTo(0, 0);
}

function applyStaticText() {
  document.documentElement.lang = LANG;
  for (const el of document.querySelectorAll('[data-i18n]')) el.textContent = t(el.dataset.i18n);
  for (const el of document.querySelectorAll('[data-i18n-aria-label]')) el.setAttribute('aria-label', t(el.dataset.i18nAriaLabel));
}

// the whole state once: at the start, regularly, after a lost connection and when the page becomes visible again
async function refresh() {
  const st = await api('/api/state');
  const known = new Set(st.devices.map((d) => d.id)); // what was removed meanwhile goes
  for (const id of Object.keys(S.devs)) if (!known.has(id)) delete S.devs[id];
  pick();
  st.devices.forEach(setSnap);
  S.names = st.deviceNames ?? {};
  S.events = st.events.slice().reverse();
  showMissed(st.events);
  updateAll();
}

function connect() {
  const es = new EventSource('/api/stream');
  es.onopen = () => { if (S.lost) { S.lost = false; refresh().catch(() => {}); loadHistory(); } };
  const refreshRecipes = () => { if (S.tab === 'recipes' && !$('#dlg').open && recipesKey() !== S.recipesKey) renderRecipes(); };
  es.addEventListener('status', (e) => {
    setSnap(JSON.parse(e.data));
    updateAll();
    refreshRecipes();
  });
  es.addEventListener('event', (e) => {
    const ev = JSON.parse(e.data);
    S.events.unshift(ev);
    S.seenEvent = Math.max(S.seenEvent ?? 0, ev.id);
    if (ev.notify) { showNotice(ev); systemNotify(ev); }
    if (ev.type === 'alarm' || ev.type === 'alarm_repeat') beep();
  });
  es.addEventListener('removed', (e) => dropDevice(JSON.parse(e.data).device));
  es.addEventListener('cleared', (e) => dropEvents(JSON.parse(e.data).device));
  es.addEventListener('job', (e) => { S.job = JSON.parse(e.data); refreshRecipes(); });
  es.addEventListener('recipes', refreshRecipes);
  es.onerror = () => {
    S.lost = true;
    updateAll();
    // an error answer (server restarting) ends an EventSource for good: without a new one no alarm would arrive
    if (es.readyState === EventSource.CLOSED) setTimeout(connect, 3000);
  };
}

async function init() {
  applyTheme();
  darkSystem.addEventListener('change', applyTheme);
  try { await loadLanguage(); } catch { /* English */ }
  applyStaticText();
  $('#popup').addEventListener('close', () => notices.clear());
  unlockSound();
  document.addEventListener('pointerdown', unlockSound);
  document.addEventListener('keydown', unlockSound);
  document.querySelectorAll('.tabs button').forEach((b) => b.addEventListener('click', () => showTab(b.dataset.tab)));
  $('#devsel').addEventListener('change', async (e) => {
    S.sel = e.target.value; localStorage.setItem('dev', S.sel); S.job = null; pick();
    showTab(S.tab);
  });
  try { await refresh(); } catch (e) { toast(e.message, true); }
  connect();
  // the back button of the browser and links change the page as well
  window.addEventListener('hashchange', () => {
    const name = location.hash.slice(1) || 'live';
    if (PAGES.includes(name) && name !== S.tab) showTab(name);
  });
  const wanted = location.hash.slice(1);
  showTab(PAGES.includes(wanted) ? wanted : 'live');
  setInterval(() => { refresh().catch(() => {}); }, 15000);
  setInterval(() => { if (S.tab === 'live') loadHistory(); }, 30000);
  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState !== 'visible') return;
    unlockSound();
    refresh().catch(() => {});
    if (S.tab === 'live') loadHistory();
  });
}

init();
