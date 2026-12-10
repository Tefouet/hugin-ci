package tui

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/raven"
	"github.com/Tefouet/hugin-ci/internal/record"
	"github.com/Tefouet/hugin-ci/internal/watch"
)

func openHome(t *testing.T, h *fakeHistory) *Model {
	t.Helper()
	m := testModel(t, Options{Root: "/x/optistore", Project: "optistore", Branch: "main", History: h, Now: func() time.Time { return t0 }})
	send(m, m.loadHome()())
	return m
}

func TestHomeShowsRecentRuns(t *testing.T) {
	runs := sampleRuns()
	for i := range 6 {
		r := runs[1]
		r.ID, r.Branch = "x"+string(rune('a'+i)), "b"+string(rune('a'+i))
		runs = append(runs, r)
	}
	m := openHome(t, &fakeHistory{runs: runs})
	view := content(m)
	if strings.Contains(view, "other") {
		t.Fatalf("another project's run on the home screen:\n%s", view)
	}
	if n := strings.Count(view, "✓ optistore") + strings.Count(view, "✗ optistore"); n != homeRuns {
		t.Fatalf("%d project runs shown, want %d:\n%s", n, homeRuns, view)
	}
	for k, tab := range map[string]Tab{"v": TabVerify, "w": TabWorkflows, "h": TabHistory} {
		send(m, press(k))
		if m.tab != tab {
			t.Fatalf("%q opened tab %d, want %d", k, m.tab, tab)
		}
		send(m, press("1"))
	}
}

func TestHomeRavenFollowsLastRun(t *testing.T) {
	m := openHome(t, &fakeHistory{runs: sampleRuns()})
	if m.state != raven.Failed {
		t.Fatalf("raven %v after a failed run, want Failed", m.state)
	}
	running := sampleRuns()
	running[0].Code, running[0].Ended, running[0].PID = nil, time.Time{}, -1
	m = openHome(t, &fakeHistory{runs: running})
	if m.state == raven.Failed || m.state == raven.Passed {
		t.Fatalf("raven %v for an unfinished run", m.state)
	}
	m = openHome(t, &fakeHistory{})
	if m.state != raven.Idle {
		t.Fatalf("raven %v without runs, want Idle", m.state)
	}
}

func TestHomeBigRaven(t *testing.T) {
	m := openHome(t, &fakeHistory{})
	w, _ := raven.Dims(raven.Large)
	if !strings.Contains(content(m), strings.TrimRight(raven.Frame(raven.Idle, 0, raven.Large, false)[3], " ")[:w/2]) {
		t.Fatalf("large raven missing:\n%s", content(m))
	}
}

func TestLiveRendersWatch(t *testing.T) {
	runs := sampleRuns()
	events := []record.Event{{RunID: "r3", Check: "lint", Status: record.StatusFailed, At: t0.Add(-150 * time.Second)}}
	h := &fakeHistory{runs: runs, liveEvents: events}
	m := testModel(t, Options{History: h, Now: func() time.Time { return t0 }})
	apply(t, m, send(m, press("5")))
	var want bytes.Buffer
	watch.RenderScreen(&want, watch.Build(runs, events, t0, record.PIDAlive), 100, false)
	view := content(m)
	for _, line := range strings.Split(strings.TrimRight(want.String(), "\n"), "\n") {
		if !strings.Contains(view, strings.TrimRight(line, " ")) {
			t.Fatalf("live view misses %q:\n%s", line, view)
		}
	}
}

func TestEmptyHistoryHomeAndLive(t *testing.T) {
	h := &fakeHistory{err: record.ErrNoHistory}
	m := openHome(t, h)
	if !strings.Contains(content(m), i18n.T("ui.history.empty")) {
		t.Fatalf("home without the empty message:\n%s", content(m))
	}
	apply(t, m, send(m, press("5")))
	if !strings.Contains(content(m), i18n.T("ui.history.empty")) {
		t.Fatalf("live without the empty message:\n%s", content(m))
	}
}

func TestRefreshCadence(t *testing.T) {
	m := testModel(t, Options{Root: "/repo"})
	if d := m.refreshEvery(); d != slowRefresh {
		t.Fatalf("idle refresh %v, want %v", d, slowRefresh)
	}
	send(m, press("5"))
	if d := m.refreshEvery(); d != fastRefresh {
		t.Fatalf("live refresh %v, want %v", d, fastRefresh)
	}
	send(m, press("2"), press("enter"))
	if d := m.refreshEvery(); d != fastRefresh {
		t.Fatalf("refresh during a run %v, want %v", d, fastRefresh)
	}
}
