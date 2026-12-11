import { test } from 'node:test';
import assert from 'node:assert/strict';
import { stepAt, LOOP_MS } from '../src/scripts/ai-loop.ts';

test('stepAt starts on the first step', () => {
  assert.deepEqual(stepAt(0, [1000, 2000]), { index: 0, progress: 0 });
});

test('stepAt moves to the next step once a duration has passed', () => {
  assert.deepEqual(stepAt(1500, [1000, 2000]), { index: 1, progress: 0.25 });
});

test('stepAt loops back to the first step after the last one', () => {
  assert.deepEqual(stepAt(3500, [1000, 2000]), { index: 0, progress: 0.5 });
});

test('stepAt treats a negative clock as the start', () => {
  assert.deepEqual(stepAt(-20, [1000]), { index: 0, progress: 0 });
});

test('LOOP_MS gives one duration per step of the loop, each long enough to read', () => {
  assert.equal(LOOP_MS.length, 4);
  for (const ms of LOOP_MS) assert.ok(ms >= 3000, `${ms} ms is too short to read`);
});
