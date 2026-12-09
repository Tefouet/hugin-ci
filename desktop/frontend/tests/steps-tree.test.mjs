import assert from "node:assert/strict";
import test from "node:test";
import {
  Folding, defaultOpen, formatSpan, jobRows, pickVariant, stepKey, stepState, stepStates, tailLines, variantKey, variantState, variantTitle,
} from "../src/steps-tree.ts";

const step = (Name, Result = "", Stage = "") => ({ Name, Stage, Result, Start: "", DurationMS: 0, Lines: [] });
const variant = (Name, Steps, Label = "") => ({ Name, Label, Steps });

test("a step without a result runs while the run is active, and was not run after", () => {
  assert.equal(stepState(step("s"), true), "running");
  assert.equal(stepState(step("s"), false), "not_run");
  assert.equal(stepState(step("s", "success"), false), "passed");
  assert.equal(stepState(step("s", "failure"), true), "failed");
  assert.equal(stepState(step("s", "skipped"), true), "not_applicable");
});

test("a step without a result that a later step follows has ended", () => {
  const steps = [step("Checkout", "", "Pre"), step("Setup Node", "", "Pre"), step("Checkout", "success", "Main"), step("Setup Node", "", "Main")];
  assert.deepEqual(stepStates(steps, true), ["passed", "passed", "passed", "running"]);
  assert.deepEqual(stepStates(steps, false), ["passed", "passed", "passed", "not_run"]);
  assert.deepEqual([...defaultOpen(steps, true)], [stepKey(steps[3], 3)], "only the last step runs");
  assert.equal(variantState(variant("v", steps.slice(0, 3)), false), "passed");
  assert.deepEqual(stepStates(null, true), []);
});

test("a variant takes its worst step", () => {
  assert.equal(variantState(variant("v", [step("a", "success"), step("b", "failure")]), true), "failed");
  assert.equal(variantState(variant("v", [step("a", "success"), step("b")]), true), "running");
  assert.equal(variantState(variant("v", [step("a", "success"), step("b")]), false), "not_run");
  assert.equal(variantState(variant("v", [step("a", "success")]), false), "passed");
  assert.equal(variantState(variant("v", []), true), "running");
});

test("the selection prefers a failure, then a running variant, and keeps the current one", () => {
  const jobs = [
    { ID: "build", Variants: [variant("CI/build", [step("a", "success")])] },
    { ID: "test", Variants: [variant("CI/test-1", [step("a")]), variant("CI/test-2", [step("a", "failure")])] },
  ];
  const failed = variantKey(jobs[1], jobs[1].Variants[1]);
  assert.equal(pickVariant(jobs, true), failed);
  jobs[1].Variants[1].Steps[0].Result = "success";
  assert.equal(pickVariant(jobs, true), variantKey(jobs[1], jobs[1].Variants[0]));
  assert.equal(pickVariant(jobs, false), variantKey(jobs[0], jobs[0].Variants[0]));
  assert.equal(pickVariant(jobs, true, failed), failed, "an existing selection stays");
  assert.equal(pickVariant([], true), "");
});

test("failed steps unfold, else the running one", () => {
  const steps = [step("setup", "success"), step("build", "failure"), step("deploy")];
  assert.deepEqual([...defaultOpen(steps, true)], [stepKey(steps[1], 1)]);
  steps[1].Result = "success";
  assert.deepEqual([...defaultOpen(steps, true)], [stepKey(steps[2], 2)]);
  assert.deepEqual([...defaultOpen(steps, false)], []);
});

test("folding follows the defaults until the user touches the variant", () => {
  const fold = new Folding();
  const first = new Set(["a"]);
  assert.equal(fold.isOpen("v", "a", first), true);
  assert.equal(fold.isOpen("v", "b", new Set(["b"])), true, "defaults move on with the run");
  fold.toggle("v", "b", new Set(["b"]));
  assert.equal(fold.isOpen("v", "b", new Set(["b"])), false, "a folded step stays folded");
  assert.equal(fold.isOpen("v", "c", new Set(["c"])), false, "the user's choice replaces the defaults");
  assert.equal(fold.isOpen("w", "x", new Set(["x"])), true, "other variants keep their defaults");
});

test("durations read like GitHub's", () => {
  assert.equal(formatSpan(0), "");
  assert.equal(formatSpan(51), "<1s");
  assert.equal(formatSpan(2400), "2s");
  assert.equal(formatSpan(65_000), "1m 05s");
  assert.equal(formatSpan(3_725_000), "1h 02m");
});

test("long steps show their last lines and count the hidden ones", () => {
  assert.deepEqual(tailLines([1, 2, 3, 4], 2), { shown: [3, 4], hidden: 2 });
  assert.deepEqual(tailLines(null), { shown: [], hidden: 0 });
});

test("the job column follows the checks and nests called and matrix jobs", () => {
  const nestedQuality = { ID: "quality", Caller: "quality", Variants: [variant("Gate/OptiStore quality/quality ", [step("a")])] };
  const cargo = { ID: "cargo-check", Caller: "quality", Variants: [variant("Gate/OptiStore quality/cargo-check", [step("a", "success")])] };
  const build = { ID: "build", Variants: [variant("CI/build", [step("a", "failure")])] };
  const matrix = { ID: "test", Variants: [variant("CI/test-1", [], "os: a"), variant("CI/test-2", [], "os: b")] };
  const checks = [{ ID: "quality", Status: "running" }, { ID: "publish", Status: "planned" }, { ID: "build", Status: "failed" }];
  const rows = jobRows([nestedQuality, cargo, build, matrix], checks, true);
  assert.deepEqual(rows.map(row => [row.kind, row.id ?? row.label, row.nested ?? false, row.state]), [
    ["group", "quality", false, "running"],
    ["variant", "quality", true, undefined],
    ["variant", "cargo-check", true, undefined],
    ["empty", "publish", false, "planned"],
    ["variant", "build", false, "failed"],
    ["group", "test", false, "running"],
    ["variant", "os: a", true, undefined],
    ["variant", "os: b", true, undefined],
  ]);
  assert.notEqual(variantKey(nestedQuality, nestedQuality.Variants[0]), variantKey({ ID: "quality", Variants: [] }, nestedQuality.Variants[0]),
    "a called job reusing the caller's ID keeps its own key");
  assert.equal(variantTitle(cargo, cargo.Variants[0]), "quality / cargo-check");
});

test("a matrix variant is titled with its values", () => {
  assert.equal(variantTitle({ ID: "test" }, variant("CI/test-2", [], "flavor: bad")), "test (flavor: bad)");
  assert.equal(variantTitle({ ID: "build" }, variant("CI/build", [])), "build");
});
