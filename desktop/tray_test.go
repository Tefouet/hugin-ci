package main

import (
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/desktop/services"
	"github.com/Tefouet/hugin-ci/internal/watch"
)

func TestTrayState(t *testing.T) {
	failed := watch.RunView{State: "failed"}
	passed := watch.RunView{State: "passed"}
	for _, tc := range []struct {
		name     string
		snapshot services.LiveState
		want     string
	}{
		{"empty", services.LiveState{}, "idle"},
		{"latest failed", services.LiveState{Recent: []watch.RunView{failed, passed}}, "failed"},
		{"older failure", services.LiveState{Recent: []watch.RunView{passed, failed}}, "idle"},
		{"running wins", services.LiveState{Running: []watch.RunView{{State: "running"}}, Recent: []watch.RunView{failed}}, "running"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := trayState(tc.snapshot); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestTrayEntriesStable(t *testing.T) {
	s := services.LiveState{Running: []watch.RunView{{Project: "api", State: "running", Checks: []watch.CheckView{{ID: "lint"}}}}}
	for _, project := range []string{"a", "b", "c", "d", "e", "f"} {
		s.Recent = append(s.Recent, watch.RunView{Project: project, State: "passed"})
	}
	roots := []string{"/repos/api"}
	before := trayEntries(s, roots)
	s.Running[0].Duration += time.Second
	s.Running[0].Checks[0].Elapsed += time.Second
	if after := trayEntries(s, roots); !slices.Equal(before, after) {
		t.Fatalf("clock changed entries: %v => %v", before, after)
	}
	if slices.Equal(before, trayEntries(s, nil)) {
		t.Fatal("removing a project must change its menu entry")
	}
	s.Recent[5].State = "failed"
	if !slices.Equal(before, trayEntries(s, roots)) {
		t.Fatal("a sixth recent run should not affect the menu")
	}
	s.Recent[0].State = "failed"
	if slices.Equal(before, trayEntries(s, roots)) {
		t.Fatal("a displayed result must change its menu entry")
	}
}

func TestTrayProjectLabels(t *testing.T) {
	roots := []string{"/one/client/api", "/two/client/api", "/two/other/api", "/two/web"}
	want := []string{"one/client/api", "two/client/api", "other/api", "web"}
	for i := range roots {
		roots[i] = filepath.FromSlash(roots[i])
		want[i] = filepath.FromSlash(want[i])
	}
	if labels := projectLabels(roots); !slices.Equal(labels, want) {
		t.Fatalf("labels %v, want %v", labels, want)
	}
}
