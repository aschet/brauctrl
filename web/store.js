// SPDX-FileCopyrightText: 2026 Thomas Ascher <thomas.ascher@gmx.at>
//
// SPDX-License-Identifier: MIT

// The recipe library as brauctrl stores it, and the check of a recipe.

import { t } from './i18n.js';
import { toast } from './dom.js';
import { api } from './server.js';
import { S, ui } from './state.js';
import { upsert, recKey, forDevice, fromDevice } from './library.js';

/** whether the library contains this recipe of the device */
export const inLibrary = (r) => S.recipes.some((x) => recKey(x) === recKey(r));

// The library is stored by brauctrl (/ui/library). The list is kept in S.recipes; a change is saved with the revision
// that was read. When another browser has saved in between, the server refuses the change and sends its library.
export async function fetchLibrary() {
  const doc = await api('/ui/library');
  S.recipes = doc.recipes; S.libRevision = doc.revision;
}

let saving = Promise.resolve(); // saves run one after the other, each with the revision of the one before
export function persist() {
  const recipes = JSON.parse(JSON.stringify(S.recipes));
  saving = saving.then(async () => {
    try {
      const doc = await api('/ui/library', { method: 'PUT', body: { revision: S.libRevision, recipes } });
      S.libRevision = doc.revision;
    } catch (e) {
      if (e.status === 409) {
        S.recipes = e.data.recipes; S.libRevision = e.data.revision; rerenderRecipePages();
        toast(t('The library was changed elsewhere and reloaded. Repeat your change.'), true);
      } else {
        toast(e.message, true);
        try { await fetchLibrary(); rerenderRecipePages(); } catch { /* the server is not reachable */ }
      }
    }
  });
  return saving;
}

export const rerenderRecipePages = () => { if (S.tab === 'recipes') ui.renderRecipes(); };

/** checks a recipe against the limits of the device; resolves to { errors, warnings } */
export const validate = (r) => api('/api/recipes/validate', { method: 'POST', body: forDevice(r) });

export function copyToLibrary(r) {
  upsert(S.recipes, { ...fromDevice(r) });
  persist();
  toast(t('Copied to the library'));
  rerenderRecipePages();
}
