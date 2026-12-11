import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, mkdirSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, dirname } from 'node:path';
import { checkLinks } from '../scripts/check-links.mjs';

const BASE = '/hugin-ci';

function makeDist(files) {
  const dir = mkdtempSync(join(tmpdir(), 'dist-'));
  for (const [path, html] of Object.entries(files)) {
    const full = join(dir, path);
    mkdirSync(dirname(full), { recursive: true });
    writeFileSync(full, html);
  }
  return dir;
}

const page = (body) => `<!doctype html><html><body>${body}</body></html>`;

test('reports a link whose target page does not exist', () => {
  const dist = makeDist({ 'index.html': page('<a href="/hugin-ci/docs/nope/">x</a>') });
  const { broken } = checkLinks(dist, BASE);
  assert.deepEqual(broken, [{ from: 'index.html', href: '/hugin-ci/docs/nope/' }]);
});

test('accepts links to existing pages and assets', () => {
  const dist = makeDist({
    'index.html': page('<a href="/hugin-ci/docs/a/">a</a><img src="/hugin-ci/_astro/x.png"><a href="/hugin-ci/">home</a>'),
    'docs/a/index.html': page(''),
    '_astro/x.png': 'png',
  });
  assert.deepEqual(checkLinks(dist, BASE).broken, []);
});

test('ignores external links, mailto and bare anchors', () => {
  const dist = makeDist({
    'index.html': page('<a href="https://github.com/x">g</a><a href="http://a.b">h</a><a href="mailto:a@b.c">m</a><a href="#top">t</a>'),
  });
  assert.deepEqual(checkLinks(dist, BASE).broken, []);
});

test('reports a root-relative link that forgets the base', () => {
  const dist = makeDist({
    'index.html': page('<a href="/docs/x/">x</a>'),
    'docs/x/index.html': page(''),
  });
  assert.deepEqual(checkLinks(dist, BASE).broken, [{ from: 'index.html', href: '/docs/x/' }]);
});

test('ignores query strings and fragments on internal links', () => {
  const dist = makeDist({
    'index.html': page('<a href="/hugin-ci/docs/a/#install">a</a>'),
    'docs/a/index.html': page(''),
  });
  assert.deepEqual(checkLinks(dist, BASE).broken, []);
});

test('lists an English docs page without a French twin, and the reverse', () => {
  const dist = makeDist({
    'index.html': page(''),
    'fr/index.html': page(''),
    'docs/a/index.html': page(''),
    'fr/docs/b/index.html': page(''),
  });
  assert.deepEqual(checkLinks(dist, BASE).missingTwins.sort(), ['docs/a/', 'fr/docs/b/']);
});

test('skips the twin check when asked', () => {
  const dist = makeDist({ 'docs/a/index.html': page('') });
  assert.deepEqual(checkLinks(dist, BASE, { twins: false }).missingTwins, []);
});
