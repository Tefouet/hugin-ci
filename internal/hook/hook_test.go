package hook

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/internal/checks"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/notify"
	"github.com/Tefouet/hugin-ci/internal/quality"
	"github.com/Tefouet/hugin-ci/internal/record"
	"github.com/Tefouet/hugin-ci/internal/testutil"
)

// Obviously fake key, taken from the fixtures of gitleaks' own tests.
// Split so that secret scanners do not flag this source file itself.
const fakeKey = "AKIA" + "Z3MSJV4WWNKWW5FG"

const zeros = "0000000000000000000000000000000000000000"

// i18n is global state: tests do not run in parallel, and every hook call
// re-initialises the language from the config, falling back to LC_ALL.
func TestMain(m *testing.M) {
	os.Setenv("LC_ALL", "en_US.UTF-8")
	i18n.Init("")
	os.Exit(m.Run())
}

type harness struct {
	env            Env
	stdout, stderr *bytes.Buffer
	rec            *notify.Recorder
	skip           string
}

func newHarness(t *testing.T, dir string) *harness {
	t.Helper()
	h := &harness{stdout: &bytes.Buffer{}, stderr: &bytes.Buffer{}, rec: &notify.Recorder{}}
	h.env = Env{
		Dir:       dir,
		DataDir:   filepath.Join(t.TempDir(), "data"),
		ConfigDir: t.TempDir(),
		Stdin:     strings.NewReader(""),
		Stdout:    h.stdout,
		Stderr:    h.stderr,
		Notifier:  h.rec,
		Getenv: func(k string) string {
			if k == "HUGIN_CI_SKIP" {
				return h.skip
			}
			return ""
		},
		Version: "test",
	}
	return h
}

// runs returns the recorded runs, newest first; none when DataDir is absent.
func runs(t *testing.T, dataDir string) []record.RunInfo {
	t.Helper()
	if _, err := os.Stat(dataDir); err != nil {
		return nil
	}
	s, err := record.Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	list, err := s.List(50)
	if err != nil {
		t.Fatal(err)
	}
	return list
}

// eventStatuses returns the "check:status" events of a run in order.
func eventStatuses(t *testing.T, dataDir, runID string) []string {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(dataDir, "history.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query(`SELECT check_id, status FROM events WHERE run_id=? ORDER BY rowid`, runID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var c, s string
		if err := rows.Scan(&c, &s); err != nil {
			t.Fatal(err)
		}
		out = append(out, c+":"+s)
	}
	return out
}

func wantOneRun(t *testing.T, dataDir string, code int) record.RunInfo {
	t.Helper()
	list := runs(t, dataDir)
	if len(list) != 1 || list[0].Code == nil || *list[0].Code != code {
		t.Fatalf("runs = %+v, want one with code %d", list, code)
	}
	return list[0]
}

func stage(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	testutil.Write(t, dir, files)
	testutil.Git(t, dir, "add", "-A")
}

func secretRepo(t *testing.T, cfg string) string {
	t.Helper()
	dir := testutil.NewRepo(t)
	files := map[string]string{"README.md": "hello\n"}
	if cfg != "" {
		files[".hugin-ci.yml"] = cfg
	}
	testutil.Commit(t, dir, files)
	stage(t, dir, map[string]string{"config.js": "const key = \"" + fakeKey + "\";\n"})
	return dir
}

func TestPreCommitBlocksSecret(t *testing.T) {
	for _, tc := range []struct{ lang, body string }{
		{"en", "Secret detected, commit blocked"},
		{"fr", "Secret détecté, commit bloqué"},
	} {
		t.Run(tc.lang, func(t *testing.T) {
			dir := secretRepo(t, "lang: "+tc.lang+"\n")
			h := newHarness(t, dir)
			if code := PreCommit(context.Background(), h.env); code != 1 {
				t.Fatalf("code = %d, want 1\nstdout:\n%s\nstderr:\n%s", code, h.stdout, h.stderr)
			}
			if len(h.rec.Calls) != 1 || h.rec.Calls[0][0] != "hugin-ci" || !strings.HasPrefix(h.rec.Calls[0][1], tc.body+" — Secrets (Gitleaks) — ") {
				t.Errorf("notifications = %q", h.rec.Calls)
			}
			if !strings.Contains(h.stdout.String(), "✗ Secrets (Gitleaks)") {
				t.Errorf("summary missing:\n%s", h.stdout)
			}
			if strings.Contains(h.stdout.String(), fakeKey) {
				t.Errorf("secret printed in clear:\n%s", h.stdout)
			}
			r := wantOneRun(t, h.env.DataDir, 1)
			if r.Kind != "pre-commit" || r.Source != "git" || r.Branch != "main" || r.Project != filepath.Base(dir) {
				t.Errorf("run = %+v", r)
			}
			got := eventStatuses(t, h.env.DataDir, r.ID)
			want := []string{"gitleaks:planned", "gitleaks:started", "gitleaks:failed"}
			if strings.Join(got, ",") != strings.Join(want, ",") {
				t.Errorf("events = %v, want %v", got, want)
			}
			log, err := os.ReadFile(filepath.Join(h.env.DataDir, "logs", r.ID+".log"))
			if err != nil || !strings.Contains(string(log), "aws-access-token") {
				t.Errorf("log = %q, %v", log, err)
			}
		})
	}
}

func TestPreCommitClean(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"README.md": "hello\n"})
	stage(t, dir, map[string]string{"main.js": "console.log(1);\n"})
	h := newHarness(t, dir)
	if code := PreCommit(context.Background(), h.env); code != 0 {
		t.Fatalf("code = %d\nstdout:\n%s\nstderr:\n%s", code, h.stdout, h.stderr)
	}
	if len(h.rec.Calls) != 0 {
		t.Errorf("notifications = %q, want none", h.rec.Calls)
	}
	if !strings.Contains(h.stdout.String(), "✓ Secrets (Gitleaks)") {
		t.Errorf("summary missing:\n%s", h.stdout)
	}
	wantOneRun(t, h.env.DataDir, 0)
}

func TestNotARepo(t *testing.T) {
	testutil.IsolateGit(t)
	h := newHarness(t, t.TempDir())
	if code := PreCommit(context.Background(), h.env); code != 0 || h.stdout.Len()+h.stderr.Len() != 0 {
		t.Errorf("PreCommit = %d, output %q %q", code, h.stdout, h.stderr)
	}
	h.env.Stdin = strings.NewReader("refs/heads/main abc refs/heads/main " + zeros + "\n")
	if code := PrePush(context.Background(), h.env); code != 0 || h.stdout.Len()+h.stderr.Len() != 0 {
		t.Errorf("PrePush = %d, output %q %q", code, h.stdout, h.stderr)
	}
	if code := Verify(context.Background(), h.env); code != 2 || h.stderr.Len() == 0 {
		t.Errorf("Verify = %d, stderr %q", code, h.stderr)
	}
}

func TestConfigError(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{".hugin-ci.yml": "notify: sometimes\n"})
	h := newHarness(t, dir)
	if code := PreCommit(context.Background(), h.env); code != 2 || !strings.Contains(h.stderr.String(), "sometimes") {
		t.Errorf("code = %d, stderr %q", code, h.stderr)
	}
}

// markerRepo is a repository whose only check is the go language check,
// replaced by a shell command that appends a line to a marker file outside
// the repository, with a quality gate that passes on its files. It returns
// the repo and the marker path.
func markerRepo(t *testing.T, extraCfg string) (string, string) {
	t.Helper()
	dir := testutil.NewRepo(t)
	marker := filepath.Join(t.TempDir(), "marker")
	cfg := "commands:\n  go: ['echo run>> \"" + marker + "\"']\n" + gateCfg + extraCfg
	testutil.Commit(t, dir, map[string]string{
		"go.mod":        "module example.com/m\n\ngo 1.26\n",
		".hugin-ci.yml": cfg,
	})
	return dir, marker
}

func markerCount(t *testing.T, marker string) int {
	t.Helper()
	data, err := os.ReadFile(marker)
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Count(string(data), "run")
}

func TestPrePushStdinCases(t *testing.T) {
	const sha = "1111111111111111111111111111111111111111"
	for _, tc := range []struct {
		name  string
		stdin string
		runs  int
	}{
		{"empty", "", 0},
		{"blank lines", "\n\r\n  \n", 0},
		{"only deletes", "(delete) " + zeros + " refs/heads/old " + sha + "\n(delete) " + zeros + " refs/heads/older " + sha + "\n", 0},
		{"new branch", "refs/heads/main " + sha + " refs/heads/main " + zeros + "\n", 1},
		{"two refs", "refs/heads/a " + sha + " refs/heads/a " + zeros + "\nrefs/heads/b " + sha + " refs/heads/b " + sha + "\n", 1},
		{"delete and update, CRLF, blanks", "\r\n(delete) " + zeros + " refs/heads/old " + sha + "\r\n\r\n  refs/heads/a   " + sha + "  refs/heads/a " + sha + "  \r\n", 1},
		{"malformed line", "garbage\n", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, marker := markerRepo(t, "")
			h := newHarness(t, dir)
			h.env.Stdin = strings.NewReader(tc.stdin)
			if code := PrePush(context.Background(), h.env); code != 0 {
				t.Fatalf("code = %d\nstdout:\n%s\nstderr:\n%s", code, h.stdout, h.stderr)
			}
			if got := markerCount(t, marker); got != tc.runs {
				t.Errorf("checks ran %d times, want %d\nstdout:\n%s", got, tc.runs, h.stdout)
			}
			if got := len(runs(t, h.env.DataDir)); got != tc.runs {
				t.Errorf("%d runs recorded, want %d", got, tc.runs)
			}
			if tc.runs == 0 && (h.stdout.Len() != 0 || len(h.rec.Calls) != 0) {
				t.Errorf("skipped push produced output %q or notifications %q", h.stdout, h.rec.Calls)
			}
		})
	}
}

func TestPrePushBareRepo(t *testing.T) {
	testutil.IsolateGit(t)
	dir := t.TempDir()
	testutil.Git(t, dir, "init", "-q", "--bare")
	h := newHarness(t, dir)
	h.env.Stdin = strings.NewReader("refs/heads/main 1111111111111111111111111111111111111111 refs/heads/main " + zeros + "\n")
	if code := PrePush(context.Background(), h.env); code != 0 || h.stdout.Len() != 0 {
		t.Errorf("code = %d, stdout %q", code, h.stdout)
	}
	if len(runs(t, h.env.DataDir)) != 0 {
		t.Error("bare push was recorded")
	}
}

func TestPrePushCache(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go not on PATH")
	}
	dir := testutil.NewRepo(t)
	marker := filepath.Join(t.TempDir(), "marker")
	// The test reads HUGIN_TEST_NONCE so that Go's own test cache cannot
	// replay a result: only hugin-ci's cache may prevent the second run.
	testutil.Commit(t, dir, map[string]string{
		"go.mod":        "module example.com/m\n\ngo 1.26\n",
		".hugin-ci.yml": "disable: [quality]\n", // phase 1 cache, without the gate
		"m_test.go": fmt.Sprintf(`package m

import (
	"os"
	"testing"
)

func TestMark(t *testing.T) {
	_ = os.Getenv("HUGIN_TEST_NONCE")
	f, err := os.OpenFile(%q, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString("run\n"); err != nil {
		t.Fatal(err)
	}
}
`, marker),
	})
	head := testutil.Git(t, dir, "rev-parse", "HEAD")
	h := newHarness(t, dir)
	push := func(nonce string) int {
		t.Setenv("HUGIN_TEST_NONCE", nonce)
		h.stdout.Reset()
		h.env.Stdin = strings.NewReader("refs/heads/main " + head + " refs/heads/main " + zeros + "\n")
		return PrePush(context.Background(), h.env)
	}

	if code := push("1"); code != 0 {
		t.Fatalf("first push = %d\nstdout:\n%s\nstderr:\n%s", code, h.stdout, h.stderr)
	}
	if got := markerCount(t, marker); got != 1 {
		t.Fatalf("first push ran the tests %d times\nstdout:\n%s", got, h.stdout)
	}
	if strings.Contains(h.stdout.String(), i18n.T("hook.cached")) {
		t.Errorf("first push reported cached:\n%s", h.stdout)
	}

	if code := push("2"); code != 0 {
		t.Fatalf("second push = %d\nstdout:\n%s\nstderr:\n%s", code, h.stdout, h.stderr)
	}
	if !strings.Contains(h.stdout.String(), i18n.T("hook.cached")) {
		t.Errorf("second push output lacks the cached text:\n%s", h.stdout)
	}
	if strings.Contains(h.stdout.String(), "$ go") {
		t.Errorf("second push ran checks:\n%s", h.stdout)
	}
	if got := markerCount(t, marker); got != 1 {
		t.Errorf("tests ran %d times in total, want 1", got)
	}
	want := [2]string{"hugin-ci", "Checks passed, push in progress"}
	if len(h.rec.Calls) != 2 || h.rec.Calls[0] != want || h.rec.Calls[1] != want {
		t.Errorf("notifications = %q", h.rec.Calls)
	}
	list := runs(t, h.env.DataDir)
	if len(list) != 2 {
		t.Fatalf("runs = %+v", list)
	}
	if got := eventStatuses(t, h.env.DataDir, list[0].ID); strings.Join(got, ",") != "go:cached" {
		t.Errorf("cached run events = %v", got)
	}

	// A change to a tracked file is a cache miss and triggers the warning.
	testutil.Write(t, dir, map[string]string{"go.mod": "module example.com/m\n\ngo 1.26\n\n"})
	h.stderr.Reset()
	if code := push("3"); code != 0 {
		t.Fatalf("third push = %d\nstdout:\n%s", code, h.stdout)
	}
	if got := markerCount(t, marker); got != 2 {
		t.Errorf("tests ran %d times in total, want 2", got)
	}
	if !strings.Contains(h.stderr.String(), i18n.T("hook.warn.dirty")) {
		t.Errorf("no uncommitted-changes warning, stderr %q", h.stderr)
	}
}

func TestPrePushCleanTreeNoDirtyWarning(t *testing.T) {
	dir, _ := markerRepo(t, "")
	testutil.Write(t, dir, map[string]string{"untracked.txt": "x\n"}) // untracked: no warning
	h := newHarness(t, dir)
	h.env.Stdin = strings.NewReader("refs/heads/main 1111111111111111111111111111111111111111 refs/heads/main " + zeros + "\n")
	if code := PrePush(context.Background(), h.env); code != 0 {
		t.Fatalf("code = %d", code)
	}
	if strings.Contains(h.stderr.String(), i18n.T("hook.warn.dirty")) {
		t.Errorf("unexpected warning: %q", h.stderr)
	}
}

func TestSkipEnv(t *testing.T) {
	dir := secretRepo(t, "")
	h := newHarness(t, dir)
	h.skip = "1"
	if code := PreCommit(context.Background(), h.env); code != 0 {
		t.Fatalf("code = %d\nstdout:\n%s", code, h.stdout)
	}
	if !strings.Contains(h.stdout.String(), i18n.T("hook.skipped")) {
		t.Errorf("stdout lacks the skipped line: %q", h.stdout)
	}
	if strings.Contains(h.stdout.String(), "Gitleaks") || len(h.rec.Calls) != 0 {
		t.Errorf("checks ran or notified: %q %q", h.stdout, h.rec.Calls)
	}
	r := wantOneRun(t, h.env.DataDir, 0)
	if got := eventStatuses(t, h.env.DataDir, r.ID); len(got) != 1 || !strings.HasSuffix(got[0], ":skipped") {
		t.Errorf("events = %v", got)
	}
	if !r.Skipped {
		t.Errorf("run not marked skipped: %+v", r)
	}
	if log, err := os.ReadFile(filepath.Join(h.env.DataDir, "logs", r.ID+".log")); err != nil || !strings.Contains(string(log), i18n.T("hook.skipped")) {
		t.Errorf("log lacks the skipped line: %q, %v", log, err)
	}

	// Any other value does not skip.
	h = newHarness(t, dir)
	h.skip = "0"
	if code := PreCommit(context.Background(), h.env); code != 1 {
		t.Errorf("HUGIN_CI_SKIP=0: code = %d, want 1", code)
	}
}

func TestHistoryUnavailable(t *testing.T) {
	dir := secretRepo(t, "")
	h := newHarness(t, dir)
	h.env.DataDir = filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(h.env.DataDir, []byte("not a dir"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := PreCommit(context.Background(), h.env); code != 1 {
		t.Fatalf("code = %d, want 1\nstdout:\n%s\nstderr:\n%s", code, h.stdout, h.stderr)
	}
	if !strings.Contains(h.stdout.String(), "── Secrets (Gitleaks)") {
		t.Errorf("check did not run:\n%s", h.stdout)
	}
	if n := strings.Count(h.stderr.String(), "\n"); n != 1 || !strings.Contains(h.stderr.String(), "history") {
		t.Errorf("stderr = %q, want one history warning", h.stderr)
	}
	if len(h.rec.Calls) != 1 {
		t.Errorf("notifications = %q", h.rec.Calls)
	}

	// Clean commit with the same broken history: exit code 0.
	testutil.Git(t, dir, "reset", "-q")
	os.Remove(filepath.Join(dir, "config.js"))
	stage(t, dir, map[string]string{"ok.js": "1\n"})
	h.stdout.Reset()
	h.stderr.Reset()
	if code := PreCommit(context.Background(), h.env); code != 0 {
		t.Errorf("clean code = %d\nstderr:\n%s", code, h.stderr)
	}
}

func TestNotifyNever(t *testing.T) {
	dir := secretRepo(t, "notify: never\n")
	h := newHarness(t, dir)
	if code := PreCommit(context.Background(), h.env); code != 1 {
		t.Fatalf("code = %d", code)
	}
	if len(h.rec.Calls) != 0 {
		t.Errorf("notifications = %q, want none", h.rec.Calls)
	}
}

func TestPushNotifyPolicy(t *testing.T) {
	const sha = "1111111111111111111111111111111111111111"
	for _, tc := range []struct {
		name, cfg string
		code      int
		want      []string
	}{
		{"always pass", "notify: always\ncommands:\n  go: ['exit 0']\n", 0, []string{"Checks passed, push in progress"}},
		{"always fail", "notify: always\ncommands:\n  go: ['exit 1']\n", 1, []string{"Checks failed, push blocked — Go — exit 1 failed: exit status 1"}},
		{"failures pass", "notify: failures\ncommands:\n  go: ['exit 0']\n", 0, nil},
		{"failures fail", "notify: failures\ncommands:\n  go: ['exit 1']\n", 1, []string{"Checks failed, push blocked — Go — exit 1 failed: exit status 1"}},
		{"never fail", "notify: never\ncommands:\n  go: ['exit 1']\n", 1, nil},
		{"fr fail", "lang: fr\ncommands:\n  go: ['exit 1']\n", 1, []string{"Contrôles en échec, push bloqué — Go — exit 1 a échoué : exit status 1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := testutil.NewRepo(t)
			testutil.Commit(t, dir, map[string]string{"go.mod": "module example.com/m\n", ".hugin-ci.yml": tc.cfg})
			h := newHarness(t, dir)
			h.env.Stdin = strings.NewReader("refs/heads/main " + sha + " refs/heads/main " + zeros + "\n")
			if code := PrePush(context.Background(), h.env); code != tc.code {
				t.Fatalf("code = %d, want %d\nstdout:\n%s", code, tc.code, h.stdout)
			}
			var got []string
			for _, c := range h.rec.Calls {
				if c[0] != "hugin-ci" {
					t.Errorf("title = %q", c[0])
				}
				got = append(got, c[1])
			}
			if strings.Join(got, "|") != strings.Join(tc.want, "|") {
				t.Errorf("notifications = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestStrictNotRun(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		strict bool
		code   int
	}{{true, 1}, {false, 0}} {
		t.Run(fmt.Sprint("strict=", tc.strict), func(t *testing.T) {
			dir := testutil.NewRepo(t)
			testutil.Commit(t, dir, map[string]string{
				"pyproject.toml": "[tool.pytest.ini_options]\n",
				".hugin-ci.yml":  fmt.Sprintf("strict: %v\n", tc.strict),
			})
			bin := t.TempDir()
			if err := os.Symlink(git, filepath.Join(bin, "git")); err != nil {
				if runtime.GOOS == "windows" {
					t.Skipf("symlink unavailable: %v", err)
				}
				t.Fatal(err)
			}
			t.Setenv("PATH", bin) // git only: pytest is missing
			h := newHarness(t, dir)
			h.env.Stdin = strings.NewReader("refs/heads/main 1111111111111111111111111111111111111111 refs/heads/main " + zeros + "\n")
			if code := PrePush(context.Background(), h.env); code != tc.code {
				t.Fatalf("code = %d, want %d\nstdout:\n%s\nstderr:\n%s", code, tc.code, h.stdout, h.stderr)
			}
			if !strings.Contains(h.stdout.String(), "– Python") {
				t.Errorf("summary lacks the not-run python line:\n%s", h.stdout)
			}
			r := wantOneRun(t, h.env.DataDir, tc.code)
			got := eventStatuses(t, h.env.DataDir, r.ID)
			if !slices.Contains(got, "python:not_run") {
				t.Errorf("events = %v", got)
			}
			if tc.strict {
				return
			}

			// A not-run check is not a pass: the same tree is not cached,
			// so installing pytest later takes effect on the next push.
			h.stdout.Reset()
			h.env.Stdin = strings.NewReader("refs/heads/main 1111111111111111111111111111111111111111 refs/heads/main " + zeros + "\n")
			if code := PrePush(context.Background(), h.env); code != 0 {
				t.Fatalf("second push = %d", code)
			}
			if strings.Contains(h.stdout.String(), i18n.T("hook.cached")) {
				t.Errorf("second push served from cache:\n%s", h.stdout)
			}
			list := runs(t, h.env.DataDir)
			if len(list) != 2 {
				t.Fatalf("runs = %+v", list)
			}
			got = eventStatuses(t, h.env.DataDir, list[0].ID)
			if !slices.Contains(got, "python:not_run") {
				t.Errorf("second push events = %v", got)
			}
		})
	}
}

func TestVerify(t *testing.T) {
	dir, marker := markerRepo(t, "")
	h := newHarness(t, dir)
	h.env.Stdin = nil // verify never reads stdin
	for i := 1; i <= 2; i++ {
		if code := Verify(context.Background(), h.env); code != 0 {
			t.Fatalf("verify #%d = %d\nstdout:\n%s\nstderr:\n%s", i, code, h.stdout, h.stderr)
		}
	}
	if got := markerCount(t, marker); got != 2 {
		t.Errorf("checks ran %d times, want 2 (verify reads no cache)", got)
	}
	if len(h.rec.Calls) != 0 {
		t.Errorf("verify notified: %q", h.rec.Calls)
	}
	list := runs(t, h.env.DataDir)
	if len(list) != 2 || list[0].Kind != "verify" || list[0].Source != "manual" {
		t.Errorf("runs = %+v", list)
	}

	// Verify marks the tree passed, gate included, so a push of the same
	// tree (HEAD, same base) is cached.
	h.stdout.Reset()
	if code := pushHEAD(t, h, dir); code != 0 {
		t.Fatalf("push = %d", code)
	}
	if got := markerCount(t, marker); got != 2 || !strings.Contains(h.stdout.String(), i18n.T("hook.cached")) {
		t.Errorf("push after verify: %d runs, stdout %q", got, h.stdout)
	}
}

func TestEmptyPlanNoChecksApply(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"README.md": "hi\n", ".hugin-ci.yml": "notify: always\ndisable: [quality]\n"})
	for _, run := range []struct {
		name string
		fn   func(context.Context, Env) int
	}{{"pre-push", PrePush}, {"verify", Verify}} {
		h := newHarness(t, dir)
		h.env.Stdin = strings.NewReader("refs/heads/main 1111111111111111111111111111111111111111 refs/heads/main " + zeros + "\n")
		if code := run.fn(context.Background(), h.env); code != 0 {
			t.Fatalf("%s: code = %d\n%s", run.name, code, h.stderr)
		}
		if !strings.Contains(h.stdout.String(), i18n.T("hook.noplan")) {
			t.Errorf("%s: stdout lacks the no-checks line: %q", run.name, h.stdout)
		}
		if len(h.rec.Calls) != 0 {
			t.Errorf("%s: notified %q", run.name, h.rec.Calls)
		}
		wantOneRun(t, h.env.DataDir, 0)
	}
}

func TestSkippedMapping(t *testing.T) {
	if got := recordStatus(checks.Skipped); got != record.StatusNotApplicable {
		t.Fatalf("recordStatus(Skipped) = %q", got)
	}
	if got := summaryMark(checks.Skipped); got != "–" {
		t.Fatalf("summaryMark(Skipped) = %q", got)
	}
	if allPassed(checks.Report{Results: []checks.Result{{Outcome: checks.Outcome{Status: checks.Skipped}}}}) {
		t.Fatal("Skipped must not count as a pass")
	}
}

// complexGo is a Go file whose only function has a cyclomatic complexity of
// 16, above the default threshold of 12.
func complexGo() string {
	var b strings.Builder
	b.WriteString("package m\n\nfunc Busy(x int) int {\n\tn := 0\n")
	for i := 0; i < 15; i++ {
		fmt.Fprintf(&b, "\tif x > %d {\n\t\tn++\n\t}\n", i)
	}
	b.WriteString("\treturn n\n}\n")
	return b.String()
}

// gateCfg keeps the gate free of external tools: no coverage report and no
// dead-code tool are needed, and Go complexity uses the built-in measurer.
const gateCfg = "quality:\n  coverage: 0\n  deadcode: false\n"

// pushHEAD runs the pre-push hook for main at dir's HEAD, as a push that
// creates the branch on the remote.
func pushHEAD(t *testing.T, h *harness, dir string) int {
	t.Helper()
	h.env.Stdin = strings.NewReader(pushLine("main", testutil.Git(t, dir, "rev-parse", "HEAD"), zeros))
	return PrePush(context.Background(), h.env)
}

// pushLine is one pre-push stdin line for refs/heads/<branch>.
func pushLine(branch, local, remote string) string {
	return "refs/heads/" + branch + " " + local + " refs/heads/" + branch + " " + remote + "\n"
}

func TestPrePushBlocksComplexity(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{
		"go.mod":        "module example.com/m\n\ngo 1.26\n",
		".hugin-ci.yml": "disable: [go]\n" + gateCfg,
		"m.go":          "package m\n\nfunc Simple() int { return 1 }\n",
	})
	base := testutil.Git(t, dir, "rev-parse", "HEAD")
	testutil.Git(t, dir, "update-ref", "refs/remotes/origin/main", base)
	testutil.Commit(t, dir, map[string]string{"busy.go": complexGo()})
	head := testutil.Git(t, dir, "rev-parse", "HEAD")

	h := newHarness(t, dir)
	h.env.Stdin = strings.NewReader(pushLine("main", head, zeros))
	if code := PrePush(context.Background(), h.env); code != 1 {
		t.Fatalf("code = %d, want 1\nstdout:\n%s\nstderr:\n%s", code, h.stdout, h.stderr)
	}
	if !strings.Contains(h.stdout.String(), "complexity") || !strings.Contains(h.stdout.String(), "busy.go") {
		t.Errorf("stdout lacks the complexity violation:\n%s", h.stdout)
	}
	if !strings.Contains(h.stdout.String(), base[:7]) {
		t.Errorf("gate not measured against origin/main %s:\n%s", base[:7], h.stdout)
	}
	if !strings.Contains(h.stdout.String(), "✗ "+i18n.T("quality.title")) {
		t.Errorf("summary lacks the failed gate line:\n%s", h.stdout)
	}
	want := [2]string{"hugin-ci", "Checks failed, push blocked — Quality gate — 1 degradation"}
	if len(h.rec.Calls) != 1 || h.rec.Calls[0] != want {
		t.Errorf("notifications = %q", h.rec.Calls)
	}
	r := wantOneRun(t, h.env.DataDir, 1)
	got := eventStatuses(t, h.env.DataDir, r.ID)
	if len(got) == 0 || got[len(got)-1] != "quality:failed" {
		t.Errorf("events = %v", got)
	}
}

func TestPrePushOtherBranchStrict(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{".hugin-ci.yml": "strict: true\n", "busy.go": complexGo()})
	other := testutil.Git(t, dir, "rev-parse", "HEAD")
	testutil.Git(t, dir, "branch", "other")
	testutil.Commit(t, dir, map[string]string{"README.md": "hi\n"})

	h := newHarness(t, dir)
	h.env.Stdin = strings.NewReader(pushLine("other", other, zeros))
	if code := PrePush(context.Background(), h.env); code != 0 {
		t.Fatalf("code = %d, want 0\nstdout:\n%s\nstderr:\n%s", code, h.stdout, h.stderr)
	}
	if want := i18n.T("quality.skipped.ref", "refs/heads/other"); !strings.Contains(h.stdout.String(), want) {
		t.Errorf("stdout lacks %q:\n%s", want, h.stdout)
	}
	r := wantOneRun(t, h.env.DataDir, 0)
	if got := eventStatuses(t, h.env.DataDir, r.ID); len(got) == 0 || got[len(got)-1] != "quality:not_applicable" {
		t.Errorf("events = %v", got)
	}
}

func TestPrePushCacheKeyIncludesBase(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{".hugin-ci.yml": gateCfg, "m.go": "package m\n\nfunc A() int { return 1 }\n"})
	first := testutil.Git(t, dir, "rev-parse", "HEAD")
	testutil.Commit(t, dir, map[string]string{"n.go": "package m\n\nfunc B() int { return 2 }\n"})
	head := testutil.Git(t, dir, "rev-parse", "HEAD")

	h := newHarness(t, dir)
	push := func(remote string) bool {
		t.Helper()
		h.stdout.Reset()
		h.env.Stdin = strings.NewReader(pushLine("main", head, remote))
		if code := PrePush(context.Background(), h.env); code != 0 {
			t.Fatalf("push (remote %s) = %d\nstdout:\n%s\nstderr:\n%s", remote, code, h.stdout, h.stderr)
		}
		return strings.Contains(h.stdout.String(), i18n.T("hook.cached"))
	}
	if push(zeros) {
		t.Fatalf("first push cached:\n%s", h.stdout)
	}
	if push(first) {
		t.Errorf("same tree with another base was a cache hit:\n%s", h.stdout)
	}
	if !push(first) {
		t.Errorf("same tree and base was not a cache hit:\n%s", h.stdout)
	}
}

// degradedRepo has one passing language check and a committed function
// above the complexity threshold, with no base to compare with.
// repoWithOrigin is an empty repository whose first commit is also
// origin/main, so the gate has a base, as in a clone: a push that creates a
// branch with nothing to compare with skips the gate.
func repoWithOrigin(t *testing.T) string {
	t.Helper()
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"README.md": "base\n"})
	testutil.Git(t, dir, "update-ref", "refs/remotes/origin/main", "HEAD")
	return dir
}

func degradedRepo(t *testing.T, extraCfg string) string {
	t.Helper()
	dir := repoWithOrigin(t)
	testutil.Commit(t, dir, degradedFiles(extraCfg))
	return dir
}

// degradedFiles is a Go module whose only function is over the complexity
// threshold, with the gate on and the go check a no-op.
func degradedFiles(extraCfg string) map[string]string {
	return map[string]string{
		"go.mod":        "module example.com/m\n\ngo 1.26\n",
		".hugin-ci.yml": "commands:\n  go: ['exit 0']\n" + gateCfg + extraCfg,
		"busy.go":       complexGo(),
	}
}

func TestVerifyRunsGate(t *testing.T) {
	h := newHarness(t, degradedRepo(t, ""))
	h.env.Stdin = nil
	if code := Verify(context.Background(), h.env); code != 1 {
		t.Fatalf("code = %d, want 1\nstdout:\n%s\nstderr:\n%s", code, h.stdout, h.stderr)
	}
	if !strings.Contains(h.stdout.String(), "complexity") {
		t.Errorf("stdout lacks the complexity violation:\n%s", h.stdout)
	}
}

func TestQualityDisabled(t *testing.T) {
	h := newHarness(t, degradedRepo(t, "disable: [quality]\n"))
	h.env.Stdin = nil
	if code := Verify(context.Background(), h.env); code != 0 {
		t.Fatalf("code = %d, want 0\nstdout:\n%s\nstderr:\n%s", code, h.stdout, h.stderr)
	}
	if strings.Contains(h.stdout.String(), i18n.T("quality.title")) {
		t.Errorf("gate ran although disabled:\n%s", h.stdout)
	}
}

func TestGateTargetError(t *testing.T) {
	// An unborn HEAD cannot be resolved: the gate is not run, with the
	// error as the reason, and does not block without strict.
	dir := testutil.NewRepo(t)
	testutil.Write(t, dir, map[string]string{".hugin-ci.yml": gateCfg})
	h := newHarness(t, dir)
	h.env.Stdin = nil
	if code := Verify(context.Background(), h.env); code != 0 {
		t.Fatalf("code = %d, want 0\nstdout:\n%s\nstderr:\n%s", code, h.stdout, h.stderr)
	}
	if !strings.Contains(h.stdout.String(), "– "+i18n.T("quality.title")) {
		t.Errorf("summary lacks the not-run gate line:\n%s", h.stdout)
	}
	r := wantOneRun(t, h.env.DataDir, 0)
	if got := eventStatuses(t, h.env.DataDir, r.ID); len(got) == 0 || got[len(got)-1] != "quality:not_run" {
		t.Errorf("events = %v", got)
	}
}

func TestPrePushGateReadsGoCoverage(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go not on PATH")
	}
	// The go check writes its profile into the run workspace; the gate must
	// read it there and find Uncovered's new lines not covered.
	dir := repoWithOrigin(t)
	testutil.Commit(t, dir, map[string]string{
		"go.mod":        "module example.com/m\n\ngo 1.26\n",
		".hugin-ci.yml": "quality:\n  coverage: 80\n  deadcode: false\n",
		"m.go": `package m

func Covered() int { return 1 }

func Uncovered(x int) int {
	y := x * 2
	y += 3
	y -= 1
	return y
}
`,
		"m_test.go": `package m

import "testing"

func TestCovered(t *testing.T) {
	if Covered() != 1 {
		t.Fatal("bad")
	}
}
`,
	})
	head := testutil.Git(t, dir, "rev-parse", "HEAD")
	h := newHarness(t, dir)
	h.env.Stdin = strings.NewReader(pushLine("main", head, zeros))
	if code := PrePush(context.Background(), h.env); code != 1 {
		t.Fatalf("code = %d, want 1\nstdout:\n%s\nstderr:\n%s", code, h.stdout, h.stderr)
	}
	out := h.stdout.String()
	if !strings.Contains(out, "✓ Go") || !strings.Contains(out, "✗ "+i18n.T("quality.title")) {
		t.Errorf("summary: want go passed, gate failed:\n%s", out)
	}
	if !strings.Contains(out, "coverage of changed lines") {
		t.Errorf("stdout lacks the coverage violation:\n%s", out)
	}
}

// hangingGateRepo has a dead-code tool on PATH that hangs and a 1s timeout:
// the gate can only end by timing out.
func hangingGateRepo(t *testing.T) string {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	// A dead-code tool that hangs: the gate must stop at cfg.Timeout and
	// fail (fail closed), not block the push.
	bin := t.TempDir()
	if err := os.Symlink(git, filepath.Join(bin, "git")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "deadcode"), []byte("#!/bin/sh\nsleep 30\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{
		"go.mod":        "module example.com/m\n\ngo 1.26\n",
		".hugin-ci.yml": "timeout: 1s\ndisable: [go]\nquality:\n  coverage: 0\n  deadcode: true\n",
		"m.go":          "package m\n\nfunc A() int { return 1 }\n",
		// A main package: deadcode applies, so the gate runs it.
		"cmd/app/main.go": "package main\n\nfunc main() {}\n",
	})
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return dir
}

func TestGateTimeout(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script tool")
	}
	dir := hangingGateRepo(t)
	h := newHarness(t, dir)
	h.env.Stdin = nil
	start := time.Now()
	code := Verify(context.Background(), h.env)
	if elapsed := time.Since(start); elapsed > 15*time.Second {
		t.Errorf("verify took %s, the gate timeout did not apply", elapsed)
	}
	if code != 1 {
		t.Fatalf("code = %d, want 1\nstdout:\n%s\nstderr:\n%s", code, h.stdout, h.stderr)
	}
	if want := i18n.T("hook.quality.timeout", "1s"); !strings.Contains(h.stdout.String(), want) {
		t.Errorf("stdout lacks %q:\n%s", want, h.stdout)
	}
}

// readAccepted loads dir's .hugin-ci/accepted.json, failing the test on error.
func readAccepted(t *testing.T, dir string) quality.Accepted {
	t.Helper()
	a, err := quality.LoadAccepted(dir)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func acceptedFile(dir string) string {
	return filepath.Join(dir, filepath.FromSlash(quality.AcceptedPath))
}

func TestAcceptWritesAndUnblocks(t *testing.T) {
	dir := degradedRepo(t, "")
	h := newHarness(t, dir)
	h.env.Stdin = nil
	if code := Accept(context.Background(), h.env); code != 0 {
		t.Fatalf("accept = %d, want 0\nstdout:\n%s\nstderr:\n%s", code, h.stdout, h.stderr)
	}
	a := readAccepted(t, dir)
	if len(a.Entries) != 1 || a.Entries[0].Rule != "complexity" || a.Entries[0].Key != "busy.go#Busy" {
		t.Fatalf("entries = %+v", a.Entries)
	}
	out := h.stdout.String()
	if !strings.Contains(out, i18n.T("accept.recorded", "complexity", "busy.go#Busy", "16")) {
		t.Errorf("stdout lacks the recorded entry:\n%s", out)
	}
	if !strings.Contains(out, i18n.T("accept.commit", quality.AcceptedPath)) {
		t.Errorf("stdout lacks the commit reminder:\n%s", out)
	}
	if status := testutil.Git(t, dir, "status", "--porcelain"); !strings.Contains(status, "?? .hugin-ci/") {
		t.Errorf("accept must not stage or commit: status %q", status)
	}
	if len(h.rec.Calls) != 0 {
		t.Errorf("accept notified: %q", h.rec.Calls)
	}
	if list := runs(t, h.env.DataDir); len(list) != 1 || list[0].Kind != "accept" || list[0].Source != "manual" {
		t.Errorf("runs = %+v", list)
	}

	// Accept marks nothing and the pass key covers accepted.json: a push
	// runs the gate against the new exceptions, and they waive the function.
	testutil.Git(t, dir, "add", quality.AcceptedPath)
	h.stdout.Reset()
	h.env.Stdin = strings.NewReader(pushLine("main", testutil.Git(t, dir, "rev-parse", "HEAD"), zeros))
	if code := PrePush(context.Background(), h.env); code != 0 {
		t.Fatalf("push after accept = %d, want 0\nstdout:\n%s\nstderr:\n%s", code, h.stdout, h.stderr)
	}
	if out := h.stdout.String(); strings.Contains(out, i18n.T("hook.cached")) || !strings.Contains(out, i18n.T("quality.waived", "busy.go:3 Busy", "16", "16")) {
		t.Errorf("push after accept: want the gate run with the function waived:\n%s", out)
	}
	h.stdout.Reset()
	h.env.Stdin = nil
	if code := Verify(context.Background(), h.env); code != 0 {
		t.Fatalf("verify after accept = %d, want 0\nstdout:\n%s\nstderr:\n%s", code, h.stdout, h.stderr)
	}
}

func TestAcceptCoverageSurvivesCommit(t *testing.T) {
	dir := testutil.NewRepo(t)
	lcov := "SF:app.txt\nDA:1,1\nDA:2,0\nDA:3,0\nend_of_record\n"
	testutil.Commit(t, dir, map[string]string{
		".hugin-ci.yml": "quality:\n  coverage: 80\n  deadcode: false\n  coverage_reports: [lcov.info]\n",
		"app.txt":       "one\ntwo\nthree\n",
		"lcov.info":     lcov,
	})
	fresh := func() {
		t.Helper()
		future := time.Now().Add(time.Hour)
		if err := os.Chtimes(filepath.Join(dir, "lcov.info"), future, future); err != nil {
			t.Fatal(err)
		}
	}
	fresh()
	h := newHarness(t, dir)
	h.env.Stdin = nil
	if code := Accept(context.Background(), h.env); code != 0 {
		t.Fatalf("accept = %d, want 0\nstdout:\n%s\nstderr:\n%s", code, h.stdout, h.stderr)
	}
	if a := readAccepted(t, dir); len(a.Entries) != 1 || a.Entries[0].Rule != "coverage" {
		t.Fatalf("entries = %+v", a.Entries)
	}
	testutil.Git(t, dir, "add", "-A")
	testutil.Git(t, dir, "commit", "-q", "-m", "accept")
	fresh()
	h.stdout.Reset()
	if code := Verify(context.Background(), h.env); code != 0 {
		t.Fatalf("verify after commit = %d, want 0\nstdout:\n%s\nstderr:\n%s", code, h.stdout, h.stderr)
	}
	// 1 of 3 lines covered: measured 33.3 %, accepted 33.33… %.
	if want := strings.TrimSuffix(i18n.T("quality.waived", "coverage", "33.3", "33.33"), ")"); !strings.Contains(h.stdout.String(), want) {
		t.Errorf("verify: the coverage degradation was not measured and waived (want %q):\n%s", want, h.stdout)
	}
}

func TestAcceptRefusesWhenChecksFail(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{
		"go.mod":        "module example.com/m\n\ngo 1.26\n",
		".hugin-ci.yml": "commands:\n  go: ['exit 1']\n" + gateCfg,
		"busy.go":       complexGo(),
	})
	h := newHarness(t, dir)
	h.env.Stdin = nil
	if code := Accept(context.Background(), h.env); code != 1 {
		t.Fatalf("accept = %d, want 1\nstdout:\n%s\nstderr:\n%s", code, h.stdout, h.stderr)
	}
	if _, err := os.Stat(acceptedFile(dir)); !os.IsNotExist(err) {
		t.Errorf("accepted.json written although a check failed (stat err %v)", err)
	}
	if !strings.Contains(h.stderr.String(), i18n.T("accept.refused.checks")) {
		t.Errorf("stderr lacks the refusal:\n%s", h.stderr)
	}
}

func TestAcceptRefusesOnGateError(t *testing.T) {
	// A malformed exceptions file makes Evaluate fail: that is not a
	// degradation to accept, and the file must be left as it is.
	dir := degradedRepo(t, "")
	testutil.Write(t, dir, map[string]string{quality.AcceptedPath: "{not json"})
	h := newHarness(t, dir)
	h.env.Stdin = nil
	if code := Accept(context.Background(), h.env); code != 1 {
		t.Fatalf("accept = %d, want 1\nstdout:\n%s\nstderr:\n%s", code, h.stdout, h.stderr)
	}
	if b, err := os.ReadFile(acceptedFile(dir)); err != nil || string(b) != "{not json" {
		t.Errorf("accepted.json changed: %q, %v", b, err)
	}
	if !strings.Contains(h.stderr.String(), i18n.T("accept.refused.gate")) {
		t.Errorf("stderr lacks the refusal:\n%s", h.stderr)
	}
}

func TestAcceptQualityDisabled(t *testing.T) {
	dir := degradedRepo(t, "disable: [quality]\n")
	h := newHarness(t, dir)
	h.env.Stdin = nil
	if code := Accept(context.Background(), h.env); code != 1 {
		t.Fatalf("accept = %d, want 1\nstdout:\n%s\nstderr:\n%s", code, h.stdout, h.stderr)
	}
	if _, err := os.Stat(acceptedFile(dir)); !os.IsNotExist(err) {
		t.Errorf("accepted.json written with the gate disabled (stat err %v)", err)
	}
	if !strings.Contains(h.stderr.String(), i18n.T("accept.disabled")) {
		t.Errorf("stderr lacks the reason:\n%s", h.stderr)
	}
}

func TestAcceptPrunes(t *testing.T) {
	dir := degradedRepo(t, "")
	old := quality.Accepted{Entries: []quality.Entry{{Rule: "complexity", Key: "gone.go#Gone", Value: 20}}}
	if err := old.Save(dir); err != nil {
		t.Fatal(err)
	}
	testutil.Git(t, dir, "add", "-A")
	testutil.Git(t, dir, "commit", "-q", "-m", "old exception")
	h := newHarness(t, dir)
	h.env.Stdin = nil
	if code := Accept(context.Background(), h.env); code != 0 {
		t.Fatalf("accept = %d, want 0\nstdout:\n%s\nstderr:\n%s", code, h.stdout, h.stderr)
	}
	a := readAccepted(t, dir)
	if len(a.Entries) != 1 || a.Entries[0].Key != "busy.go#Busy" {
		t.Fatalf("entries = %+v", a.Entries)
	}
	if want := i18n.T("accept.pruned", "complexity", "gone.go#Gone", "20"); !strings.Contains(h.stdout.String(), want) {
		t.Errorf("stdout lacks %q:\n%s", want, h.stdout)
	}
}

func TestAcceptNothingToAccept(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{".hugin-ci.yml": gateCfg, "m.go": "package m\n\nfunc A() int { return 1 }\n"})
	h := newHarness(t, dir)
	h.env.Stdin = nil
	if code := Accept(context.Background(), h.env); code != 0 {
		t.Fatalf("accept = %d, want 0\nstdout:\n%s\nstderr:\n%s", code, h.stdout, h.stderr)
	}
	if _, err := os.Stat(acceptedFile(dir)); !os.IsNotExist(err) {
		t.Errorf("accepted.json created with nothing to accept (stat err %v)", err)
	}
	if !strings.Contains(h.stdout.String(), i18n.T("accept.none")) {
		t.Errorf("stdout lacks %q:\n%s", i18n.T("accept.none"), h.stdout)
	}
}

func TestAcceptRefusesOnGateTimeout(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script tool")
	}
	dir := hangingGateRepo(t)
	h := newHarness(t, dir)
	h.env.Stdin = nil
	if code := Accept(context.Background(), h.env); code != 1 {
		t.Fatalf("accept = %d, want 1\nstdout:\n%s\nstderr:\n%s", code, h.stdout, h.stderr)
	}
	if _, err := os.Stat(acceptedFile(dir)); !os.IsNotExist(err) {
		t.Errorf("accepted.json written after a gate timeout (stat err %v)", err)
	}
	if !strings.Contains(h.stderr.String(), i18n.T("accept.refused.gate")) {
		t.Errorf("stderr lacks the refusal:\n%s", h.stderr)
	}
}

func TestAcceptKeepsUnmeasuredEntries(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	// PATH holds git only: the deadcode tool is missing on this machine, so
	// the dead-code exception a teammate accepted must survive this accept,
	// while the complexity rule, measured, still prunes its stale entry.
	bin := t.TempDir()
	if err := os.Symlink(git, filepath.Join(bin, "git")); err != nil {
		t.Fatal(err)
	}
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{
		"go.mod":        "module example.com/m\n\ngo 1.26\n",
		".hugin-ci.yml": "disable: [go]\nquality:\n  coverage: 0\n  deadcode: true\n",
		"busy.go":       complexGo(),
		// A main package: deadcode applies, and is missing here.
		"cmd/app/main.go": "package main\n\nfunc main() {}\n",
	})
	old := quality.Accepted{Entries: []quality.Entry{
		{Rule: "complexity", Key: "gone.go#Gone", Value: 20},
		{Rule: "deadcode", Key: "busy.go#helper", Value: 1},
	}}
	if err := old.Save(dir); err != nil {
		t.Fatal(err)
	}
	testutil.Git(t, dir, "add", "-A")
	testutil.Git(t, dir, "commit", "-q", "-m", "exceptions")
	t.Setenv("PATH", bin)

	h := newHarness(t, dir)
	h.env.Stdin = nil
	if code := Accept(context.Background(), h.env); code != 0 {
		t.Fatalf("accept = %d, want 0\nstdout:\n%s\nstderr:\n%s", code, h.stdout, h.stderr)
	}
	want := []quality.Entry{
		{Rule: "complexity", Key: "busy.go#Busy", Value: 16},
		{Rule: "deadcode", Key: "busy.go#helper", Value: 1},
	}
	if got := readAccepted(t, dir).Entries; !slices.Equal(got, want) {
		t.Fatalf("entries = %+v, want %+v", got, want)
	}
	out := h.stdout.String()
	for _, line := range []string{
		i18n.T("accept.notrun", i18n.T("quality.notrun.deadcode.tool", "deadcode")),
		i18n.T("accept.kept", "deadcode", "busy.go#helper", "1"),
		i18n.T("accept.recorded", "complexity", "busy.go#Busy", "16"),
		i18n.T("accept.pruned", "complexity", "gone.go#Gone", "20"),
	} {
		if !strings.Contains(out, line) {
			t.Errorf("stdout lacks %q:\n%s", line, out)
		}
	}
	for _, bad := range []string{
		i18n.T("accept.pruned", "deadcode", "busy.go#helper", "1"),
		i18n.T("accept.recorded", "deadcode", "busy.go#helper", "1"),
	} {
		if strings.Contains(out, bad) {
			t.Errorf("stdout has %q:\n%s", bad, out)
		}
	}
}

// numbered returns lines from..to, one number per line.
func numbered(from, to int) string {
	var b strings.Builder
	for i := from; i <= to; i++ {
		fmt.Fprintf(&b, "%d\n", i)
	}
	return b.String()
}

func TestAcceptOnPushedBranchUnblocksPrePush(t *testing.T) {
	// feat is already on the remote (f1, fully covered); f2 adds two
	// uncovered lines. Pre-push measures from the remote sha (0 % of 2
	// lines); accept and verify must use the same base, or accept finds
	// nothing to accept (10 of 12 lines since the merge-base, 83 %) and the
	// push stays blocked.
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{
		".hugin-ci.yml": "quality:\n  coverage: 80\n  deadcode: false\n  coverage_reports: [lcov.info]\n",
		".gitignore":    "lcov.info\n",
		"app.txt":       numbered(1, 10),
	})
	remote := t.TempDir()
	testutil.Git(t, remote, "init", "-q", "--bare")
	testutil.Git(t, dir, "remote", "add", "origin", remote)
	testutil.Git(t, dir, "push", "-q", "origin", "main")
	testutil.Git(t, dir, "remote", "set-head", "origin", "main")
	testutil.Git(t, dir, "checkout", "-q", "-b", "feat")
	testutil.Commit(t, dir, map[string]string{"app.txt": numbered(1, 20)})
	f1 := testutil.Git(t, dir, "rev-parse", "HEAD")
	testutil.Git(t, dir, "push", "-q", "-u", "origin", "feat")
	testutil.Commit(t, dir, map[string]string{"app.txt": numbered(1, 22)})

	var lcov strings.Builder
	lcov.WriteString("SF:app.txt\n")
	for l := 1; l <= 22; l++ {
		hit := 1
		if l > 20 {
			hit = 0
		}
		fmt.Fprintf(&lcov, "DA:%d,%d\n", l, hit)
	}
	lcov.WriteString("end_of_record\n")
	testutil.Write(t, dir, map[string]string{"lcov.info": lcov.String()})
	fresh := func() {
		t.Helper()
		future := time.Now().Add(time.Hour)
		if err := os.Chtimes(filepath.Join(dir, "lcov.info"), future, future); err != nil {
			t.Fatal(err)
		}
	}

	h := newHarness(t, dir)
	h.env.Stdin = nil
	fresh()
	if code := Verify(context.Background(), h.env); code != 1 {
		t.Fatalf("verify = %d, want 1 like the push\nstdout:\n%s\nstderr:\n%s", code, h.stdout, h.stderr)
	}
	if !strings.Contains(h.stdout.String(), f1[:7]) {
		t.Errorf("verify not measured against the pushed feat %s:\n%s", f1[:7], h.stdout)
	}
	h.stdout.Reset()
	fresh()
	if code := Accept(context.Background(), h.env); code != 0 {
		t.Fatalf("accept = %d, want 0\nstdout:\n%s\nstderr:\n%s", code, h.stdout, h.stderr)
	}
	if a := readAccepted(t, dir); len(a.Entries) != 1 || a.Entries[0].Rule != "coverage" || a.Entries[0].Value != 0 {
		t.Fatalf("entries = %+v\nstdout:\n%s", a.Entries, h.stdout)
	}
	testutil.Git(t, dir, "add", quality.AcceptedPath)
	testutil.Git(t, dir, "commit", "-q", "-m", "accept coverage")
	head := testutil.Git(t, dir, "rev-parse", "HEAD")

	h.stdout.Reset()
	fresh()
	h.env.Stdin = strings.NewReader(pushLine("feat", head, testutil.Git(t, remote, "rev-parse", "refs/heads/feat")))
	if code := PrePush(context.Background(), h.env); code != 0 {
		t.Fatalf("push after accept = %d, want 0\nstdout:\n%s\nstderr:\n%s", code, h.stdout, h.stderr)
	}
	if want := strings.TrimSuffix(i18n.T("quality.waived", "coverage", "0", "0"), ")"); !strings.Contains(h.stdout.String(), want) {
		t.Errorf("push: the coverage degradation was not measured and waived (want %q):\n%s", want, h.stdout)
	}
}

func TestVerifySourceAppAndIDFile(t *testing.T) {
	h := newHarness(t, testutil.NewRepo(t))
	h.skip = "1"
	h.env.Source = "app"
	h.env.IDFile = filepath.Join(t.TempDir(), "run-id")
	// The launcher may already have created its handoff file.
	if err := os.WriteFile(h.env.IDFile, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := Verify(context.Background(), h.env); code != 0 {
		t.Fatalf("verify exited %d: %s", code, h.stderr)
	}
	r := wantOneRun(t, h.env.DataDir, 0)
	if r.Source != "app" || r.Kind != "verify" {
		t.Fatalf("recorded source %q, kind %q", r.Source, r.Kind)
	}
	if got, err := os.ReadFile(h.env.IDFile); err != nil || string(got) != r.ID+"\n" {
		t.Fatalf("ID file = %q, %v; want %q", got, err, r.ID+"\n")
	}
	info, err := os.Stat(h.env.IDFile)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("ID file permissions = %o", info.Mode().Perm())
	}
}

func TestPrePushFirstPushSkipsGate(t *testing.T) {
	// First push to an empty remote: no remote sha, no origin ref. The whole
	// project is not "what the push changes": the gate is skipped, even in
	// strict mode, and the push goes through.
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, degradedFiles("strict: true\n"))
	h := newHarness(t, dir)
	if code := pushHEAD(t, h, dir); code != 0 {
		t.Fatalf("code = %d, want 0\nstdout:\n%s\nstderr:\n%s", code, h.stdout, h.stderr)
	}
	if !strings.Contains(h.stdout.String(), i18n.T("quality.skipped.nobase")) {
		t.Errorf("stdout lacks the reason:\n%s", h.stdout)
	}
}
