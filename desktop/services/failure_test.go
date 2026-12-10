package services

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/paths"
	"github.com/Tefouet/hugin-ci/internal/record"
)

// finishedRun records a verify run that wrote the vitest fixture as its log.
func finishedRun(t *testing.T, dir string, code int, withLog bool) string {
	t.Helper()
	return finishedProject(t, dir, "app", code, withLog)
}

func finishedProject(t *testing.T, dir, project string, code int, withLog bool) string {
	t.Helper()
	run := begin(t, openWriter(t, dir), record.Meta{Project: project, Kind: "verify", Source: "app"})
	if withLog {
		log, err := os.ReadFile(filepath.Join("testdata", "checks-vitest.log"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := run.Output().Write(log); err != nil {
			t.Fatal(err)
		}
	}
	finish(t, run, code)
	return run.ID
}

func TestHistoryFailureVerify(t *testing.T) {
	i18n.Init("en")
	dir := t.TempDir()
	id := finishedRun(t, dir, 1, true)
	s, err := NewHistory(dir, record.PIDAlive).Failure(id, "")
	if err != nil || len(s.Units) != 1 || s.Units[0].Name != "Node" {
		t.Fatalf("summary %+v, %v", s, err)
	}
}

func TestHistoryFailureKeepsOnlyExistingPaths(t *testing.T) {
	i18n.Init("en")
	dir, root := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "src"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "src", "a.ts"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	run := begin(t, openWriter(t, dir), record.Meta{Project: "app", Kind: "verify", Source: "app"})
	log := "── Node\n× src/a.ts:3:1 broken\n× connect registry.npmjs.org:443 refused\n× src/gone.ts:9:2 broken\n✗ failed (1s)\n"
	if _, err := run.Output().Write([]byte(log)); err != nil {
		t.Fatal(err)
	}
	finish(t, run, 1)
	h := NewHistory(dir, record.PIDAlive)
	s, err := h.Failure(run.ID, root)
	if err != nil || len(s.Units) != 1 || len(s.Units[0].Lines) != 3 {
		t.Fatalf("summary %+v, %v", s, err)
	}
	lines := s.Units[0].Lines
	if lines[0].Path != "src/a.ts" || lines[0].Line != 3 || lines[0].Col != 1 {
		t.Errorf("existing file dropped: %+v", lines[0])
	}
	for _, l := range lines[1:] {
		if l.Path != "" || l.Line != 0 || l.Col != 0 {
			t.Errorf("path that is no project file kept: %+v", l)
		}
	}
	// Without a root nothing can be checked: the paths stay as read.
	s, err = h.Failure(run.ID, "")
	if err != nil || s.Units[0].Lines[1].Path != "registry.npmjs.org" {
		t.Errorf("without root: %+v, %v", s, err)
	}
}

func TestHistoryFailurePassed(t *testing.T) {
	dir := t.TempDir()
	id := finishedRun(t, dir, 0, true)
	s, err := NewHistory(dir, record.PIDAlive).Failure(id, "")
	if err != nil || len(s.Units) != 0 {
		t.Fatalf("summary %+v, %v", s, err)
	}
}

func TestHistoryFailureMissingLog(t *testing.T) {
	dir := t.TempDir()
	id := finishedRun(t, dir, 1, false)
	h := NewHistory(dir, record.PIDAlive)
	s, err := NewHistory(t.TempDir(), record.PIDAlive).Failure(id, "")
	if err != nil || len(s.Units) != 0 {
		t.Fatalf("no history: %+v, %v", s, err)
	}
	logPath := func() string {
		st, err := record.OpenReadOnly(dir)
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		p, err := st.LogPath(id)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}()
	if err := os.Remove(logPath); err != nil {
		t.Fatal(err)
	}
	s, err = h.Failure(id, "")
	if err != nil || len(s.Units) != 0 {
		t.Fatalf("deleted log: %+v, %v", s, err)
	}
}

func TestResultMessageAddsFirstLine(t *testing.T) {
	i18n.Init("en")
	_, root, _, _ := fakeLauncher(t, `true`)
	dir, err := paths.DataDir()
	if err != nil {
		t.Fatal(err)
	}
	id := finishedRun(t, dir, 1, true)
	got := resultMessage(root, LaunchState{Kind: "verify", RunID: id}, 1, time.Second)
	if !strings.Contains(got, " — Node — @app/db:test:  × PostgreSQL") || len([]rune(got)) > 120 {
		t.Fatalf("message %q (%d characters)", got, len([]rune(got)))
	}
	long := finishedProject(t, dir, strings.Repeat("é", 60), 1, true)
	got = resultMessage(root, LaunchState{Kind: "verify", RunID: long}, 1, time.Second)
	if len([]rune(got)) != 120 || !strings.Contains(got, " — Node — ") {
		t.Fatalf("cut message %q (%d characters)", got, len([]rune(got)))
	}
	passed := finishedRun(t, dir, 0, true)
	if got := resultMessage(root, LaunchState{Kind: "verify", RunID: passed}, 0, time.Second); strings.Contains(got, " — ") {
		t.Fatalf("passed run: %q", got)
	}
}
