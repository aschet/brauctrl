// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// Forecasts from the recorded temperature curve. A point is { t: ms, temp: °C, heat: 0|1 }.

/** °C/min until a rate has been measured */
export const DEFAULT_RATE = 1.2;

const has = (v) => v !== null && v !== undefined;

/** least squares line y = a + b·x */
function line(xs, ys) {
  const n = xs.length, mx = xs.reduce((a, x) => a + x, 0) / n, my = ys.reduce((a, y) => a + y, 0) / n;
  const sxx = xs.reduce((a, x) => a + (x - mx) ** 2, 0);
  const b = sxx > 0 ? xs.reduce((a, x, i) => a + (x - mx) * (ys[i] - my), 0) / sxx : 0;
  return { a: my - b * mx, b };
}

/**
 * Heating rate in °C/min of the latest run (at most 12 min) with the heater on and the temperature below its target.
 * prior is the rate measured before; it counts in while the run is shorter than 10 min. Returns { value, minutes } or null.
 */
export function heatingRate(points, now, prior = DEFAULT_RATE) {
  const heating = points.filter((p) => has(p.temp) && p.heat && has(p.target) && p.temp < p.target - 0.5 && now - p.t < 12 * 60000);
  const run = [];
  for (let i = heating.length - 1; i >= 0; i--) {
    if (run.length && run[0].t - heating[i].t > 45000) break; // interrupted: a flat part would lower the rate
    run.unshift(heating[i]);
  }
  if (run.length < 4) return null;
  const span = (run.at(-1).t - run[0].t) / 60000;
  if (span < 2) return null;
  const measured = line(run.map((p) => (p.t - run[0].t) / 60000), run.map((p) => p.temp)).b;
  if (!(measured > 0.05 && measured < 5)) return null;
  const w = Math.min(1, span / 10);
  return { value: w * measured + (1 - w) * prior, minutes: span };
}

/**
 * Seconds until the end of the program from stage cur on: heating at rate plus the timed stages. The time the device waits
 * for a confirmation is not known and not included.
 */
export function programRest(stages, cur, temp, remainingSec, rate) {
  let now = temp ?? 0, sec = 0;
  stages.forEach((x, i) => {
    if (i < cur) return;
    const holding = i === cur && has(remainingSec);
    if (has(x.temp) && !holding && x.temp > now) sec += ((x.temp - now) / rate) * 60;
    if (has(x.temp)) now = Math.max(now, x.temp);
    if (x.min) sec += holding ? remainingSec : x.min * 60;
  });
  return sec;
}
