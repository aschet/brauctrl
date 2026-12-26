// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// Web interface of the Braumeister – plain ES modules, no build step. This module has the header, the tabs and the
// connection to brauctrl.

import { LANG, t, N_, tr, loadLanguage } from './i18n.js';
import { $, h, fill, toast } from './dom.js';
import { api } from './server.js';
import { S, devName, pick, setSnap, dropDevice, dropEvents, ui } from './state.js';
import { darkSystem, applyTheme } from './prefs.js';
import { unlockSound, beep, systemNotify } from './alarm.js';
import { loadHistory } from './chart.js';
import { fetchLibrary, rerenderRecipePages } from './store.js';
import { deviceKey, renderSettings, loadSetup } from './settings.js';
import { renderLive } from './brew.js';
import { recipesKey, renderRecipes } from './recipes.js';

/** the event of the lost connection, when a Braumeister that was at work is not connected any more */
function lostEvent(d) {
  if (d.online) return null;
  const last = S.events.find((e) => e.deviceId === d.id && (e.type === 'offline' || e.type === 'online')); // newest first
  return last?.type === 'offline' && last.severity === 'alarm' ? last : null;
}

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

  // What a device waits for and a lost connection: one band below the header, the same on every page, until the input is
  // made on the device or it reports again. A line that is about another device or page leads there.
  const waiting = all.filter((x) => x.waiting).sort((a, b) => (a.id === d?.id ? -1 : b.id === d?.id ? 1 : 0));
  const rows = waiting.map((x) => ({ id: x.id, name: x.id !== d?.id ? `${devName(x)}: ` : '', title: tr(x.waiting.title), text: tr(x.waiting.message) ?? '', go: x.id !== d?.id || S.tab !== 'live' }));
  for (const x of all) {
    const ev = lostEvent(x);
    if (ev) rows.push({ id: x.id, lost: true, name: x.id !== d?.id ? `${devName(x)}: ` : '', title: tr(ev.title), text: tr(ev.message) ?? '', go: x.id !== d?.id || S.tab !== 'live' });
  }
  if (S.testAlarm) rows.push({ id: null, name: '', title: t('Test alarm'), text: '', go: false });
  const banner = $('#alarm');
  banner.hidden = !rows.length;
  const key = JSON.stringify(rows);
  if (banner.dataset.key !== key) {
    banner.dataset.key = key;
    fill(banner, rows.map((row) => h(row.go ? 'button' : 'div', { class: row.lost ? 'wait lost' : 'wait', onclick: row.go ? () => goTo(row.id) : null },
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
    updateHeader();
    if (ev.notify) systemNotify(ev);
    if (ev.type === 'alarm') beep();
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
  Object.assign(ui, { updateAll, updateHeader, renderRecipes });
  applyTheme();
  darkSystem.addEventListener('change', applyTheme);
  try { await loadLanguage(); } catch { /* English */ }
  applyStaticText();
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
