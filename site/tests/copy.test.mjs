import { test } from 'node:test';
import assert from 'node:assert/strict';
import { writeClipboard } from '../src/scripts/copy.ts';

test('writeClipboard writes the exact text and reports done', async () => {
  let written = null;
  const result = await writeClipboard('curl -fsSL x | sh', { writeText: async (s) => { written = s; } });
  assert.equal(result, 'done');
  assert.equal(written, 'curl -fsSL x | sh');
});

test('writeClipboard reports failed when the clipboard refuses', async () => {
  const result = await writeClipboard('x', { writeText: async () => { throw new Error('denied'); } });
  assert.equal(result, 'failed');
});

test('writeClipboard reports failed when there is no clipboard', async () => {
  assert.equal(await writeClipboard('x', undefined), 'failed');
});
