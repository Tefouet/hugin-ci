package record

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestHistoryFiltersBeforePaging(t *testing.T) {
	s := openStore(t)
	start := time.Unix(1700000000, 0)
	for i := range 3 {
		insertWatchRun(t, s, fmt.Sprint(i), "old", start, time.Time{})
	}
	for i := range 150 {
		insertWatchRun(t, s, fmt.Sprintf("passed-%d", i), "new", start.Add(time.Hour), start.Add(2*time.Hour))
	}
	dead := func(int) bool { return false }
	for _, limit := range []int{100, 3} {
		got, next, err := s.History(HistoryQuery{Result: "interrupted", Limit: limit}, dead)
		if err != nil || len(got) != 3 || next != nil {
			t.Fatalf("limit %d: got %d runs, next %+v, err %v", limit, len(got), next, err)
		}
		for i, run := range got {
			if run.ID != fmt.Sprint(2-i) {
				t.Fatalf("row %d: got %q", i, run.ID)
			}
		}
	}
}

func TestHistoryCursorStable(t *testing.T) {
	s := openStore(t)
	start := time.Unix(1770000000, 123456789)
	for i := range 250 {
		at := start.Add(time.Duration(i/7) * time.Second)
		insertWatchRun(t, s, fmt.Sprintf("%03d", i), "p", at, at)
	}
	q := HistoryQuery{Limit: 100}
	index := 249
	for _, size := range []int{100, 100, 50} {
		rows, next, err := s.History(q, PIDAlive)
		if err != nil || len(rows) != size {
			t.Fatalf("page: got %d rows, err %v, want %d", len(rows), err, size)
		}
		for _, run := range rows {
			if run.ID != fmt.Sprintf("%03d", index) {
				t.Fatalf("row %d: got %s", index, run.ID)
			}
			index--
		}
		last := rows[size-1]
		if index < 0 {
			if next != nil {
				t.Fatalf("unexpected final cursor %+v", next)
			}
		} else if next == nil || next.ID != last.ID || !next.Started.Equal(last.Started) {
			t.Fatalf("after %s: cursor %+v", last.ID, next)
		}
		q.After = next
	}
}

func TestHistorySearch(t *testing.T) {
	s := openStore(t)
	if _, err := s.db.Exec(`INSERT INTO runs(id,project,branch,started,pid) VALUES
		('a','my-api','main',1,8), ('b','cli','feat/api',2,8), ('c','web','main',3,8)`); err != nil {
		t.Fatal(err)
	}
	got, next, err := s.History(HistoryQuery{Search: "API", Limit: 100}, func(int) bool { return true })
	if err != nil || len(got) != 2 || got[0].ID != "b" || got[1].ID != "a" || next != nil {
		t.Fatalf("got %+v, next %+v, err %v", got, next, err)
	}
}

func TestRunByID(t *testing.T) {
	s := openStore(t)
	insertWatchRun(t, s, "abcd", "project", time.Now(), time.Time{})
	got, err := s.Run("abcd")
	if err != nil || got.ID != "abcd" || got.Project != "project" {
		t.Fatalf("Run = %+v, %v", got, err)
	}
	for _, id := range []string{"abc", "missing"} {
		if _, err := s.Run(id); !errors.Is(err, ErrNoRun) {
			t.Errorf("Run(%q): got %v, want ErrNoRun", id, err)
		}
	}
}

func TestHistoryResultStates(t *testing.T) {
	s := openStore(t)
	if _, err := s.db.Exec(`INSERT INTO runs(id,started,code,pid) VALUES
		('live',5,NULL,42), ('dead',4,NULL,12), ('ok',3,0,12), ('bypass',2,0,12), ('bad',1,7,12)`); err != nil {
		t.Fatal(err)
	}
	insertWatchEvent(t, s, "bypass", time.Unix(2, 0), StatusSkipped)
	alive := func(pid int) bool { return pid == 42 }
	for _, tc := range []struct{ result, wantID string }{
		{"passed", "ok"}, {"failed", "bad"}, {"skipped", "bypass"}, {"interrupted", "dead"},
	} {
		runs, next, err := s.History(HistoryQuery{Result: tc.result, Limit: 1}, alive)
		if err != nil || len(runs) != 1 || runs[0].ID != tc.wantID || next != nil {
			t.Errorf("%s: runs %+v, next %+v, err %v", tc.result, runs, next, err)
		}
	}
	runs, _, err := s.History(HistoryQuery{Result: "running", Limit: 10}, alive)
	if err != nil || len(runs) != 0 {
		t.Fatalf("running runs belong only in unfiltered results: got %+v, %v", runs, err)
	}
}

func TestHistoryCursorFractionalSecond(t *testing.T) {
	s := openStore(t)
	at := time.Unix(123, 2)
	for _, id := range []string{"a", "b"} {
		insertWatchRun(t, s, id, "p", at, at)
	}
	_, next, err := s.History(HistoryQuery{Limit: 1}, PIDAlive)
	if err != nil || next == nil {
		t.Fatalf("first page cursor %+v, err %v", next, err)
	}
	got, next, err := s.History(HistoryQuery{Limit: 1, After: next}, PIDAlive)
	if err != nil || len(got) != 1 || got[0].ID != "a" || next != nil {
		t.Fatalf("second page %+v, cursor %+v, err %v", got, next, err)
	}
}
