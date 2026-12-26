// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// What the status of a running program shows: the forecast of the time it still needs (the heating rate comes from the
// server) and whether the bar below the header already names the state.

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

/** whether what the Braumeister waits for and its state say the same, one of them possibly in more detail */
export const sameSubject = (waiting, state) => waiting.startsWith(state) || state.startsWith(waiting);

/**
 * Whether the hop addition i of the recipe (0-based, in the order of adding) has been made. hop is what the Braumeister
 * reports during the boil: the next addition, null once all are made.
 */
export const hopAdded = (i, hop) => !!hop && (hop.index === null || i < hop.index);
