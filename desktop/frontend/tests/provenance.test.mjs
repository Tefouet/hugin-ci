import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { provenanceLine } from "../src/provenance.ts";

// A translator over the real locale files, formatted as i18n.ts does.
function translator(lang) {
  const messages = JSON.parse(readFileSync(new URL(`../../../internal/i18n/locales/${lang}.json`, import.meta.url), "utf8"));
  return (key, ...values) => {
    let next = 0;
    return (messages[key] ?? key).replace(/%[ds]/g, m => (next < values.length ? String(values[next++]) : m));
  };
}
const en = translator("en");
const fr = translator("fr");
const tool = (check, tool, version, source) => ({ check, tool, version, source });

test("provenanceLine names the commit, a changed tree and the tools", () => {
  const p = { recorded: true, info: { commit: "abc1234def", dirty: true, version: "1.0", network: "" }, tools: [tool("node", "eslint", "9.1.0", "project")] };
  assert.equal(provenanceLine(p, en), "Ran on abc1234+dirty with eslint 9.1.0 (project)");
});

test("provenanceLine lists act images with digests cut to 12 hex", () => {
  const digest = "catthehacker/ubuntu@sha256:" + "1234567890abcdef".repeat(4);
  const p = { recorded: true, info: { commit: "abc1234def", dirty: false, version: "1.0", network: "" }, tools: [tool("act", "ubuntu-latest", digest, "pinned"), tool("act", "act", "", "path")] };
  assert.equal(provenanceLine(p, en), "Ran on abc1234 with act (path); images ubuntu-latest: catthehacker/ubuntu@sha256:1234567890ab…");
});

test("provenanceLine says when nothing was recorded", () => {
  const p = { recorded: false, info: { commit: "", dirty: false, version: "", network: "" }, tools: null };
  assert.equal(provenanceLine(p, en), "Not recorded");
  assert.equal(provenanceLine(p, fr), "Non enregistré");
});
