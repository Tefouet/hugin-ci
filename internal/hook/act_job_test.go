package hook

import (
	"context"
	"database/sql"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/testutil"
)

const jobsWorkflow = `on: push
jobs:
  build:
    runs-on: linux
    steps:
      - run: make
  test:
    runs-on: linux
    needs: build
    steps:
      - run: make test
  deploy:
    runs-on: linux
    needs: test
    steps:
      - run: make deploy
  lint:
    runs-on: linux
    steps:
      - run: make lint
`

// actJobHarness builds a repository holding jobsWorkflow, with a fake act and
// docker so the run reaches (or stops before) act without touching the real ones.
func actJobHarness(t *testing.T, workflow string) *harness {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fake act and docker are POSIX shell scripts")
	}
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{
		".hugin-ci.yml":            "lang: fr\n",
		".github/workflows/ci.yml": workflow,
	})
	bin := t.TempDir()
	for _, name := range []string{"act", "docker"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(git, filepath.Join(bin, "git")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	return newHarness(t, dir)
}

// eventReasons returns the "check:status:reason" events of the only run.
func eventReasons(t *testing.T, dataDir string) []string {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(dataDir, "history.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query(`SELECT check_id, status, COALESCE(reason,'') FROM events ORDER BY rowid`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var c, s, r string
		if err := rows.Scan(&c, &s, &r); err != nil {
			t.Fatal(err)
		}
		out = append(out, c+":"+s+":"+r)
	}
	return out
}

func TestActJobEvents(t *testing.T) {
	h := actJobHarness(t, jobsWorkflow)
	Act(context.Background(), h.env, "ci.yml", "push", "deploy")
	got := eventReasons(t, h.env.DataDir)
	for _, want := range []string{"build:planned:", "test:planned:", "deploy:planned:", "lint:skipped:Non sélectionné (--job deploy)"} {
		if !slices.Contains(got, want) {
			t.Errorf("event %q missing from %v", want, got)
		}
	}
	if !strings.Contains(h.stdout.String(), "Job deploy : exécute aussi build, test (needs)") {
		t.Errorf("selection line missing:\n%s", h.stdout)
	}
}

func TestActJobAloneLine(t *testing.T) {
	h := actJobHarness(t, jobsWorkflow)
	Act(context.Background(), h.env, "ci.yml", "push", "lint")
	if !strings.Contains(h.stdout.String(), "Job lint seul") {
		t.Errorf("alone line missing:\n%s", h.stdout)
	}
}

func TestActRejectsUnknownJob(t *testing.T) {
	h := actJobHarness(t, jobsWorkflow)
	if code := Act(context.Background(), h.env, "ci.yml", "push", "nope"); code != 2 {
		t.Fatalf("code %d", code)
	}
	if !strings.Contains(h.stderr.String(), `job "nope" inconnu dans ci.yml ; jobs : build, test, deploy, lint`) {
		t.Errorf("stderr %q", h.stderr)
	}
	if r := runs(t, h.env.DataDir); len(r) != 0 {
		t.Errorf("runs %+v", r)
	}
}

func TestActPortBusyMarksOnlySelected(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	defer l.Close()
	port := strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
	wf := strings.Replace(jobsWorkflow, "  lint:\n    runs-on: linux\n",
		"  lint:\n    runs-on: linux\n    container:\n      image: x\n      ports: ['"+port+":80']\n", 1)
	wf = strings.Replace(wf, "  build:\n    runs-on: linux\n",
		"  build:\n    runs-on: linux\n    container:\n      image: x\n      ports: ['"+port+":80']\n", 1)
	h := actJobHarness(t, wf)
	if code := Act(context.Background(), h.env, "ci.yml", "push", "deploy"); code != 2 {
		t.Fatalf("code %d\n%s\n%s", code, h.stdout, h.stderr)
	}
	got := eventReasons(t, h.env.DataDir)
	for _, id := range []string{"build", "test", "deploy"} {
		if !slices.ContainsFunc(got, func(e string) bool { return strings.HasPrefix(e, id+":not_run:") }) {
			t.Errorf("%s not marked not_run: %v", id, got)
		}
	}
	if !slices.ContainsFunc(got, func(e string) bool { return strings.HasPrefix(e, "lint:skipped:") }) ||
		slices.ContainsFunc(got, func(e string) bool { return strings.HasPrefix(e, "lint:not_run") }) {
		t.Errorf("lint should stay skipped: %v", got)
	}
}
