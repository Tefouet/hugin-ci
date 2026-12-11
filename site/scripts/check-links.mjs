#!/usr/bin/env node
// Checks the built site: every internal href/src must resolve to a file in
// dist, with the base path, and every docs page must exist in both languages.
import { readdirSync, readFileSync, existsSync, statSync } from 'node:fs';
import { join, relative, sep } from 'node:path';
import { fileURLToPath } from 'node:url';

function walk(dir) {
  return readdirSync(dir, { withFileTypes: true }).flatMap((e) =>
    e.isDirectory() ? walk(join(dir, e.name)) : [join(dir, e.name)],
  );
}

const ATTR = /\s(?:href|src)="([^"]*)"/g;

function resolves(dist, path) {
  const full = join(dist, decodeURIComponent(path));
  if (existsSync(full) && statSync(full).isFile()) return true;
  return existsSync(join(full, 'index.html'));
}

/** Page path of a docs html file ("docs/a/" or "fr/docs/a/"), or null. */
function docsPage(rel) {
  const m = rel.match(/^((?:fr\/)?docs\/(?:.+\/)?)index\.html$/);
  return m ? m[1] : null;
}

/** Root-relative links in one html file that leave base or lead nowhere. */
function brokenIn(dist, prefix, rel) {
  const html = readFileSync(join(dist, rel), 'utf8');
  const broken = [];
  for (const [, raw] of html.matchAll(ATTR)) {
    const href = raw.replaceAll('&amp;', '&');
    if (!href.startsWith('/') || href.startsWith('//')) continue;
    const path = href.split(/[?#]/)[0];
    const ok = (path + '/').startsWith(prefix) && resolves(dist, path.slice(prefix.length));
    if (!ok) broken.push({ from: rel, href: raw });
  }
  return broken;
}

/** Docs pages that exist in one locale only. */
function missingTwinsOf(files) {
  const pages = new Set(files.map(docsPage).filter(Boolean));
  return [...pages].filter((p) => !pages.has(p.startsWith('fr/') ? p.slice(3) : 'fr/' + p));
}

export function checkLinks(dist, base, { twins = true } = {}) {
  const prefix = base.endsWith('/') ? base : base + '/';
  const files = walk(dist).map((f) => relative(dist, f).split(sep).join('/'));
  const broken = files.filter((f) => f.endsWith('.html')).flatMap((rel) => brokenIn(dist, prefix, rel));
  return { broken, missingTwins: twins ? missingTwinsOf(files) : [] };
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const dist = process.argv[2] ?? 'dist';
  const twins = !process.argv.includes('--no-twins');
  const { broken, missingTwins } = checkLinks(dist, '/hugin-ci', { twins });
  for (const b of broken) console.error(`broken link in ${b.from}: ${b.href}`);
  for (const t of missingTwins) console.error(`no translation twin for ${t}`);
  if (broken.length || missingTwins.length) process.exit(1);
  console.log('links ok');
}
