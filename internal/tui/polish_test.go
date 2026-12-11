package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/Tefouet/hugin-ci/internal/record"
)

// The header does not repeat the app name when the project is hugin-ci itself.
func TestHeaderNoRepeatedName(t *testing.T) {
	m := testModel(t, Options{Root: "/x/hugin-ci", Project: "hugin-ci", Branch: "main"})
	if got := m.header()[0]; strings.Count(got, "hugin-ci") != 1 || !strings.Contains(got, "main") {
		t.Fatalf("header title %q, want hugin-ci once and the branch", got)
	}
	m = testModel(t, Options{Root: "/x/optistore", Project: "optistore", Branch: "main"})
	if got := m.header()[0]; !strings.Contains(got, "hugin-ci · optistore · main") {
		t.Fatalf("header title %q, want app, project and branch", got)
	}
}

// Long branch or project names are cut so every row keeps its columns.
func TestRunRowColumnsAligned(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	code := 0
	mk := func(project, branch, kind string) record.RunInfo {
		return record.RunInfo{ID: branch, Project: project, Branch: branch, Kind: kind, Started: now.Add(-time.Hour), Ended: now.Add(-time.Hour + time.Second), Code: &code}
	}
	rows := []string{
		runRow(mk("hugin-ci", "main", "verify"), now),
		runRow(mk("hugin-ci", "hugin-ci-quality-screen", "pre-commit"), now),
		runRow(mk("a-very-long-project-name", "hugin-ci-act-events", "pre-push"), now),
	}
	col := func(row string) int { return ansi.StringWidth(row[:strings.Index(row, "1s")]) }
	for _, r := range rows[1:] {
		if col(r) != col(rows[0]) {
			t.Fatalf("duration column moved:\n%s", strings.Join(rows, "\n"))
		}
	}
	if !strings.Contains(rows[1], "…") {
		t.Fatalf("long branch not marked as cut: %q", rows[1])
	}
}
