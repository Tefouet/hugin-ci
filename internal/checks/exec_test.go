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
