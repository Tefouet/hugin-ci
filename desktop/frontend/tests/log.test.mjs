import assert from "node:assert/strict";
import test from "node:test";
import { lineKind } from "../src/log.ts";

test("results and section rules are classified, other lines stay plain", () => {
  assert.equal(lineKind("✗ échec : go test -json"), "bad");
  assert.equal(lineKind("FAIL    example.com/demo  0.671s"), "bad");
  assert.equal(lineKind("  ✓ Workflows (Actionlint) (0s)"), "good");
  assert.equal(lineKind("ok  \texample.com/demo\t0.2s"), "good");
  assert.equal(lineKind("── Barrière qualité"), "head");
  assert.equal(lineKind("qualité : 1 dégradation"), "");
  assert.equal(lineKind("okay then"), "");
  assert.equal(lineKind('{"level":"fatal","msg":"EOF","time":"now"}'), "bad");
  assert.equal(lineKind('time="now" level=error msg="no docker"'), "bad");
  assert.equal(lineKind("level=warning msg=arch"), "");
});
