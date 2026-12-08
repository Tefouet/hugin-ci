import assert from "node:assert/strict";
import test from "node:test";
import { SelectedRun } from "../src/selected-run.ts";

test("uses raw byte offsets and drains a final chunk after completion", async () => {
  let state = "running";
  const reads = [];
  const output = [];
  const chunks = new Map([[0, { Data: "é", Next: 12 }]]);
  const selected = new SelectedRun({
    detail: async () => ({ Row: { State: state } }),
    log: async offset => {
      reads.push(offset);
      return chunks.get(offset) ?? { Data: "", Next: offset };
    },
    show() {}, append: text => output.push(text), gone: () => assert.fail("unexpected missing log"),
  });
  await selected.refresh(true);
  chunks.set(12, { Data: "tail", Next: 16 });
  await selected.refresh(false);
  state = "passed";
  chunks.set(16, { Data: "end", Next: 19 });
  await selected.refresh(true);
  await selected.refresh(false);
  assert.deepEqual(reads, [0, 12, 12, 16, 16, 19]);
  assert.deepEqual(output, ["é", "tail", "end"]);
});

test("queues completion during an outstanding read and ignores a deselected run", async () => {
  const pending = Promise.withResolvers();
  let state = "running";
  const states = [];
  let reads = 0;
  const selected = new SelectedRun({
    detail: async () => ({ Row: { State: state } }),
    log: async offset => ++reads === 1 ? pending.promise : { Next: offset, Data: "" },
    show: detail => states.push(detail.Row.State), append() {}, gone() {},
  });
  const first = selected.refresh(true);
  await new Promise(resolve => setImmediate(resolve));
  state = "failed";
  const last = selected.refresh(true);
  pending.resolve({ Next: 0, Data: "" });
  await Promise.all([first, last]);
  assert.deepEqual(states, ["running", "failed"]);
  assert.equal(reads, 2);

  const delayed = Promise.withResolvers();
  const old = new SelectedRun({ detail: async () => delayed.promise, log: assert.fail,
    show: () => assert.fail("rendered stale selection"), append: assert.fail, gone: assert.fail });
  const initial = old.refresh(true);
  old.close();
  delayed.resolve({ Row: { State: "running" } });
  await initial;
});

test("an interrupted selection accepts a recorded exit and tails only while running", async () => {
  const states = [];
  let reads = 0;
  let row = { State: "running", Code: null };
  const selected = new SelectedRun({
    detail: async () => ({ Row: row }),
    log: async offset => { reads++; return { Next: offset, Data: "" }; },
    show: detail => states.push(detail.Row.State), append() {}, gone() {},
  });
  await selected.refresh(true);
  await selected.refresh(false);
  assert.equal(reads, 2);
  row = { State: "interrupted", Code: null };
  await selected.refresh(true);
  const interruptedReads = reads;
  await selected.refresh(false);
  assert.equal(reads, interruptedReads);
  row = { State: "passed", Code: 0 };
  await selected.refresh(true);
  await selected.refresh(true);
  await selected.refresh(false);
  assert.deepEqual(states, ["running", "interrupted", "passed"]);
  assert.equal(reads, interruptedReads + 1);
});
