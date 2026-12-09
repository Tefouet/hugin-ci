import assert from "node:assert/strict";
import test from "node:test";
import { gapMessage, langName, location, matches, trendKey, wantsFullProfile } from "../src/quality-model.ts";

const gap = (Kind, Lang = "", Tool = "") => ({ Kind, Lang, Tool, Install: "" });
const finding = (fields) => ({
  File: "", Line: 0, EndLine: 0, Name: "", Kind: "", Value: 0, A: 0, B: 0,
  Other: "", OtherLine: 0, From: "", To: "", Reason: "", Tail: "", ...fields,
});

test("each kind of gap says why its part is missing", () => {
  assert.deepEqual(gapMessage("complexity", gap("tool", "js", "lizard"), "quick"), ["app.quality.gap.tool", "JavaScript/TypeScript", "lizard"]);
  assert.deepEqual(gapMessage("deadcode", gap("tool", "js", "knip"), "quick"), ["app.quality.gap.knip", "JavaScript/TypeScript"]);
  assert.deepEqual(gapMessage("deadcode", gap("na", "go", "deadcode"), "quick"), ["app.quality.gap.na", "Go", "deadcode"]);
  assert.deepEqual(gapMessage("coverage", gap("noreport", "python"), "quick"), ["app.quality.gap.noreport", "Python"]);
  assert.deepEqual(gapMessage("duplication", gap("off"), "quick"), ["app.quality.gap.off", "quality.duplication: 0"]);
  assert.deepEqual(gapMessage("checks", gap("profile"), "quick"), ["app.quality.gap.profile", "quick"]);
  assert.deepEqual(gapMessage("todo", gap("later"), "quick"), ["app.quality.gap.none"]);
});

test("an unknown language keeps its code", () => {
  assert.equal(langName("rust"), "Rust");
  assert.equal(langName("zig"), "zig");
});

test("the full profile is offered only where it measures the missing part", () => {
  assert.equal(wantsFullProfile(gap("profile"), "quick"), true);
  assert.equal(wantsFullProfile(gap("noreport", "js"), ""), true);
  assert.equal(wantsFullProfile(gap("noreport", "js"), "full"), false);
  assert.equal(wantsFullProfile(gap("profile"), "release"), false);
  assert.equal(wantsFullProfile(gap("tool", "js", "lizard"), "quick"), false);
});

test("the trend line tells first, incomparable, unchanged and changed scans apart", () => {
  assert.equal(trendKey({ HasPrevious: false, Comparable: false, Delta: 0, TodoDelta: 0 }), "app.quality.trend.first");
  assert.equal(trendKey({ HasPrevious: true, Comparable: false, Delta: 3, TodoDelta: 0 }), "app.quality.trend.incomparable");
  assert.equal(trendKey({ HasPrevious: true, Comparable: true, Delta: 0, TodoDelta: 0 }), "app.quality.trend.same");
  assert.equal(trendKey({ HasPrevious: true, Comparable: true, Delta: -1.5, TodoDelta: 0 }), "app.quality.trend.delta");
});

test("a location names the file, then its line or line range", () => {
  assert.equal(location("a.go"), "a.go");
  assert.equal(location("a.go", 4), "a.go:4");
  assert.equal(location("a.go", 4, 4), "a.go:4");
  assert.equal(location("a.go", 4, 9), "a.go:4-9");
});

test("the filter matches file, name, other file and kind, ignoring case", () => {
  const row = finding({ File: "apps/web/Cart.tsx", Name: "computeTotal", Other: "apps/admin/Cart.tsx", Kind: "exports" });
  assert.equal(matches(row, ""), true);
  assert.equal(matches(row, "  cart.TSX "), true);
  assert.equal(matches(row, "admin"), true);
  assert.equal(matches(row, "computetotal"), true);
  assert.equal(matches(row, "export"), true);
  assert.equal(matches(row, "invoice"), false);
});
