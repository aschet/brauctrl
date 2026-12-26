// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// The temperature history of the brew page.

import { t } from './i18n.js';
import { $ } from './dom.js';
import { api } from './server.js';
import { fmtClock, has } from './format.js';
import { S } from './state.js';

// one brew day: the chart starts with the first value of this span, at least half an hour wide
const HISTORY_MINUTES = 360;
export function drawChart() {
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

export async function loadHistory() {
  S.histDev = S.dev?.id;
  try { S.history = S.dev ? (await api(`/api/history?minutes=${HISTORY_MINUTES}&device=${encodeURIComponent(S.dev.id)}`)).points : []; } catch { S.history = []; }
  drawChart();
}
