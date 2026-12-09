import assert from "node:assert/strict";
import test from "node:test";
import {
  categoryKey, gapMessage, matches, packageText, severityCounts, severityKey, severityRank,
  shortFingerprint, sortFindings, sortLicenses, statusKey, total,
} from "../src/security-model.ts";

const finding = (fields) => ({
  Tool: "", Rule: "", Severity: "info", File: "", Line: 0, Title: "", Package: "", Version: "", Fixed: "",
  Redacted: "", Fingerprint: "", Status: "", Reason: "", New: false, ...fields,
});

test("severities rank from critical down to info", () => {
  assert.deepEqual(["critical", "high", "medium", "low", "info", "weird"].map(severityRank), [4, 3, 2, 1, 0, -1]);
  assert.equal(severityKey("high"), "app.security.severity.high");
  assert.equal(severityKey("weird"), "app.security.severity.info");
  assert.equal(categoryKey("deps"), "app.security.category.deps");
  assert.equal(statusKey("accepted_risk"), "app.security.status.accepted_risk");
});

test("the summary lists every severity worst first, missing ones as zero", () => {
  const counts = { high: 2, low: 1 };
  assert.deepEqual(severityCounts(counts), [["critical", 0], ["high", 2], ["medium", 0], ["low", 1], ["info", 0]]);
  assert.equal(total(counts), 3);
});

test("findings sort worst first with the accepted ones last, stable otherwise", () => {
  const rows = [
    finding({ Fingerprint: "low", Severity: "low" }),
    finding({ Fingerprint: "accepted", Severity: "critical", Status: "accepted_risk" }),
    finding({ Fingerprint: "high-a", Severity: "high" }),
    finding({ Fingerprint: "false", Severity: "low", Status: "false_positive" }),
    finding({ Fingerprint: "high-b", Severity: "high" }),
    finding({ Fingerprint: "critical", Severity: "critical" }),
  ];
  assert.deepEqual(sortFindings(rows).map(row => row.Fingerprint), ["critical", "high-a", "high-b", "low", "accepted", "false"]);
  assert.equal(rows[0].Fingerprint, "low", "the input is not modified");
});

test("denied licenses come first", () => {
  const rows = [
    { Package: "b", Name: "MIT", Denied: false },
    { Package: "z", Name: "GPL-3.0", Denied: true },
    { Package: "a", Name: "Apache-2.0", Denied: false },
  ];
  assert.deepEqual(sortLicenses(rows).map(row => row.Package), ["z", "a", "b"]);
});

test("a package shows its version and the fixed one", () => {
  assert.equal(packageText(finding({ Package: "lodash", Version: "4.17.0", Fixed: "4.17.21" })), "lodash@4.17.0 → 4.17.21");
  assert.equal(packageText(finding({ Package: "lodash", Version: "4.17.0" })), "lodash@4.17.0");
  assert.equal(packageText(finding({ Package: "lodash" })), "lodash");
  assert.equal(packageText(finding({ File: "a.go" })), "");
});

test("a fingerprint is shortened to twelve characters", () => {
  assert.equal(shortFingerprint("0123456789abcdef0123"), "0123456789ab");
  assert.equal(shortFingerprint("abc"), "abc");
});

test("the filter matches file, title, rule, package, tool and fingerprint, ignoring case", () => {
  const row = finding({ File: "src/App.ts", Title: "Hard-coded key", Rule: "CVE-2024-1", Package: "Lodash", Tool: "trivy", Fingerprint: "abcdef" });
  for (const query of ["", " app.TS ", "hard-coded", "cve-2024", "lodash", "TRIVY", "abcd"]) assert.equal(matches(row, query), true, query);
  assert.equal(matches(row, "gosec"), false);
});

test("a missing tool says how to get it", () => {
  assert.deepEqual(gapMessage({ Tool: "gosec", Install: "go install x", Site: "https://g" }), ["app.security.gap.install", "gosec"]);
  assert.deepEqual(gapMessage({ Tool: "trivy", Install: "", Site: "https://trivy.dev" }), ["app.security.gap.site", "trivy"]);
  assert.deepEqual(gapMessage({ Tool: "other", Install: "", Site: "" }), ["app.security.gap.manual", "other"]);
});
