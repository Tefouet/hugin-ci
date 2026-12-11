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
