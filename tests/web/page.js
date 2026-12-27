// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// Loads the unchanged web interface (web/app.js and its modules) with a minimal stand-in for the browser: the elements of index.html,
// the calls to the server, the event stream and the few browser functions the page uses. Each call of openPage gives a
// new page.

import { readFileSync } from 'node:fs';
import { registerHooks } from 'node:module';

// The modules of the page hold its state. A query on app.js is passed on to what it imports, so each page gets its own.
registerHooks({
  resolve(specifier, context, nextResolve) {
    const found = nextResolve(specifier, context);
    const page = context.parentURL ? new URL(context.parentURL).search : '';
    return page && found.url.includes('/web/') ? { ...found, url: found.url + page } : found;
  },
});

const file = (path) => readFileSync(new URL(path, import.meta.url), 'utf8');
export const states = JSON.parse(file('testdata/states.json'));

class TextNode {
  constructor(text) { this.nodeType = 3; this.data = text; this.parentNode = null; }
  get textContent() { return this.data; }
}

// The properties the page sets must exist, else it would set attributes instead, as a browser does for unknown names.
const PROPERTIES = ['value', 'type', 'checked', 'disabled', 'hidden', 'selected', 'title', 'href', 'download', 'maxLength',
  'placeholder', 'autofocus', 'tabIndex', 'draggable', 'inputMode', 'step', 'accept', 'open', 'target', 'rel', 'role'];

class Element {
  constructor(tag) {
    Object.assign(this, { nodeType: 1, tagName: tag, parentNode: null, childNodes: [], attributes: {}, listeners: {},
      dataset: {}, style: {}, id: '', className: '', innerHTML: '' });
    for (const p of PROPERTIES) this[p] = undefined;
  }
  get children() { return this.childNodes.filter((n) => n.nodeType === 1); }
  get textContent() { return this.childNodes.map((n) => n.textContent).join(''); }
  set textContent(text) { this.replaceChildren(new TextNode(String(text))); }
  get classList() { return { toggle: () => {}, contains: (c) => this.className.split(' ').includes(c) }; }
  append(...kids) {
    for (const k of kids) {
      const node = typeof k === 'string' ? new TextNode(k) : k;
      node.parentNode = this;
      this.childNodes.push(node);
    }
  }
  replaceChildren(...kids) { this.childNodes = []; this.append(...kids); }
  remove() { if (this.parentNode) this.parentNode.childNodes = this.parentNode.childNodes.filter((n) => n !== this); }
  setAttribute(name, value) { this.attributes[name] = String(value); }
  getAttribute(name) { return this.attributes[name] ?? null; }
  addEventListener(type, fn) { (this.listeners[type] ??= []).push(fn); }
  showModal() { this.open = true; }
  close() { this.open = false; }
  setSelectionRange() {}
  click() { fire(this, 'click'); }
  get scrollHeight() { return 0; }
  get clientWidth() { return this.tagName === 'canvas' ? 600 : 0; }
  get clientHeight() { return this.tagName === 'canvas' ? 200 : 0; }
  getContext() {
    this.drawn ??= [];
    const drawn = this.drawn;
    return new Proxy({}, { get: (o, key) => o[key] ?? ((...args) => drawn.push([key, ...args])), set: (o, key, v) => { o[key] = v; return true; } });
  }
}

/** all elements below and including el */
export function* walk(el) {
  yield el;
  for (const k of el.children) yield* walk(k);
}

export function fire(el, type, props = {}) {
  const event = { target: el, currentTarget: el, preventDefault() { this.defaultPrevented = true; }, ...props };
  return Promise.all((el.listeners[type] ?? []).map((fn) => fn(event)));
}

/** the visible text of an element, the parts separated by blanks */
export function text(el) {
  if (el.nodeType === 3) return el.data.trim();
  if (el.hidden) return '';
  return el.childNodes.map(text).filter(Boolean).join(' ');
}

const settle = async () => { for (let i = 0; i < 10; i++) await new Promise(setImmediate); };

// the static elements of index.html
const PAGE_IDS = ['devsel', 'conn', 'alarm', 'page-title', 'tab-live', 'tab-recipes', 'tab-settings', 'toasts', 'dlg'];

let pages = 0;

/**
 * Opens the page. state is one of testdata/states.json; routes answers further or other requests, keyed by
 * "METHOD /path" without the query: a function of the request body that returns the answer or [status, answer].
 */
export async function openPage({ state = { devices: [], events: [], history: [] }, names = {}, library = [], routes = {},
  language = 'en-US', hash = '', storage = {}, secure = false, notification = 'default' } = {}) {
  const body = new Element('body');
  const root = new Element('html');
  root.append(body);
  for (const id of PAGE_IDS) {
    const el = new Element(id === 'devsel' ? 'select' : 'div');
    el.id = id;
    el.hidden = ['devsel', 'alarm', 'tab-recipes', 'tab-settings'].includes(id);
    body.append(el);
  }
  for (const name of ['live', 'recipes', 'settings']) {
    const b = new Element('button');
    b.dataset.tab = name;
    body.append(b);
  }

  const page = { requests: [], timers: [], notifications: [], beeps: 0, confirm: true, stream: null, hidden: false };
  const all = () => [...walk(root)];
  const select = (selector) => {
    if (selector.startsWith('#')) return all().filter((e) => e.id === selector.slice(1));
    if (selector === '.tabs button') return all().filter((e) => e.dataset.tab);
    const data = /^\[data-([a-z0-9-]+)\]$/.exec(selector);
    if (!data) throw new Error(`selector not supported: ${selector}`);
    const key = data[1].replace(/-(\w)/g, (_, c) => c.toUpperCase());
    return all().filter((e) => e.dataset[key] !== undefined);
  };

  const answers = {
    'GET /api/state': () => ({ devices: state.devices, events: state.events, deviceNames: names }),
    'GET /api/history': () => ({ points: state.history }),
    'GET /ui/library': () => ({ recipes: library, revision: 1 }),
    'PUT /ui/library': (doc) => ({ revision: doc.revision + 1 }),
    'GET /ui/version': () => ({ version: '1.2.3' }),
    'GET /ui/licenses': () => [200, [{ name: 'brauctrl', license: 'MIT', text: 'Permission is\nhereby granted.\n\n* one\n  * two' }]],
    'GET /api/setup': () => ({ address: '192.0.2.10', dns: true, netmask: '255.255.255.0', gateway: '192.0.2.1', hosts: ['api2.myspeidel.com'] }),
    'POST /api/recipes/validate': () => ({ errors: [], warnings: [] }),
    ...routes,
  };

  class Source {
    static CLOSED = 2;
    constructor() { this.readyState = 1; this.listeners = {}; page.stream = this; }
    addEventListener(type, fn) { this.listeners[type] = fn; }
  }
  class Audio {
    state = 'running';
    currentTime = 0;
    createOscillator() { page.beeps++; return { frequency: {}, connect() {}, start() {}, stop() {} }; }
    createGain() { return { connect() {}, gain: { setValueAtTime() {}, exponentialRampToValueAtTime() {} } }; }
    resume() { return Promise.resolve(); }
  }
  class Note {
    static permission = notification;
    static requestPermission() { Note.permission = 'granted'; return Promise.resolve('granted'); }
    constructor(title, options) { page.notifications.push({ title, ...options }); }
  }
  const store = new Map(Object.entries(storage));
  const media = () => ({ matches: false, addEventListener() {} });

  const globals = {
    document: {
      documentElement: root, visibilityState: 'visible', listeners: {},
      createElement: (tag) => new Element(tag),
      createTextNode: (t) => new TextNode(t),
      querySelector: (s) => select(s)[0] ?? null,
      querySelectorAll: select,
      addEventListener(type, fn) { (this.listeners[type] ??= []).push(fn); },
    },
    window: { scrollY: 0, devicePixelRatio: 1, isSecureContext: secure, Notification: Note, matchMedia: media, scrollTo() {}, addEventListener() {} },
    matchMedia: media,
    localStorage: { getItem: (k) => store.get(k) ?? null, setItem: (k, v) => store.set(k, String(v)), removeItem: (k) => store.delete(k) },
    navigator: { languages: [language], userActivation: { hasBeenActive: false } },
    location: { hash },
    fetch: async (url, { method = 'GET', body: sent } = {}) => {
      const locale = /^locales\/(\w+)\.json$/.exec(url);
      if (locale) return { ok: true, status: 200, json: async () => JSON.parse(file(`../../web/locales/${locale[1]}.json`)) };
      const path = url.split('?')[0];
      const request = { method, path, url, body: typeof sent === 'string' ? JSON.parse(sent) : sent };
      page.requests.push(request);
      const answer = answers[`${method} ${path}`];
      if (!answer) return { ok: false, status: 404, json: async () => ({}) };
      const result = answer(request.body);
      const [status, data] = Array.isArray(result) ? result : [200, result];
      return { ok: status < 300, status, json: async () => structuredClone(data) };
    },
    EventSource: Source,
    AudioContext: Audio,
    Notification: Note,
    confirm: () => page.confirm,
    getComputedStyle: () => ({ getPropertyValue: () => '#000' }),
    requestAnimationFrame: (fn) => fn(),
    setTimeout: (fn, ms) => page.timers.push({ fn, ms }),
    clearTimeout: (id) => { if (page.timers[id - 1]) page.timers[id - 1].fn = () => {}; },
    setInterval: () => 0,
  };
  for (const [name, value] of Object.entries(globals)) Object.defineProperty(globalThis, name, { value, configurable: true, writable: true });

  Object.assign(page, {
    settle,
    $: (id) => select(`#${id}`)[0],
    text: (id) => text(select(`#${id}`)[0]),
    /** the elements below the one with the id that match */
    find: (id, match) => [...walk(select(`#${id}`)[0])].filter(match),
    /** the first button below the element with the given text or label */
    button(id, label) {
      const b = page.find(id, (e) => e.tagName === 'button' && (text(e) === label || e.getAttribute('aria-label') === label))[0];
      if (!b) throw new Error(`no button "${label}" in #${id}`);
      return b;
    },
    async click(el) {
      if (el.disabled) throw new Error(`button is disabled: ${text(el) || el.getAttribute('aria-label')}`);
      await fire(el, 'click');
      await settle();
    },
    async input(el, value, type = 'input') { el.value = value; await fire(el, type); await settle(); },
    async tab(name) { await page.click(select('.tabs button').find((b) => b.dataset.tab === name)); },
    /** a message of the event stream */
    async emit(type, data) { page.stream.listeners[type]({ data: JSON.stringify(data) }); await settle(); },
    async runTimers() { for (const t of page.timers.splice(0)) t.fn(); await settle(); },
    sent: (method, path) => page.requests.filter((r) => r.method === method && r.path === path),
  });

  await import(`../../web/app.js?page=${++pages}`);
  await settle();
  return page;
}
