// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// Forecast of the time the running program still needs. The heating rate comes from the server.

const has = (v) => v !== null && v !== undefined;

/**
 * Seconds until the end of the given stages from stage cur on: heating at rate plus the timed stages. The running stage
 * is heated to the setpoint the device reports, when there is one. The time the device waits for a confirmation is not
 * known and not included.
 */
export function programRest(stages, cur, temp, remainingSec, rate, setpoint) {
  let now = temp ?? 0, sec = 0;
  stages.forEach((x, i) => {
    if (i < cur) return;
    const holding = i === cur && has(remainingSec);
    const goal = i === cur && has(x.temp) && has(setpoint) ? setpoint : x.temp;
    if (has(goal) && !holding && goal > now) sec += ((goal - now) / rate) * 60;
    if (has(goal)) now = Math.max(now, goal);
    if (x.min) sec += holding ? remainingSec : x.min * 60;
  });
  return sec;
}
