import assert from "node:assert/strict";
import test from "node:test";
import { counts, matches, projectState, sortProjects } from "../src/project-filter.ts";

const item = (Name, index, State, Started, active = false) => ({
  Name, Root: "/code/" + Name, index, active, latest: State ? { State, Started } : undefined,
});
const items = [
  item("web", 0, "passed", "2026-12-08T10:00:00Z"),
  item("Api", 1, "failed", "2026-12-08T09:00:00Z"),
  item("docs", 2),
  item("shop", 3, "passed", "2026-12-08T11:00:00Z", true),
  item("cli", 4, "interrupted", "2026-12-08T08:00:00Z"),
];

test("derives a state from the latest run and the launcher", () => {
  assert.deepEqual(items.map(projectState), ["passed", "failed", "never", "running", "other"]);
  assert.equal(projectState(item("x", 0, "cached", "2026-12-08T10:00:00Z")), "passed");
});

test("searches name and path, case-insensitively, then filters by state", () => {
  assert.deepEqual(items.filter(i => matches(i, "API", "")).map(i => i.Name), ["Api"]);
  assert.deepEqual(items.filter(i => matches(i, "/code/s", "")).map(i => i.Name), ["shop"]);
  assert.deepEqual(items.filter(i => matches(i, "", "never")).map(i => i.Name), ["docs"]);
  assert.deepEqual(items.filter(i => matches(i, "  ", "passed")).map(i => i.Name), ["web"]);
});

test("sorts by added order, name, recency and urgency", () => {
  const names = sort => sortProjects(items, sort).map(i => i.Name);
  assert.deepEqual(names(""), ["web", "Api", "docs", "shop", "cli"]);
  assert.deepEqual(names("name"), ["Api", "cli", "docs", "shop", "web"]);
  assert.deepEqual(names("recent"), ["shop", "web", "Api", "cli", "docs"]);
  assert.deepEqual(names("state"), ["Api", "shop", "cli", "web", "docs"]);
  assert.deepEqual(items.map(i => i.Name), ["web", "Api", "docs", "shop", "cli"], "input untouched");
});

test("counts each filter within the current search", () => {
  assert.deepEqual(counts(items, ""), { "": 5, failed: 1, passed: 1, running: 1, never: 1 });
  assert.deepEqual(counts(items, "s"), { "": 2, failed: 0, passed: 0, running: 1, never: 1 });
});
