package gitx_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/testutil"
)

var ctx = context.Background()

func TestOpenNotRepo(t *testing.T) {
	testutil.IsolateGit(t)
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(t.TempDir()))
	_, err := gitx.Open(ctx, t.TempDir())
	if err != gitx.ErrNotRepo {
		t.Fatalf("err = %v, want ErrNotRepo", err)
	}
}

func TestOpenRepoAndBare(t *testing.T) {
	dir := testutil.NewRepo(t)
	r, err := gitx.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := filepath.EvalSymlinks(dir)
	got, _ := filepath.EvalSymlinks(r.Root)
	if got != want || r.IsBare(ctx) {
		t.Fatalf("root %q want %q bare=%v", got, want, r.IsBare(ctx))
	}
	bare := filepath.Join(t.TempDir(), "b.git")
	testutil.Git(t, dir, "init", "-q", "--bare", bare)
	br, err := gitx.Open(ctx, bare)
	if err != nil || !br.IsBare(ctx) {
		t.Fatalf("bare open: %v bare=%v", err, br.IsBare(ctx))
	}
}

func TestStagedFirstCommit(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Write(t, dir, map[string]string{"a.txt": "one\ntwo\nthree\n"})
	testutil.Git(t, dir, "add", "a.txt")
	r, _ := gitx.Open(ctx, dir)
	files, err := r.Staged(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Path != "a.txt" || string(files[0].Content) != "one\ntwo\nthree\n" ||
		!reflect.DeepEqual(files[0].AddedLines, []int{1, 2, 3}) {
		t.Fatalf("got %+v", files)
	}
}

func TestStagedModifiedLines(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"a.txt": "1\n2\n3\n4\n5\n"})
	testutil.Write(t, dir, map[string]string{"a.txt": "1\n2\n3\nFOUR\n5\n"})
	testutil.Git(t, dir, "add", "a.txt")
	r, _ := gitx.Open(ctx, dir)
	files, err := r.Staged(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || !reflect.DeepEqual(files[0].AddedLines, []int{4}) {
		t.Fatalf("got %+v", files)
	}
}

// A textconv driver must not change what is scanned: the raw content and
// the lines really added.
func TestStagedIgnoresTextconv(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Git(t, dir, "config", "diff.first.textconv", "head -n 1")
	testutil.Commit(t, dir, map[string]string{".gitattributes": "*.txt diff=first\n", "a.txt": "1\n2\n3\n4\n5\n"})
	testutil.Write(t, dir, map[string]string{"a.txt": "1\n2\n3\nFOUR\n5\n"})
	testutil.Git(t, dir, "add", "a.txt")
	r, _ := gitx.Open(ctx, dir)
	files, err := r.Staged(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || string(files[0].Content) != "1\n2\n3\nFOUR\n5\n" || !reflect.DeepEqual(files[0].AddedLines, []int{4}) {
		t.Fatalf("got %+v", files)
	}
}

func TestStagedPathLikeStage(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("':' is not allowed in windows file names")
	}
	dir := testutil.NewRepo(t)
	testutil.Write(t, dir, map[string]string{"1:x": "content\n"})
	testutil.Git(t, dir, "add", "-A")
	r, _ := gitx.Open(ctx, dir)
	files, err := r.Staged(ctx)
	if err != nil || len(files) != 1 || string(files[0].Content) != "content\n" {
		t.Fatalf("got %+v, %v", files, err)
	}
}

func TestStagedSkipsBinaryAndDeleted(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"gone.txt": "x\n"})
	testutil.Git(t, dir, "rm", "-q", "gone.txt")
	testutil.Write(t, dir, map[string]string{"bin.dat": "ab\x00cd", "ok.txt": "hi\n"})
	testutil.Git(t, dir, "add", "-A")
	r, _ := gitx.Open(ctx, dir)
	files, err := r.Staged(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Path != "ok.txt" {
		t.Fatalf("got %+v", files)
	}
}

func TestBranch(t *testing.T) {
	dir := testutil.NewRepo(t)
	r, _ := gitx.Open(ctx, dir)
	if b := r.Branch(ctx); b != "main" { // unborn branch still has a symbolic name
		t.Fatalf("unborn branch = %q", b)
	}
	testutil.Commit(t, dir, map[string]string{"a": "x"})
	if b := r.Branch(ctx); b != "main" {
		t.Fatalf("branch = %q", b)
	}
}

func TestBranchDetached(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"a": "x"})
	testutil.Git(t, dir, "checkout", "-q", "--detach")
	r, _ := gitx.Open(ctx, dir)
	if b := r.Branch(ctx); !regexp.MustCompile(`^[0-9a-f]{7,}$`).MatchString(b) {
		t.Fatalf("branch = %q", b)
	}
}

func TestGlobalIsolated(t *testing.T) {
	realHome, _ := os.UserHomeDir()
	testutil.NewRepo(t)
	if err := gitx.GlobalSet(ctx, "hook.hugin-ci-commit.command", "x y"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(os.Getenv("GIT_CONFIG_GLOBAL"))
	if err != nil || !strings.Contains(string(b), "hugin-ci-commit") {
		t.Fatalf("global file: %v %q", err, b)
	}
	if realHome == os.Getenv("HOME") {
		t.Fatal("HOME not isolated")
	}
	v, ok, err := gitx.GlobalGet(ctx, "hook.hugin-ci-commit.command")
	if err != nil || !ok || v != "x y" {
		t.Fatalf("get = %q %v %v", v, ok, err)
	}
	if _, ok, err := gitx.GlobalGet(ctx, "hook.nothing.here"); ok || err != nil {
		t.Fatalf("absent key: %v %v", ok, err)
	}
}

func TestGlobalSections(t *testing.T) {
	testutil.NewRepo(t)
	s, err := gitx.GlobalSections(ctx, "hook.outils-ci")
	if err != nil || s == nil || len(s) != 0 {
		t.Fatalf("empty: %#v %v", s, err)
	}
	for _, k := range []string{
		"hook.outils-ci-commit.command", "hook.outils-ci-commit.event",
		"hook.outils-ci-push.command", "hook.other.command", "user.name",
	} {
		if err := gitx.GlobalSet(ctx, k, "v"); err != nil {
			t.Fatal(err)
		}
	}
	s, err = gitx.GlobalSections(ctx, "hook.outils-ci")
	if err != nil || !reflect.DeepEqual(s, []string{"hook.outils-ci-commit", "hook.outils-ci-push"}) {
		t.Fatalf("got %v %v", s, err)
	}
	if err := gitx.GlobalUnsetSection(ctx, "hook.outils-ci-commit"); err != nil {
		t.Fatal(err)
	}
	if err := gitx.GlobalUnsetSection(ctx, "hook.outils-ci-commit"); err != nil {
		t.Fatalf("absent section should not error: %v", err)
	}
	s, _ = gitx.GlobalSections(ctx, "hook.outils-ci")
	if !reflect.DeepEqual(s, []string{"hook.outils-ci-push"}) {
		t.Fatalf("after unset: %v", s)
	}
}

func TestPathWithSpaces(t *testing.T) {
	dir := testutil.NewRepoAt(t, filepath.Join(t.TempDir(), "mes projets"))
	testutil.Write(t, dir, map[string]string{"dossier x/a b.txt": "é\nline2\n", "é ü.txt": "z\n"})
	testutil.Git(t, dir, "add", "-A")
	r, err := gitx.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	files, err := r.Staged(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][]int{}
	for _, f := range files {
		got[f.Path] = f.AddedLines
	}
	want := map[string][]int{"dossier x/a b.txt": {1, 2}, "é ü.txt": {1}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
}

func TestVersion(t *testing.T) {
	testutil.IsolateGit(t)
	major, _, err := gitx.Version(ctx)
	if err != nil || major < 2 {
		t.Fatalf("version %d err %v", major, err)
	}
}

func TestGitErrorIncludesStderr(t *testing.T) {
	dir := testutil.NewRepo(t)
	r, _ := gitx.Open(ctx, dir)
	_, err := r.Git(ctx, "rev-parse", "--verify", "nope-ref")
	if err == nil || !strings.Contains(err.Error(), "nope-ref") {
		t.Fatalf("err = %v", err)
	}
}

func TestStagedRenamedAndModified(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"f.txt": "1\n2\n3\n4\n5\n6\n"})
	testutil.Git(t, dir, "mv", "f.txt", "g.txt")
	testutil.Write(t, dir, map[string]string{"g.txt": "1\n2\n3\n4\n5\n6\nSECRET\n"})
	testutil.Git(t, dir, "add", "-A")
	r, _ := gitx.Open(ctx, dir)
	files, err := r.Staged(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Without rename detection the file is a plain add: every line is "added".
	if len(files) != 1 || files[0].Path != "g.txt" || !reflect.DeepEqual(files[0].AddedLines, []int{1, 2, 3, 4, 5, 6, 7}) {
		t.Fatalf("got %+v", files)
	}
}

func TestStagedSkipsGitlink(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"a.txt": "x\n"})
	sha := testutil.Git(t, dir, "rev-parse", "HEAD")
	testutil.Git(t, dir, "update-index", "--add", "--cacheinfo", "160000,"+sha+",sub")
	testutil.Write(t, dir, map[string]string{"b.txt": "y\n"})
	testutil.Git(t, dir, "add", "b.txt")
	r, _ := gitx.Open(ctx, dir)
	files, err := r.Staged(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Path != "b.txt" {
		t.Fatalf("got %+v", files)
	}
}

func TestStagedWithColorAlways(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Git(t, dir, "config", "color.ui", "always")
	testutil.Git(t, dir, "config", "color.diff", "always")
	testutil.Write(t, dir, map[string]string{"a.txt": "one\ntwo\n"})
	testutil.Git(t, dir, "add", "a.txt")
	r, _ := gitx.Open(ctx, dir)
	files, err := r.Staged(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || !reflect.DeepEqual(files[0].AddedLines, []int{1, 2}) {
		t.Fatalf("got %+v", files)
	}
}

func TestGlobalUnset(t *testing.T) {
	testutil.IsolateGit(t)
	if err := gitx.GlobalSet(ctx, "core.hooksPath", "/old"); err != nil {
		t.Fatal(err)
	}
	if err := gitx.GlobalUnset(ctx, "core.hooksPath"); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := gitx.GlobalGet(ctx, "core.hooksPath"); ok || err != nil {
		t.Fatalf("still set: %v %v", ok, err)
	}
	if err := gitx.GlobalUnset(ctx, "core.hooksPath"); err != nil {
		t.Fatalf("absent key should not error: %v", err)
	}
}

func TestGlobalUnsetSectionAbsentFrench(t *testing.T) {
	testutil.IsolateGit(t)
	t.Setenv("LC_ALL", "fr_FR.UTF-8")
	t.Setenv("LANG", "fr_FR.UTF-8")
	if err := gitx.GlobalSet(ctx, "hook.outils-ci-commit.command", "x"); err != nil {
		t.Fatal(err)
	}
	if err := gitx.GlobalUnsetSection(ctx, "hook.outils-ci-push"); err != nil {
		t.Fatalf("absent section under a French locale: %v", err)
	}
	if err := gitx.GlobalUnsetSection(ctx, "hook.outils-ci-commit"); err != nil {
		t.Fatal(err)
	}
	if s, _ := gitx.GlobalSections(ctx, "hook.outils-ci"); len(s) != 0 {
		t.Fatalf("left: %v", s)
	}
}
