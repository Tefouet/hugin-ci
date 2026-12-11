import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { agentsRule } from '../src/data/agents-rule.ts';

// The rule is shown on the homepage and in the docs; both must say the same.
const pages = {
  en: 'src/content/docs/docs/start/ai-assistants.mdx',
  fr: 'src/content/docs/fr/docs/start/ai-assistants.mdx',
};

for (const [locale, page] of Object.entries(pages)) {
  test(`the ${locale} docs show the homepage's AGENTS.md rule word for word`, () => {
    assert.ok(readFileSync(page, 'utf8').includes(agentsRule[locale]), `${page} drifted from src/data/agents-rule.ts`);
  });
}

test('the rule forbids every way to skip the checks', () => {
  for (const rule of Object.values(agentsRule)) {
    for (const word of ['--no-verify', 'HUGIN_CI_SKIP', 'hugin-ci verify', '.env']) assert.ok(rule.includes(word), word);
  }
});
