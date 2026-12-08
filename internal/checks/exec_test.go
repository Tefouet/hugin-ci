package checks

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/i18n"
)

// syncBuf is a bytes.Buffer safe for concurrent writes.
type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func TestMissingBinaryIsNotRun(t *testing.T) {
	var buf syncBuf
	o := runCmd(t.Context(), t.TempDir(), &buf, 0, "hugin-ci-no-such-binary-xyz")
	if o.Status != NotRun || !strings.Contains(o.Reason, "hugin-ci-no-such-binary-xyz") {
		t.Fatalf("outcome = %+v, want NotRun naming the tool", o)
	}
}

func TestTimeout(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs sleep")
	}
	var buf syncBuf
	start := time.Now()
	o := runCmd(t.Context(), t.TempDir(), &buf, 100*time.Millisecond, "sleep", "5")
	if o.Status != Failed || !strings.Contains(o.Reason, "timed out after") {
		t.Fatalf("outcome = %+v, want Failed timed out", o)
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("took %v, process was not killed", d)
	}
}

func TestTimeoutKillsProcessGroup(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix process groups")
	}
	var buf syncBuf
	start := time.Now()
	// The shell forks a child that inherits the output pipe.
	o := runShell(t.Context(), t.TempDir(), &buf, 100*time.Millisecond, "sleep 5 & sleep 5")
	if o.Status != Failed {
		t.Fatalf("outcome = %+v, want Failed", o)
	}
	if d := time.Since(start); d > 1500*time.Millisecond {
		t.Fatalf("took %v, group was not killed", d)
	}
}

func TestRunCmdStreamsAndEchoes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs sh")
	}
	dir := t.TempDir()
	var buf syncBuf
	o := runCmd(t.Context(), dir, &buf, 0, "sh", "-c", "echo out; echo err >&2; pwd; exit 3")
	if o.Status != Failed {
		t.Fatalf("outcome = %+v, want Failed", o)
	}
	s := buf.String()
	for _, want := range []string{"$ sh -c echo out; echo err >&2; pwd; exit 3", "out\n", "err\n"} {
		if !strings.Contains(s, want) {
			t.Errorf("output %q missing %q", s, want)
		}
	}
}

func TestCommandsOverride(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs sh syntax")
	}
	root := t.TempDir()
	write(t, root, map[string]string{"go.mod": "module x\n"})
	c := newConfig()
	c.Commands["go"] = []string{"echo first", "echo second && false", "echo never"}
	checks := PrePush(gitx.Repo{Root: root}, c)
	var buf syncBuf
	o := checks[0].Run(t.Context(), &buf)
	s := buf.String()
	if o.Status != Failed {
		t.Fatalf("outcome = %+v, want Failed", o)
	}
	if !strings.Contains(s, "first") || !strings.Contains(s, "second") || strings.Contains(s, "never") {
		t.Fatalf("output = %q: want first and second, not never", s)
	}
	c.Commands["go"] = []string{"echo ok"}
	if o := PrePush(gitx.Repo{Root: root}, c)[0].Run(t.Context(), &buf); o.Status != Passed {
		t.Fatalf("outcome = %+v, want Passed", o)
	}
}

func TestRunSteps(t *testing.T) {
	step := func(o Outcome) func(context.Context) Outcome { return func(context.Context) Outcome { return o } }
	tests := []struct {
		name  string
		steps []Outcome
		want  Status
	}{
		{"all pass", []Outcome{{Status: Passed}, {Status: Passed}}, Passed},
		{"notrun then pass", []Outcome{{Status: NotRun, Reason: "x"}, {Status: Passed}}, NotRun},
		{"notrun then fail", []Outcome{{Status: NotRun, Reason: "x"}, {Status: Failed}}, Failed},
		{"pass then fail stops", []Outcome{{Status: Passed}, {Status: Failed}, {Status: NotRun}}, Failed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var steps []func(context.Context) Outcome
			for _, o := range tt.steps {
				steps = append(steps, step(o))
			}
			if got := runSteps(t.Context(), steps); got.Status != tt.want {
				t.Fatalf("status = %v, want %v", got.Status, tt.want)
			}
		})
	}
}

func TestMain(m *testing.M) {
	i18n.Init("en")
	os.Exit(m.Run())
}

func TestCheckTimeoutSpansSteps(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs sh and sleep")
	}
	root := t.TempDir()
	write(t, root, map[string]string{"go.mod": "module x\n"})
	c := newConfig()
	c.Timeout = 400 * time.Millisecond
	c.Commands["go"] = []string{"sleep 0.3", "sleep 0.3"}
	var buf syncBuf
	start := time.Now()
	o := PrePush(gitx.Repo{Root: root}, c)[0].Run(t.Context(), &buf)
	if o.Status != Failed || !strings.Contains(o.Reason, "timed out after 400ms") {
		t.Fatalf("outcome = %+v, want Failed timed out after 400ms", o)
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("took %v, want < 1s", d)
	}
}

func TestParentCancelIsNotTimeout(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs sleep")
	}
	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(100*time.Millisecond, cancel)
	var buf syncBuf
	o := runCmd(ctx, t.TempDir(), &buf, time.Minute, "sleep", "5")
	if o.Status != Failed || o.Reason != "canceled" {
		t.Fatalf("outcome = %+v, want Failed canceled", o)
	}
}

func fakePytest(t *testing.T, root string, code int) {
	t.Helper()
	write(t, root, map[string]string{
		"pyproject.toml":   "[tool.pytest.ini_options]\n",
		".venv/bin/pytest": "#!/bin/sh\necho fake pytest\nexit " + strconv.Itoa(code) + "\n",
	})
	if err := os.Chmod(filepath.Join(root, ".venv", "bin", "pytest"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestPytestNoTestsCollectedPasses(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake pytest is a shell script")
	}
	root := t.TempDir()
	fakePytest(t, root, 5)
	var buf syncBuf
	o := runPython(t.Context(), root, &buf)
	if o.Status != Passed || o.Reason != "no tests collected" {
		t.Fatalf("outcome = %+v, want Passed: no tests collected", o)
	}
	root = t.TempDir()
	fakePytest(t, root, 1)
	if o := runPython(t.Context(), root, &buf); o.Status != Failed {
		t.Fatalf("exit 1: outcome = %+v, want Failed", o)
	}
}

func TestRunStepsAllSteps(t *testing.T) {
	var ran []string
	step := func(name string, o Outcome) func(context.Context) Outcome {
		return func(context.Context) Outcome { ran = append(ran, name); return o }
	}
	steps := func() []func(context.Context) Outcome {
		return []func(context.Context) Outcome{
			step("a", Outcome{Failed, "first"}),
			step("b", Outcome{Status: Passed}),
			step("c", Outcome{Failed, "second"}),
		}
	}
	got := runSteps(WithAllSteps(t.Context(), func(StepResult) {}), steps())
	if got.Status != Failed || got.Reason != "first" || strings.Join(ran, "") != "abc" {
		t.Fatalf("all steps: got %+v ran %v, want first failure after a,b,c", got, ran)
	}
	ran = nil
	got = runSteps(t.Context(), steps())
	if got.Reason != "first" || strings.Join(ran, "") != "a" {
		t.Fatalf("default: got %+v ran %v, want only a", got, ran)
	}
}

func TestExecuteReportsStep(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs sh")
	}
	var got []StepResult
	ctx := WithAllSteps(t.Context(), func(r StepResult) { got = append(got, r) })
	var buf syncBuf
	o := runCmd(ctx, t.TempDir(), &buf, 0, "sh", "-c", "seq 1 30; exit 1")
	if o.Status != Failed || len(got) != 1 {
		t.Fatalf("outcome %+v, reports %d", o, len(got))
	}
	r := got[0]
	if r.Step != "sh -c seq 1 30; exit 1" || r.Status != Failed || r.Duration <= 0 || r.Reason == "" {
		t.Fatalf("result = %+v", r)
	}
	if strings.Contains(r.Tail, "$ ") {
		t.Fatalf("tail holds the echo line: %q", r.Tail)
	}
	lines := strings.Split(r.Tail, "\n")
	if len(lines) != 20 || lines[0] != "11" || lines[19] != "30" {
		t.Fatalf("tail = %q, want lines 11..30", r.Tail)
	}
	got = nil
	runCmd(ctx, t.TempDir(), &buf, 0, "sh", "-c", "seq 1 30")
	if len(got) != 1 || got[0].Status != Passed || got[0].Tail != "" {
		t.Fatalf("passing step result = %+v, want Passed without tail", got)
	}
}

func TestExecuteNoReportWithoutAllSteps(t *testing.T) {
	var buf syncBuf
	if o := runCmd(t.Context(), t.TempDir(), &buf, 0, "hugin-ci-no-such-binary-xyz"); o.Status != NotRun {
		t.Fatalf("outcome = %+v", o)
	}
}

func TestAllStepsCommandsOverride(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs sh syntax")
	}
	root := t.TempDir()
	write(t, root, map[string]string{"go.mod": "module x\n"})
	c := newConfig()
	c.Commands["go"] = []string{"echo first && false", "echo second"}
	var got []StepResult
	ctx := WithAllSteps(t.Context(), func(r StepResult) { got = append(got, r) })
	var buf syncBuf
	o := PrePush(gitx.Repo{Root: root}, c)[0].Run(ctx, &buf)
	if o.Status != Failed || len(got) != 2 {
		t.Fatalf("outcome %+v, results %+v", o, got)
	}
	if got[0].Check != "go" || got[0].Status != Failed || got[0].Step != "echo first && false" ||
		got[1].Check != "go" || got[1].Status != Passed || got[1].Step != "echo second" {
		t.Fatalf("results = %+v", got)
	}
	if !strings.Contains(buf.String(), "second") {
		t.Fatalf("output = %q: second did not run", buf.String())
	}
}

func TestAllStepsMissingTool(t *testing.T) {
	var got []StepResult
	ctx := WithAllSteps(t.Context(), func(r StepResult) { got = append(got, r) })
	var buf syncBuf
	runCmd(ctx, t.TempDir(), &buf, 0, "hugin-ci-no-such-binary-xyz", "a")
	if len(got) != 1 || got[0].Status != NotRun || got[0].Step != "hugin-ci-no-such-binary-xyz a" || got[0].Reason == "" {
		t.Fatalf("results = %+v, want one NotRun", got)
	}
}

func TestAllStepsPytestNoTestsReportsPassed(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake pytest is a shell script")
	}
	root := t.TempDir()
	fakePytest(t, root, 5)
	var got []StepResult
	ctx := WithAllSteps(t.Context(), func(r StepResult) { got = append(got, r) })
	var buf syncBuf
	o := runPython(ctx, root, &buf)
	if o.Status != Passed || len(got) != 1 {
		t.Fatalf("outcome %+v, results %+v", o, got)
	}
	if got[0].Status != Passed || got[0].Reason != "no tests collected" || got[0].Tail != "" {
		t.Fatalf("result = %+v, want Passed, no tests collected, no tail", got[0])
	}
}

func TestIsInterrupted(t *testing.T) {
	defer i18n.Init(i18n.Lang())
	for _, lang := range []string{"en", "fr"} {
		t.Run(lang, func(t *testing.T) {
			i18n.Init(lang)
			timeout := i18n.T("checks.err.timeout", time.Second)
			for _, tc := range []struct {
				outcome Outcome
				want    bool
			}{
				{Outcome{Failed, timeout}, true},
				{Outcome{Failed, i18n.T("checks.err.canceled")}, true},
				{Outcome{Failed, i18n.T("checks.err.failed", timeout, "exit status 1")}, false},
				{Outcome{Passed, timeout}, false},
			} {
				if got := IsInterrupted(tc.outcome); got != tc.want {
					t.Errorf("IsInterrupted(%+v) = %t, want %t", tc.outcome, got, tc.want)
				}
			}
		})
	}
}
