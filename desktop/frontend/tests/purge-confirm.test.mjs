import assert from "node:assert/strict";
import test from "node:test";
import { purgeConfirm } from "../src/purge-confirm.ts";

function clock() {
  let pending;
  return {
    schedule: (fn) => { pending = fn; return 1; },
    cancel: () => { pending = undefined; },
    fire: () => { const fn = pending; pending = undefined; fn?.(); },
  };
}

test("the first click only arms the purge", () => {
  let purged = 0;
  const c = clock();
  const p = purgeConfirm(() => purged++, 4000, c.schedule, c.cancel);
  assert.equal(p.click(), "armed");
  assert.equal(p.armed(), true);
  assert.equal(purged, 0);
});

test("a second click confirms the purge", () => {
  let purged = 0;
  const c = clock();
  const p = purgeConfirm(() => purged++, 4000, c.schedule, c.cancel);
  p.click();
  assert.equal(p.click(), "confirmed");
  assert.equal(purged, 1);
  assert.equal(p.armed(), false);
});

test("the confirmation lapses after the delay", () => {
  let purged = 0, changes = 0;
  const c = clock();
  const p = purgeConfirm(() => purged++, 4000, c.schedule, c.cancel, () => changes++);
  p.click();
  c.fire();
  assert.equal(p.armed(), false);
  assert.equal(changes, 1);
  assert.equal(p.click(), "armed");
  assert.equal(purged, 0);
});
