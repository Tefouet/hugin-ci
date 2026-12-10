package tui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/record"
)

func verifyModel(t *testing.T, h *fakeHistory, l *fakeLauncher) *Model {
	t.Helper()
	m := testModel(t, Options{Root: "/repo", Project: "repo", History: h, Launcher: l})
	send(m, press("2"))
	return m
}

func TestVerifyStartsCLI(t *testing.T) {
	l := &fakeLauncher{}
	m := verifyModel(t, &fakeHistory{}, l)
	send(m, press("enter"))
	if len(l.starts) != 1 {
		t.Fatalf("%d starts, want 1", len(l.starts))
	}
	s := l.starts[0]
	if s.dir != "/repo" || len(s.args) != 3 || s.args[0] != "verify" || s.args[1] != "--id-file" || s.args[2] == "" {
		t.Fatalf("start = %+v", s)
	}
}

func TestVerifyOutsideRepo(t *testing.T) {
	l := &fakeLauncher{}
	m := testModel(t, Options{Launcher: l})
	send(m, press("2"), press("enter"))
	if len(l.starts) != 0 {
		t.Fatal("verify started outside a repository")
	}
	if !strings.Contains(content(m), i18n.T("ui.err.norepo")) {
		t.Fatalf("no repository message:\n%s", content(m))
	}
}

func TestOutputRing(t *testing.T) {
	m := verifyModel(t, &fakeHistory{}, &fakeLauncher{})
	send(m, press("enter"))
	for i := range 600 {
		send(m, runLineMsg{gen: m.run.gen, line: fmt.Sprintf("\x1b[31mline %d\x1b[0m", i)})
	}
	if len(m.run.out) != outputMax {
		t.Fatalf("%d lines kept, want %d", len(m.run.out), outputMax)
	}
	if last := m.run.out[len(m.run.out)-1]; last != "line 599" {
		t.Fatalf("last line %q", last)
	}
	for _, l := range m.run.out {
		if strings.Contains(l, "\x1b") {
			t.Fatalf("escape kept in %q", l)
		}
	}
}

func TestRunBusy(t *testing.T) {
	l := &fakeLauncher{}
	m := verifyModel(t, &fakeHistory{}, l)
	send(m, press("enter"), press("enter"))
	if len(l.starts) != 1 {
		t.Fatalf("%d starts, want 1", len(l.starts))
	}
	if !strings.Contains(content(m), i18n.T("ui.run.busy")) {
		t.Fatalf("no busy message:\n%s", content(m))
	}
}

func TestQuitDuringRunConfirm(t *testing.T) {
	l := &fakeLauncher{}
	m := verifyModel(t, &fakeHistory{}, l)
	send(m, press("enter"))
	if isQuit(send(m, press("q"))) {
		t.Fatal("q quit during a run without asking")
	}
	if !strings.Contains(content(m), i18n.T("ui.run.confirmstop")) {
		t.Fatalf("no confirmation:\n%s", content(m))
	}
	if isQuit(send(m, press("n"))) || l.procs[0].interrupted != 0 {
		t.Fatal("n stopped the run or quit")
	}
	send(m, press("q"), press("o"))
	if l.procs[0].interrupted != 1 {
		t.Fatalf("interrupted %d times, want 1", l.procs[0].interrupted)
	}
	if !isQuit(send(m, runDoneMsg{gen: m.run.gen, code: 130})) {
		t.Fatal("no quit once the stopped run ended")
	}
}

func TestStopWithCtrlCStays(t *testing.T) {
	l := &fakeLauncher{}
	m := verifyModel(t, &fakeHistory{}, l)
	send(m, press("enter"), press("ctrl+c"), press("o"))
	if l.procs[0].interrupted != 1 {
		t.Fatal("ctrl+c then o did not stop the run")
	}
	if isQuit(send(m, runDoneMsg{gen: m.run.gen, code: 130})) {
		t.Fatal("ctrl+c stop quit the screen")
	}
}

func TestKillAfterGrace(t *testing.T) {
	l := &fakeLauncher{}
	m := verifyModel(t, &fakeHistory{}, l)
	send(m, press("enter"), press("q"))
	if cmd := send(m, press("o")); cmd == nil {
		t.Fatal("no grace timer after the interrupt")
	}
	send(m, killMsg{gen: m.run.gen})
	if l.procs[0].killed != 1 {
		t.Fatalf("killed %d times, want 1", l.procs[0].killed)
	}
}

func TestStartFailure(t *testing.T) {
	l := &fakeLauncher{err: errors.New("no such file")}
	m := verifyModel(t, &fakeHistory{}, l)
	send(m, press("enter"))
	if m.run.running {
		t.Fatal("run marked running after a failed start")
	}
	if !strings.Contains(content(m), "no such file") {
		t.Fatalf("start error not shown:\n%s", content(m))
	}
	l.err = nil
	send(m, press("enter"))
	if len(l.starts) != 2 || !m.run.running {
		t.Fatal("could not start again after a failed start")
	}
}

// finish ends the run with code, as run id, and applies the load it asks for.
func finish(t *testing.T, m *Model, id string, code int) {
	t.Helper()
	l := m.o.Launcher.(*fakeLauncher)
	idFile := l.starts[len(l.starts)-1].args[2]
	if err := os.WriteFile(idFile, []byte(id+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := send(m, runDoneMsg{gen: m.run.gen, code: code})
	if cmd == nil {
		t.Fatal("no load after the run ended")
	}
	send(m, cmd())
}

func TestVerifySummary(t *testing.T) {
	log, err := filepath.Abs("../failsum/testdata/checks-vitest.log")
	if err != nil {
		t.Fatal(err)
	}
	one := 1
	h := &fakeHistory{
		runs: []record.RunInfo{{ID: "r1", Project: "repo", Kind: "verify", Code: &one}},
		logs: map[string]string{"r1": log},
	}
	m := verifyModel(t, h, &fakeLauncher{})
	send(m, press("enter"))
	finish(t, m, "r1", 1)
	view := content(m)
	if !strings.Contains(view, i18n.T("ui.failure.title")) {
		t.Fatalf("no failure block:\n%s", view)
	}
	block := view[strings.Index(view, i18n.T("ui.failure.title")):]
	if n := strings.Count(block, "\n  "); n > failureMax {
		t.Fatalf("%d summary lines, want at most %d", n, failureMax)
	}
}

func TestVerifyPassed(t *testing.T) {
	zero := 0
	h := &fakeHistory{runs: []record.RunInfo{{ID: "r2", Project: "repo", Kind: "verify", Code: &zero}}}
	m := verifyModel(t, h, &fakeLauncher{})
	send(m, press("enter"))
	finish(t, m, "r2", 0)
	if !strings.Contains(content(m), i18n.T("ui.verify.passed")) {
		t.Fatalf("no passed message:\n%s", content(m))
	}
}

var _ tea.Msg = runDoneMsg{}
