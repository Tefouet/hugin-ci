package checks

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/testutil"
)

func TestCheckEnvDropsRepoSelection(t *testing.T) {
	in := []string{
		"PATH=/usr/bin", "GIT_DIR=/r/.git/worktrees/wt", "GIT_WORK_TREE=/r", "GIT_INDEX_FILE=/r/index",
		"GIT_PREFIX=sub/", "GIT_COMMON_DIR=/r/.git", "GIT_OBJECT_DIRECTORY=/o",
		"GIT_ALTERNATE_OBJECT_DIRECTORIES=/a", "GIT_NAMESPACE=ns",
		"GIT_AUTHOR_NAME=kept", "HOME=/h", "GIT_DIRX=kept", "EMPTY=",
	}
	got := checkEnv(in)
	want := []string{"PATH=/usr/bin", "GIT_AUTHOR_NAME=kept", "HOME=/h", "GIT_DIRX=kept", "EMPTY="}
	if !slices.Equal(got, want) {
		t.Fatalf("checkEnv = %q, want %q", got, want)
	}
	if runtime.GOOS == "windows" {
		if got := checkEnv([]string{"git_dir=x"}); len(got) != 0 {
			t.Fatalf("windows names are case-insensitive: %q", got)
		}
	}
}

func TestWindowsCmdLine(t *testing.T) {
	entry := `echo "a b" && "C:\Program Files\x.exe" --flag="q"`
	want := `cmd /S /C "echo "a b" && "C:\Program Files\x.exe" --flag="q""`
	if got := windowsCmdLine(entry); got != want {
		t.Fatalf("windowsCmdLine = %s, want %s", got, want)
	}
}

// TestCheckIgnoresHookGitDir reproduces a pre-push from a linked worktree:
// Git exports an absolute GIT_DIR=<main>/.git/worktrees/wt (and the index).
// A check that runs git init + commit in its own temp dir must not touch the
// worktree's branch or index.
func TestCheckIgnoresHookGitDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs sh")
	}
	main := testutil.NewRepo(t)
	testutil.Commit(t, main, map[string]string{"go.mod": "module x\n"})
	wt := filepath.Join(t.TempDir(), "wt")
	testutil.Git(t, main, "worktree", "add", "-q", "-b", "wt", wt)
	gitDir := testutil.Git(t, wt, "rev-parse", "--absolute-git-dir")
	index := filepath.Join(gitDir, "index")
	head := testutil.Git(t, wt, "rev-parse", "HEAD")
	indexBefore, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}

	inner := t.TempDir()
	c := newConfig()
	c.Commands["go"] = []string{`cd '` + inner + `' && git init -q && echo x > f && git add f && ` +
		`git -c user.name=t -c user.email=t@example.com -c commit.gpgsign=false commit -q -m inner`}
	t.Setenv("GIT_DIR", gitDir)
	t.Setenv("GIT_INDEX_FILE", index)
	var buf syncBuf
	o := PrePush(gitx.Repo{Root: wt}, c)[0].Run(t.Context(), &buf)
	os.Unsetenv("GIT_DIR")
	os.Unsetenv("GIT_INDEX_FILE")
	if o.Status != Passed {
		t.Fatalf("outcome = %+v\n%s", o, buf.String())
	}

	if got := testutil.Git(t, wt, "rev-parse", "HEAD"); got != head {
		t.Fatalf("worktree HEAD moved: %s -> %s", head, got)
	}
	indexAfter, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(indexBefore, indexAfter) {
		t.Fatal("worktree index changed")
	}
	if got := testutil.Git(t, inner, "log", "--format=%s"); got != "inner" {
		t.Fatalf("inner repo log = %q, want the inner commit", got)
	}
}

func TestCleanEnvExported(t *testing.T) {
	got := CleanEnv([]string{"GIT_DIR=x", "PATH=/bin"})
	if !reflect.DeepEqual(got, []string{"PATH=/bin"}) {
		t.Fatalf("CleanEnv = %q", got)
	}
}
