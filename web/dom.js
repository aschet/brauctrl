// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// Building the elements of the page. All dynamic text is set via textContent.

export const $ = (sel, root = document) => root.querySelector(sel);

export function h(tag, props = {}, ...kids) {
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
export const fill = (el, ...kids) => el.replaceChildren(...kids.flat().filter((k) => k !== null && k !== undefined && k !== false));

export function toast(text, err = false) {
  const el = h('div', { class: 'toast' + (err ? ' err' : '') }, text);
  $('#toasts').append(el);
  setTimeout(() => el.remove(), err ? 7000 : 3500);
}

// Rebuilding a page empties it for a moment, which makes the browser jump to the top. The page keeps its height while it is
// rebuilt and the scroll position is set again afterwards.
export function keepScroll(fn) {
  const y = window.scrollY, el = document.documentElement;
  el.style.minHeight = `${el.scrollHeight}px`;
  try { return fn(); } finally {
    window.scrollTo(0, y);
    requestAnimationFrame(() => { window.scrollTo(0, y); el.style.minHeight = ''; });
  }
}

const svg = (d) => `<svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${d}</svg>`;
export const ICON_ADD = svg('<path d="M12 5v14M5 12h14"/>');
export const ICON_UP = svg('<path d="m6 15 6-6 6 6"/>');
export const ICON_DOWN = svg('<path d="m6 9 6 6 6-6"/>');
export const ICON_X = svg('<path d="M6 6l12 12M18 6 6 18"/>');
export const ICON_CHECK = svg('<path d="m5 13 4 4L19 7"/>');
export const ICON_DOWNLOAD = svg('<path d="M12 4v11M7 10l5 5 5-5M5 20h14"/>');
export function iconBtn(icon, label, onclick, disabled = false, cls = '') {
  return h('button', { class: `icon ${cls}`, title: label, 'aria-label': label, onclick, disabled, innerHTML: icon }); // static markup defined above
}
