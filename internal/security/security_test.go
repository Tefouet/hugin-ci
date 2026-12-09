package security

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/testutil"
)

func TestSeverityOrder(t *testing.T) {
	order := []Severity{Critical, High, Medium, Low, Info}
	for i := 1; i < len(order); i++ {
		if order[i-1].Rank() <= order[i].Rank() {
			t.Errorf("%s must rank above %s", order[i-1], order[i])
		}
	}
	if Severity("bogus").Rank() >= Info.Rank() {
		t.Error("an unknown severity must rank below info")
	}
	lower := map[Severity]Severity{Critical: High, High: Medium, Medium: Low, Low: Info, Info: Info}
	for in, want := range lower {
		if got := in.Lower(); got != want {
			t.Errorf("%s.Lower() = %s, want %s", in, got, want)
		}
	}
}

// withRunners replaces the registry for one test.
func withRunners(t *testing.T, rs ...runner) {
	t.Helper()
	old := runners
	runners = rs
	t.Cleanup(func() { runners = old })
}

func TestRunNoRunners(t *testing.T) {
	withRunners(t)
	res := Run(context.Background(), gitx.Repo{Root: t.TempDir()}, Options{})
	if res.Findings == nil || res.Tools == nil || res.NotRun == nil || res.Licenses == nil ||
		res.Counts == nil || res.ByCategory == nil {
		t.Fatalf("nil part in %+v", res)
	}
	if len(res.Findings)+len(res.Tools)+len(res.NotRun)+len(res.Licenses) != 0 {
		t.Fatalf("not empty: %+v", res)
	}
	b, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "null") {
		t.Fatalf("null in JSON: %s", b)
	}
}

// fakeTool writes an executable named name in a temp dir that prints out and
// exits with code. It returns a LookPath that finds only it.
func fakeTool(t *testing.T, name, script string) func(string) (string, error) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell script tool")
	}
	dir := t.TempDir()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return func(n string) (string, error) {
		if n == name {
			return p, nil
		}
		return "", errors.New("not found")
	}
}

func jsonRunner(category, tool string) runner {
	return runner{Category: category, Run: func(ctx context.Context, _ gitx.Repo, o Options) Output {
		var v map[string]any
		if line, ok := toolJSON(ctx, o, category, tool, &v); !ok {
			return Output{NotRun: []string{line}, Tools: []ToolRun{{Name: tool, Category: category}}}
		}
		return Output{
			Tools:    []ToolRun{{Name: tool, Category: category, Ran: true}},
			Findings: []Finding{{Category: category, Tool: tool, Rule: "r", Severity: Low, File: "a", Line: 1}},
		}
	}}
}

func TestRunGarbageIsOneNotRunLine(t *testing.T) {
	i18n.Init("en")
	look := fakeTool(t, "garbage", `echo 'this is not json'; echo boom >&2; exit 2`)
	other := fakeTool(t, "good", `echo '{"ok":true}'`)
	lookBoth := func(n string) (string, error) {
		if p, err := look(n); err == nil {
			return p, nil
		}
		return other(n)
	}
	withRunners(t, jsonRunner(CategorySAST, "garbage"), jsonRunner(CategoryIaC, "good"))
	res := Run(context.Background(), gitx.Repo{Root: t.TempDir()}, Options{LookPath: lookBoth})
	if len(res.NotRun) != 1 || !strings.Contains(res.NotRun[0], "garbage") {
		t.Fatalf("not run = %q", res.NotRun)
	}
	if !strings.Contains(res.NotRun[0], "boom") {
		t.Errorf("not-run line lacks the stderr tail: %q", res.NotRun[0])
	}
	if len(res.Findings) != 1 || res.Findings[0].Tool != "good" {
		t.Fatalf("the other category must still run: %+v", res.Findings)
	}
	if res.Counts[Low] != 1 || res.ByCategory[CategoryIaC] != 1 {
		t.Fatalf("counts = %v %v", res.Counts, res.ByCategory)
	}
}

func TestRunMissingToolNotRun(t *testing.T) {
	i18n.Init("en")
	withRunners(t, jsonRunner(CategoryDeps, "absent"))
	res := Run(context.Background(), gitx.Repo{Root: t.TempDir()}, Options{
		LookPath: func(string) (string, error) { return "", errors.New("no") },
	})
	if len(res.NotRun) != 1 || !strings.Contains(res.NotRun[0], "absent") {
		t.Fatalf("not run = %q", res.NotRun)
	}
}

func TestRunToolTimeout(t *testing.T) {
	i18n.Init("en")
	look := fakeTool(t, "slow", `exec sleep 5`)
	old := toolTimeout
	toolTimeout = 100 * time.Millisecond
	t.Cleanup(func() { toolTimeout = old })
	withRunners(t, jsonRunner(CategoryWorkflows, "slow"))
	start := time.Now()
	res := Run(context.Background(), gitx.Repo{Root: t.TempDir()}, Options{LookPath: look})
	if time.Since(start) > 4*time.Second {
		t.Fatal("the timeout did not stop the tool")
	}
	if len(res.NotRun) != 1 || !strings.Contains(res.NotRun[0], "slow") {
		t.Fatalf("not run = %q", res.NotRun)
	}
}

func TestRunToolInRepoRootWithEnv(t *testing.T) {
	root := t.TempDir()
	look := fakeTool(t, "where", `printf '{"dir":"%s","v":"%s"}' "$(pwd -P)" "$HUGIN_TEST_V"`)
	var got map[string]string
	withRunners(t, runner{Category: CategorySAST, Run: func(ctx context.Context, _ gitx.Repo, o Options) Output {
		if line, ok := toolJSON(ctx, o, CategorySAST, "where", &got); !ok {
			t.Errorf("not run: %s", line)
		}
		return Output{}
	}})
	Run(context.Background(), gitx.Repo{Root: root}, Options{LookPath: look, Env: []string{"HUGIN_TEST_V=x", "PATH=" + os.Getenv("PATH")}})
	want, _ := filepath.EvalSymlinks(root)
	if got["dir"] != want || got["v"] != "x" {
		t.Fatalf("got %v, want dir %s and v x", got, want)
	}
}

func TestRunPanickingRunner(t *testing.T) {
	i18n.Init("en")
	withRunners(t,
		runner{Category: CategorySecrets, Run: func(context.Context, gitx.Repo, Options) Output { panic("bad") }},
		runner{Category: CategoryDeps, Run: func(context.Context, gitx.Repo, Options) Output {
			return Output{Findings: []Finding{{Category: CategoryDeps, Tool: "t", Severity: High}}}
		}},
	)
	res := Run(context.Background(), gitx.Repo{Root: t.TempDir()}, Options{})
	if len(res.NotRun) != 1 || len(res.Findings) != 1 {
		t.Fatalf("res = %+v", res)
	}
}

func TestRunSortsAndCounts(t *testing.T) {
	withRunners(t, runner{Category: CategorySAST, Run: func(context.Context, gitx.Repo, Options) Output {
		return Output{
			Findings: []Finding{
				{Category: CategorySAST, Severity: Low, File: "a.go", Line: 3},
				{Category: CategorySAST, Severity: Critical, File: "z.go", Line: 1},
				{Category: CategorySAST, Severity: Low, File: "a.go", Line: 1},
				{Category: CategorySAST, Severity: High, File: "b.go", Line: 9},
				{Category: CategorySAST, Severity: High, File: "vendor/x.go", Line: 1},
				{Category: CategorySAST, Severity: Medium, File: "c.go", Status: "accepted_risk"},
			},
			Licenses: []License{{Package: "p", Name: "MIT"}},
			SBOM:     "sbom.cdx.json",
		}
	}})
	res := Run(context.Background(), gitx.Repo{Root: t.TempDir()}, Options{Ignore: []string{"vendor/**"}})
	var got []string
	for _, f := range res.Findings {
		got = append(got, string(f.Severity)+" "+f.File)
	}
	want := "critical z.go,high b.go,medium c.go,low a.go,low a.go"
	if strings.Join(got, ",") != want {
		t.Fatalf("order = %v, want %s", got, want)
	}
	if res.Findings[3].Line != 1 {
		t.Errorf("same file must sort by line: %+v", res.Findings[3:])
	}
	if res.Counts[Critical] != 1 || res.Counts[High] != 1 || res.Counts[Medium] != 0 || res.Counts[Low] != 2 || res.ByCategory[CategorySAST] != 4 {
		t.Fatalf("counts = %v, by category = %v", res.Counts, res.ByCategory)
	}
	if len(res.Licenses) != 1 || res.SBOM != "sbom.cdx.json" {
		t.Fatalf("licenses/SBOM lost: %+v %q", res.Licenses, res.SBOM)
	}
}

func TestFindingJSONSnakeCase(t *testing.T) {
	b, err := json.Marshal(Finding{Category: CategoryDeps, Severity: High, Fingerprint: "f", Confidence: "reported"})
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{`"category"`, `"tool"`, `"rule"`, `"severity":"high"`, `"file"`, `"line"`, `"title"`,
		`"package"`, `"version"`, `"fixed"`, `"redacted"`, `"fingerprint"`, `"confidence"`, `"status"`, `"new"`} {
		if !strings.Contains(string(b), k) {
			t.Errorf("missing %s in %s", k, b)
		}
	}
}

func TestNetworkTools(t *testing.T) {
	if got := NetworkTools(Options{}); strings.Join(got, ",") != "osv-scanner,trivy" {
		t.Fatalf("NetworkTools = %v", got)
	}
	if got := NetworkTools(Options{Offline: true}); len(got) != 0 {
		t.Fatalf("offline NetworkTools = %v", got)
	}
}

func TestRunReportsProgress(t *testing.T) {
	i18n.Init("en")
	fixed := func(out Output) func(context.Context, gitx.Repo, Options) Output {
		return func(context.Context, gitx.Repo, Options) Output { return out }
	}
	// Registered out of report order: Run still goes secrets, deps, sast, licenses.
	withRunners(t,
		runner{Category: CategoryLicenses, Run: fixed(Output{NotRun: []string{"trivy missing"}})},
		runner{Category: CategorySAST, Run: func(context.Context, gitx.Repo, Options) Output { panic("boom") }},
		runner{Category: CategoryDeps, Run: fixed(Output{
			Tools:    []ToolRun{{Name: "osv-scanner", Ran: true}},
			Findings: []Finding{{Category: CategoryDeps, File: "go.mod"}, {Category: CategoryDeps, File: "vendor/x.go"}},
		})},
		runner{Category: CategorySecrets, Run: fixed(Output{})},
	)
	if got := strings.Join(Plan(), ","); got != "secrets,deps,sast,licenses" {
		t.Fatalf("plan %s", got)
	}
	var steps []Step
	Run(context.Background(), gitx.Repo{Root: t.TempDir()}, Options{Ignore: []string{"vendor/**"}, Progress: func(s Step) { steps = append(steps, s) }})
	want := []Step{
		{Category: CategorySecrets, Status: StepRunning}, {Category: CategorySecrets, Status: StepSkipped},
		{Category: CategoryDeps, Status: StepRunning}, {Category: CategoryDeps, Status: StepDone, Count: 1},
		{Category: CategorySAST, Status: StepRunning}, {Category: CategorySAST, Status: StepFailed},
		{Category: CategoryLicenses, Status: StepRunning}, {Category: CategoryLicenses, Status: StepSkipped, Detail: "trivy missing"},
	}
	if len(steps) != len(want) {
		t.Fatalf("steps %+v", steps)
	}
	for i := range want {
		got := steps[i]
		if i == 5 {
			if !strings.Contains(got.Detail, "boom") {
				t.Errorf("failed step lacks the panic: %+v", got)
			}
			got.Detail = ""
		}
		if got != want[i] {
			t.Errorf("step %d = %+v, want %+v", i, got, want[i])
		}
	}
	// A nil callback stays silent.
	Run(context.Background(), gitx.Repo{Root: t.TempDir()}, Options{})
}

func lookFrom(found ...string) func(string) (string, error) {
	return func(name string) (string, error) {
		for _, f := range found {
			if f == name {
				return "/fake/" + name, nil
			}
		}
		return "", exec.ErrNotFound
	}
}

func TestNeedsNothingWhenPresent(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"go.mod": "module x\n", "Dockerfile": "FROM alpine\n", ".github/workflows/ci.yml": "on: push\n"})
	got := Needs(context.Background(), gitx.Repo{Root: dir}, Options{LookPath: lookFrom("trivy", "gosec", "hadolint", "zizmor")})
	if len(got) != 0 {
		t.Fatalf("needs %v", got)
	}
}

func TestNeedsByFiles(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"go.mod": "module x\n", "Dockerfile": "FROM alpine\n", ".github/workflows/ci.yml": "on: push\n"})
	got := Needs(context.Background(), gitx.Repo{Root: dir}, Options{LookPath: lookFrom()})
	if want := "trivy,gosec,hadolint,zizmor"; strings.Join(got, ",") != want {
		t.Fatalf("needs %v, want %s", got, want)
	}
}

func TestNeedsNothingToExamine(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"README.md": "x\n"})
	got := Needs(context.Background(), gitx.Repo{Root: dir}, Options{LookPath: lookFrom()})
	if strings.Join(got, ",") != "trivy" {
		t.Fatalf("needs %v", got)
	}
}
