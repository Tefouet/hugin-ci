import assert from "node:assert/strict";
import test from "node:test";
import { runnableEvents } from "../src/events.ts";

test("offers only the act events a workflow declares, in a fixed order", () => {
  assert.deepEqual(runnableEvents(["workflow_dispatch", "push"]), ["push", "workflow_dispatch"]);
  assert.deepEqual(runnableEvents(["pull_request"]), ["pull_request"]);
});

test("offers nothing for a workflow act cannot start from the app", () => {
  assert.deepEqual(runnableEvents(["deployment_status", "schedule"]), []);
  assert.deepEqual(runnableEvents([]), []);
  assert.deepEqual(runnableEvents(null), []);
  assert.deepEqual(runnableEvents(undefined), []);
});
