// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// Texts in the language of the browser. English is the original language: every visible text is written in English
// and passed through t(); it is translated when there is a file for the language (locales/<code>.json).

let DICT = {};
export let LANG = 'en';
export const t = (text, params) => {
  const s = DICT[text] ?? text;
  return params ? s.replace(/\{(\w+)\}/g, (_, k) => tr(params[k] ?? `{${k}}`)) : s;
};
export const N_ = (text) => text; // marks a text for extraction; translate it later with t()

// A message of the server is { text, params }: the English text with {placeholders}; a parameter can be a message or a
// list of messages. Anything else is returned as it is.
export const tr = (v) => (Array.isArray(v) ? joinMessages(v) : v?.text === undefined ? v : t(v.text, v.params));
// sentences follow each other, other entries are separated by semicolons (like the console output of the program)
export const joinMessages = (list) => list.map(tr).reduce((all, s) => (all ? `${all}${all.endsWith('.') ? '' : ';'} ${s}` : s), '');

/** takes the first language of the browser that there is a translation for; English needs none */
export async function loadLanguage() {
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
