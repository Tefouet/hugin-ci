import assert from "node:assert/strict";
import test from "node:test";
import {
  formatSpan, hasProgress, headline, orderPhases, percent, phaseKey, phaseNote, phaseSpan, phaseState,
} from "../src/scan-progress-model.ts";

const phase = (Phase, Status, fields = {}) => ({ Phase, Status, Detail: "", Count: 0, Started: 0, Ended: 0, ...fields });

test("phases are named from the catalog, security ones after their category", () => {
  assert.equal(phaseKey("complexity"), "app.scan.phase.complexity");
  assert.equal(phaseKey("security.deps"), "app.security.category.deps");
});

test("phases follow the run order, unknown ones last in their own order", () => {
  const got = orderPhases([phase("report", "pending"), phase("zeta", "pending"), phase("security.secrets", "pending"),
    phase("alpha", "pending"), phase("checks", "pending"), phase("todos", "pending")]);
  assert.deepEqual(got.map(item => item.Phase), ["checks", "todos", "security.secrets", "report", "zeta", "alpha"]);
  assert.deepEqual(orderPhases(null), []);
});

test("each status maps to a mark of the steps view", () => {
  assert.equal(phaseState("pending"), "planned");
  assert.equal(phaseState("running"), "running");
  assert.equal(phaseState("done"), "passed");
  assert.equal(phaseState("failed"), "failed");
  assert.equal(phaseState("skipped"), "skipped");
  assert.equal(phaseState("interrupted"), "interrupted");
  assert.equal(phaseState("odd"), "planned");
});

test("a phase runs until now, or from its start to its end", () => {
  assert.equal(phaseSpan(phase("todos", "running", { Started: 1000 }), 4500), 3500);
  assert.equal(phaseSpan(phase("todos", "done", { Started: 1000, Ended: 3000 }), 9999), 2000);
  assert.equal(phaseSpan(phase("todos", "skipped", { Ended: 3000 }), 9999), 0);
  assert.equal(phaseSpan(phase("todos", "pending"), 9999), 0);
  assert.equal(phaseSpan(phase("todos", "running", { Started: 5000 }), 1000), 0);
});

test("the bar is the share of ended phases", () => {
  assert.equal(percent(0, 0), 0);
  assert.equal(percent(1, 3), 33);
  assert.equal(percent(3, 3), 100);
  assert.equal(percent(5, 3), 100);
  assert.equal(percent(-1, 3), 0);
});

test("durations read like the steps view", () => {
  assert.equal(formatSpan(0), "");
  assert.equal(formatSpan(400), "<1s");
  assert.equal(formatSpan(42_000), "42s");
  assert.equal(formatSpan(187_000), "3m 07s");
  assert.equal(formatSpan(3_900_000), "1h 05m");
});

test("each phase says what it found, why it was skipped or what runs", () => {
  assert.deepEqual(phaseNote(phase("complexity", "done", { Count: 3 })), ["app.scan.count.complexity", 3]);
  assert.deepEqual(phaseNote(phase("security.sast", "done", { Count: 0 })), ["app.scan.count.security", 0]);
  assert.deepEqual(phaseNote(phase("checks", "failed", { Count: 2 })), ["app.scan.count.checks", 2]);
  assert.equal(phaseNote(phase("report", "failed", { Detail: "disk full" })), "disk full");
  assert.equal(phaseNote(phase("report", "done")), null);
  assert.equal(phaseNote(phase("security.deps", "skipped", { Detail: "osv-scanner not found" })), "osv-scanner not found");
  assert.deepEqual(phaseNote(phase("security.iac", "skipped")), ["app.state.not_applicable"]);
  assert.equal(phaseNote(phase("checks", "running", { Detail: "Go tests" })), "Go tests");
  assert.equal(phaseNote(phase("history", "running")), null);
  assert.equal(phaseNote(phase("history", "pending")), null);
});

test("the headline says running, finished or stopped", () => {
  const view = (Active, Phases, Started = 1000, Ended = 0) => ({ Active, Phases, Done: 0, Total: Phases.length, Started, Ended });
  assert.deepEqual(headline(view(true, [phase("todos", "running")]), 5000), ["app.scan.progress.running"]);
  assert.deepEqual(headline(view(false, [phase("todos", "done")], 1000, 43_000), 0), ["app.scan.progress.done", "42s"]);
  assert.deepEqual(headline(view(false, [phase("checks", "failed"), phase("todos", "done")], 1000, 1200), 0), ["app.scan.progress.done", "<1s"]);
  assert.deepEqual(headline(view(false, [phase("todos", "interrupted")], 1000, 11_000), 0), ["app.scan.progress.stopped", "10s"]);
  assert.deepEqual(headline(view(false, [phase("report", "failed")], 1000, 3000), 0), ["app.scan.progress.stopped", "2s"]);
});

test("an empty view has nothing to show", () => {
  assert.equal(hasProgress(null), false);
  assert.equal(hasProgress({ Active: true, Phases: null, Done: 0, Total: 0, Started: 0, Ended: 0 }), false);
  assert.equal(hasProgress({ Active: false, Phases: [phase("todos", "done")], Done: 1, Total: 1, Started: 1, Ended: 2 }), true);
});
