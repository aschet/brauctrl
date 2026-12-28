// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// The brew page: status, steps of the program and events.

import { t, tr } from './i18n.js';
import { $, h, fill, toast, ICON_DOWNLOAD } from './dom.js';
import { api } from './server.js';
import { num, degrees, fmtMin, fmtDur, fmtClock, has, fmtStamp, fmtSpan } from './format.js';
import { S, dropEvents } from './state.js';
import { drawChart } from './chart.js';
import { programRest, sameSubject, hopAdded } from './estimate.js';
import { setupPanel } from './settings.js';

// Nothing has to be closed here: what the Braumeister waits for and a connection lost while it was at work are shown by
// the band below the header, for as long as that is so. Everything else is an entry of the event list.
const WAITING = ['alarm', 'prompt'];

// what waits for the user looks different from what went wrong
const toneOf = (ev) => ([...WAITING, 'program_stop'].includes(ev.type) ? 'ev-wait' : 'sev-' + ev.severity);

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

export function renderLive() {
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
  return step && d.waiting && sameSubject(d.waiting.title.text, d.state.text.text) ? step.label : tr(d.state.text);
}

/** index of the stage the device is in now (or -1 when it cannot be told) */
function currentStage(d, stages) {
  const code = d.status?.code;
  const restIdx = stages.filter((x) => x.rest !== undefined);
  const at = (id) => stages.findIndex((x) => x.id === id);
  if (code === 2120 || (code >= 2200 && code < 2800)) return at('heat');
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
  // during a countdown to a delayed start, the time left is not the time of a step: it comes before all of them
  const waiting = d.status.code === 2120 || d.status.code === 2752;
  const left = waiting ? null : d.remainingSec;
  const secondsTo = (part) => (waiting ? d.remainingSec ?? 0 : 0) +
    programRest(part, cur, d.status.tempC, left, d.heatingRate, d.status.targetC || null);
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
  const { stages, cur } = f;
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
            h('span', { class: state === 'done' || (state === 'now' && hopAdded(j, d.hop)) ? 'done' : '' }, j < x.hops.length - 1 ? m : t('{n} min', { n: m }))]))) : null);
    })));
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
