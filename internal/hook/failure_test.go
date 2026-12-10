package hook

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/Tefouet/hugin-ci/internal/failsum"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/testutil"
)

// failingNodeRepo is a repository whose node check fails with the given
// shell command; the quality gate is off so only that check runs.
func failingNodeRepo(t *testing.T, lang, nodeCmd string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fake checks use a POSIX shell")
	}
	dir := testutil.NewRepo(t)
	cfg := "lang: " + lang + "\ndisable: [quality]\ncommands:\n  node: ['" + nodeCmd + "']\n"
	testutil.Commit(t, dir, map[string]string{"package.json": "{}\n", ".hugin-ci.yml": cfg})
	return dir
}

// afterHeader returns the non-empty lines that follow the header line.
func afterHeader(out, header string) []string {
	_, rest, ok := strings.Cut(out, header)
	if !ok {
		return nil
	}
	var lines []string
	for _, l := range strings.Split(rest, "\n") {
		if strings.TrimSpace(l) != "" {
			lines = append(lines, l)
		}
	}
	return lines
}

func TestVerifyPrintsFailureBlock(t *testing.T) {
	dir := failingNodeRepo(t, "fr", "echo × broken test; exit 1")
	h := newHarness(t, dir)
	if code := Verify(context.Background(), h.env); code != 1 {
		t.Fatalf("code = %d\n%s\n%s", code, h.stdout, h.stderr)
	}
	out := h.stdout.String()
	const head = "Pourquoi l’échec :"
	lines := afterHeader(out, head)
	if len(lines) == 0 || !strings.Contains(lines[0], "Node — × broken test") {
		t.Fatalf("no failure block:\n%s", out)
	}
	if !strings.HasSuffix(strings.TrimRight(out, "\n"), lines[len(lines)-1]) {
		t.Errorf("block is not at the end of the output:\n%s", out)
	}
}

func TestFailureBlockNotInRunLog(t *testing.T) {
	// The log is what the summary reads: the block must not feed it back.
	dir := failingNodeRepo(t, "fr", "echo × broken test; exit 1")
	h := newHarness(t, dir)
	if code := Verify(context.Background(), h.env); code != 1 {
		t.Fatalf("code = %d\n%s\n%s", code, h.stdout, h.stderr)
	}
	r := wantOneRun(t, h.env.DataDir, 1)
	log, err := os.ReadFile(filepath.Join(h.env.DataDir, "logs", r.ID+".log"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(log), "Pourquoi l’échec") {
		t.Errorf("failure block written to the run log:\n%s", log)
	}
}

func TestWriteFailureTitles(t *testing.T) {
	i18n.Init("en")
	sum := failsum.Summary{Units: []failsum.Unit{
		{Kind: "step", Job: "build", Name: "Test", Lines: []failsum.Line{{Text: "× broken"}}},
		{Kind: "step", Job: "e2e", Name: "Set up job"},
		{Kind: "run", Lines: []failsum.Line{{Text: "✗ act stopped"}}},
	}}
	var b bytes.Buffer
	writeFailure(&b, sum)
	got := afterHeader(b.String(), i18n.T("hook.failure.head"))
	want := []string{
		"  build · Test — × broken",
		"  e2e · Set up job — " + i18n.T("hook.failure.none"),
		"  ✗ act stopped",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("block =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if i18n.T("hook.failure.none") == "hook.failure.none" {
		t.Error("hook.failure.none has no message")
	}
	b.Reset()
	writeFailure(&b, failsum.Summary{Units: []failsum.Unit{{Kind: "run"}}})
	if b.Len() != 0 {
		t.Errorf("block for a unit with neither title nor line: %q", b.String())
	}
}

func TestVerifyPassedPrintsNoBlock(t *testing.T) {
	dir := failingNodeRepo(t, "fr", "echo ok")
	h := newHarness(t, dir)
	if code := Verify(context.Background(), h.env); code != 0 {
		t.Fatalf("code = %d\n%s\n%s", code, h.stdout, h.stderr)
	}
	if strings.Contains(h.stdout.String(), "Pourquoi l’échec") {
		t.Errorf("block on a passing run:\n%s", h.stdout)
	}
}

func TestFailureBlockMaxSixLines(t *testing.T) {
	dir := testutil.NewRepo(t)
	if runtime.GOOS == "windows" {
		t.Skip("fake checks use a POSIX shell")
	}
	cmd := "echo × a1; echo × a2; echo × a3; echo × a4; exit 1"
	cfg := "lang: fr\ndisable: [quality]\ncommands:\n  node: ['" + cmd + "']\n  go: ['" + cmd + "']\n  python: ['" + cmd + "']\n"
	testutil.Commit(t, dir, map[string]string{
		"package.json": "{}\n", "go.mod": "module ex/p\n", "pyproject.toml": "[tool.pytest.ini_options]\n",
		".hugin-ci.yml": cfg,
	})
	h := newHarness(t, dir)
	if code := Verify(context.Background(), h.env); code != 1 {
		t.Fatalf("code = %d\n%s\n%s", code, h.stdout, h.stderr)
	}
	lines := afterHeader(h.stdout.String(), "Pourquoi l’échec :")
	if len(lines) != 6 {
		t.Fatalf("block has %d lines, want 6:\n%s", len(lines), h.stdout)
	}
	// Units are in log order; the first unit's lines come first.
	first := strings.SplitN(strings.TrimSpace(lines[0]), " — ", 2)[0]
	if !strings.HasPrefix(strings.TrimSpace(lines[0]), first+" — × a1") || !strings.HasPrefix(strings.TrimSpace(lines[3]), first+" — ") {
		t.Errorf("block does not start with the first unit's lines:\n%s", strings.Join(lines, "\n"))
	}
}

func TestPushNotificationHasFirstLine(t *testing.T) {
	const sha = "1111111111111111111111111111111111111111"
	for _, tc := range []struct{ name, cmd, want string }{
		{"short", "echo × broken test; exit 1", "Checks failed, push blocked — Node — × broken test"},
		{"cut", "echo × " + strings.Repeat("é", 200) + "; exit 1", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := failingNodeRepo(t, "en", tc.cmd)
			h := newHarness(t, dir)
			h.env.Stdin = strings.NewReader(pushLine("main", sha, zeros))
			if code := PrePush(context.Background(), h.env); code != 1 {
				t.Fatalf("code = %d\n%s\n%s", code, h.stdout, h.stderr)
			}
			if len(h.rec.Calls) != 1 {
				t.Fatalf("notifications = %q", h.rec.Calls)
			}
			body := h.rec.Calls[0][1]
			if tc.want != "" && body != tc.want {
				t.Errorf("body = %q, want %q", body, tc.want)
			}
			if n := utf8.RuneCountInString(body); n > 120 || !utf8.ValidString(body) {
				t.Errorf("body has %d runes (valid=%v): %q", n, utf8.ValidString(body), body)
			}
			if tc.want == "" && utf8.RuneCountInString(body) != 120 {
				t.Errorf("body not cut to 120 runes: %q", body)
			}
		})
	}
}
