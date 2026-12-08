package fingerprint

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/testutil"
)

func setup(t *testing.T) (gitx.Repo, string) {
	t.Helper()
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"a.txt": "one\n", ".gitignore": "ignored.log\n"})
	return gitx.Repo{Root: dir}, dir
}

func key(t *testing.T, r gitx.Repo, salt string) string {
	t.Helper()
	k, err := Worktree(context.Background(), r, salt)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestStableWhenUnchanged(t *testing.T) {
	r, dir := setup(t)
	testutil.Write(t, dir, map[string]string{"new.txt": "x"})
	if a, b := key(t, r, "s"), key(t, r, "s"); a != b || len(a) != 64 {
		t.Fatalf("unstable or malformed key: %q %q", a, b)
	}
}

func TestChangesOnTrackedEdit(t *testing.T) {
	r, dir := setup(t)
	before := key(t, r, "s")
	testutil.Write(t, dir, map[string]string{"a.txt": "two\n"})
	if key(t, r, "s") == before {
		t.Fatal("key unchanged after tracked edit")
	}
}

func TestChangesOnTrackedDelete(t *testing.T) {
	r, dir := setup(t)
	before := key(t, r, "s")
	if err := os.Remove(filepath.Join(dir, "a.txt")); err != nil {
		t.Fatal(err)
	}
	if key(t, r, "s") == before {
		t.Fatal("key unchanged after tracked delete")
	}
}

func TestChangesOnUntrackedFile(t *testing.T) {
	r, dir := setup(t)
	before := key(t, r, "s")
	testutil.Write(t, dir, map[string]string{"untracked.txt": "a"})
	withFile := key(t, r, "s")
	if withFile == before {
		t.Fatal("key unchanged after untracked file")
	}
	testutil.Write(t, dir, map[string]string{"untracked.txt": "b"})
	if key(t, r, "s") == withFile {
		t.Fatal("key unchanged after untracked content edit")
	}
}

func TestIgnoresGitignored(t *testing.T) {
	r, dir := setup(t)
	before := key(t, r, "s")
	testutil.Write(t, dir, map[string]string{"ignored.log": "noise"})
	if key(t, r, "s") != before {
		t.Fatal("gitignored file changed the key")
	}
}

func TestSaltChangesKey(t *testing.T) {
	r, _ := setup(t)
	if key(t, r, "a") == key(t, r, "b") {
		t.Fatal("salt did not change the key")
	}
}

func TestNoFieldCollision(t *testing.T) {
	r, dir := setup(t)
	testutil.Write(t, dir, map[string]string{"p": "q"})
	k1 := key(t, r, "s")
	if err := os.Remove(filepath.Join(dir, "p")); err != nil {
		t.Fatal(err)
	}
	testutil.Write(t, dir, map[string]string{"pq": ""})
	if key(t, r, "s") == k1 {
		t.Fatal("path/content boundary collision")
	}
}

func TestSymlinkAndNestedRepo(t *testing.T) {
	r, dir := setup(t)
	if err := os.Symlink("a.txt", filepath.Join(dir, "link")); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	k1 := key(t, r, "s")
	if err := os.Remove(filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("other", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	if key(t, r, "s") == k1 {
		t.Fatal("symlink target change not reflected")
	}
	nested := filepath.Join(dir, "nested")
	testutil.NewRepoAt(t, nested)
	testutil.Write(t, nested, map[string]string{"f": "x"})
	key(t, r, "s") // must not error on a directory entry
}

func TestWorktreeExclude(t *testing.T) {
	r, dir := setup(t)
	const acc = ".hugin-ci/accepted.json"
	ctx := context.Background()
	excl := func() string {
		t.Helper()
		k, err := Worktree(ctx, r, "s", acc)
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	before := excl()
	testutil.Write(t, dir, map[string]string{acc: `{"version":1}`})
	if excl() != before {
		t.Fatal("untracked excluded file changed the key")
	}
	testutil.Git(t, dir, "add", acc)
	if excl() != before {
		t.Fatal("staged excluded file changed the key")
	}
	testutil.Git(t, dir, "commit", "-q", "-m", "accept")
	testutil.Write(t, dir, map[string]string{acc: `{"version":1,"entries":[]}`})
	if excl() != before {
		t.Fatal("modified excluded file changed the key")
	}
	if key(t, r, "s") == before {
		t.Fatal("without exclude the file must count")
	}
	testutil.Write(t, dir, map[string]string{"a.txt": "two\n"})
	if excl() == before {
		t.Fatal("other edits must still change the key")
	}
}

func TestWorktreeKeepSkipsUntrackedOutputs(t *testing.T) {
	r, dir := setup(t)
	keep := func(p string) bool { return filepath.Ext(p) == ".go" }
	k := func() string {
		t.Helper()
		v, err := WorktreeKeep(context.Background(), r, "s", keep)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	base := k()
	testutil.Write(t, dir, map[string]string{"junit.xml": "1"})
	if k() != base {
		t.Fatal("untracked junit.xml changed the key")
	}
	testutil.Write(t, dir, map[string]string{"junit.xml": "2"})
	if k() != base {
		t.Fatal("rewritten junit.xml changed the key")
	}
	testutil.Write(t, dir, map[string]string{"new.go": "package x"})
	withGo := k()
	if withGo == base {
		t.Fatal("untracked new.go did not change the key")
	}
	testutil.Write(t, dir, map[string]string{"a.txt": "two\n"})
	if k() == withGo {
		t.Fatal("modified tracked file did not change the key")
	}
}

func TestWorktreeUnchanged(t *testing.T) {
	r, dir := setup(t)
	before := key(t, r, "s")
	testutil.Write(t, dir, map[string]string{"junit.xml": "1"})
	if key(t, r, "s") == before {
		t.Fatal("Worktree ignored an untracked junit.xml")
	}
}
