package scan

import (
	"context"
	"os"
	"os/exec"
	"reflect"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/testutil"
)

// commitAt writes files, stages everything and commits with both dates set
// to at.
func commitAt(t *testing.T, dir string, at time.Time, files map[string]string) {
	t.Helper()
	testutil.Write(t, dir, files)
	testutil.Git(t, dir, "add", "-A")
	gitAt(t, dir, at, "commit", "-q", "-m", "change")
}

func gitAt(t *testing.T, dir string, at time.Time, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	d := at.Format(time.RFC3339)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_DATE="+d, "GIT_COMMITTER_DATE="+d)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func openRepo(t *testing.T, dir string) gitx.Repo {
	t.Helper()
	r, err := gitx.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

const goBody = "package a\n\n// F does a few things so that rename detection has content to match.\nfunc F(a, b int) int {\n\tif a > 0 {\n\t\treturn 1\n\t}\n\treturn b\n}\n"

func TestChurnRename(t *testing.T) {
	dir := testutil.NewRepo(t)
	now := time.Now()
	commitAt(t, dir, now.Add(-72*time.Hour), map[string]string{"a.go": goBody, "gone.go": "package a\n"})
	testutil.Git(t, dir, "mv", "a.go", "b.go")
	gitAt(t, dir, now.Add(-48*time.Hour), "commit", "-q", "-m", "rename")
	if err := os.Remove(dir + "/gone.go"); err != nil {
		t.Fatal(err)
	}
	commitAt(t, dir, now.Add(-24*time.Hour), map[string]string{"b.go": goBody + "\nvar X = 1\n"})

	got, err := Churn(context.Background(), openRepo(t, dir), now.Add(-30*24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]int{"b.go": 3}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Churn = %v, want %v", got, want)
	}
}

func TestChurnSince(t *testing.T) {
	dir := testutil.NewRepo(t)
	now := time.Now()
	commitAt(t, dir, now.Add(-400*24*time.Hour), map[string]string{"a.go": "package a\n", "b.go": "package a\n"})
	commitAt(t, dir, now.Add(-time.Hour), map[string]string{"a.go": "package a\n\nvar X = 1\n"})
	got, err := Churn(context.Background(), openRepo(t, dir), now.Add(-182*24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]int{"a.go": 1}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Churn = %v, want %v", got, want)
	}
}

func TestChurnEmptyRepo(t *testing.T) {
	dir := testutil.NewRepo(t)
	got, err := Churn(context.Background(), openRepo(t, dir), time.Now().Add(-time.Hour))
	if err != nil || len(got) != 0 {
		t.Fatalf("Churn = %v, %v; want empty, nil", got, err)
	}
}
