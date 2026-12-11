package quality_test

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/internal/checks"
	"github.com/Tefouet/hugin-ci/internal/config"
	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/quality"
	"github.com/Tefouet/hugin-ci/internal/testutil"
)

const baseA = "package a\n\nfunc Small() int { return 1 }\n"

const helperBody = `(items []string, prefix string) (map[string]int, []string) {
	counts := map[string]int{}
	var order []string
	for _, item := range items {
		key := strings.TrimSpace(prefix + item)
		if _, seen := counts[key]; !seen {
			order = append(order, key)
		}
		counts[key] = counts[key] + len(item)
	}
	return counts, order
}
`

// complexFunc has cyclomatic complexity 15 (1 + 14 ifs) and starts on line 4
// when appended to baseA. Each if spans 3 lines.
func complexFunc() string {
	var b strings.Builder
	b.WriteString("func Complex(x int) int {\n\ty := 0\n")
	for i := 1; i <= 14; i++ {
		fmt.Fprintf(&b, "\tif x > %d {\n\t\ty += %d\n\t}\n", i, i*7)
	}
	b.WriteString("\treturn y\n}\n")
	return b.String()
}

func noTool(string) (string, error) { return "", errors.New("not found") }

// degraded commits a base (a.go small, b.go with Helper), then adds an
// over-complex function and a copy of Helper to a.go in the working tree.
func degraded(t *testing.T) quality.In {
	t.Helper()
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{
		"a.go": baseA,
		"b.go": "package a\n\nimport \"strings\"\n\nfunc Helper" + helperBody,
	})
	base := testutil.Git(t, dir, "rev-parse", "HEAD")
	testutil.Write(t, dir, map[string]string{"a.go": baseA + complexFunc() + "\nfunc HelperCopy" + helperBody})
	r, err := gitx.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load("", "")
	if err != nil {
		t.Fatal(err)
	}
	cfg.Quality.Coverage = 0
	cfg.Quality.DeadCode = false
	return quality.In{
		Repo:      r,
		Config:    cfg,
		Target:    quality.Target{Ref: quality.PushRef{LocalRef: "HEAD"}, Run: true, Base: base},
		Artifacts: t.TempDir(),
		Started:   time.Now().Add(-time.Minute),
		LookPath:  noTool,
	}
}

func evaluate(t *testing.T, in quality.In) quality.Report {
	t.Helper()
	rep, err := quality.Evaluate(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

func rules(vs []quality.Violation) []string {
	var out []string
	for _, v := range vs {
		out = append(out, v.Rule)
	}
	return out
}

func TestEvaluateComplexityAndDup(t *testing.T) {
	rep := evaluate(t, degraded(t))
	if len(rep.NotRun) != 0 {
		t.Errorf("NotRun = %q", rep.NotRun)
	}
	if got := rules(rep.Violations); len(got) != 2 || got[0] != "complexity" || got[1] != "duplication" {
		t.Fatalf("violations = %+v", rep.Violations)
	}
	cx, dup := rep.Violations[0], rep.Violations[1]
	if cx.File != "a.go" || cx.Line != 4 || cx.Symbol != "Complex" || cx.Measured != 15 || cx.Threshold != 12 || cx.Key != "a.go#Complex" {
		t.Errorf("complexity = %+v", cx)
	}
	if dup.File != "a.go" || dup.Symbol != "" || dup.Measured < 50 || dup.Threshold != 50 || dup.Key == "" {
		t.Errorf("duplication = %+v", dup)
	}
	if len(rep.All) != 2 || len(rep.Waived) != 0 {
		t.Errorf("All = %+v, Waived = %+v", rep.All, rep.Waived)
	}
}

func TestEvaluateCoverageMissingReport(t *testing.T) {
	in := degraded(t)
	in.Config.Quality = config.Quality{Coverage: 80}
	rep := evaluate(t, in)
	if len(rep.NotRun) != 1 || len(rep.Violations) != 0 {
		t.Fatalf("NotRun = %q, violations = %+v", rep.NotRun, rep.Violations)
	}
	var out bytes.Buffer
	if o := quality.Gate(in, nil).Run(ctx, &out); o.Status != checks.NotRun || o.Reason == "" {
		t.Errorf("gate outcome = %+v", o)
	}
}

func writeAccepted(t *testing.T, root string, a quality.Accepted) {
	t.Helper()
	if err := a.Save(root); err != nil {
		t.Fatal(err)
	}
}

func TestEvaluateWaived(t *testing.T) {
	in := degraded(t)
	in.Config.Quality.Duplication = 0
	writeAccepted(t, in.Repo.Root, quality.Accepted{Version: 1, Entries: []quality.Entry{
		{Rule: "complexity", Key: "a.go#Complex", Value: 15},
	}})
	rep := evaluate(t, in)
	if len(rep.Violations) != 0 || len(rep.Waived) != 1 || len(rep.All) != 1 {
		t.Fatalf("report = %+v", rep)
	}
	var out bytes.Buffer
	i18n.Init("en")
	o := quality.Gate(in, nil).Run(ctx, &out)
	if o.Status != checks.Passed {
		t.Errorf("status = %v, want Passed; out:\n%s", o.Status, &out)
	}
	if !strings.Contains(out.String(), "accepted: a.go:4 Complex 15 (accepted 15)") {
		t.Errorf("waived line missing:\n%s", &out)
	}
}

func TestEvaluateWorseThanAccepted(t *testing.T) {
	in := degraded(t)
	in.Config.Quality.Duplication = 0
	writeAccepted(t, in.Repo.Root, quality.Accepted{Version: 1, Entries: []quality.Entry{
		{Rule: "complexity", Key: "a.go#Complex", Value: 14},
	}})
	if rep := evaluate(t, in); len(rep.Violations) != 1 || len(rep.Waived) != 0 {
		t.Fatalf("report = %+v", rep)
	}
}

func TestEvaluateMalformedAccepted(t *testing.T) {
	in := degraded(t)
	testutil.Write(t, in.Repo.Root, map[string]string{quality.AcceptedPath: "{"})
	if _, err := quality.Evaluate(ctx, in); err == nil || !strings.Contains(err.Error(), "accepted.json") {
		t.Fatalf("err = %v", err)
	}
	var out bytes.Buffer
	if o := quality.Gate(in, nil).Run(ctx, &out); o.Status != checks.Failed {
		t.Errorf("a malformed exceptions file must fail the gate, got %+v", o)
	}
}

func TestGateSkippedOtherBranch(t *testing.T) {
	i18n.Init("en")
	in := quality.In{Target: quality.Target{Run: false, Skipped: []string{"refs/heads/other"}}}
	var out bytes.Buffer
	o := quality.Gate(in, nil).Run(ctx, &out)
	if o.Status != checks.Skipped || !strings.Contains(o.Reason, "refs/heads/other") {
		t.Fatalf("outcome = %+v", o)
	}
	if !strings.Contains(out.String(), "branch not checked out") || !strings.Contains(out.String(), "refs/heads/other") {
		t.Errorf("out = %q", &out)
	}
}

func TestGateMessage(t *testing.T) {
	i18n.Init("en")
	in := degraded(t)
	in.Target.Skipped = []string{"refs/heads/side"}
	var rep quality.Report
	var out bytes.Buffer
	o := quality.Gate(in, &rep).Run(ctx, &out)
	if o.Status != checks.Failed {
		t.Fatalf("status = %v", o.Status)
	}
	s := out.String()
	short := in.Target.Base[:7]
	for _, want := range []string{
		"quality: 2 degradations compared with " + short,
		"  a.go:4  Complex  complexity 15 > 12",
		"a.go:",
		"also at b.go:",
		"hugin-ci accept",
		".hugin-ci/accepted.json",
		"quality gate not run: branch not checked out",
		"refs/heads/side",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("output lacks %q:\n%s", want, s)
		}
	}
	if len(rep.All) != 2 {
		t.Errorf("report not captured: %+v", rep)
	}
}

func TestGateNoBaseHeader(t *testing.T) {
	i18n.Init("en")
	in := degraded(t)
	in.Target.Base = ""
	in.Config.Quality.Duplication = 0
	var out bytes.Buffer
	quality.Gate(in, nil).Run(ctx, &out)
	if !strings.Contains(out.String(), "quality: 1 degradation compared with no base") {
		t.Errorf("out:\n%s", &out)
	}
}

func TestGateFirstPushNoBaseSkipped(t *testing.T) {
	// A push that creates the branch on a remote with nothing to compare
	// with (an empty, new repository) has no base: the whole project would
	// count as changed, so the gate is skipped, never failed.
	i18n.Init("en")
	in := degraded(t)
	in.Target.Base = ""
	in.Target.Ref.RemoteSHA = strings.Repeat("0", 40)
	var out bytes.Buffer
	o := quality.Gate(in, nil).Run(ctx, &out)
	if o.Status != checks.Skipped || !strings.Contains(o.Reason, "hugin-ci scan") {
		t.Fatalf("outcome = %+v\n%s", o, &out)
	}
	if strings.Contains(out.String(), "degradation") {
		t.Errorf("measured anyway:\n%s", &out)
	}
}

func TestEvaluateCoverageViolation(t *testing.T) {
	i18n.Init("en")
	in := degraded(t)
	in.Config.Quality = config.Quality{Coverage: 80}
	// Uncovered: 4-6, then 8, 10, ..., 26 (11 ranges, 13 lines); covered:
	// 7, 9, ..., 27 (11 lines), so 11/24 = 45.83 %.
	var lcov strings.Builder
	lcov.WriteString("SF:a.go\n")
	for l := 4; l <= 27; l++ {
		hit := 0
		if l >= 7 && l%2 == 1 {
			hit = 1
		}
		fmt.Fprintf(&lcov, "DA:%d,%d\n", l, hit)
	}
	lcov.WriteString("end_of_record\n")
	testutil.Write(t, in.Repo.Root, map[string]string{"lcov.info": lcov.String()})

	rep := evaluate(t, in)
	if len(rep.Violations) != 1 || len(rep.NotRun) != 0 {
		t.Fatalf("report = %+v", rep)
	}
	v := rep.Violations[0]
	key, err := quality.ContentKey(ctx, in.Repo, in.Config.Quality)
	if err != nil {
		t.Fatal(err)
	}
	if v.Rule != "coverage" || v.File != "" || v.Line != 0 || v.Measured < 45.8 || v.Measured > 45.9 || v.Threshold != 80 || v.Key != key {
		t.Errorf("violation = %+v (content key %s)", v, key)
	}
	var out bytes.Buffer
	quality.Gate(in, nil).Run(ctx, &out)
	s := out.String()
	if !strings.Contains(s, "coverage of changed lines 45.8 % < 80 %  (uncovered: a.go:4-6, a.go:8, a.go:10") ||
		!strings.Contains(s, "a.go:24, …)") || strings.Contains(s, "a.go:26") {
		t.Errorf("coverage line:\n%s", s)
	}
}

func TestEvaluateMeasurerErrorNotRun(t *testing.T) {
	i18n.Init("en")
	in := degraded(t)
	in.Config.Quality.Duplication = 0
	testutil.Write(t, in.Repo.Root, map[string]string{"a.go": baseA + "func Broken( {\n"})
	rep := evaluate(t, in)
	if len(rep.Violations) != 0 || len(rep.NotRun) != 1 || !strings.Contains(rep.NotRun[0], "a.go") {
		t.Fatalf("report = %+v", rep)
	}
	if want := []quality.Scope{{Rule: "complexity", File: "a.go"}}; !reflect.DeepEqual(rep.Unmeasured, want) {
		t.Errorf("Unmeasured = %+v, want %+v", rep.Unmeasured, want)
	}
}

func TestEvaluateLizardMissingOnePerGroup(t *testing.T) {
	i18n.Init("en")
	in := degraded(t)
	in.Config.Quality.Duplication = 0
	testutil.Commit(t, in.Repo.Root, map[string]string{"x.py": "a = 1\n", "y.py": "b = 1\n"})
	testutil.Write(t, in.Repo.Root, map[string]string{"x.py": "a = 2\n", "y.py": "b = 2\n"})
	rep := evaluate(t, in)
	if len(rep.NotRun) != 1 || !strings.Contains(rep.NotRun[0], ".py") || !strings.Contains(rep.NotRun[0], "lizard") {
		t.Fatalf("NotRun = %q", rep.NotRun)
	}
	if want := []quality.Scope{{Rule: "complexity", File: "x.py"}, {Rule: "complexity", File: "y.py"}}; !reflect.DeepEqual(rep.Unmeasured, want) {
		t.Errorf("Unmeasured = %+v, want %+v", rep.Unmeasured, want)
	}
}

// mainPkg is a tracked main package: deadcode applies to the module.
var mainPkg = map[string]string{"cmd/app/main.go": "package main\n\nfunc main() {}\n"}

func TestEvaluateDeadcodeMissingTool(t *testing.T) {
	in := degraded(t)
	testutil.Write(t, in.Repo.Root, map[string]string{"go.mod": "module example.com/a\n"})
	testutil.Write(t, in.Repo.Root, mainPkg)
	testutil.Git(t, in.Repo.Root, "add", "cmd/app/main.go")
	in.Config.Quality = config.Quality{DeadCode: true}
	rep := evaluate(t, in)
	if len(rep.NotRun) != 1 || !strings.Contains(rep.NotRun[0], "deadcode") {
		t.Fatalf("NotRun = %q", rep.NotRun)
	}
	if want := []quality.Scope{{Rule: "deadcode"}}; !reflect.DeepEqual(rep.Unmeasured, want) {
		t.Errorf("Unmeasured = %+v, want %+v", rep.Unmeasured, want)
	}
}

func TestEvaluateBudgetKey(t *testing.T) {
	in := degraded(t)
	in.Config.Quality = config.Quality{}
	in.Config.Budgets = config.Budgets{Files: []config.FileBudget{{Path: "a.go", MaxBytes: 1}, {Path: "none/*.js", MaxBytes: 1}}}
	rep := evaluate(t, in)
	key, err := quality.ContentKey(ctx, in.Repo, in.Config.Quality)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Violations) != 1 || rep.Violations[0].Key != key+":files:a.go" {
		t.Fatalf("violations = %+v", rep.Violations)
	}
	if len(rep.NotRun) != 1 || !strings.Contains(rep.NotRun[0], "none/*.js") {
		t.Errorf("NotRun = %q", rep.NotRun)
	}
}

func TestEvaluateIgnoresAcceptedFile(t *testing.T) {
	in := degraded(t)
	in.Config.Quality = config.Quality{Coverage: 80}
	// Only accepted.json changes; a report instruments its lines as uncovered.
	testutil.Commit(t, in.Repo.Root, map[string]string{"a.go": baseA, quality.AcceptedPath: "{\"version\": 1, \"entries\": []}\n"})
	in.Target.Base = testutil.Git(t, in.Repo.Root, "rev-parse", "HEAD")
	testutil.Write(t, in.Repo.Root, map[string]string{
		quality.AcceptedPath: "{\n  \"version\": 1,\n  \"entries\": []\n}\n",
		"lcov.info":          "SF:" + quality.AcceptedPath + "\nDA:1,0\nDA:2,0\nDA:3,0\nDA:4,0\nend_of_record\n",
	})
	if rep := evaluate(t, in); len(rep.Violations) != 0 {
		t.Fatalf("violations = %+v", rep.Violations)
	}
}

func TestGatePassedWithSkippedRefs(t *testing.T) {
	i18n.Init("en")
	in := degraded(t)
	if err := os.WriteFile(filepath.Join(in.Repo.Root, "a.go"), []byte(baseA), 0o644); err != nil {
		t.Fatal(err)
	}
	in.Target.Skipped = []string{"refs/heads/x"}
	var out bytes.Buffer
	o := quality.Gate(in, nil).Run(ctx, &out)
	if o.Status != checks.Passed || !strings.Contains(out.String(), "refs/heads/x") {
		t.Fatalf("outcome = %+v, out:\n%s", o, &out)
	}
}

// coverageFixture gives a.go 1 covered line out of 2 changed instrumented
// ones. extra changes the bytes without changing the result, as a report
// regenerated by a later run does (timestamps, test names).
func coverageFixture(extra string) string {
	return "TN:" + extra + "\nSF:a.go\nDA:4,0\nDA:5,1\nend_of_record\n"
}

func TestGateCoverageBadSecondReportNotRun(t *testing.T) {
	// Go + JS: the Go profile covers every changed Go line. A JS report that
	// is stale or unreadable must not leave the gate Passed: it is named, the
	// gate is NotRun and coverage is unmeasured (accept keeps its exceptions).
	i18n.Init("en")
	for name, tc := range map[string]struct {
		reports []string
		file    string
		body    string
		stale   bool
		want    string
	}{
		"control: fresh":        {nil, "coverage/lcov.info", "SF:a.go\nDA:4,1\nend_of_record\n", false, ""},
		"stale default":         {nil, "coverage/lcov.info", "SF:web/x.js\nDA:1,0\nend_of_record\n", true, "coverage report coverage/lcov.info is older than this run"},
		"unparsable configured": {[]string{"web/cov.xml"}, "web/cov.xml", "<coverage><broken", false, "coverage report web/cov.xml cannot be read"},
	} {
		t.Run(name, func(t *testing.T) {
			in := degraded(t)
			in.Config.Quality = config.Quality{Coverage: 80, CoverageReports: tc.reports}
			testutil.Write(t, in.Repo.Root, map[string]string{"go.mod": "module example.com/a\n", tc.file: tc.body})
			testutil.Write(t, in.Artifacts, map[string]string{checks.GoCoverFile: "mode: set\nexample.com/a/a.go:1.1,200.1 1 1\n"})
			if tc.stale {
				old := time.Now().Add(-time.Hour)
				if err := os.Chtimes(filepath.Join(in.Repo.Root, filepath.FromSlash(tc.file)), old, old); err != nil {
					t.Fatal(err)
				}
			}
			var rep quality.Report
			var out bytes.Buffer
			o := quality.Gate(in, &rep).Run(ctx, &out)
			if tc.want == "" {
				if o.Status != checks.Passed || len(rep.Unmeasured) != 0 {
					t.Fatalf("outcome = %+v, report = %+v\n%s", o, rep, &out)
				}
				return
			}
			if o.Status != checks.NotRun || !strings.Contains(o.Reason, tc.want) {
				t.Fatalf("outcome = %+v, want NotRun naming %q\n%s", o, tc.want, &out)
			}
			if want := []quality.Scope{{Rule: "coverage"}}; !reflect.DeepEqual(rep.Unmeasured, want) {
				t.Errorf("Unmeasured = %+v, want %+v", rep.Unmeasured, want)
			}
		})
	}
}

func TestEvaluateCoverageBadReportStillMeasuresTheOthers(t *testing.T) {
	// The Go profile leaves a changed line uncovered: that violation is real
	// and reported next to the reason for the unusable report.
	in := degraded(t)
	in.Config.Quality = config.Quality{Coverage: 80, CoverageReports: []string{"web/lcov.info"}}
	testutil.Write(t, in.Repo.Root, map[string]string{"go.mod": "module example.com/a\n", "web/lcov.info": "garbage\n"})
	testutil.Write(t, in.Artifacts, map[string]string{checks.GoCoverFile: "mode: set\nexample.com/a/a.go:1.1,200.1 1 0\n"})
	rep := evaluate(t, in)
	if got := rules(rep.Violations); len(got) != 1 || got[0] != "coverage" || len(rep.NotRun) != 1 {
		t.Fatalf("violations = %+v, NotRun = %q", rep.Violations, rep.NotRun)
	}
}

// In a Go library (no tracked main package) the gate agrees with doctor:
// deadcode does not apply, whether or not it is installed. No "not run"
// (which strict would turn into a block on every push), the rule is not
// unmeasured (accept may drop stale dead-code exceptions), and the note says
// why nothing is measured.
func TestGateDeadcodeNotApplicableToLibrary(t *testing.T) {
	i18n.Init("en")
	in := degraded(t)
	testutil.Write(t, in.Repo.Root, map[string]string{"go.mod": "module example.com/a\n"})
	in.Config.Quality = config.Quality{DeadCode: true}
	in.Config.Strict = true
	check := func(name string) {
		t.Helper()
		var rep quality.Report
		var out bytes.Buffer
		o := quality.Gate(in, &rep).Run(ctx, &out)
		if o.Status != checks.Passed || len(rep.NotRun) != 0 || len(rep.Unmeasured) != 0 {
			t.Fatalf("%s: outcome = %+v, report = %+v\n%s", name, o, rep, &out)
		}
		if want := i18n.T("quality.na.deadcode"); !strings.Contains(out.String(), want) {
			t.Errorf("%s: output lacks %q:\n%s", name, want, &out)
		}
	}
	in.LookPath = noTool
	check("deadcode not on PATH")
	if runtime.GOOS == "windows" {
		return
	}
	// Installed, the tool is not even run: it could only fail.
	script := filepath.Join(t.TempDir(), "deadcode")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho 'deadcode: packages contain errors' >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	in.LookPath = func(string) (string, error) { return script, nil }
	check("deadcode installed")
}

func TestGateDeadcodeNoMainFromTool(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script tool")
	}
	i18n.Init("en")
	in := degraded(t)
	testutil.Write(t, in.Repo.Root, map[string]string{"go.mod": "module example.com/a\n"})
	testutil.Write(t, in.Repo.Root, mainPkg)
	testutil.Git(t, in.Repo.Root, "add", "cmd/app/main.go")
	in.Config.Quality = config.Quality{DeadCode: true}
	script := filepath.Join(t.TempDir(), "deadcode")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho 'deadcode: no main packages' >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	in.LookPath = func(string) (string, error) { return script, nil }
	var rep quality.Report
	var out bytes.Buffer
	o := quality.Gate(in, &rep).Run(ctx, &out)
	if o.Status != checks.Passed || len(rep.NotRun) != 0 || len(rep.Unmeasured) != 0 {
		t.Fatalf("outcome = %+v, report = %+v", o, rep)
	}
	if want := i18n.T("quality.na.deadcode"); !strings.Contains(out.String(), want) {
		t.Errorf("output lacks %q:\n%s", want, &out)
	}

	// Any other deadcode exit 1 is an error: not run, never a silent pass.
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho 'deadcode: packages contain errors' >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	rep = quality.Report{}
	if o := quality.Gate(in, &rep).Run(ctx, &out); o.Status != checks.NotRun || !strings.Contains(o.Reason, "packages contain errors") {
		t.Fatalf("outcome = %+v", o)
	}
	if want := []quality.Scope{{Rule: "deadcode"}}; !reflect.DeepEqual(rep.Unmeasured, want) {
		t.Errorf("Unmeasured = %+v, want %+v", rep.Unmeasured, want)
	}
}

func TestCoverageWaiverSurvivesRegeneratedReport(t *testing.T) {
	for name, report := range map[string]string{
		"default path":    "coverage.xml",
		"configured path": "reports/cov.info",
	} {
		t.Run(name, func(t *testing.T) {
			in := degraded(t)
			in.Config.Quality = config.Quality{Coverage: 80}
			if report != "coverage.xml" {
				in.Config.Quality.CoverageReports = []string{report}
			}
			in.Config.Budgets = config.Budgets{Files: []config.FileBudget{{Path: "a.go", MaxBytes: 1}}}
			write := func(extra string) {
				content := coverageFixture(extra)
				if report == "coverage.xml" {
					content = `<?xml version="1.0"?><coverage timestamp="` + extra + `"><packages><package><classes>` +
						`<class filename="a.go"><lines><line number="4" hits="0"/><line number="5" hits="1"/></lines></class>` +
						`</classes></package></packages></coverage>`
				}
				testutil.Write(t, in.Repo.Root, map[string]string{report: content})
			}
			write("1700000000")
			first := evaluate(t, in)
			if got := rules(first.Violations); len(got) != 2 || got[0] != "coverage" || got[1] != "budget" {
				t.Fatalf("first run violations = %+v, NotRun = %q", first.Violations, first.NotRun)
			}
			writeAccepted(t, in.Repo.Root, quality.Accepted{}.With(first.All, first.Unmeasured))

			write("1700000999")
			in.Started = time.Now().Add(-time.Minute)
			second := evaluate(t, in)
			if len(second.Violations) != 0 || len(second.Waived) != 2 {
				t.Fatalf("after regenerating the report: violations = %+v, waived = %+v", second.Violations, second.Waived)
			}
		})
	}
}

func TestCoverageWaiverSurvivesTestOutputs(t *testing.T) {
	in := degraded(t)
	in.Config.Quality = config.Quality{Coverage: 80, CoverageReports: []string{"reports/cov.info"}}
	testutil.Write(t, in.Repo.Root, map[string]string{"reports/cov.info": coverageFixture("1")})
	first := evaluate(t, in)
	if got := rules(first.Violations); len(got) != 1 || got[0] != "coverage" {
		t.Fatalf("first run violations = %+v, NotRun = %q", first.Violations, first.NotRun)
	}
	writeAccepted(t, in.Repo.Root, quality.Accepted{}.With(first.All, first.Unmeasured))

	testutil.Write(t, in.Repo.Root, map[string]string{
		"junit.xml":          "<testsuites time=\"1.2\"/>",
		"htmlcov/index.html": "<html>new bytes</html>",
	})
	in.Started = time.Now().Add(-time.Minute)
	second := evaluate(t, in)
	if len(second.Violations) != 0 || len(second.Waived) != 1 {
		t.Fatalf("after test outputs: violations = %+v, waived = %+v", second.Violations, second.Waived)
	}
}

func TestGateUntestedJSFileBlocks(t *testing.T) {
	i18n.Init("en")
	in := degraded(t)
	in.Config.Quality = config.Quality{Coverage: 80, CoverageReports: []string{"coverage/lcov.info"}}
	testutil.Write(t, in.Repo.Root, map[string]string{
		"a.js":               "let a = 1\nlet b = 2\n",
		"b.js":               "let c = 3\nlet d = 4\nlet e = 5\n",
		"coverage/lcov.info": "SF:a.js\nDA:1,1\nDA:2,1\nend_of_record\n",
	})
	testutil.Git(t, in.Repo.Root, "add", "a.js", "b.js")
	var out bytes.Buffer
	var rep quality.Report
	o := quality.Gate(in, &rep).Run(ctx, &out)
	if o.Status != checks.Failed || len(rep.Violations) != 1 || rep.Violations[0].Rule != "coverage" {
		t.Fatalf("outcome = %+v, violations = %+v, output:\n%s", o, rep.Violations, out.String())
	}
	if !strings.Contains(out.String(), "b.js:1-3") {
		t.Errorf("output does not list b.js:\n%s", out.String())
	}
}

func untestedGate(t *testing.T, files map[string]string, reports []string) (checks.Outcome, quality.Report, string) {
	t.Helper()
	i18n.Init("en")
	in := degraded(t)
	in.Config.Quality = config.Quality{Coverage: 80, CoverageReports: reports}
	testutil.Write(t, in.Repo.Root, files)
	args := []string{"add"}
	for f := range files {
		if strings.HasSuffix(f, ".js") || strings.HasSuffix(f, ".py") {
			args = append(args, f)
		}
	}
	testutil.Git(t, in.Repo.Root, args...)
	var out bytes.Buffer
	var rep quality.Report
	o := quality.Gate(in, &rep).Run(ctx, &out)
	return o, rep, out.String()
}

func TestGateStaleSecondReportNoUntestedViolation(t *testing.T) {
	in := degraded(t)
	in.Config.Quality = config.Quality{Coverage: 80, CoverageReports: []string{"cov/a.info", "cov/b.info"}}
	testutil.Write(t, in.Repo.Root, map[string]string{
		"a.js":       "let a = 1\n",
		"b.js":       "let c = 3\n",
		"cov/a.info": "SF:a.js\nDA:1,1\nend_of_record\n",
		"cov/b.info": "SF:b.js\nDA:1,1\nend_of_record\n",
	})
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(in.Repo.Root, "cov/b.info"), old, old); err != nil {
		t.Fatal(err)
	}
	testutil.Git(t, in.Repo.Root, "add", "a.js", "b.js")
	rep := evaluate(t, in)
	if len(rep.Violations) != 0 || len(rep.NotRun) == 0 {
		t.Fatalf("violations = %+v, NotRun = %q", rep.Violations, rep.NotRun)
	}
}

// Jest and Vitest run in web/ write SF paths relative to web/ (the report's
// parent directory), not to the report's own directory nor to the root. The
// covered line of web/src/a.js and all of web/src/b.js must count as
// covered; only the uncovered line is a violation, never an untested file.
func TestGateLCOVInSubdirectoryRelativePaths(t *testing.T) {
	o, rep, out := untestedGate(t, map[string]string{
		"web/src/a.js":           "let a = 1\nlet b = 2\n",
		"web/src/b.js":           "let c = 3\n",
		"web/coverage/lcov.info": "SF:src/a.js\nDA:1,1\nDA:2,0\nend_of_record\nSF:src/b.js\nDA:1,1\nend_of_record\n",
	}, []string{"web/coverage/lcov.info"})
	if o.Status != checks.Failed || len(rep.Violations) != 1 || rep.Violations[0].Rule != "coverage" {
		t.Fatalf("outcome = %+v, violations = %+v\n%s", o, rep.Violations, out)
	}
	if !strings.Contains(out, "uncovered: web/src/a.js:2") || strings.Contains(out, "a.js:1") || strings.Contains(out, "b.js") {
		t.Errorf("want only web/src/a.js:2 uncovered:\n%s", out)
	}
}

// A path relative to the report's own directory still resolves there.
func TestGateLCOVPathRelativeToReportDir(t *testing.T) {
	o, rep, out := untestedGate(t, map[string]string{
		"web/src/a.js":           "let a = 1\n",
		"web/coverage/lcov.info": "SF:../src/a.js\nDA:1,1\nend_of_record\n",
	}, []string{"web/coverage/lcov.info"})
	if o.Status != checks.Passed || len(rep.Violations) != 0 {
		t.Fatalf("outcome = %+v, violations = %+v\n%s", o, rep.Violations, out)
	}
}

// coverage.py run in backend/ writes <source>.</source> (backend/) and
// filenames relative to it into backend/coverage.xml.
func TestGateCoberturaInSubdirectoryRelativeSource(t *testing.T) {
	o, rep, out := untestedGate(t, map[string]string{
		"backend/pkg/mod.py": "x = 1\ny = 2\n",
		"backend/coverage.xml": `<?xml version="1.0"?><coverage><sources><source>.</source></sources><packages><package><classes>` +
			`<class filename="pkg/mod.py"><lines><line number="1" hits="1"/><line number="2" hits="0"/></lines></class>` +
			`</classes></package></packages></coverage>`,
	}, []string{"backend/coverage.xml"})
	if o.Status != checks.Failed || len(rep.Violations) != 1 || rep.Violations[0].Rule != "coverage" {
		t.Fatalf("outcome = %+v, violations = %+v\n%s", o, rep.Violations, out)
	}
	if !strings.Contains(out, "uncovered: backend/pkg/mod.py:2") || strings.Contains(out, "mod.py:1") {
		t.Errorf("want only backend/pkg/mod.py:2 uncovered:\n%s", out)
	}
}

// A Go dead item whose body changed but whose declaration line did not is
// reported; an unrelated dead item in the same file is not.
func TestGateDeadcodeBodyChange(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script tool")
	}
	in := degraded(t)
	dir := in.Repo.Root
	oldSrc := "package a\n\n// Dead is unused.\nfunc Dead() {\n\tx := 1\n\t_ = x\n}\n\nfunc Other() {\n\ty := 1\n\t_ = y\n}\n"
	testutil.Commit(t, dir, map[string]string{"go.mod": "module example.com/a\n", "a.go": oldSrc, "b.go": "package a\n", "cmd/app/main.go": mainPkg["cmd/app/main.go"]})
	in.Target.Base = testutil.Git(t, dir, "rev-parse", "HEAD")
	testutil.Write(t, dir, map[string]string{"a.go": strings.Replace(oldSrc, "\tx := 1\n", "\tx := 2\n", 1)})
	in.Config.Quality = config.Quality{DeadCode: true}
	script := filepath.Join(t.TempDir(), "deadcode")
	out := "#!/bin/sh\necho 'a.go:4:6: unreachable func: Dead'\necho 'a.go:9:6: unreachable func: Other'\n"
	if err := os.WriteFile(script, []byte(out), 0o755); err != nil {
		t.Fatal(err)
	}
	in.LookPath = func(string) (string, error) { return script, nil }
	rep := evaluate(t, in)
	var got []string
	for _, v := range rep.Violations {
		if v.Rule == "deadcode" {
			got = append(got, v.Key)
		}
	}
	if !reflect.DeepEqual(got, []string{"a.go#Dead"}) {
		t.Fatalf("deadcode keys = %q, violations = %+v, notrun = %q", got, rep.Violations, rep.NotRun)
	}
}
