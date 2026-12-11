import assert from "node:assert/strict";
import test from "node:test";
import { diffLines, showApprove } from "../src/trust-model.ts";

test("showApprove only for a failed run blocked by the trust step", () => {
  const blocked = { Row: { State: "failed" }, Checks: [{ ID: "trust", Status: "failed" }] };
  assert.equal(showApprove(blocked), true);
  assert.equal(showApprove({ Row: { State: "failed" }, Checks: [{ ID: "go", Status: "failed" }] }), false);
  assert.equal(showApprove({ Row: { State: "passed" }, Checks: [{ ID: "trust", Status: "failed" }] }), false);
  assert.equal(showApprove({ Row: { State: "failed" }, Checks: null }), false);
});

test("diffLines lists removed then added commands, as the CLI does", () => {
  assert.deepEqual(diffLines({ Added: ["node: pnpm run test => vitest run --bail"], Removed: ["node: pnpm run test => vitest run"] }), [
    "- node: pnpm run test => vitest run",
    "+ node: pnpm run test => vitest run --bail",
  ]);
  assert.deepEqual(diffLines({ Added: null, Removed: null }), []);
});
