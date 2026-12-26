// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// Numbers, durations and times as the pages show them.

import { LANG } from './i18n.js';

export const num = (v, d = 1) => (v === null || v === undefined ? '–' : new Intl.NumberFormat(LANG, { minimumFractionDigits: d, maximumFractionDigits: d }).format(v));
export const degrees = (v) => `${num(v, Number.isInteger(v) ? 0 : 1)} °C`;
export const fmtMin = (m) => (m < 60 ? `${m} min` : `${Math.floor(m / 60)} h ${String(m % 60).padStart(2, '0')} min`);
// a time that is left, in whole minutes; a started minute counts
export const fmtDur = (s) => (s === null || s === undefined ? '–' : fmtMin(Math.max(0, Math.ceil(s / 60))));
// always 24 hours: a page does not learn the time format set in the system, only the language of the browser
export const fmtClock = (ms) => new Date(ms).toLocaleTimeString(LANG, { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' });
export const has = (v) => v !== null && v !== undefined;
// time of an event, with the date for earlier days
export const fmtStamp = (ms) => (new Date(ms).toDateString() === new Date().toDateString() ? fmtClock(ms)
  : `${new Date(ms).toLocaleDateString(LANG, { day: '2-digit', month: '2-digit' })} ${fmtClock(ms)}`);

export const fmtSpan = (sec) => fmtMin(Math.max(1, Math.round(sec / 60)));
