//go:build e2e

package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/testutil"
)

// overComplex has a cyclomatic complexity of 15, above the default 12.
const overComplex = `package app

func Classify(n int) string {
	if n < 0 {
		return "negative"
	}
	if n == 0 {
		return "zero"
	}
	if n == 1 {
		return "one"
	}
	if n == 2 {
		return "two"
	}
	if n == 3 {
		return "three"
	}
	if n == 4 {
		return "four"
	}
	if n == 5 {
		return "five"
	}
	if n == 6 {
		return "six"
	}
	if n == 7 {
		return "seven"
	}
	if n == 8 {
		return "eight"
	}
	if n == 9 {
		return "nine"
	}
	if n == 10 {
		return "ten"
	}
	if n == 11 {
		return "eleven"
	}
	if n == 12 {
		return "twelve"
	}
	return "many"
}
`

// buildBinary compiles the hugin-ci binary. It runs before the git
// isolation so that Go keeps its usual caches.
func buildBinary(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "hugin-ci")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	cmd := exec.Command("go", "build", "-o", bin, "./cmd/hugin-ci")
	cmd.Dir = filepath.Join("..", "..")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

// runIn runs name in dir with the isolated environment and returns its
// stdout and stderr together (git relays hook output on stderr), and its
// error.
func runIn(t *testing.T, dir, name string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "LC_ALL=en_US.UTF-8")
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	return out.String(), err
}

func mustRun(t *testing.T, dir, name string, args ...string) string {
	t.Helper()
	out, err := runIn(t, dir, name, args...)
	if err != nil {
		t.Fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, out)
	}
	return out
}

// TestE2EGateBlocksThenAccept drives the real binary through real Git hooks:
// the gate blocks a degradation, hugin-ci accept records it, and the push
// goes through once the exceptions file is committed. Hooks are installed in
// the temporary global Git config only, and the only remote is a local bare
// repository.
func TestE2EGateBlocksThenAccept(t *testing.T) {
	bin := buildBinary(t)
	isolate(t) // temp HOME, global Git config and data dir: nothing real is touched

	remote := filepath.Join(t.TempDir(), "remote.git")
	mustRun(t, "", "git", "init", "-q", "--bare", "--initial-branch=main", remote)
	work := t.TempDir()
	mustRun(t, work, "git", "init", "-q", "--initial-branch=main")
	for _, kv := range [][2]string{
		{"user.name", "Test User"}, {"user.email", "test@example.com"}, {"commit.gpgsign", "false"},
	} {
		mustRun(t, work, "git", "config", kv[0], kv[1])
	}
	mustRun(t, work, "git", "remote", "add", "origin", "file://"+filepath.ToSlash(remote))
	mustRun(t, work, bin, "install")

	// No external tool is needed: coverage and dead code are off, and Go
	// complexity is measured in-process.
	testutil.Write(t, work, map[string]string{
		".hugin-ci.yml": "notify: never\nquality:\n  coverage: 0\n  deadcode: false\n",
		"app.go":        "package app\n\nfunc Add(a, b int) int { return a + b }\n",
	})
	mustRun(t, work, "git", "add", "-A")
	mustRun(t, work, "git", "commit", "-q", "-m", "clean base")
	if out, err := runIn(t, work, "git", "push", "origin", "main"); err != nil {
		t.Fatalf("clean base push must succeed: %v\n%s", err, out)
	}

	testutil.Write(t, work, map[string]string{"app.go": overComplex})
	mustRun(t, work, "git", "add", "-A")
	mustRun(t, work, "git", "commit", "-q", "-m", "complex change")
	out, err := runIn(t, work, "git", "push", "origin", "main")
	if err == nil {
		t.Fatalf("the gate must block the over-complex push:\n%s", out)
	}
	t.Logf("blocked push output:\n%s", out)
	if !strings.Contains(out, "complexity") || !strings.Contains(out, "app.go") {
		t.Fatalf("output must name the complexity degradation:\n%s", out)
	}
	if log := mustRun(t, "", "git", "--git-dir", remote, "log", "--format=%s", "main"); strings.Contains(log, "complex change") {
		t.Fatalf("the blocked commit reached the remote:\n%s", log)
	}

	out = mustRun(t, work, bin, "accept")
	if !strings.Contains(out, "recorded: complexity") {
		t.Fatalf("accept must record the exception:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(work, ".hugin-ci", "accepted.json")); err != nil {
		t.Fatal(err)
	}
	if status := mustRun(t, work, "git", "status", "--short"); !strings.Contains(status, ".hugin-ci/") {
		t.Fatalf("accept must leave the file uncommitted:\n%s", status)
	}
	mustRun(t, work, "git", "add", ".hugin-ci/accepted.json")
	mustRun(t, work, "git", "commit", "-q", "-m", "accept complexity")
	if out, err := runIn(t, work, "git", "push", "origin", "main"); err != nil {
		t.Fatalf("push with the committed exception must succeed: %v\n%s", err, out)
	}
	log := mustRun(t, "", "git", "--git-dir", remote, "log", "--format=%s", "main")
	for _, want := range []string{"clean base", "complex change", "accept complexity"} {
		if !strings.Contains(log, want) {
			t.Fatalf("remote log lacks %q:\n%s", want, log)
		}
	}
}

// TestE2EScanOut runs the real binary's scan with --out in a temp repo: it
// exits 0, writes both reports and prints the report path.
func TestE2EScanOut(t *testing.T) {
	bin := buildBinary(t)
	isolate(t)
	work := t.TempDir()
	mustRun(t, work, "git", "init", "-q", "--initial-branch=main")
	for _, kv := range [][2]string{
		{"user.name", "Test User"}, {"user.email", "test@example.com"}, {"commit.gpgsign", "false"},
	} {
		mustRun(t, work, "git", "config", kv[0], kv[1])
	}
	testutil.Write(t, work, map[string]string{
		"go.mod": "module example.com/app\n\ngo 1.22\n",
		"app.go": overComplex,
	})
	mustRun(t, work, "git", "add", "-A")
	mustRun(t, work, "git", "commit", "-q", "-m", "base")
	out := filepath.Join(t.TempDir(), "reports")
	summary := mustRun(t, work, bin, "scan", "--out", out)
	report := filepath.Join(out, "report.html")
	for _, p := range []string{report, filepath.Join(out, "report.json")} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("%v\n%s", err, summary)
		}
	}
	if !strings.Contains(summary, report) {
		t.Fatalf("summary lacks the report path %s:\n%s", report, summary)
	}
	if status := mustRun(t, work, "git", "status", "--porcelain"); status != "" {
		t.Fatalf("scan must not modify the repository:\n%s", status)
	}
}

func TestE2EFlaky(t *testing.T) {
	bin := buildBinary(t)
	isolate(t)
	work := testutil.NewRepo(t)
	testutil.Commit(t, work, map[string]string{
		".hugin-ci.yml": "lang: en\nnotify: never\ndisable: [quality]\n",
		"go.mod":        "module example.com/flip\n\ngo 1.26.0\n",
		"flip_test.go": `package flip

import (
	"os"
	"testing"
)

func TestFlip(t *testing.T) {
	state, err := os.ReadFile(os.Getenv("FLIP_STATE_FILE"))
	if err != nil {
		t.Fatal(err)
	}
	if string(state) == "fail" {
		t.Fatal("external state is fail")
	}
}
`,
	})

	// Go tracks getenv for its test cache. Changing the input path makes
	// both runs execute while the working tree and config stay identical.
	inputs := t.TempDir()
	testutil.Write(t, inputs, map[string]string{"first": "pass", "second": "fail"})
	t.Setenv("FLIP_STATE_FILE", filepath.Join(inputs, "first"))
	mustRun(t, work, bin, "verify")

	t.Setenv("FLIP_STATE_FILE", filepath.Join(inputs, "second"))
	cmd := exec.Command(bin, "verify")
	cmd.Dir = work
	stdout, err := cmd.Output()
	exit, ok := err.(*exec.ExitError)
	if !ok || exit.ExitCode() != 1 {
		t.Fatalf("verify with failing test: want exit 1, got %v\n%s", err, stdout)
	}
	for _, want := range []string{"--- FAIL: TestFlip", "FAIL\texample.com/flip", "TestFlip looks flaky"} {
		if !bytes.Contains(stdout, []byte(want)) {
			t.Errorf("verify stdout lacks %q:\n%s\nstderr:\n%s", want, stdout, exit.Stderr)
		}
	}

	out := t.TempDir()
	mustRun(t, work, bin, "scan", "--out", out)
	data, err := os.ReadFile(filepath.Join(out, "report.json"))
	if err != nil {
		t.Fatal(err)
	}
	var report struct {
		Flaky []struct {
			Test string `json:"test"`
		} `json:"flaky"`
	}
	if err := json.Unmarshal(data, &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Flaky) != 1 || report.Flaky[0].Test != "example.com/flip.TestFlip" {
		t.Fatalf("unexpected flaky tests in scan report: %+v", report.Flaky)
	}
}
