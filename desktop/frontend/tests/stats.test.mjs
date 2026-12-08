import assert from "node:assert/strict";
import test from "node:test";
import { bars, summarize } from "../src/stats.ts";

const row = (ID, Project, State, start, seconds) => ({
  ID, Project, State, Started: start,
  Ended: seconds === null ? "0001-01-01T00:00:00Z" : new Date(Date.parse(start) + seconds * 1000).toISOString(),
});
const rows = [
  row("e", "api", "running", "2026-12-08T10:05:00", null),
  row("d", "api", "failed", "2026-12-08T10:00:00", 4),
  row("c", "web", "passed", "2026-12-08T09:00:00", 1),
  row("b", "api", "passed", "2026-12-07T09:00:00", 2),
  row("a", "web", "interrupted", "2026-12-07T08:00:00", 3),
];

test("summarize counts finished runs, today's runs and projects whose latest run failed", () => {
  assert.deepEqual(summarize(rows, new Date("2026-12-08T12:00:00")), {
    finished: 3, rate: 2 / 3, median: 2000, today: 3, todayFailed: 1, failing: 1, projects: 2,
  });
});

test("summarize has no rate or median without finished runs", () => {
  const empty = summarize([rows[0]], new Date("2026-12-08T12:00:00"));
  assert.equal(empty.rate, null);
  assert.equal(empty.median, null);
});

test("bars run oldest first and scale against the slowest run", () => {
  assert.deepEqual(bars(rows, 3).map(({ row, share }) => [row.ID, share]), [["c", .25], ["d", 1], ["e", 0]]);
});
