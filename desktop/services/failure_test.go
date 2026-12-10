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
