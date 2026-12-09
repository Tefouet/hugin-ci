package security

import (
	"context"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/gitx"
)

func secret(file string, line int, redacted string) Finding {
	return Finding{Category: CategorySecrets, Tool: "gitleaks", Rule: "aws-access-token", Severity: High,
		File: file, Line: line, Redacted: redacted}
}

func withPrints(fs ...Finding) []Finding {
	for i := range fs {
		fs[i].Fingerprint = Fingerprint(fs[i])
	}
	return fs
}

func ranTools(names ...string) []ToolRun {
	var out []ToolRun
	for _, n := range names {
		cat := CategorySecrets
		if n == "hadolint" {
			cat = CategoryIaC
		}
		out = append(out, ToolRun{Name: n, Category: cat, Ran: true})
	}
	return out
}

func TestFingerprintIgnoresLine(t *testing.T) {
	a := Fingerprint(secret("a.js", 3, "key = REDACTED"))
	b := Fingerprint(secret("a.js", 40, "  key = REDACTED \t"))
	if a == "" || a != b {
		t.Fatalf("fingerprints differ: %q %q", a, b)
	}
	if len(a) != 64 {
		t.Fatalf("not a hex SHA-256: %q", a)
	}
	if c := Fingerprint(secret("a.js", 3, "other = REDACTED")); c == a {
		t.Fatal("a changed redacted line must change the fingerprint")
	}
	if c := Fingerprint(secret("b.js", 3, "key = REDACTED")); c == a {
		t.Fatal("another file must change the fingerprint")
	}
}

func TestFingerprintDeps(t *testing.T) {
	d := Finding{Category: CategoryDeps, Tool: "osv-scanner", Rule: "CVE-2024-1", File: "go.sum", Package: "x", Version: "1.0.0", Title: "t"}
	a := Fingerprint(d)
	d.Title = "another title"
	d.Line = 7
	if b := Fingerprint(d); a == "" || a != b {
		t.Fatalf("deps fingerprint must ignore title and line: %q %q", a, b)
	}
	d.Version = "1.0.1"
	if Fingerprint(d) == a {
		t.Fatal("another version must change the fingerprint")
	}
	// A package without a file still has a fingerprint.
	d.File = ""
	if Fingerprint(d) == "" {
		t.Fatal("deps finding with a package must have a fingerprint")
	}
}

func TestFingerprintUnmatched(t *testing.T) {
	for name, f := range map[string]Finding{
		"no rule":             {Category: CategorySAST, Tool: "gosec", File: "a.go", Title: "x"},
		"no file nor package": {Category: CategorySAST, Tool: "gosec", Rule: "G101", Title: "x"},
		"no text":             {Category: CategorySAST, Tool: "gosec", Rule: "G101", File: "a.go"},
	} {
		if fp := Fingerprint(f); fp != "" {
			t.Errorf("%s: fingerprint %q, want unmatched", name, fp)
		}
	}
	// Without a redacted line the title is used.
	if Fingerprint(Finding{Category: CategoryIaC, Tool: "hadolint", Rule: "DL3007", File: "Dockerfile", Title: "latest"}) == "" {
		t.Fatal("title must stand in for the redacted line")
	}
}

func TestCompareLineShift(t *testing.T) {
	prev := &Result{Findings: withPrints(secret("a.js", 3, "k = REDACTED"))}
	cur := &Result{Findings: withPrints(secret("a.js", 13, "k = REDACTED")), Tools: ranTools("gitleaks")}
	n, fixed, unchecked := Compare(prev, cur)
	if n != 0 || fixed != 0 || unchecked != 0 || cur.Findings[0].New {
		t.Fatalf("line shift: new %d fixed %d unchecked %d", n, fixed, unchecked)
	}
}

func TestCompareChangedLine(t *testing.T) {
	prev := &Result{Findings: withPrints(secret("a.js", 3, "k = REDACTED"))}
	cur := &Result{Findings: withPrints(secret("a.js", 3, "k2 = REDACTED")), Tools: ranTools("gitleaks")}
	n, fixed, unchecked := Compare(prev, cur)
	if n != 1 || fixed != 1 || unchecked != 0 || !cur.Findings[0].New {
		t.Fatalf("changed line: new %d fixed %d unchecked %d", n, fixed, unchecked)
	}
}

func TestCompareNoPrevious(t *testing.T) {
	cur := &Result{Findings: withPrints(secret("a.js", 3, "k = REDACTED")), Tools: ranTools("gitleaks")}
	n, fixed, unchecked := Compare(nil, cur)
	if n != 0 || fixed != 0 || unchecked != 0 || cur.Findings[0].New {
		t.Fatalf("no previous scan: new %d fixed %d unchecked %d", n, fixed, unchecked)
	}
}

func TestCompareToolMissingIsUnchecked(t *testing.T) {
	prev := &Result{Findings: withPrints(
		secret("a.js", 3, "k = REDACTED"),
		Finding{Category: CategoryIaC, Tool: "hadolint", Rule: "DL3007", File: "Dockerfile", Title: "latest"},
	)}
	// hadolint failed this time; gitleaks ran and no longer sees its finding.
	cur := &Result{Findings: []Finding{}, Tools: []ToolRun{
		{Name: "gitleaks", Category: CategorySecrets, Ran: true},
		{Name: "hadolint", Category: CategoryIaC, Ran: false},
	}}
	n, fixed, unchecked := Compare(prev, cur)
	if n != 0 || fixed != 1 || unchecked != 1 {
		t.Fatalf("new %d fixed %d unchecked %d, want 0 1 1", n, fixed, unchecked)
	}
	// Tool absent from the list: unchecked too.
	cur.Tools = cur.Tools[:1]
	if _, fixed, unchecked := Compare(prev, cur); fixed != 1 || unchecked != 1 {
		t.Fatalf("absent tool: fixed %d unchecked %d", fixed, unchecked)
	}
}

func TestCompareUnmatched(t *testing.T) {
	bare := Finding{Category: CategorySAST, Tool: "gitleaks", Title: "no rule", File: "a.go"}
	prev := &Result{Findings: withPrints(bare)}
	cur := &Result{Findings: withPrints(Finding{Category: CategorySAST, Tool: "gitleaks", Title: "other", File: "b.go"}), Tools: ranTools("gitleaks")}
	n, fixed, unchecked := Compare(prev, cur)
	if n != 0 || fixed != 0 || unchecked != 0 || cur.Findings[0].New {
		t.Fatalf("unmatched: new %d fixed %d unchecked %d", n, fixed, unchecked)
	}
}

func TestCompareDuplicatesCountOnce(t *testing.T) {
	prev := &Result{Findings: withPrints(secret("a.js", 1, "k = REDACTED"), secret("a.js", 9, "k = REDACTED"))}
	cur := &Result{Findings: withPrints(secret("b.js", 1, "k = REDACTED"), secret("b.js", 9, "k = REDACTED")), Tools: ranTools("gitleaks")}
	n, fixed, _ := Compare(prev, cur)
	if n != 1 || fixed != 1 {
		t.Fatalf("duplicates: new %d fixed %d, want 1 1", n, fixed)
	}
	if !cur.Findings[0].New || !cur.Findings[1].New {
		t.Fatal("both copies are new")
	}
}

func TestCompareAcceptedLeftOut(t *testing.T) {
	prev := &Result{Findings: []Finding{}}
	cur := &Result{Findings: withPrints(secret("a.js", 3, "k = REDACTED")), Tools: ranTools("gitleaks")}
	cur.Findings[0].Status = "accepted_risk"
	if n, _, _ := Compare(prev, cur); n != 0 || cur.Findings[0].New {
		t.Fatalf("accepted finding counted as new: %d", n)
	}
	// An accepted finding that disappears is not counted as fixed.
	prev2 := &Result{Findings: cur.Findings}
	cur2 := &Result{Findings: []Finding{}, Tools: ranTools("gitleaks")}
	if _, fixed, unchecked := Compare(prev2, cur2); fixed != 0 || unchecked != 0 {
		t.Fatalf("accepted finding counted: fixed %d unchecked %d", fixed, unchecked)
	}
}

func TestRunSetsFingerprintsAndAccepts(t *testing.T) {
	f1 := secret("a.js", 3, "k = REDACTED")
	f2 := Finding{Category: CategoryIaC, Tool: "hadolint", Rule: "DL3007", Severity: High, File: "Dockerfile", Title: "latest"}
	withRunners(t, runner{Category: CategorySecrets, Run: func(context.Context, gitx.Repo, Options) Output {
		return Output{Findings: []Finding{f1, f2}}
	}})
	fp1 := Fingerprint(f1)
	res := Run(context.Background(), gitx.Repo{Root: t.TempDir()}, Options{Accept: []Accept{
		{Fingerprint: fp1[:12], Status: "false_positive", Reason: "test fixture"},
		{Fingerprint: "abc", Status: "accepted_risk"}, // too short to match a prefix
	}})
	if len(res.Findings) != 2 {
		t.Fatalf("accepted findings must stay listed: %+v", res.Findings)
	}
	var accepted, open Finding
	for _, f := range res.Findings {
		if f.Fingerprint == "" {
			t.Fatalf("finding without fingerprint: %+v", f)
		}
		if f.Rule == f1.Rule {
			accepted = f
		} else {
			open = f
		}
	}
	if accepted.Status != "false_positive" || accepted.Reason != "test fixture" || open.Status != "" {
		t.Fatalf("accepted = %+v, open = %+v", accepted, open)
	}
	if res.Counts[High] != 1 || res.ByCategory[CategorySecrets] != 0 || res.ByCategory[CategoryIaC] != 1 {
		t.Fatalf("counts = %v %v", res.Counts, res.ByCategory)
	}
	// The full fingerprint matches too.
	res = Run(context.Background(), gitx.Repo{Root: t.TempDir()}, Options{Accept: []Accept{
		{Fingerprint: Fingerprint(f2), Status: "accepted_risk"},
	}})
	for _, f := range res.Findings {
		if (f.Rule == f2.Rule) != (f.Status == "accepted_risk") {
			t.Fatalf("full fingerprint: %+v", f)
		}
	}
}
