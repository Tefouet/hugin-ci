package services

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/internal/testutil"
	"github.com/Tefouet/hugin-ci/internal/watch"
)

const workflowYAML = `on: push
jobs:
  build:
    runs-on: ubuntu-latest
    steps:
      - run: echo ok
  deploy:
    needs: build
    runs-on: ubuntu-latest
    steps:
      - run: echo deploy
        if: unknown_variable
`

func TestWorkflowsLoadIssuesAttached(t *testing.T) {
	root := tempRepo(t)
	testutil.Write(t, root, map[string]string{
		".github/workflows/bad.yml": "on: [\n",
		".github/workflows/ci.yml":  workflowYAML,
	})
	view, err := (Workflows{}).Load(root)
	if err != nil || len(view.Files) != 2 {
		t.Fatalf("load %+v, %v", view, err)
	}
	bad, ci := view.Files[0], view.Files[1]
	if bad.File.ParseError == "" || len(bad.FileIssues) == 0 || len(bad.JobIssues) != 0 {
		t.Fatalf("broken file %+v", bad)
	}
	if ci.File.Name != "ci.yml" || !reflect.DeepEqual(ci.Columns, [][]string{{"build"}, {"deploy"}}) ||
		len(ci.Unresolved) != 0 || len(ci.JobIssues["deploy"]) != 1 || len(ci.JobIssues["build"]) != 0 || len(ci.FileIssues) != 0 {
		t.Fatalf("workflow %+v", ci)
	}
}

func TestMatchRunOwnWins(t *testing.T) {
	if id := (Workflows{}).MatchRun(t.TempDir(), "ci.yml", "my-run", LiveState{}); id != "my-run" {
		t.Fatalf("got %q", id)
	}
}

func TestMatchRunExactJobSet(t *testing.T) {
	root := tempRepo(t)
	testutil.Write(t, root, map[string]string{".github/workflows/ci.yml": workflowYAML})
	base := watch.RunView{ID: "older", Project: filepath.Base(root), Branch: "main", Kind: "workflow", Started: time.Unix(10, 0), Checks: []watch.CheckView{{ID: "deploy"}, {ID: "build"}}}
	newest := base
	newest.ID, newest.Started = "newest", time.Unix(20, 0)
	var rejected []watch.RunView
	for _, change := range []func(*watch.RunView){
		func(r *watch.RunView) { r.Kind = "pre-push" },
		func(r *watch.RunView) { r.Project = "another" },
		func(r *watch.RunView) { r.Branch = "feature" },
		func(r *watch.RunView) { r.Checks = r.Checks[:1] },
		func(r *watch.RunView) { r.Checks = append(r.Checks, watch.CheckView{ID: "extra"}) },
		func(r *watch.RunView) { r.Checks = []watch.CheckView{{ID: "deploy"}, {ID: "other"}} },
	} {
		r := base
		r.ID, r.Started = "wrong", time.Unix(30, 0)
		change(&r)
		rejected = append(rejected, r)
	}
	w := Workflows{}
	live := LiveState{Running: rejected}
	if id := w.MatchRun(root, "ci.yml", "", live); id != "" {
		t.Fatalf("mismatch returned %q", id)
	}
	live.Running = append(live.Running, base)
	live.Recent = []watch.RunView{newest}
	if id := w.MatchRun(root, "ci.yml", "", live); id != "newest" {
		t.Fatalf("got %q", id)
	}
	if id := w.MatchRun(root, "missing.yml", "", live); id != "" {
		t.Fatalf("missing workflow matched %q", id)
	}
	testutil.Write(t, root, map[string]string{".github/workflows/also.yml": workflowYAML})
	if id := w.MatchRun(root, "ci.yml", "", live); id != "" {
		t.Fatalf("ambiguous workflow matched %q", id)
	}
}
