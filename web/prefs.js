// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// What this browser remembers, and light or dark.

import { drawChart } from './chart.js';

export const prefs = {
  get sound() { return localStorage.getItem('sound') !== '0'; },
  set sound(v) { localStorage.setItem('sound', v ? '1' : '0'); },
  get theme() { return localStorage.getItem('theme') ?? 'system'; },
  set theme(v) { localStorage.setItem('theme', v); },
  get notif() { return localStorage.getItem('notif') === '1'; },
  set notif(v) { localStorage.setItem('notif', v ? '1' : '0'); },
};

export const darkSystem = window.matchMedia('(prefers-color-scheme: dark)');
export function applyTheme() {
  const theme = prefs.theme === 'system' ? (darkSystem.matches ? 'dark' : 'light') : prefs.theme;
  document.documentElement.dataset.theme = theme;
  drawChart(); // the chart takes its colors when it is drawn
}
