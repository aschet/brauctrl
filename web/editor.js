// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// The dialog that edits one recipe.

import { t, tr } from './i18n.js';
import { $, h, fill, toast, ICON_X } from './dom.js';
import { fmtSpan } from './format.js';
import { S } from './state.js';
import { upsert, normalize, nameChars, deviceName, forDevice, MAX_RESTS, MAX_HOPS, MAX_NAME } from './library.js';
import { inLibrary, persist, rerenderRecipePages, validate, copyToLibrary } from './store.js';

const emptyRecipe = () => ({ name: '', mashIn: NaN, rests: [], boilMin: NaN, boilTemp: NaN, hops: [] }); // NaN: not filled in

/** whether every field of the editor has a value */
const isFilled = (r) => !!r.name.trim() && [r.mashIn, r.boilMin, r.boilTemp, ...r.rests.flatMap((x) => [x.temp, x.min]), ...r.hops].every(Number.isFinite);

/** total duration of mashing and boiling, without heating up; '' while the values are incomplete */
function totalText(r) {
  const mins = [...(r.rests ?? []).filter((x) => x.min > 0).map((x) => x.min), r.boilMin];
  if (mins.some((m) => !Number.isFinite(m))) return '';
  const total = mins.reduce((a, m) => a + m, 0);
  return total ? fmtSpan(total * 60) : '';
}

// The editor, for a recipe of the library or, with toSlot, for one in a slot of the device (kept in the working copy of the
// device list until it is sent).
export function editRecipe(rec, toSlot) {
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
    if (r.rests.length < MAX_RESTS) restsBox.append(h('button', { class: 'linkbtn addbtn', onclick: () => { r.rests.push({ temp: NaN, min: NaN }); drawRests(); check(); } }, t('+ Rest')));
  };
  const drawHops = () => {
    hopsBox.replaceChildren(...r.hops.map((x, i) => line(t('Hops {n}', { n: i + 1 }),
      field(() => x, (v) => { r.hops[i] = v; }, t('Hops {n}', { n: i + 1 })), unit(t('min before the end')),
      del(() => { r.hops.splice(i, 1); drawHops(); check(); }))));
    if (r.hops.length < MAX_HOPS) hopsBox.append(h('button', { class: 'linkbtn addbtn', onclick: () => { r.hops.push(NaN); drawHops(); check(); } }, t('+ Hops')));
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
