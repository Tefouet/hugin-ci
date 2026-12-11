import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { parseTranscript, statusOf } from '../src/scripts/transcript.ts';

test('parseTranscript splits typed commands from output and keeps blank lines', () => {
  assert.deepEqual(parseTranscript('$ git push\nok\n\n'), [
    { kind: 'cmd', text: 'git push' },
    { kind: 'out', text: 'ok' },
    { kind: 'out', text: '' },
  ]);
});

test('parseTranscript drops the single trailing newline of a file', () => {
  assert.deepEqual(parseTranscript('$ a\nb\n'), [
    { kind: 'cmd', text: 'a' },
    { kind: 'out', text: 'b' },
  ]);
});

test('a "$ " line inside the output of a check is output, not a typed command', () => {
  const lines = parseTranscript('$ git push\n▶ Go\n── Go\n$ go vet ./...\n');
  assert.deepEqual(lines.map((l) => l.kind), ['cmd', 'out', 'out', 'out']);
});

test('statusOf marks real failure lines as fail', () => {
  for (const line of [
    '✗ failed: 1 secret(s) detected (100ms)',
    '✗ Quality gate (100ms)',
    '--- FAIL: TestTotalWithDiscount (0.00s)',
    "error: failed to push some refs to 'github.com:acme/invoice.git'",
    '✗ échec : 1 dégradation (100ms)',
  ]) assert.equal(statusOf(line), 'fail', line);
});

test('statusOf marks real success lines as pass', () => {
  for (const line of ['✓ passed (1s)', '✓ Go (1s)', '✓ réussi (100ms)', 'ok  \texample.com/invoice\t0.600s\tcoverage: 100.0% of statements'])
    assert.equal(statusOf(line), 'pass', line);
});

test('statusOf leaves other lines neutral', () => {
  for (const line of ['▶ Go', '$ go vet ./...', 'coverage: 100.0% of statements', ''])
    assert.equal(statusOf(line), 'neutral', line);
});

test('every recorded scene parses with exactly one typed command first', () => {
  for (const lang of ['en', 'fr'])
    for (const scene of ['commit-blocked', 'push-failed', 'push-passed']) {
      const lines = parseTranscript(readFileSync(new URL(`../src/data/demo/${lang}/${scene}.txt`, import.meta.url), 'utf8'));
      assert.equal(lines[0].kind, 'cmd', `${lang}/${scene}`);
      assert.equal(lines.filter((l) => l.kind === 'cmd').length, 1, `${lang}/${scene}`);
    }
});

test('gateExcerpt keeps the quality gate block of a recording, from its header to its verdict', async () => {
  const { gateExcerpt } = await import('../src/scripts/transcript.ts');
  for (const lang of ['en', 'fr']) {
    const text = readFileSync(new URL(`../src/data/demo/${lang}/push-complexity.txt`, import.meta.url), 'utf8');
    const lines = gateExcerpt(text);
    assert.ok(lines.some((l) => l.includes('shipping.go:4') && l.includes('15 > 12')), lang);
    assert.match(lines.at(-1), /^✗/, lang);
    assert.ok(!lines.some((l) => l.startsWith('▶') || l.startsWith('──')), lang);
    assert.ok(!lines.some((l) => l.includes('go test')), lang);
  }
});
