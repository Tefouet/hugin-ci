package gitx_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/testutil"
)

func openRepo(t *testing.T, dir string) gitx.Repo {
	t.Helper()
	r, err := gitx.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestChangedLinesWorkingTree(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"a.go": "one\ntwo\nthree\n"})
	testutil.Write(t, dir, map[string]string{"a.go": "one\nTWO\nthree\nfour\n"})
	r := openRepo(t, dir)
	base, err := r.HeadSHA(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.ChangedLines(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]int{"a.go": {2, 4}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestChangedLinesNoBase(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"a.go": "1\n2\n3\n", "sub/b.go": "x\ny\n"})
	got, err := openRepo(t, dir).ChangedLines(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]int{"a.go": {1, 2, 3}, "sub/b.go": {1, 2}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestChangedLinesDeleteAndRename(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"b.go": "b1\nb2\n", "c.go": "c1\nc2\nc3\n", "keep.go": "k\n"})
	testutil.Git(t, dir, "rm", "-q", "b.go")
	testutil.Git(t, dir, "mv", "c.go", "d.go")
	r := openRepo(t, dir)
	base, err := r.HeadSHA(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.ChangedLines(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]int{"d.go": {1, 2, 3}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestChangedLinesBinaryAndSpaces(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"img.bin": "a\x00b\n", "my file.go": "1\n"})
	testutil.Write(t, dir, map[string]string{"img.bin": "a\x00c\n", "my file.go": "1\n2\n"})
	r := openRepo(t, dir)
	base, _ := r.HeadSHA(ctx)
	got, err := r.ChangedLines(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]int{"my file.go": {2}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestHasCommitUnknown(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"a": "1\n"})
	r := openRepo(t, dir)
	if r.HasCommit(ctx, strings.Repeat("a", 40)) {
		t.Fatal("unknown sha reported as present")
	}
	head, _ := r.HeadSHA(ctx)
	if !r.HasCommit(ctx, head) {
		t.Fatal("HEAD not found")
	}
}

func TestMergeBase(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"a": "1\n"})
	r := openRepo(t, dir)
	fork, _ := r.HeadSHA(ctx)
	testutil.Git(t, dir, "checkout", "-q", "-b", "feature")
	testutil.Commit(t, dir, map[string]string{"f": "f\n"})
	testutil.Git(t, dir, "checkout", "-q", "main")
	testutil.Commit(t, dir, map[string]string{"m": "m\n"})
	got, ok := r.MergeBase(ctx, "main", "feature")
	if !ok || got != fork {
		t.Fatalf("MergeBase = %q, %v; want %q", got, ok, fork)
	}
	if _, ok := r.MergeBase(ctx, "main", "nope"); ok {
		t.Fatal("unknown ref must report ok=false")
	}
}

func TestReadTreeFilter(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"a.go": "A\n", "pkg/b.go": "B\nB2\n", "README.md": "r\n"})
	r := openRepo(t, dir)
	rev, _ := r.HeadSHA(ctx)
	testutil.Write(t, dir, map[string]string{"a.go": "changed\n"})
	got, err := r.ReadTree(ctx, rev, func(p string) bool { return strings.HasSuffix(p, ".go") })
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]byte{"a.go": []byte("A\n"), "pkg/b.go": []byte("B\nB2\n")}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestShow(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"a.go": "A\n", "pkg/b.go": "B\n"})
	r := openRepo(t, dir)
	rev, _ := r.HeadSHA(ctx)
	b, ok, err := r.Show(ctx, rev, "a.go")
	if err != nil || !ok || string(b) != "A\n" {
		t.Fatalf("Show = %q, %v, %v", b, ok, err)
	}
	if _, ok, err := r.Show(ctx, rev, "pkg"); ok || err != nil {
		t.Fatalf("directory: ok=%v err=%v", ok, err)
	}
}

func TestShowAbsent(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"a.go": "A\n"})
	r := openRepo(t, dir)
	rev, _ := r.HeadSHA(ctx)
	b, ok, err := r.Show(ctx, rev, "missing.go")
	if ok || err != nil || b != nil {
		t.Fatalf("Show = %q, %v, %v; want absent without error", b, ok, err)
	}
}

func TestChangedLinesIgnoresPrefixConfig(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"a.go": "one\ntwo\n"})
	testutil.Write(t, dir, map[string]string{"a.go": "one\nTWO\nthree\n"})
	r := openRepo(t, dir)
	base, _ := r.HeadSHA(ctx)
	want := map[string][]int{"a.go": {2, 3}}
	for _, key := range []string{"diff.noprefix", "diff.mnemonicPrefix"} {
		testutil.Git(t, dir, "config", key, "true")
		got, err := r.ChangedLines(ctx, base)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: got %v, %v; want %v", key, got, err, want)
		}
		testutil.Git(t, dir, "config", "--unset", key)
	}
}

func TestIsAncestor(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"a.go": "one\n"})
	first := testutil.Git(t, dir, "rev-parse", "HEAD")
	testutil.Commit(t, dir, map[string]string{"a.go": "two\n"})
	second := testutil.Git(t, dir, "rev-parse", "HEAD")
	r := openRepo(t, dir)
	if !r.IsAncestor(ctx, first, second) {
		t.Error("first should be an ancestor of second")
	}
	if r.IsAncestor(ctx, second, first) {
		t.Error("second is not an ancestor of first")
	}
	if !r.IsAncestor(ctx, second, second) {
		t.Error("a commit is its own ancestor")
	}
	if r.IsAncestor(ctx, "0123456789012345678901234567890123456789", second) {
		t.Error("unknown commit must report false")
	}
}
