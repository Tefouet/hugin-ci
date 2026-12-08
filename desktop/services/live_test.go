package services

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/internal/record"
)

func openWriter(t *testing.T, dir string) *record.Store {
	t.Helper()
	s, err := record.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func begin(t *testing.T, s *record.Store, meta record.Meta) *record.Run {
	t.Helper()
	r, err := s.Begin(meta)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func finish(t *testing.T, r *record.Run, code int) {
	t.Helper()
	if err := r.Finish(code); err != nil {
		t.Fatal(err)
	}
}

func TestLiveNoHistoryThenStore(t *testing.T) {
	dir := t.TempDir()
	live := NewLive(dir, record.PIDAlive, time.Now)
	defer live.Close()
	first, _ := live.Tick()
	if !first.NoHistory || first.Error != "" {
		t.Fatalf("before store creation: %+v", first)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("reader created files: %v, %v", entries, err)
	}

	r := begin(t, openWriter(t, dir), record.Meta{Project: "api"})
	defer finish(t, r, 0)
	s, changed := live.Tick()
	if !changed || s.NoHistory || s.Error != "" || len(s.Running) != 1 || s.Running[0].ID != r.ID {
		t.Fatalf("after store creation: %+v, changed=%v", s, changed)
	}
	if !reflect.DeepEqual(live.Current(), s) {
		t.Fatal("Current missed the new run")
	}
}

func TestLiveIdleNoChange(t *testing.T) {
	dir := t.TempDir()
	store := openWriter(t, dir)
	now := time.Now()
	live := NewLive(dir, record.PIDAlive, func() time.Time { return now })
	defer live.Close()
	live.Tick()
	now = now.Add(5 * time.Second)
	if _, changed := live.Tick(); changed {
		t.Fatal("idle clock tick reported a change")
	}

	r := begin(t, store, record.Meta{})
	r.Event("go", record.StatusStarted, "")
	now = time.Now()
	s, changed := live.Tick()
	if !changed || len(s.Running) != 1 || len(s.Running[0].Checks) != 1 || s.Running[0].Checks[0].Started.IsZero() {
		t.Fatalf("start: %+v, changed=%v", s, changed)
	}
	now = now.Add(5 * time.Second)
	if s, changed := live.Tick(); changed || s.Running[0].Checks[0].Elapsed < 5*time.Second {
		t.Fatalf("elapsed time: %+v, changed=%v", s, changed)
	}
	r.Event("go", record.StatusPassed, "")
	if s, changed := live.Tick(); !changed || s.Running[0].Checks[0].Status != record.StatusPassed {
		t.Fatalf("check completion: %+v, changed=%v", s, changed)
	}
	finish(t, r, 0)
	if s, changed := live.Tick(); !changed || len(s.Recent) != 1 || s.Recent[0].State != "passed" || s.Recent[0].End.IsZero() {
		t.Fatalf("run completion: %+v, changed=%v", s, changed)
	}
}

func TestLiveReplacedDirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires renaming an open database directory")
	}
	for _, missingTick := range []bool{false, true} {
		t.Run(fmt.Sprintf("pollWhileMissing=%t", missingTick), func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "data")
			old := begin(t, openWriter(t, dir), record.Meta{Project: "old"})
			finish(t, old, 0)
			live := NewLive(dir, record.PIDAlive, time.Now)
			defer live.Close()
			if s, _ := live.Tick(); len(s.Recent) != 1 || s.Recent[0].ID != old.ID {
				t.Fatalf("original snapshot: %+v", s)
			}
			if err := os.Rename(dir, dir+"-old"); err != nil {
				t.Fatal(err)
			}
			if missingTick {
				if s, changed := live.Tick(); !changed || !s.NoHistory || s.Error != "" {
					t.Fatalf("missing database: %+v", s)
				}
			}
			newRun := begin(t, openWriter(t, dir), record.Meta{Project: "new"})
			finish(t, newRun, 0)
			if s, changed := live.Tick(); !changed || len(s.Recent) != 1 || s.Recent[0].ID != newRun.ID {
				t.Fatalf("replacement snapshot: %+v", s)
			}
		})
	}
}

func TestLiveEmptyDataDir(t *testing.T) {
	live := NewLive("", record.PIDAlive, time.Now)
	defer live.Close()
	if s, _ := live.Tick(); s.Error == "" || s.NoHistory {
		t.Fatalf("invalid data directory: %+v", s)
	}
}
