import assert from "node:assert/strict";
import test from "node:test";
import { locateLine, summaryText } from "../src/failure.ts";
import { initStrings } from "../src/i18n.ts";

// Without a document, initStrings would fail; t falls back to the key when no strings are loaded.
const none = "app.failure.none";

test("locateLine finds where a 1-based line starts across text nodes", () => {
  assert.deepEqual(locateLine(["a\nb\n", "c\nd"], 3), { chunk: 1, offset: 0 });
  assert.deepEqual(locateLine(["a\nb\n"], 2), { chunk: 0, offset: 2 });
  assert.deepEqual(locateLine(["a\nb", "c\n"], 2), { chunk: 0, offset: 2 });
  assert.deepEqual(locateLine(["a"], 1), { chunk: 0, offset: 0 });
  assert.equal(locateLine(["a"], 5), undefined);
  assert.equal(locateLine(["a\nb\n"], 3), undefined);
  assert.equal(locateLine(["a"], 0), undefined);
});

test("summaryText gives one unit — line per line", () => {
  const line = Text => ({ Text, LogLine: 0, Path: "", Line: 0, Col: 0 });
  const unit = (Name, Lines) => ({ Kind: "check", Name, Job: "", Caller: "", Variant: "", StepIndex: -1, Lines });
  assert.equal(summaryText({ Units: [unit("Node", [line("× t")]), unit("Rust", [line("error[E0308]: x")])] }),
    "Node — × t\nRust — error[E0308]: x");
  assert.equal(summaryText({ Units: [unit("Node", [])] }), "Node — " + none);
});
