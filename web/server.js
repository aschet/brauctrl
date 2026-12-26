// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// Requests to brauctrl.

import { t, tr } from './i18n.js';

export async function api(path, { method = 'GET', body, raw } = {}) {
  // raw: a document that is sent as it is, { type: Content-Type, data: bytes }
  let res;
  try {
    res = await fetch(path, {
      method,
      headers: raw ? { 'Content-Type': raw.type } : body !== undefined ? { 'Content-Type': 'application/json' } : undefined,
      body: raw ? raw.data : body !== undefined ? JSON.stringify(body) : undefined,
      cache: 'no-store',
    });
  } catch { // the browser's own message ("Failed to fetch") says nothing to the user
    throw Object.assign(new Error(t('Server not reachable')), { data: {}, status: 0 });
  }
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    const code = res.status;
    const message = data.error ? tr(data.error) : t('Server error ({code})', { code });
    throw Object.assign(new Error(message), { data, status: code });
  }
  return data;
}
