// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// The settings page and what has to be entered to connect a Braumeister.

import { t } from './i18n.js';
import { $, h, toast, ICON_X, iconBtn, fill } from './dom.js';
import { api } from './server.js';
import { S, devName, dropDevice, ui } from './state.js';
import { prefs, applyTheme } from './prefs.js';
import { unlockSound, wakeSound, beep, systemNotify } from './alarm.js';

export const deviceKey = () => Object.keys(S.devs).sort().join();

async function removeDevice(id) {
  if (!confirm(t('Delete “{name}”?', { name: devName(S.devs[id]) }))) return;
  try { await api(`/api/devices/${encodeURIComponent(id)}`, { method: 'DELETE' }); dropDevice(id); } catch (e) { toast(e.message, true); }
}
export function renderSettings() {
  S.settingsKey = deviceKey();
  const check = (label, get, set, disabled = false) => h('label', { class: 'check' }, label, h('input', { type: 'checkbox', checked: get(), disabled, onchange: (e) => set(e.target.checked) }));
  const notify = 'Notification' in window && window.isSecureContext;
  const alarm = h('section', { class: 'panel' }, h('h2', {}, t('Alarm')),
    check(t('Sound'), () => prefs.sound, (v) => { prefs.sound = v; unlockSound(); }),
    notify ? check(t('Message while the browser is in the background'), () => prefs.notif && Notification.permission === 'granted', async (v) => {
      prefs.notif = v && (Notification.permission === 'granted' || (await Notification.requestPermission()) === 'granted');
      renderSettings();
    }, Notification.permission === 'denied') : null,
    notify && Notification.permission === 'denied' ? h('p', { class: 'note' }, t('Blocked in the browser settings.')) : null,
    h('button', { class: 'btn secondary', onclick: async () => {
      if (prefs.sound) await wakeSound();
      beep();
      clearTimeout(S.testAlarm);
      S.testAlarm = setTimeout(() => { S.testAlarm = null; ui.updateHeader(); }, 8000);
      ui.updateHeader();
      systemNotify({ title: t('Test alarm'), type: 'test' });
    } }, t('Test alarm')),
    h('p', { class: 'note' }, t('Alarm output requires an open page.')));
  // one line per setting of the view: name on the left, choice on the right
  const choice = (label, onchange, options, chosen) => h('label', { class: 'choice' }, label,
    h('select', { onchange: (e) => onchange(e.target.value) }, options.map(([value, text]) => h('option', { value, selected: value === chosen }, text))));
  const view = h('section', { class: 'panel' }, h('h2', {}, t('Display')),
    choice(t('Appearance'), (v) => { prefs.theme = v; applyTheme(); }, [['system', t('As the system')], ['light', t('Light')], ['dark', t('Dark')]], prefs.theme));
  // one name per device; without one the device ID is shown. A single Braumeister needs no name: it is shown nowhere.
  const ids = Object.keys(S.devs).sort();
  const devices = ids.length > 1 ? h('section', { class: 'panel' }, h('h2', {}, t('Braumeisters')), ids.map((id) => {
    const bin = iconBtn(ICON_X, t('Delete'), () => removeDevice(id));
    Object.assign(bin, { hidden: S.devs[id].online });
    bin.dataset.remove = id;
    return h('div', { class: 'choice device' }, h('span', {}, id),
    h('input', { type: 'text', maxLength: 30, placeholder: t('Name'), 'aria-label': `${t('Name')} ${id}`, value: S.names[id] ?? '', onchange: async (e) => {
      try {
        S.names = (await api('/api/settings', { method: 'PUT', body: { deviceNames: { ...S.names, [id]: e.target.value } } })).deviceNames;
        ui.updateHeader();
      } catch (err) { toast(err.message, true); }
    } }),
    bin);
  })) : null;
  // two columns that fill from the top, so that no gap is left beside a high panel
  $('#tab-settings').replaceChildren(h('div', { class: 'col' }, alarm, view), h('div', { class: 'col' }, devices, setupPanel()),
    h('p', { class: 'version' },
      S.version ? h('a', { href: 'https://github.com/aschet/brauctrl', target: '_blank', rel: 'noopener noreferrer' }, t('Version {v}', { v: S.version })) : null,
      S.licenses ? h('button', { class: 'linkbtn', onclick: showLicenses }, t('Licenses')) : null));
}

// The license texts have fixed line breaks; joined into paragraphs they fit any width. A list item starts its own.
const paragraphs = (text) => text.split(/\n\s*\n|\n(?=\s*\* )/).map((p) => p.replace(/\s+/g, ' ').trim()).filter(Boolean);

function showLicenses() {
  const dlg = $('#dlg');
  fill(dlg, h('h3', {}, t('Licenses')),
    S.licenses.map((l) => h('details', { class: 'license' },
      h('summary', {}, l.name, h('span', { class: 'note' }, l.license)),
      paragraphs(l.text).map((p) => h('p', {}, p)))),
    h('div', { class: 'dlg-actions stay' }, h('button', { class: 'btn', onclick: () => dlg.close() }, t('Close'))));
  dlg.showModal();
  dlg.scrollTop = 0;
}

// What has to be entered so that the device reaches this server: with the built-in DNS server on the device, else in the router.
export function setupPanel(intro) {
  const x = S.setup;
  const rows = (list) => h('dl', { class: 'sum' }, list.flatMap(([label, value]) => [h('dt', {}, label), h('dd', {}, value)]));
  return h('section', { class: 'panel' }, h('h2', {}, t('Braumeister Setup')), intro ? h('p', { class: 'note' }, intro) : null,
    !x?.address ? null : [
      x.dnsFailed ? h('p', { class: 'msg warn' }, t('DNS server not started: port 53 is in use or not permitted.')) : null,
      h('p', {}, x.dns ? t('On the Braumeister: “Settings”, “WiFi”, if connected “Disconnect” first, then “Manual” instead of “DHCP”') : t('Name entries in the router')),
      // the names are the ones on the device's screen and are therefore not translated
      x.dns ? rows([['IP-Adr.', t('unused address in the network')], ['Subnet Mask', x.netmask || '–'], ['GateWay', x.gateway || t('address of the router')], ['DNS', x.address]]) : null,
      x.dns ? h('p', {}, t('Or name entries in the router')) : null,
      rows(x.hosts.map((host) => [host, x.address])),
      h('p', { class: 'note' }, x.dns ? t('Server firewall: open port 80 (TCP) and port 53 (UDP).') : t('Server firewall: open port 80 (TCP).'))]);
}
export async function loadSetup() {
  try { S.version ??= (await api('/ui/version')).version; } catch { /* the line stays empty */ }
  try { S.licenses ??= await api('/ui/licenses'); } catch { /* the button stays away */ }
  try { S.setup = await api('/api/setup'); } catch { return; }
  if (S.tab === 'settings') renderSettings(); else ui.updateAll();
}
