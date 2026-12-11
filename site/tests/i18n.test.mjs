import { test } from 'node:test';
import assert from 'node:assert/strict';
import { en } from '../src/i18n/en.ts';
import { fr } from '../src/i18n/fr.ts';
import { localePath, otherLocale } from '../src/i18n/index.ts';

function keys(obj, prefix = '') {
  return Object.entries(obj).flatMap(([k, v]) =>
    v && typeof v === 'object' && !Array.isArray(v) ? keys(v, `${prefix}${k}.`) : [`${prefix}${k}`],
  );
}

function values(obj) {
  return Object.values(obj).flatMap((v) =>
    Array.isArray(v) ? v.flatMap((x) => (typeof x === 'object' ? values(x) : [x])) : typeof v === 'object' ? values(v) : [v],
  );
}

test('the French dictionary has exactly the English keys', () => {
  assert.deepEqual(keys(fr).sort(), keys(en).sort());
});

test('no dictionary value is empty', () => {
  for (const v of [...values(en), ...values(fr)]) assert.ok(String(v).trim().length > 0, `empty value: ${JSON.stringify(v)}`);
});

test('localePath prefixes the base, and fr/ for French', () => {
  assert.equal(localePath('fr', 'docs/install/'), '/hugin-ci/fr/docs/install/');
  assert.equal(localePath('en', 'docs/install/'), '/hugin-ci/docs/install/');
  assert.equal(localePath('en', ''), '/hugin-ci/');
  assert.equal(localePath('fr', ''), '/hugin-ci/fr/');
});

test('otherLocale switches between the two languages', () => {
  assert.equal(otherLocale('en'), 'fr');
  assert.equal(otherLocale('fr'), 'en');
});
