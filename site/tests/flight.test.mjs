import { test } from 'node:test';
import assert from 'node:assert/strict';
import { progressOf } from '../src/scripts/flight.ts';

test('a chapter below the middle of the screen has not started', () => {
  assert.equal(progressOf(600, 1000, 800), 0);
});

test('a chapter whose top is at the middle starts at 0', () => {
  assert.equal(progressOf(400, 1000, 800), 0);
});

test('halfway through a chapter is 0.5', () => {
  assert.equal(progressOf(-100, 1000, 800), 0.5);
});

test('a chapter scrolled past is complete, never more', () => {
  assert.equal(progressOf(-5000, 1000, 800), 1);
});

test('a zero-height chapter does not divide by zero', () => {
  assert.equal(progressOf(-10, 0, 800), 1);
});

import { hopFrames, PERCH } from '../src/scripts/flight.ts';

test('the raven hops in an arc from one perch to the next and lands there', () => {
  const frames = hopFrames(0, 1);
  assert.equal(frames[0].transform, `translate(${PERCH[0]}px, 0px)`);
  assert.equal(frames.at(-1).transform, `translate(${PERCH[1]}px, 0px)`);
  const lifts = frames.map((f) => Number(/, (-?[\d.]+)px/.exec(f.transform)[1]));
  assert.ok(Math.min(...lifts) < -20, 'it rises above the rail');
});

test('a longer flight goes higher', () => {
  const top = (frames) => Math.min(...frames.map((f) => Number(/, (-?[\d.]+)px/.exec(f.transform)[1])));
  assert.ok(top(hopFrames(0, 2)) < top(hopFrames(0, 1)));
});
