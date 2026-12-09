package scan

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/security"
)

func TestPlan(t *testing.T) {
	sec := make([]string, 0, len(security.Categories))
	for _, c := range security.Plan() {
		sec = append(sec, "security."+c)
	}
	measures := []string{"history", "complexity", "duplication", "deadcode", "coverage", "todos"}
	for _, tc := range []struct {
		profile  string
		security bool
		want     []string
	}{
		{"quick", false, append(slices.Clone(measures), "report")},
		{"full", false, append(append([]string{"checks"}, measures...), "report")},
		{"quick", true, append(append(slices.Clone(measures), sec...), "report")},
		{"release", false, append(append(append([]string{"checks"}, measures...), "outdated"), append(sec, "report")...)},
	} {
		if got := Plan(tc.profile, tc.security); !slices.Equal(got, tc.want) {
			t.Errorf("Plan(%s, %v) = %v, want %v", tc.profile, tc.security, got, tc.want)
		}
	}
	if len(sec) != 6 || sec[0] != "security.secrets" || sec[5] != "security.licenses" {
		t.Errorf("security phases %v", sec)
	}
}

func TestRunReportsProgress(t *testing.T) {
	i18n.Init("en")
	dir := goRepo(t)
	cfg := loadConfig(t, dir)
	cfg.Quality.Duplication = 0
	var events []Event
	o := quickOptions(&bytes.Buffer{})
	o.Out = t.TempDir()
	o.Security = true
	o.Progress = func(e Event) { events = append(events, e) }
	if _, _, err := Run(context.Background(), openRepo(t, dir), cfg, nil, "", o); err != nil {
		t.Fatal(err)
	}
	plan := Plan("quick", true)
	if len(events) < len(plan) {
		t.Fatalf("events %+v", events)
	}
	for i, ph := range plan {
		if e := events[i]; e.Phase != ph || e.Status != StatusPending || e.At.IsZero() {
			t.Fatalf("plan event %d = %+v, want %s pending", i, e, ph)
		}
	}
	last := map[string]Event{}
	var order []string
	for _, e := range events[len(plan):] {
		if !slices.Contains(plan, e.Phase) {
			t.Fatalf("phase %s not in the plan", e.Phase)
		}
		if e.Status == StatusRunning && !slices.Contains(order, e.Phase) {
			order = append(order, e.Phase)
		}
		last[e.Phase] = e
	}
	var ran []string
	for _, ph := range plan {
		if slices.Contains(order, ph) {
			ran = append(ran, ph)
		}
	}
	if !slices.Equal(order, ran) {
		t.Fatalf("phases ran in order %v, plan %v", order, plan)
	}
	for _, ph := range plan {
		e, ok := last[ph]
		if !ok || (e.Status != StatusDone && e.Status != StatusSkipped) {
			t.Errorf("phase %s ended %+v", ph, e)
		}
	}
	if e := last["todos"]; e.Status != StatusDone || e.Count != 1 {
		t.Errorf("todos %+v", e)
	}
	if e := last["duplication"]; e.Status != StatusSkipped || !strings.Contains(e.Detail, "quality.duplication: 0") {
		t.Errorf("duplication %+v", e)
	}
	// noTools hides every security tool: their categories are skipped with the reason.
	if e := last["security.deps"]; e.Status != StatusSkipped || e.Detail == "" {
		t.Errorf("security.deps %+v", e)
	}
	if e := last["report"]; e.Status != StatusDone {
		t.Errorf("report %+v", e)
	}
}

func TestProgressNilAndFailure(t *testing.T) {
	var p *progress
	p.plan([]string{"report"})
	p.start("report")
	p.fail(errors.New("x"))
	if newProgress(nil) != nil {
		t.Fatal("a nil callback must give a nil progress")
	}
	var got []Event
	p = newProgress(func(e Event) { got = append(got, e) })
	p.start("report")
	p.fail(errors.New("disk full"))
	p.fail(errors.New("twice"))
	if len(got) != 2 || got[1].Status != StatusFailed || got[1].Detail != "disk full" || got[1].Phase != "report" {
		t.Fatalf("events %+v", got)
	}
}
