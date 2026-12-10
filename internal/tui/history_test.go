package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/record"
)

var t0 = time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

func code(c int) *int { return &c }

func sampleRuns() []record.RunInfo {
	return []record.RunInfo{
		{ID: "r3", Project: "optistore", Branch: "main", Kind: "verify", Started: t0.Add(-3 * time.Minute), Ended: t0.Add(-2 * time.Minute), Code: code(1)},
		{ID: "r2", Project: "optistore", Branch: "feat", Kind: "workflow", Started: t0.Add(-2 * time.Hour), Ended: t0.Add(-2*time.Hour + 90*time.Second), Code: code(0)},
		{ID: "r1", Project: "other", Branch: "main", Kind: "pre-push", Started: t0.Add(-48 * time.Hour), Ended: t0.Add(-48*time.Hour + time.Second), Code: code(0)},
	}
}

// historyModel opens the History tab and applies its loading.
func historyModel(t *testing.T, h *fakeHistory) *Model {
	t.Helper()
	m := testModel(t, Options{History: h, Now: func() time.Time { return t0 }})
	apply(t, m, send(m, press("4")))
	return m
}

// apply runs a loading command and sends its message back.
func apply(t *testing.T, m *Model, cmd tea.Cmd) {
	t.Helper()
	if cmd == nil {
		t.Fatal("nothing loaded")
	}
	send(m, cmd())
}

func TestHistoryList(t *testing.T) {
	m := historyModel(t, &fakeHistory{runs: sampleRuns()})
	view := content(m)
	for _, want := range []string{"✗", "✓", "optistore", "feat", "workflow", "1m0s", "1m30s", "other"} {
		if !strings.Contains(view, want) {
			t.Fatalf("%q missing:\n%s", want, view)
		}
	}
}

func TestHistoryFilter(t *testing.T) {
	h := &fakeHistory{runs: sampleRuns()}
	m := historyModel(t, h)
	send(m, press("/"), press("o"), press("p"), press("t"), press("i"))
	apply(t, m, send(m, press("enter")))
	if q := h.queries[len(h.queries)-1]; q.Search != "opti" || q.Limit != historyLimit {
		t.Fatalf("query %+v", q)
	}
	for _, want := range []string{"failed", "passed", ""} {
		apply(t, m, send(m, press("f")))
		if q := h.queries[len(h.queries)-1]; q.Result != want || q.Search != "opti" {
			t.Fatalf("after f: query %+v, want result %q", q, want)
		}
	}
}

func TestHistoryTypingIsNotAShortcut(t *testing.T) {
	m := historyModel(t, &fakeHistory{runs: sampleRuns()})
	send(m, press("/"))
	if isQuit(send(m, press("q"))) || m.tab != TabHistory {
		t.Fatal("q quit while typing a filter")
	}
	send(m, press("3"))
	if m.tab != TabHistory || m.hist.input != "q3" {
		t.Fatalf("tab %d, input %q", m.tab, m.hist.input)
	}
}

func TestHistoryDetail(t *testing.T) {
	log, _ := filepath.Abs("../failsum/testdata/checks-vitest.log")
	h := &fakeHistory{
		runs:   sampleRuns(),
		events: map[string][]record.Event{"r2": {{Check: "lint", Status: record.StatusPassed}, {Check: "test", Status: record.StatusFailed}}},
		logs:   map[string]string{"r3": log},
	}
	m := historyModel(t, h)
	apply(t, m, send(m, press("enter")))
	if !strings.Contains(content(m), i18n.T("ui.failure.title")) {
		t.Fatalf("failed run without its summary:\n%s", content(m))
	}
	send(m, press("esc"), press("down"))
	apply(t, m, send(m, press("enter")))
	view := content(m)
	if !strings.Contains(view, "✓ lint") || !strings.Contains(view, "✗ test") {
		t.Fatalf("checks missing:\n%s", view)
	}
	send(m, press("esc"))
	if m.hist.detail != nil || m.hist.cursor != 1 {
		t.Fatalf("Esc did not return to the list at the same row (cursor %d)", m.hist.cursor)
	}
}

func TestLogView(t *testing.T) {
	var b strings.Builder
	for i := range 200 {
		fmt.Fprintf(&b, "\x1b[32mlog line %d\x1b[0m\n", i)
	}
	path := filepath.Join(t.TempDir(), "r3.log")
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	m := historyModel(t, &fakeHistory{runs: sampleRuns(), logs: map[string]string{"r3": path}})
	apply(t, m, send(m, press("enter")))
	apply(t, m, send(m, press("l")))
	view := content(m)
	if !strings.Contains(view, "log line 0") || strings.Contains(view, "log line 199") {
		t.Fatalf("log does not start at the top:\n%s", view)
	}
	if strings.Contains(view, "\x1b[32m") {
		t.Fatal("log keeps its colours")
	}
	send(m, press("G"))
	if !strings.Contains(content(m), "log line 199") {
		t.Fatalf("G does not reach the end:\n%s", content(m))
	}
	send(m, press("g"), press("pgdown"))
	if top := m.hist.log.top; top == 0 {
		t.Fatal("PgDown does not move")
	}
	send(m, press("esc"))
	if m.hist.log != nil || m.hist.detail == nil {
		t.Fatal("Esc does not return to the detail")
	}
}

func TestNoHistory(t *testing.T) {
	m := historyModel(t, &fakeHistory{err: record.ErrNoHistory})
	if !strings.Contains(content(m), i18n.T("ui.history.empty")) {
		t.Fatalf("no empty message:\n%s", content(m))
	}
}
