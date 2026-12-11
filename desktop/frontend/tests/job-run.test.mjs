import assert from "node:assert/strict";
import test from "node:test";
import { needsChain, partialCount, offlineAvailable } from "../src/job-run.ts";

const jobs = [
  { ID: "lint" },
  { ID: "build", Needs: null },
  { ID: "test", Needs: ["Build"] },
  { ID: "deploy", Needs: ["test", "lint2"] },
  { ID: "lint2", Needs: [] },
];

test("needsChain lists transitive needs in file order", () => {
  assert.deepEqual(needsChain(jobs.slice(0, 4), "deploy"), ["build", "test"]);
  assert.deepEqual(needsChain(jobs, "deploy"), ["build", "test", "lint2"]);
  assert.deepEqual(needsChain(jobs, "lint"), []);
  assert.deepEqual(needsChain(jobs, "DEPLOY"), ["build", "test", "lint2"]);
});

test("needsChain stops on cycles and excludes the job itself", () => {
  const cycle = [{ ID: "a", Needs: ["b"] }, { ID: "b", Needs: ["a", "a"] }];
  assert.deepEqual(needsChain(cycle, "a"), ["b"]);
  assert.deepEqual(needsChain([{ ID: "x", Needs: ["x"] }], "x"), []);
});

test("partialCount counts the jobs that ran", () => {
  assert.deepEqual(partialCount([{ Status: "passed" }, { Status: "failed" }, { Status: "skipped" }]), { run: 2, total: 3 });
  assert.equal(partialCount([{ Status: "passed" }, { Status: "not_applicable" }]), undefined);
  assert.equal(partialCount([]), undefined);
});

test("offlineAvailable only off the host runner", () => {
  assert.equal(offlineAvailable("docker"), true);
  assert.equal(offlineAvailable("host"), false);
});
