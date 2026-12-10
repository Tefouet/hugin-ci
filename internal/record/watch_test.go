package record

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestStateRule(t *testing.T) {
	zero, one := 0, 1
	alive := func(int) bool { return true }
	dead := func(int) bool { return false }
	cases := []struct {
		ri    RunInfo
		alive func(int) bool
		want  string
	}{
		{RunInfo{Code: &zero}, dead, "passed"},
		{RunInfo{Code: &zero, Skipped: true}, dead, "skipped"},
		{RunInfo{Code: &one}, dead, "failed"},
		{RunInfo{PID: 42}, alive, "running"},
		{RunInfo{PID: 42}, dead, "interrupted"},
	}
	for _, c := range cases {
		if got := c.ri.State(c.alive); got != c.want {
			t.Errorf("State(%+v) = %q, want %q", c.ri, got, c.want)
		}
	}
}

func TestPIDAlive(t *testing.T) {
	if !PIDAlive(os.Getpid()) {
		t.Error("the current process should be alive")
	}
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	if PIDAlive(cmd.Process.Pid) {
		t.Error("a reaped child should be dead")
	}
	if PIDAlive(0) || PIDAlive(-1) {
		t.Error("non-positive PIDs are never alive")
	}
}

func TestOpenReadOnlyMissing(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "none")
	for _, path := range []string{missing, dir} {
		if s, err := OpenReadOnly(path); !errors.Is(err, ErrNoHistory) {
			t.Fatalf("OpenReadOnly(%q) = %v, %v", path, s, err)
		}
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("missing history created entries: %v, %v", entries, err)
	}
}

func TestOpenReadOnlyDuringInitialization(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "history.db")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := OpenReadOnly(dir)
	if s != nil {
		defer s.Close()
	}
	if !errors.Is(err, ErrNoHistory) {
		t.Fatalf("before schema creation: got %v, want ErrNoHistory", err)
	}
	writer, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	reader, err := OpenReadOnly(dir)
	if err != nil {
		t.Fatalf("after schema creation: %v", err)
	}
	defer reader.Close()
}

func TestOpenReadOnlyNoWrites(t *testing.T) {
	writer := openStore(t)
	r, err := writer.Begin(Meta{Project: "demo"})
	if err != nil {
		t.Fatal(err)
	}
	r.Event("", StatusSkipped, "")
	if err := r.Finish(0); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	reader, err := OpenReadOnly(writer.dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	runs, err := reader.Active("", 1, time.Now())
	if err != nil || len(runs) != 1 || runs[0].ID != r.ID || !runs[0].Skipped {
		t.Fatalf("Active = %+v, %v", runs, err)
	}
	var timeout int
	if err := reader.db.QueryRow("PRAGMA busy_timeout").Scan(&timeout); err != nil || timeout != 2000 {
		t.Fatalf("busy_timeout = %d, %v", timeout, err)
	}
	if _, err := reader.db.Exec("INSERT INTO runs(id) VALUES ('other')"); err == nil {
		t.Fatal("insert into read-only store succeeded")
	}
}

func TestReadOnlyBesideWriter(t *testing.T) {
	writer := openStore(t)
	reader, err := OpenReadOnly(writer.dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()

	// Pin a read snapshot on one connection. Poll on the other while the
	// hook commits, so even a fast writer must complete beside a reader.
	reader.db.SetMaxOpenConns(2)
	snapshot, err := reader.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	var count int
	if err := snapshot.QueryRow("SELECT count(*) FROM runs").Scan(&count); err != nil {
		snapshot.Rollback()
		t.Fatal(err)
	}
	deadline := time.After(2500 * time.Millisecond)

	done := make(chan error, 1)
	go func() {
		defer close(done)
		r, err := writer.Begin(Meta{})
		if err != nil {
			done <- err
			return
		}
		for range 50 {
			r.Event("go", StatusStarted, "")
		}
		done <- r.Finish(7)
	}()
	defer func() {
		snapshot.Rollback()
		<-done
	}()

	writerFinished := false
	for {
		runs, err := reader.Active("", 1, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if len(runs) > 0 {
			events, err := reader.Events([]string{runs[0].ID})
			if err != nil {
				t.Fatal(err)
			}
			if writerFinished {
				if runs[0].Code == nil || *runs[0].Code != 7 || len(events) != 50 {
					t.Fatalf("incomplete result: run = %+v, events = %d", runs[0], len(events))
				}
				return
			}
		} else if writerFinished {
			t.Fatal("finished run missing from reader")
		}
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
			writerFinished = true
		case <-deadline:
			t.Fatal("reader and writer exceeded the busy timeout allowance")
		default:
		}
	}
}

func insertWatchRun(t *testing.T, s *Store, id, project string, started, ended time.Time) {
	t.Helper()
	var end, code any
	if !ended.IsZero() {
		end, code = unix(ended), 0
	}
	if _, err := s.db.Exec("INSERT INTO runs(id,project,started,ended,code) VALUES(?,?,?,?,?)", id, project, unix(started), end, code); err != nil {
		t.Fatal(err)
	}
}

func insertWatchEvent(t *testing.T, s *Store, id string, at time.Time, status Status) {
	t.Helper()
	check := "go"
	if status == StatusSkipped {
		check = "" // the bypass event has no check ID
	}
	if _, err := s.db.Exec("INSERT INTO events(run_id,at,check_id,status,reason) VALUES(?,?,?,?,?)", id, unix(at), check, status, "detail"); err != nil {
		t.Fatal(err)
	}
}

func TestActive(t *testing.T) {
	s := openStore(t)
	now := time.Now().Truncate(time.Second)
	insertWatchRun(t, s, "active", "p", now, time.Time{})
	insertWatchRun(t, s, "stale", "p", now.Add(-25*time.Hour), time.Time{})
	for i := range 7 {
		insertWatchRun(t, s, fmt.Sprint(i), "p", now.Add(-time.Duration(10-i)*time.Hour), now.Add(-time.Duration(i+1)*time.Minute))
	}
	runs, err := s.Active("", 5, now)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, r := range runs {
		ids = append(ids, r.ID)
	}
	if !slices.Equal(ids, []string{"active", "0", "1", "2", "3", "4"}) {
		t.Fatalf("Active IDs = %v", ids)
	}
}

func TestActiveProjectFilter(t *testing.T) {
	s := openStore(t)
	now := time.Now()
	for i, project := range []string{"Web_App", "web-api", "50%", "École", "hugin-ci"} {
		at := now.Add(time.Duration(i) * time.Second)
		insertWatchRun(t, s, project, project, at, at)
	}
	for _, tc := range []struct {
		filter string
		limit  int
		want   []string
	}{
		{"WEB_", 1, []string{"Web_App"}}, {"web", 2, []string{"web-api", "Web_App"}},
		{"%", 1, []string{"50%"}}, {"éco", 1, []string{"École"}},
	} {
		runs, err := s.Active(tc.filter, tc.limit, now)
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, r := range runs {
			ids = append(ids, r.ID)
		}
		if !slices.Equal(ids, tc.want) {
			t.Errorf("filter %q: got %v, want %v", tc.filter, ids, tc.want)
		}
	}
}

func TestActiveLastActivity(t *testing.T) {
	s := openStore(t)
	now := time.Now().Truncate(time.Second)
	want := map[string]time.Time{"with": now.Add(40 * time.Second), "without": now, "earlier": now}
	for id := range want {
		insertWatchRun(t, s, id, "p", now, time.Time{})
	}
	insertWatchEvent(t, s, "with", want["with"], StatusStarted)
	insertWatchEvent(t, s, "earlier", now.Add(-time.Minute), StatusStarted)
	runs, err := s.Active("", 0, now)
	if err != nil || len(runs) != len(want) {
		t.Fatalf("Active = %v, %v", runs, err)
	}
	for _, r := range runs {
		if !r.LastActivity.Equal(want[r.ID]) {
			t.Errorf("%s last activity = %v, want %v", r.ID, r.LastActivity, want[r.ID])
		}
	}
}

func TestEventsAndAfter(t *testing.T) {
	s := openStore(t)
	now := time.Now().Truncate(time.Second)
	insertWatchRun(t, s, "a", "Web_App", now, time.Time{})
	insertWatchRun(t, s, "b", "web-api", now, time.Time{})
	insertWatchRun(t, s, "old", "Web_App", now.Add(-25*time.Hour), time.Time{})
	for _, id := range []string{"a", "b", "a", "b", "old", "a"} {
		insertWatchEvent(t, s, id, now, StatusStarted)
	}
	if events, err := (&Store{}).Events(nil); events != nil || err != nil {
		t.Fatalf("empty Events = %v, %v", events, err)
	}
	all, err := s.Events([]string{"a", "b", "old"})
	if err != nil || len(all) != 5 {
		t.Fatalf("Events = %v, %v", all, err)
	}
	for i, e := range all {
		if i > 0 && e.Seq <= all[i-1].Seq {
			t.Fatalf("unordered events: %v", all)
		}
		if e.Check != "go" || e.Status != StatusStarted || e.Reason != "detail" || !e.At.Equal(now) {
			t.Fatalf("event = %+v", e)
		}
	}
	a, err := s.Events([]string{"a"})
	if err != nil || !slices.Equal(a, []Event{all[0], all[2], all[4]}) || a[0].RunID != "a" {
		t.Fatalf("Events(a) = %v, %v", a, err)
	}
	for filter, want := range map[string][]Event{"": all[3:], "WEB_": all[4:]} {
		got, err := s.EventsAfter(all[2].Seq, filter)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("EventsAfter(%q) = %v, %v, want %v", filter, got, err, want)
		}
	}
}

func TestLastEventSeqBefore(t *testing.T) {
	s := openStore(t)
	start := time.Unix(100, 0)
	if got, err := s.LastEventSeqBefore(start); err != nil || got != 0 {
		t.Fatalf("empty cursor = %d, %v", got, err)
	}
	if _, err := s.db.Exec("INSERT INTO events(rowid,at) VALUES (7,98), (31,99), (32,100), (43,101)"); err != nil {
		t.Fatal(err)
	}
	if got, err := s.LastEventSeqBefore(start); err != nil || got != 31 {
		t.Fatalf("cursor = %d, %v; want 31", got, err)
	}
}

func TestJobSkippedEventDoesNotSkipRun(t *testing.T) {
	s := openStore(t)
	r, err := s.Begin(Meta{Project: "demo"})
	if err != nil {
		t.Fatal(err)
	}
	r.Event("build", StatusPlanned, "")
	r.Event("lint", StatusSkipped, "Not selected (--job build)")
	r.Event("build", StatusPassed, "")
	if err := r.Finish(0); err != nil {
		t.Fatal(err)
	}
	runs, err := s.List(1)
	if err != nil || len(runs) != 1 {
		t.Fatalf("List = %+v, %v", runs, err)
	}
	if got := runs[0].State(func(int) bool { return false }); got != "passed" || runs[0].Skipped {
		t.Fatalf("State = %q, Skipped = %v, want passed", got, runs[0].Skipped)
	}
}
