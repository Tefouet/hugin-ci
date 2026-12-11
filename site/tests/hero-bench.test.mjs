import { test } from 'node:test';
import assert from 'node:assert/strict';
import { SCENES, STOP, GATE_X, LIMIT, poseAt, sceneAt, CYCLE } from '../src/scripts/hero-bench-model.ts';

const byId = (id) => SCENES.find((s) => s.id === id);

test('the four runs come from the real recordings, in order', () => {
  assert.deepEqual(SCENES.map((s) => s.id), ['secret', 'test', 'complexity', 'pass']);
  assert.equal(byId('secret').failsAt, 'scan');
  assert.equal(byId('test').failsAt, 'press');
  assert.equal(byId('complexity').failsAt, 'gate');
  assert.equal(byId('complexity').complexity, 15);
  assert.equal(byId('pass').failsAt, null);
});

test('a crate drops from the hopper before it moves', () => {
  const start = poseAt(byId('pass'), 0);
  assert.equal(start.x, STOP.start);
  assert.ok(start.z > 0);
  assert.equal(poseAt(byId('pass'), 0.9).z, 0);
});

test('a secret stops the crate at the scanner and sends it back', () => {
  const s = byId('secret');
  const scanning = poseAt(s, 2.5);
  assert.equal(scanning.x, STOP.scan);
  assert.ok(scanning.beam > 0);
  const verdict = poseAt(s, 3.2);
  assert.equal(verdict.lamps.scan, 'fail');
  assert.equal(verdict.step, 'scan-fail');
  const end = poseAt(s, s.duration - 0.01);
  assert.ok(end.x < STOP.scan);
  assert.ok(end.opacity < 0.2);
  assert.equal(end.lamps.press, 'off');
});

test('a failing test lights the press red and never reaches the gate', () => {
  const s = byId('test');
  assert.equal(poseAt(s, 3.2).lamps.scan, 'ok');
  const pressing = poseAt(s, 4.8);
  assert.equal(pressing.x, STOP.press);
  assert.ok(pressing.ram > 0.5);
  assert.equal(poseAt(s, 5.6).lamps.press, 'fail');
  for (let t = 0; t < s.duration; t += 0.1) assert.ok(poseAt(s, t).x <= STOP.press);
});

test('complexity over the limit keeps the gate shut', () => {
  const s = byId('complexity');
  const read = poseAt(s, 7.6);
  assert.equal(read.x, STOP.gate);
  assert.equal(read.needle, 15);
  assert.ok(read.needle > LIMIT);
  assert.equal(read.lamps.gate, 'fail');
  for (let t = 0; t < s.duration; t += 0.1) {
    const p = poseAt(s, t);
    assert.equal(p.panel, 0);
    assert.ok(p.x + 15 < GATE_X);
  }
});

test('a clean push opens the gate and reaches origin', () => {
  const s = byId('pass');
  const read = poseAt(s, 7.6);
  assert.ok(read.needle <= LIMIT);
  assert.equal(read.lamps.gate, 'ok');
  assert.equal(poseAt(s, 8.1).panel, 1);
  const end = poseAt(s, s.duration - 0.01);
  assert.equal(end.x, STOP.origin);
  assert.equal(end.lamps.origin, 'ok');
  assert.equal(end.step, 'pass');
});

test('the crate only passes the gate line while the panel is up', () => {
  const s = byId('pass');
  for (let t = 0; t < s.duration; t += 0.05) {
    const p = poseAt(s, t);
    if (p.x + 15 > GATE_X - 2 && p.x - 15 < GATE_X + 2) assert.equal(p.panel, 1, `t=${t.toFixed(2)}`);
  }
});

test('the loop walks through every run and wraps', () => {
  assert.equal(CYCLE, SCENES.reduce((sum, s) => sum + s.duration, 0));
  assert.equal(sceneAt(0).scene.id, 'secret');
  assert.equal(sceneAt(CYCLE - 0.01).scene.id, 'pass');
  assert.equal(sceneAt(CYCLE + 0.5).scene.id, 'secret');
  assert.ok(Math.abs(sceneAt(CYCLE + 0.5).t - 0.5) < 1e-9);
});
