package tui

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/raven"
	"github.com/Tefouet/hugin-ci/internal/record"
)

// C-1: moving and opening in an empty history must not crash.
func TestEmptyHistoryKeys(t *testing.T) {
	for _, h := range []*fakeHistory{{err: record.ErrNoHistory}, {}} {
		m := historyModel(t, h)
		send(m, press("down"), press("j"), press("up"))
		if cmd := send(m, press("enter")); cmd != nil {
			send(m, cmd())
		}
		if m.hist.cursor != 0 {
			t.Fatalf("cursor %d in an empty list", m.hist.cursor)
		}
	}
	m := workflowsModel(t, t.TempDir(), &fakeLauncher{})
	send(m, press("down"), press("enter"), press("x"))
	if m.wf.cursor != 0 {
		t.Fatalf("workflows cursor %d in an empty list", m.wf.cursor)
	}
}

// I-1: the stop question shows on every tab, and the screen answers keys.
func TestStopQuestionOnEveryTab(t *testing.T) {
	l := &fakeLauncher{}
	m := verifyModel(t, &fakeHistory{}, l)
	send(m, press("enter"), press("5"), press("q"))
	if !strings.Contains(content(m), i18n.T("ui.run.confirmstop")) {
		t.Fatalf("question hidden on Live:\n%s", content(m))
	}
	send(m, press("n"))
	if strings.Contains(content(m), i18n.T("ui.run.confirmstop")) || !m.run.running {
		t.Fatal("n did not close the question")
	}
}

// I-2: a run that ends while the question is open does not quit.
func TestRunEndsWhileAsking(t *testing.T) {
	m := verifyModel(t, &fakeHistory{}, &fakeLauncher{})
	send(m, press("enter"), press("q"))
	if isQuit(send(m, runDoneMsg{gen: m.run.gen, code: 0})) {
		t.Fatal("quit although the question was not answered")
	}
	if m.run.confirming {
		t.Fatal("question still open after the run ended")
	}
}

// I-3: q typed in the History filter during a run is a letter.
func TestFilterTypingDuringRun(t *testing.T) {
	l := &fakeLauncher{}
	m := testModel(t, Options{Root: "/repo", Launcher: l, History: &fakeHistory{runs: sampleRuns()}})
	send(m, press("2"), press("enter"))
	apply(t, m, send(m, press("4")))
	send(m, press("/"), press("q"))
	if m.run.confirming || m.hist.input != "q" {
		t.Fatalf("confirming %v, input %q", m.run.confirming, m.hist.input)
	}
}

// I-4: the screen never grows past the terminal, and the list follows the cursor.
func TestViewFitsHeight(t *testing.T) {
	var runs []record.RunInfo
	for i := range 50 {
		r := sampleRuns()[0]
		r.ID, r.Branch = fmt.Sprint("r", i), fmt.Sprint("branch", i)
		runs = append(runs, r)
	}
	m := historyModel(t, &fakeHistory{runs: runs})
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	if n := len(strings.Split(content(m), "\n")); n > 24 {
		t.Fatalf("view has %d lines for 24 rows", n)
	}
	for range 49 {
		send(m, press("down"))
	}
	view := content(m)
	if !strings.Contains(view, "branch49") || !strings.Contains(view, i18n.T("ui.footer.keys")) {
		t.Fatalf("cursor row or footer off screen:\n%s", view)
	}
}

// I-5: the id file goes away however the run ends.
func TestIDFileRemoved(t *testing.T) {
	idFile := func(l *fakeLauncher) string { return l.starts[len(l.starts)-1].args[2] }

	l := &fakeLauncher{err: os.ErrNotExist}
	m := verifyModel(t, &fakeHistory{}, l)
	send(m, press("enter"))
	if _, err := os.Stat(idFile(l)); err == nil {
		t.Fatal("id file kept after a failed start")
	}

	l = &fakeLauncher{}
	m = verifyModel(t, &fakeHistory{err: record.ErrNoHistory}, l)
	send(m, press("enter"))
	send(m, send(m, runDoneMsg{gen: m.run.gen, code: 1})())
	if _, err := os.Stat(idFile(l)); err == nil {
		t.Fatal("id file kept after a run without history")
	}

	l = &fakeLauncher{}
	m = verifyModel(t, &fakeHistory{}, l)
	send(m, press("enter"), press("q"), press("o"))
	send(m, runDoneMsg{gen: m.run.gen, code: 130})
	if _, err := os.Stat(idFile(l)); err == nil {
		t.Fatal("id file kept when quitting after a stop")
	}
}

// I-6: an open History list is reread on the refresh cadence.
func TestHistoryRefreshes(t *testing.T) {
	h := &fakeHistory{runs: sampleRuns()}
	m := historyModel(t, h)
	apply(t, m, send(m, press("f"))) // failed runs: tells its query from Home's
	before := len(h.queries)
	drain(m, send(m, refreshMsg{}))
	for _, q := range h.queries[before:] {
		if q.Result == "failed" {
			return
		}
	}
	t.Fatal("History not reread on refresh")
}

// drain runs a batch of commands, skipping timers.
func drain(m *Model, cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	select {
	case msg := <-done:
		if b, ok := msg.(tea.BatchMsg); ok {
			for _, c := range b {
				drain(m, c)
			}
			return
		}
		send(m, msg)
	case <-time.After(50 * time.Millisecond):
	}
}

// M-1: a late progress read does not replace the final one.
func TestLateProgressIgnored(t *testing.T) {
	m := verifyModel(t, &fakeHistory{}, &fakeLauncher{})
	send(m, press("enter"))
	send(m, runDataMsg{gen: m.run.gen, final: true, id: "r1", events: []record.Event{{Check: "lint", Status: record.StatusPassed}}})
	send(m, runDataMsg{gen: m.run.gen, id: "r1", events: []record.Event{{Check: "lint", Status: record.StatusStarted}}})
	if m.run.events[0].Status != record.StatusPassed {
		t.Fatal("late progress overwrote the final state")
	}
}

// M-2: Ctrl+C while stopping quits once the run ended, like q.
func TestCtrlCWhileStopping(t *testing.T) {
	m := verifyModel(t, &fakeHistory{}, &fakeLauncher{})
	send(m, press("enter"), press("ctrl+c"), press("o"))
	if isQuit(send(m, press("ctrl+c"))) {
		t.Fatal("ctrl+c quit before the run ended")
	}
	if !isQuit(send(m, runDoneMsg{gen: m.run.gen, code: 130})) {
		t.Fatal("no quit after ctrl+c while stopping")
	}
}

// M-6: with animation off, a passed raven rests on its feet.
func TestStillPassedRaven(t *testing.T) {
	m := testModel(t, Options{})
	m.anim, m.state = false, raven.Passed
	got := strings.Join(m.ravenAt(raven.Small), "\n")
	want := strings.Join(raven.Frame(raven.Passed, time.Hour, raven.Small, false), "\n")
	if got != want {
		t.Fatalf("still passed raven is mid-hop:\n%s", got)
	}
}
