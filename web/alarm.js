// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// Alarm sound, vibration and the message of the system.

import { tr } from './i18n.js';
import { ui } from './state.js';
import { prefs } from './prefs.js';

// A browser plays sound only after the page was touched once; until then the context stays suspended.
let audio = null;
export function unlockSound() {
  if (!prefs.sound) return;
  try {
    audio ??= new AudioContext();
    if (audio.state !== 'running') audio.resume().then(() => ui.updateAll()).catch(() => {});
  } catch { /* no audio */ }
}

// for the test alarm: also with a context the browser has suspended
export async function wakeSound() {
  audio ??= new AudioContext();
  await audio.resume();
}

export function beep() {
  if (navigator.userActivation?.hasBeenActive ?? true) navigator.vibrate?.([300, 150, 300]); // refused before the first tap
  if (!prefs.sound || audio?.state !== 'running') return;
  for (let i = 0; i < 3; i++) {
    const o = audio.createOscillator(), g = audio.createGain();
    o.frequency.value = 880; o.connect(g); g.connect(audio.destination);
    const t0 = audio.currentTime + i * 0.35;
    g.gain.setValueAtTime(0.0001, t0); g.gain.exponentialRampToValueAtTime(0.5, t0 + 0.02); g.gain.exponentialRampToValueAtTime(0.0001, t0 + 0.28);
    o.start(t0); o.stop(t0 + 0.3);
  }
}

export function systemNotify(ev) {
  if (!prefs.notif || !('Notification' in window) || Notification.permission !== 'granted') return;
  try { new Notification(tr(ev.title), { body: tr(ev.message) ?? '', icon: 'icon.svg', tag: 'bm-' + (ev.alarm ?? ev.type), silent: !prefs.sound }); } catch { /* this browser does not allow it */ }
}
