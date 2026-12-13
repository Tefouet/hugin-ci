package record

import (
	"fmt"
	"os"
	"testing"
)

// storeWithRuns holds a finished run, a running one and a passed check.
func storeWithRuns(t *testing.T) (s *Store, done, running *Run) {
	t.Helper()
	s = openStore(t)
	done, err := s.Begin(Meta{Project: "p", Kind: "pre-push"})
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprint(done.Output(), "finished log")
	done.Event("gitleaks", StatusPassed, "")
	if err := done.Finish(0); err != nil {
		t.Fatal(err)
	}
	if running, err = s.Begin(Meta{Project: "p", Kind: "workflow"}); err != nil {
		t.Fatal(err)
	}
	fmt.Fprint(running.Output(), "live log")
	if err := s.MarkPassed("k"); err != nil {
		t.Fatal(err)
	}
	return s, done, running
}

func TestUsageAndRunning(t *testing.T) {
	s, _, _ := storeWithRuns(t)
	if u, err := s.Usage(); err != nil || u.Runs != 1 || u.LogBytes == 0 || u.Passed != 1 {
		t.Fatalf("usage %+v, err %v", u, err)
	}
	if !s.Running(func(int) bool { return true }) || s.Running(func(int) bool { return false }) {
		t.Fatal("running run not seen, or a dead one seen")
	}
}

func TestClearHistoryKeepsRunningRuns(t *testing.T) {
	s, done, running := storeWithRuns(t)
	if n, err := s.ClearHistory(); err != nil || n != 1 {
		t.Fatalf("cleared %d, err %v", n, err)
	}
	if list, _ := s.List(10); len(list) != 1 || list[0].ID != running.ID {
		t.Fatalf("left %+v", list)
	}
	if _, err := os.Stat(s.logFile(done.ID)); !os.IsNotExist(err) {
		t.Fatalf("finished log still there: %v", err)
	}
	if _, err := os.Stat(s.logFile(running.ID)); err != nil {
		t.Fatalf("running log removed: %v", err)
	}
	if !s.Passed("k") {
		t.Fatal("history purge emptied the result cache")
	}
}

func TestPurgeOnAClosedStore(t *testing.T) {
	s, _, _ := storeWithRuns(t)
	s.Close()
	if _, err := s.Usage(); err == nil {
		t.Error("usage")
	}
	if _, err := s.ClearHistory(); err == nil {
		t.Error("history")
	}
	if _, err := s.ClearPassed(); err == nil {
		t.Error("results")
	}
	if s.Running(func(int) bool { return true }) {
		t.Error("running")
	}
}

func TestClearPassed(t *testing.T) {
	s := openStore(t)
	for _, k := range []string{"a", "b"} {
		if err := s.MarkPassed(k); err != nil {
			t.Fatal(err)
		}
	}
	n, err := s.ClearPassed()
	if err != nil || n != 2 || s.Passed("a") {
		t.Fatalf("cleared %d, err %v", n, err)
	}
}
