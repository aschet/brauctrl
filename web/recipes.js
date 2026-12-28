// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// The recipes page: library, list of the Braumeister and transfer.

import { t, N_, tr, joinMessages } from './i18n.js';
import { $, h, fill, toast, keepScroll, ICON_ADD, ICON_UP, ICON_DOWN, ICON_X, ICON_CHECK, iconBtn } from './dom.js';
import { api } from './server.js';
import { S } from './state.js';
import { upsert, remove, recKey, forDevice, fromDevice, move, listKey, MAX_SLOTS } from './library.js';
import { inLibrary, persist, copyToLibrary } from './store.js';
import { editRecipe } from './editor.js';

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
// marks a dragged recipe of the Braumeister that the library does not have yet; only the type is readable during the drag
const NOT_IN_LIBRARY = 'application/x-not-in-library';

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

export const recipesKey = () => JSON.stringify([S.dev?.id, S.dev?.online, S.dev?.recipes?.slots, S.dev?.readiness, S.job, S.libRevision, S.recipes.length]);
export function renderRecipes() { S.recipesKey = recipesKey(); keepScroll(renderRecipesNow); }
function renderRecipesNow() {
  const root = $('#tab-recipes');
  const d = S.dev;
  // Without a connection the last list may be outdated, so it is not shown; a changed working copy is kept for later.
  const away = !!d && !d.online;
  const plan = away ? null : syncPlan();
  const ready = d?.readiness;
  const job = S.job;
  const busy = job && ['sending', 'verifying'].includes(job.state);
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
  const takes = (e) => e.dataTransfer.types.includes(NOT_IN_LIBRARY);
  const libPanel = h('section', { class: 'panel',
    ondragover: (e) => { if (takes(e)) { e.preventDefault(); e.currentTarget.classList.toggle('drop-into', true); } },
    ondragleave: (e) => { if (!e.currentTarget.contains(e.relatedTarget)) e.currentTarget.classList.toggle('drop-into', false); },
    ondrop: (e) => { if (takes(e)) { e.preventDefault(); copyToLibrary(plan.items[Number(e.dataTransfer.getData('text/plain').slice(4))]); } } },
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
      ondragstart: (e) => {
        e.dataTransfer.setData('text/plain', `dev:${i}`);
        if (!inLibrary(r)) e.dataTransfer.setData(NOT_IN_LIBRARY, '');
        e.dataTransfer.effectAllowed = 'copyMove';
      },
      // within the list a recipe is moved, one from the library is copied
      ondragover: (e) => { e.preventDefault(); if (e.dataTransfer.effectAllowed !== 'copy') e.dataTransfer.dropEffect = 'move'; mark(e.currentTarget.parentNode, i); },
      ondrop: (e) => drop(e, e.currentTarget.parentNode, i) },
      h('span', { class: 'slotno' }, String(i + 1)),
      h('button', { class: 'rowmain', onclick: () => editRecipe(r, (x) => { plan.items[i] = { ...x, id: undefined }; }) }, h('b', {}, r.name), brief(r)),
      iconBtn(ICON_UP, t('Move up'), () => { move(plan.items, i, i - 1); renderRecipes(); }, i === 0),
      iconBtn(ICON_DOWN, t('Move down'), () => { move(plan.items, i, i + 1); renderRecipes(); }, i === items.length - 1),
      iconBtn(ICON_X, t('Remove'), () => { plan.items.splice(i, 1); renderRecipes(); }));
  }));
  const devPanel = h('section', { class: 'panel', ondragover: (e) => { e.preventDefault(); }, ondrop: (e) => { if (!e.defaultPrevented) drop(e, slotList, items.length); } },
    h('div', { class: 'panel-head' }, h('h2', {}, t('On the Braumeister')), plan ? h('span', { class: 'note' }, `${items.length}/${MAX_SLOTS}`) : null),
    plan ? (items.length ? slotList : h('p', { class: 'note' }, t('The list on the Braumeister is empty.'))) : h('p', { class: 'note' }, away ? t('The Braumeister is not connected.') : d ? t('Recipe list not received yet.') : t('No Braumeister')),
    plan?.changed && dirty ? h('p', { class: 'msg warn' }, t('The list on the Braumeister has changed. Sending overwrites it.')) : null,
    // said at once, not only after a change to the list
    problem && !busy && !away ? h('p', { class: 'msg warn' }, t('Synchronization currently not possible: {reason}', { reason: problem })) : null,
    // "done" says nothing about a list changed since; a failure leaves the list unsent and stays
    job && (busy || (!dirty && !away) || job.state !== 'done') ? jobView(job) : null,
    dirty ? h('div', { class: 'sendbar' },
      h('button', { class: 'btn secondary', onclick: () => { S.plan = null; renderRecipes(); } }, t('Discard')),
      h('button', { class: 'btn', disabled: !!problem || busy || !items.length, onclick: () => confirmUpload(items) }, t('Send to Braumeister'))) : null);

  root.replaceChildren(libPanel, devPanel);
}

const JOB_STATE = { sending: N_('Transferring'), verifying: N_('Checking'), done: N_('Done'), failed: N_('Failed'), mismatch: N_('Mismatch') };
function jobView(j) {
  const cls = j.state === 'done' ? 'ok' : ['failed', 'mismatch'].includes(j.state) ? 'err' : 'warn';
  return h('p', { class: 'msg ' + cls }, tr(j.message) || (JOB_STATE[j.state] ? t(JOB_STATE[j.state]) : j.state));
}

function confirmUpload(picked) {
  const dlg = $('#dlg');
  fill(dlg, h('h3', {}, t('Replace the Recipes on the Braumeister?')),
    S.plan?.changed ? h('p', { class: 'msg warn' }, t('The list on the Braumeister has changed. Sending overwrites it.')) : null,
    h('ol', {}, picked.map((r) => h('li', {}, r.name))),
    h('p', { class: 'note' }, t('Do not use the Braumeister during the transfer.')),
    h('div', { class: 'dlg-actions' },
      h('button', { class: 'btn secondary', onclick: () => dlg.close() }, t('Cancel')),
      h('button', { class: 'btn', onclick: async () => {
        dlg.close();
        try { S.job = await api(`/api/devices/${encodeURIComponent(S.dev.id)}/recipes`, { method: 'PUT', body: { recipes: picked.map(forDevice) } }); renderRecipes(); } catch (e) { toast(e.message, true); }
      } }, t('Replace'))));
  dlg.showModal();
}
