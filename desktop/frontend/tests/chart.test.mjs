import assert from "node:assert/strict";
import test from "node:test";
import { segments } from "../src/chart.ts";

const point = (day, Score, Break = false) => ({
  At: new Date(Date.UTC(2026, 11, day)).toISOString(), Score, Break,
});
const series = (Profile, ...Points) => ({ Profile, Points });

test("a break starts a new polyline at the first incomparable scan", () => {
  assert.deepEqual(segments([
    series("quick", point(1, 75), point(2, 50, true), point(5, 100)),
    series("release", point(3, 0)),
  ], 200, 80), [
    { profile: "quick", paths: ["0,20", "50,40 200,0"] },
    { profile: "release", paths: ["100,80"] },
  ]);
});

test("a missing score leaves a gap and contributes no point", () => {
  assert.deepEqual(segments([
    series("full", point(1, 0), point(2, null), point(3, 50)),
    series("quick", point(4, null)),
  ], 120, 40), [
    { profile: "full", paths: ["0,40", "80,20"] },
    { profile: "quick", paths: [] },
  ]);
});

test("coincident dates and out-of-range scores stay inside the chart", () => {
  const [result] = segments([series("full", point(1, -1), point(1, 101))], 60, 20);
  assert.deepEqual(result.paths, ["30,20 30,0"]);
  assert.deepEqual(segments([], 60, 20), []);
});
