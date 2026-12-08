import assert from "node:assert/strict";
import test from "node:test";
import { historyRowState } from "../src/history-row.ts";

test("resolves every previously running row missing from Live's running list by full ID", async () => {
  const ids = Array.from({ length: 7 }, (_, i) => "same-prefix-" + i);
  const live = new Map(ids.slice(0, 5).map(id => [id, "passed"]));
  live.set(ids[6], "running");
  const requested = [];
  const detail = async id => {
    requested.push(id);
    return { Row: { State: id === ids[5] ? "failed" : "passed" } };
  };
  const states = await Promise.all(ids.map(id => historyRowState(id, "running", live, detail)));
  assert.deepEqual(states, ["passed", "passed", "passed", "passed", "passed", "failed", "running"]);
  assert.deepEqual(requested, ids.slice(0, 6));
  assert.equal(await historyRowState("finished", "failed", live, assert.fail), "failed");
});
