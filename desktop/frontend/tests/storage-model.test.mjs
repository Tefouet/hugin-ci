import assert from "node:assert/strict";
import test from "node:test";
import { formatBytes } from "../src/storage-model.ts";

test("sizes read in the largest unit under 1024", () => {
  assert.equal(formatBytes(0, "en"), "0 B");
  assert.equal(formatBytes(1023, "en"), "1023 B");
  assert.equal(formatBytes(1536, "en"), "1.5 KB");
  assert.equal(formatBytes(5 * 1024 ** 3, "en"), "5 GB");
});

test("French sizes use the French unit and decimal comma", () => {
  assert.equal(formatBytes(1536, "fr"), "1,5 Ko");
  assert.equal(formatBytes(2.25 * 1024 ** 2, "fr"), "2,3 Mo");
});
