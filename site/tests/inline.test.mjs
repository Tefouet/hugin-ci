import { test } from 'node:test';
import assert from 'node:assert/strict';
import { splitCode } from '../src/scripts/inline.ts';

test('splitCode turns backticked runs into code parts', () => {
  assert.deepEqual(splitCode('run `hugin-ci install --repo` there.'), [
    { code: false, text: 'run ' },
    { code: true, text: 'hugin-ci install --repo' },
    { code: false, text: ' there.' },
  ]);
});

test('splitCode leaves text without backticks whole', () => {
  assert.deepEqual(splitCode('plain'), [{ code: false, text: 'plain' }]);
});

test('splitCode keeps an unmatched backtick as text', () => {
  assert.deepEqual(splitCode('a `b'), [{ code: false, text: 'a `b' }]);
});
