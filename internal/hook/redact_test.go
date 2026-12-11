package hook

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/testutil"
)

const fakeToken = "ghp_" + "abcdefghijklmnop" // split: see fakeKey

// tokenRepo is a repository whose go check runs command, with the quality
// gate off.
func tokenRepo(t *testing.T, command string) string {
	t.Helper()
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{
		"go.mod":        "module example.com/m\n\ngo 1.26\n",
		".hugin-ci.yml": "disable: [quality]\ncommands:\n  go: ['" + command + "']\n",
	})
	return dir
}

// dataHolds reports whether any file under dir contains s.
func dataHolds(t *testing.T, dir, s string) bool {
	t.Helper()
	found := false
	filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if b, err := os.ReadFile(path); err == nil && bytes.Contains(b, []byte(s)) {
			found = true
		}
		return nil
	})
	return found
}

func runLog(t *testing.T, dataDir string) string {
	t.Helper()
	r := runs(t, dataDir)
	if len(r) == 0 {
		t.Fatal("no run recorded")
	}
	b, err := os.ReadFile(filepath.Join(dataDir, "logs", r[0].ID+".log"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestPrePushRedactsLog(t *testing.T) {
	cmd := `echo "$GITHUB_TOKEN"; exit 1`
	if runtime.GOOS == "windows" {
		cmd = `echo %GITHUB_TOKEN% & exit 1`
	}
	t.Setenv("GITHUB_TOKEN", fakeToken)
	h := newHarness(t, tokenRepo(t, cmd))
	if code := Verify(context.Background(), h.env); code != 1 {
		t.Fatalf("code = %d, stdout %s", code, h.stdout)
	}
	if strings.Contains(h.stdout.String(), fakeToken) || !strings.Contains(h.stdout.String(), "REDACTED(GITHUB_TOKEN)") {
		t.Errorf("stdout not redacted:\n%s", h.stdout)
	}
	if log := runLog(t, h.env.DataDir); !strings.Contains(log, "REDACTED(GITHUB_TOKEN)") {
		t.Errorf("log not redacted:\n%s", log)
	}
	if dataHolds(t, h.env.DataDir, fakeToken) {
		t.Error("the token is stored in the data directory")
	}
}

func TestRunCancelledRedacted(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell command")
	}
	t.Setenv("GITHUB_TOKEN", fakeToken)
	h := newHarness(t, tokenRepo(t, `printf %s "$GITHUB_TOKEN"; sleep 30`))
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	Verify(ctx, h.env)
	if strings.Contains(h.stdout.String(), fakeToken) || dataHolds(t, h.env.DataDir, fakeToken) {
		t.Errorf("token left after cancel:\n%s", h.stdout)
	}
	if !strings.Contains(runLog(t, h.env.DataDir), "REDACTED(GITHUB_TOKEN)") {
		t.Errorf("partial line lost:\n%s", runLog(t, h.env.DataDir))
	}
}

func TestNoRedactEnv(t *testing.T) {
	cmd := `echo "$GITHUB_TOKEN"`
	if runtime.GOOS == "windows" {
		cmd = `echo %GITHUB_TOKEN%`
	}
	t.Setenv("GITHUB_TOKEN", fakeToken)
	h := newHarness(t, tokenRepo(t, cmd))
	h.env.Getenv = func(k string) string {
		if k == "HUGIN_CI_NO_REDACT" {
			return "1"
		}
		return ""
	}
	Verify(context.Background(), h.env)
	log := runLog(t, h.env.DataDir)
	if !strings.HasPrefix(log, i18n.T("hook.redact.off")+"\n") || !strings.Contains(log, fakeToken) {
		t.Errorf("log:\n%s", log)
	}
}
