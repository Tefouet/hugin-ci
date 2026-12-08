package hook

import (
	"database/sql"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/record"
	"github.com/Tefouet/hugin-ci/internal/testutil"
)

func flakyHarness(t *testing.T) *harness {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fake go uses a shell script")
	}
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{
		"go.mod": "module ex/p\n", "p.go": "package p\n",
		".hugin-ci.yml": "disable: [quality]\nlang: en\n",
	})
	bin := t.TempDir()
	const script = `#!/bin/sh
case "$1" in
vet) exit 0 ;;
test)
  case " $* " in
    *" -json "*)
      printf '{"Action":"%s","Package":"ex/p","Test":"TestA"}\n' "$TEST_A_RESULT"
      printf '{"Action":"%s","Package":"ex/p"}\n' "$TEST_A_RESULT" ;;
    *) echo "$TEST_A_RESULT ex/p" ;;
  esac
  [ "$TEST_A_RESULT" = pass ] ;;
*) exit 2 ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return newHarness(t, dir)
}

func verifyFlaky(t *testing.T, h *harness, result string, wantCode int) string {
	t.Helper()
	t.Setenv("TEST_A_RESULT", result)
	h.stdout.Reset()
	if code := Verify(t.Context(), h.env); code != wantCode {
		t.Fatalf("verify = %d, want %d\n%s\n%s", code, wantCode, h.stdout, h.stderr)
	}
	return h.stdout.String()
}

func TestFlakyHintAfterFlip(t *testing.T) {
	h := flakyHarness(t)
	if out := verifyFlaky(t, h, "pass", 0); strings.Contains(out, "looks flaky") {
		t.Fatalf("unexpected hint on passing run:\n%s", out)
	}
	out := verifyFlaky(t, h, "fail", 1)
	hint := "test ex/p.TestA looks flaky: failed 1 time and passed 1 time"
	if pos := strings.Index(out, "✗ Go ("); pos < 0 || !strings.Contains(out[pos:], hint) {
		t.Errorf("missing hint after failed summary:\n%s", out)
	}
}

func TestFlakyHintNeverUnblocks(t *testing.T) {
	h := flakyHarness(t)
	verifyFlaky(t, h, "pass", 0)
	// A new tool version misses the push cache but keeps the same test key.
	h.env.Version = "next"
	h.env.Stdin = strings.NewReader(pushLine("main", testutil.Git(t, h.env.Dir, "rev-parse", "HEAD"), zeros))
	t.Setenv("TEST_A_RESULT", "fail")
	h.stdout.Reset()
	if code := PrePush(t.Context(), h.env); code != 1 || !strings.Contains(h.stdout.String(), "✗ Go (") || !strings.Contains(h.stdout.String(), "ex/p.TestA looks flaky") {
		t.Errorf("push = %d, want blocked with a failed summary and hint:\n%s", code, h.stdout)
	}
}

func TestFlakyNotOnDifferentCode(t *testing.T) {
	h := flakyHarness(t)
	verifyFlaky(t, h, "pass", 0)
	testutil.Write(t, h.env.Dir, map[string]string{"p.go": "package p\nconst N = 2\n"})
	if out := verifyFlaky(t, h, "fail", 1); strings.Contains(out, "looks flaky") {
		t.Errorf("unexpected hint after code changed:\n%s", out)
	}
}

func TestFlakyNoStore(t *testing.T) {
	h := flakyHarness(t)
	if err := os.WriteFile(h.env.DataDir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	verifyFlaky(t, h, "pass", 0)
	out := verifyFlaky(t, h, "fail", 1)
	if strings.Contains(out, "looks flaky") || !strings.Contains(out, "fail ex/p") || !strings.Contains(out, "✗ Go (") {
		t.Errorf("want plain failed check output with no hint:\n%s", out)
	}
}

func TestFlakyCacheHitRecordsNothing(t *testing.T) {
	h := flakyHarness(t)
	t.Setenv("TEST_A_RESULT", "pass")
	ref := pushLine("main", testutil.Git(t, h.env.Dir, "rev-parse", "HEAD"), zeros)
	for range 2 {
		h.env.Stdin = strings.NewReader(ref)
		h.stdout.Reset()
		if code := PrePush(t.Context(), h.env); code != 0 {
			t.Fatalf("push = %d\n%s", code, h.stdout)
		}
	}
	if !strings.Contains(h.stdout.String(), i18n.T("hook.cached")) {
		t.Fatalf("second push missed cache:\n%s", h.stdout)
	}
	db, err := sql.Open("sqlite", filepath.Join(h.env.DataDir, "history.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var passes int
	root := testutil.Git(t, h.env.Dir, "rev-parse", "--show-toplevel")
	err = db.QueryRow(`SELECT COALESCE(SUM(passes), 0) FROM test_stats
		WHERE project=? AND check_id='go' AND test_id='ex/p.TestA'`, record.ProjectID(root)).Scan(&passes)
	if err != nil || passes != 1 {
		t.Errorf("recorded passes = %d, want 1 (err %v)", passes, err)
	}
}
