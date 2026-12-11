package failsum

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/internal/act"
)

func fixture(t testing.TB, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func readSteps(t testing.TB, name string) *act.Steps {
	t.Helper()
	s := act.ReadSteps(strings.NewReader(fixture(t, name)))
	return &s
}

// logLine is the 1-based number of the first log line containing substr.
func logLine(t testing.TB, log, substr string) int {
	t.Helper()
	for i, l := range strings.Split(log, "\n") {
		if strings.Contains(l, substr) {
			return i + 1
		}
	}
	t.Fatalf("%q not in log", substr)
	return 0
}

func TestChecksVitest(t *testing.T) {
	log := fixture(t, "checks-vitest.log")
	sum := Checks(strings.NewReader(log), "/repo")
	if len(sum.Units) != 1 {
		t.Fatalf("units = %+v", sum.Units)
	}
	u := sum.Units[0]
	if u.Kind != "check" || u.Name != "Node" || u.StepIndex != -1 {
		t.Fatalf("unit = %+v", u)
	}
	wants := []string{"×", "FAIL", "AssertionError"}
	if len(u.Lines) != len(wants) {
		t.Fatalf("lines = %+v", u.Lines)
	}
	for i, w := range wants {
		if !strings.Contains(u.Lines[i].Text, w) || u.Lines[i].LogLine != logLine(t, log, w) {
			t.Errorf("line %d = %+v, want %q at %d", i, u.Lines[i], w, logLine(t, log, w))
		}
	}
}

func TestChecksIgnoresToolCrossLines(t *testing.T) {
	sum := Checks(strings.NewReader(fixture(t, "checks-vitest.log")), "/repo")
	for _, u := range sum.Units {
		for _, l := range u.Lines {
			if strings.Contains(l.Text, "secrets") {
				t.Errorf("cross line kept: %+v", l)
			}
		}
	}
	// The cross line sits before the status line: the section must still be
	// closed by that status line, not by the cross line.
	if len(sum.Units) != 1 || sum.Units[0].Name != "Node" {
		t.Fatalf("units = %+v", sum.Units)
	}
}

func TestChecksSkipsWriteSummaryBlock(t *testing.T) {
	sum := Checks(strings.NewReader(fixture(t, "checks-vitest.log")), "/repo")
	for _, u := range sum.Units {
		if u.Name == "Workflows (Actionlint)" {
			t.Errorf("passed section reported: %+v", u)
		}
	}
	if len(sum.Units) != 1 {
		t.Errorf("units = %+v", sum.Units)
	}
	// An unfinished section must not swallow the summary block either.
	open := "── Node\n× boom\n\n✗ Node (1s)\n"
	got := Checks(strings.NewReader(open), "/repo")
	for _, u := range got.Units {
		for _, l := range u.Lines {
			if strings.Contains(l.Text, "Node (1s)") {
				t.Errorf("summary line kept: %+v", l)
			}
		}
	}
}

func TestChecksCrashWithoutStatusLine(t *testing.T) {
	log := "── Node\nrunning\npanic: runtime error: boom\n"
	sum := Checks(strings.NewReader(log), "/repo")
	if len(sum.Units) != 1 || sum.Units[0].Kind != "run" || sum.Units[0].Name != "" {
		t.Fatalf("units = %+v", sum.Units)
	}
	lines := sum.Units[0].Lines
	if len(lines) != 1 || !strings.Contains(lines[0].Text, "panic: runtime error") || lines[0].LogLine != 3 {
		t.Errorf("lines = %+v", lines)
	}
}

func TestChecksWithoutSections(t *testing.T) {
	sum := Checks(strings.NewReader("starting\nerror: no config found\n"), "/repo")
	if len(sum.Units) != 1 || sum.Units[0].Kind != "run" || len(sum.Units[0].Lines) != 1 {
		t.Fatalf("units = %+v", sum.Units)
	}
}

func TestChecksReasonFirst(t *testing.T) {
	sum := Checks(strings.NewReader(fixture(t, "checks-actionlint-en.log")), "/repo")
	if len(sum.Units) != 1 {
		t.Fatalf("units = %+v", sum.Units)
	}
	lines := sum.Units[0].Lines
	if len(lines) != 3 || lines[0].Text != "2 problems" {
		t.Fatalf("lines = %+v", lines)
	}
	for _, l := range lines[1:] {
		if l.Path != ".github/workflows/ci.yml" || l.Line == 0 {
			t.Errorf("line = %+v", l)
		}
	}
	if lines[1].Line != 12 || lines[1].Col != 7 {
		t.Errorf("location = %+v", lines[1])
	}
}

func TestWorkflowFailedStep(t *testing.T) {
	steps := readSteps(t, "workflow.steps.jsonl")
	sum := Workflow(strings.NewReader(fixture(t, "workflow.log")), steps, "/repo")
	if len(sum.Units) != 1 {
		t.Fatalf("units = %+v", sum.Units)
	}
	u := sum.Units[0]
	if u.Kind != "step" || u.Job != "api-integration" || u.Name != "Setup pnpm" || u.Variant != "CI/api-integration" {
		t.Fatalf("unit = %+v", u)
	}
	want := -1
	for i, s := range steps.Jobs[0].Variants[0].Steps {
		if s.Name == "Setup pnpm" {
			want = i
		}
	}
	if u.StepIndex != want || want < 0 {
		t.Errorf("StepIndex = %d, want %d", u.StepIndex, want)
	}
	if len(u.Lines) != 1 || !strings.Contains(u.Lines[0].Text, "::error::Error: ENOTEMPTY") || u.Lines[0].LogLine != 0 {
		t.Errorf("lines = %+v", u.Lines)
	}
}

func TestWorkflowActMessages(t *testing.T) {
	// act writes the error of a step as its own message, next to the result,
	// and a "Set up job" failure has no output of its own at all.
	sum := Workflow(strings.NewReader(""), readSteps(t, "workflow-act-errors.steps.jsonl"), "/repo")
	want := []struct{ title, first string }{
		{"cargo-check · Cargo check", "/var/run/act/workflow/4: line 2: cargo: command not found"},
		{"deploy · actions/setup-node@v4", "archive/tar: write too long"},
		{"build · Set up job", "context canceled"},
		{"e2e-web · Set up job", "failed to start container: Error response from daemon: failed to set up container networking: Bind for 0.0.0.0:5432 failed: port is already allocated"},
		{"api-integration · Setup pnpm", "❗  ::error::Error: ENOTEMPTY: directory not empty, rmdir '/repo/setup-pnpm'"},
	}
	if len(sum.Units) != len(want) {
		t.Fatalf("units = %+v", sum.Units)
	}
	for i, w := range want {
		u := sum.Units[i]
		if u.Title() != w.title || len(u.Lines) == 0 || u.Lines[0].Text != w.first {
			t.Errorf("unit %d = %q %+v, want %q first %q", i, u.Title(), u.Lines, w.title, w.first)
		}
		for _, l := range u.Lines {
			if strings.Contains(l.Text, "Failure - ") || l.Text == "<nil>" || strings.HasPrefix(l.Text, "Cleaning up") || l.Text == "exit status 1" {
				t.Errorf("unit %d kept act chatter %q", i, l.Text)
			}
		}
	}
	// The exitcode message is strong too: both lines are kept, output first.
	if l := sum.Units[0].Lines; len(l) != 2 || !strings.HasPrefix(l[1].Text, "exitcode '127'") {
		t.Errorf("cargo lines = %+v", l)
	}
}

func TestWorkflowJobActErrorFromLog(t *testing.T) {
	// Without a steps file, act's error just before the failed step is all
	// the log says of a job that failed while setting up.
	log := "[build] ⭐ Run Set up job\n" +
		"[build]   🐳  docker pull image=ubuntu:act-latest\n" +
		"[build] context canceled\n" +
		"[build]   ❌  Failure - Set up job\n" +
		"[build] 🏁  Job failed\n" +
		"[lint]   🐳  docker pull image=ubuntu:act-latest\n" +
		"[lint]   ❌  Failure - Set up job\n" +
		"[lint] 🏁  Job failed\n"
	sum := Workflow(strings.NewReader(log), nil, "/repo")
	if len(sum.Units) != 2 {
		t.Fatalf("units = %+v", sum.Units)
	}
	if l := sum.Units[0].Lines; len(l) != 1 || l[0].Text != "context canceled" || l[0].LogLine != 3 {
		t.Errorf("build lines = %+v", l)
	}
	if l := sum.Units[1].Lines; len(l) != 0 {
		t.Errorf("lint lines = %+v, want none (only chatter)", l)
	}
}

func TestWorkflowStopped(t *testing.T) {
	sum := Workflow(strings.NewReader(fixture(t, "workflow-stopped.log")), nil, "/repo")
	if len(sum.Units) != 1 || sum.Units[0].Kind != "run" {
		t.Fatalf("units = %+v", sum.Units)
	}
	lines := sum.Units[0].Lines
	if len(lines) != 1 || !strings.HasPrefix(lines[0].Text, "✗ act s") || !strings.Contains(lines[0].Text, "Could not find any stages to run") || lines[0].LogLine != 1 {
		t.Errorf("lines = %+v", lines)
	}
}

func TestWorkflowWithoutSteps(t *testing.T) {
	log := fixture(t, "workflow.log")
	sum := Workflow(strings.NewReader(log), nil, "/repo")
	if len(sum.Units) != 1 {
		t.Fatalf("units = %+v", sum.Units)
	}
	u := sum.Units[0]
	if u.Kind != "job" || u.Name != "api-integration" || u.Job != "api-integration" || u.StepIndex != -1 {
		t.Fatalf("unit = %+v", u)
	}
	if len(u.Lines) != 1 || u.Lines[0].LogLine != logLine(t, log, "::error::") {
		t.Errorf("lines = %+v", u.Lines)
	}
}

func TestWorkflowJobWithoutFailedStepFromLog(t *testing.T) {
	// The steps file knows the job but no step failed: the log still names it.
	steps := readSteps(t, "workflow.steps.jsonl")
	steps.Jobs[0].Variants[0].Steps[1].Result = "success"
	sum := Workflow(strings.NewReader(fixture(t, "workflow.log")), steps, "/repo")
	if len(sum.Units) != 1 || sum.Units[0].Kind != "job" {
		t.Fatalf("units = %+v", sum.Units)
	}
}

func TestForRunPassed(t *testing.T) {
	log := fixture(t, "checks-vitest.log")
	if got := ForRun("verify", false, strings.NewReader(log), nil, "/repo"); len(got.Units) != 0 {
		t.Errorf("units = %+v", got.Units)
	}
	if got := ForRun("other", true, strings.NewReader(log), nil, "/repo"); len(got.Units) != 0 {
		t.Errorf("units = %+v", got.Units)
	}
	for _, kind := range []string{"verify", "pre-commit", "pre-push"} {
		if got := ForRun(kind, true, strings.NewReader(log), nil, "/repo"); len(got.Units) != 1 {
			t.Errorf("%s: units = %+v", kind, got.Units)
		}
	}
	got := ForRun("workflow", true, strings.NewReader(fixture(t, "workflow.log")), readSteps(t, "workflow.steps.jsonl"), "/repo")
	if len(got.Units) != 1 || got.Units[0].Kind != "step" {
		t.Errorf("workflow units = %+v", got.Units)
	}
}

func TestLimits(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 7; i++ {
		fmt.Fprintf(&b, "── Check %d\n× problem %d\n✗ failed (1s)\n\n", i, i)
	}
	sum := Checks(strings.NewReader(b.String()), "/repo")
	if len(sum.Units) != 5 {
		t.Errorf("units = %d, want 5", len(sum.Units))
	}
}

func TestFirst(t *testing.T) {
	sum := Checks(strings.NewReader(fixture(t, "checks-vitest.log")), "/repo")
	if got := sum.First(); !strings.HasPrefix(got, "Node — ") || len(got) <= len("Node — ") {
		t.Errorf("First = %q", got)
	}
	if got := (Summary{}).First(); got != "" {
		t.Errorf("empty First = %q", got)
	}
	if got := (Summary{Units: []Unit{{Name: "x"}}}).First(); got != "x" {
		t.Errorf("First without lines = %q, want the unit title", got)
	}
	step := Unit{Kind: "step", Name: "Setup Node", Job: "quality", Lines: []Line{{Text: "boom"}}}
	if got := (Summary{Units: []Unit{step}}).First(); got != "quality · Setup Node — boom" {
		t.Errorf("step First = %q", got)
	}
	// A unit with a line wins over an earlier unit without one.
	if got := (Summary{Units: []Unit{{Kind: "job", Name: "a"}, step}}).First(); got != "quality · Setup Node — boom" {
		t.Errorf("First = %q", got)
	}
}

func TestUnitTitle(t *testing.T) {
	for _, c := range []struct {
		u    Unit
		want string
	}{
		{Unit{Kind: "step", Job: "build", Name: "Test"}, "build · Test"},
		{Unit{Kind: "job", Job: "build", Name: "build"}, "build"},
		{Unit{Kind: "check", Name: "Node"}, "Node"},
		{Unit{Kind: "run"}, ""},
	} {
		if got := c.u.Title(); got != c.want {
			t.Errorf("Title(%+v) = %q, want %q", c.u, got, c.want)
		}
	}
}

func TestChecksReasonWithParentheses(t *testing.T) {
	log := "── Node\nok\n✗ failed: tests (a) broke (3s)\n"
	sum := Checks(strings.NewReader(log), "/repo")
	if len(sum.Units) != 1 || len(sum.Units[0].Lines) == 0 || sum.Units[0].Lines[0].Text != "tests (a) broke" {
		t.Fatalf("units = %+v", sum.Units)
	}
}

func TestChecksANSIReason(t *testing.T) {
	log := "── Node\nok\n✗ failed: \x1b[31mlockfile is stale\x1b[0m (3s)\n"
	sum := Checks(strings.NewReader(log), "/repo")
	if len(sum.Units) != 1 || len(sum.Units[0].Lines) == 0 || sum.Units[0].Lines[0].Text != "lockfile is stale" {
		t.Fatalf("units = %+v", sum.Units)
	}
}

func TestWorkflowRunLineANSI(t *testing.T) {
	sum := Workflow(strings.NewReader("\x1b[31m✗ act stopped: boom\x1b[0m\n"), nil, "/repo")
	if len(sum.Units) != 1 || sum.Units[0].Lines[0].Text != "✗ act stopped: boom" {
		t.Fatalf("units = %+v", sum.Units)
	}
}

// largeRun is a ~1 MiB log with failing sections and jobs, and a ~1.1 MB steps
// file whose failed step has no strong line.
func largeRun(t testing.TB) (log, stepsFile string) {
	var b strings.Builder
	for i := 0; b.Len() < 1<<20; i++ {
		switch i % 5 {
		case 0:
			fmt.Fprintf(&b, "── Check %d\n", i)
		case 1:
			fmt.Fprintf(&b, "@app/pkg:test: ok src/file%d.test.ts took 12ms\n", i)
		case 2:
			fmt.Fprintf(&b, "@app/pkg:test:  × case %d : expected true\n", i)
		case 3:
			fmt.Fprintf(&b, "[job%d] some output that is not interesting at all %d\n", i%7, i)
		case 4:
			fmt.Fprintf(&b, "✗ failed (%ds)\n\n", i)
		}
	}
	var s strings.Builder
	for i := 0; s.Len() < 1_100_000; i++ {
		// The failed step prints a lot and no strong line: every line is classified.
		fmt.Fprintf(&s, `{"job":"build","variant":"CI/build","stage":"Main","step":"Test","id":"1","raw":true,"msg":"  ⬇ Downloading https://registry.example.org/pkg-%d/-/pkg-%d.tgz (%d kB) for the workspace graph of @scope/package-name"}`+"\n", i, i, i)
	}
	s.WriteString(`{"job":"build","variant":"CI/build","stage":"Main","step":"Test","id":"1","result":"failure","msg":"Failure"}` + "\n")
	return b.String(), s.String()
}

// TestLargeRunUnder200ms is a timing assertion: run it with -short on a
// loaded machine or under -race (about 20x slower), where it is skipped. It
// is skipped on CI too (CI set, as GitHub Actions does): shared runners are
// slower and noisy (298 ms seen on ubuntu-latest).
func TestLargeRunUnder200ms(t *testing.T) {
	if testing.Short() {
		t.Skip("timing assertion skipped with -short")
	}
	if os.Getenv("CI") != "" {
		t.Skip("timing assertion skipped on CI runners")
	}
	log, stepsFile := largeRun(t)
	const budget = 200 * time.Millisecond

	start := time.Now()
	steps := act.ReadSteps(strings.NewReader(stepsFile))
	wf := ForRun("workflow", true, strings.NewReader(log), &steps, "/repo")
	d := time.Since(start)
	if len(wf.Units) == 0 {
		t.Fatal("no unit")
	}
	if d > budget {
		t.Errorf("workflow took %v, budget %v", d, budget)
	}

	start = time.Now()
	ck := ForRun("verify", true, strings.NewReader(log), nil, "/repo")
	d = time.Since(start)
	if len(ck.Units) != 5 {
		t.Errorf("units = %d", len(ck.Units))
	}
	if d > budget {
		t.Errorf("checks took %v, budget %v", d, budget)
	}
}

func BenchmarkLargeRun(b *testing.B) {
	log, stepsFile := largeRun(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		steps := act.ReadSteps(strings.NewReader(stepsFile))
		ForRun("workflow", true, strings.NewReader(log), &steps, "/repo")
	}
}

func TestChecksGenericReasonDemoted(t *testing.T) {
	for _, tc := range []struct{ name, log, want string }{
		{"en strong line first",
			"── Node\n$ npm test\n× broken test\n✗ failed: npm test failed: exit status 1 (0s)\n", "× broken test"},
		{"fr strong line first",
			"── Node\n$ npm test\n× broken test\n✗ échec : npm test a échoué : exit status 1 (0s)\n", "× broken test"},
		{"generic kept without strong line",
			"── Node\n$ npm test\nok\n✗ failed: npm test failed: exit status 1 (0s)\n", "npm test failed: exit status 1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sum := Checks(strings.NewReader(tc.log), "/repo")
			if len(sum.Units) != 1 || len(sum.Units[0].Lines) == 0 || sum.Units[0].Lines[0].Text != tc.want {
				t.Fatalf("units = %+v, want first line %q", sum.Units, tc.want)
			}
		})
	}
}
