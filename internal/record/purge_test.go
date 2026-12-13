package record

import (
	"fmt"
	"os"
	"testing"
)

func TestClearHistoryKeepsRunningRuns(t *testing.T) {
	s := openStore(t)
	done, err := s.Begin(Meta{Project: "p", Kind: "pre-push"})
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprint(done.Output(), "finished log")
	done.Event("gitleaks", StatusPassed, "")
	if err := done.Finish(0); err != nil {
		t.Fatal(err)
	}
	running, err := s.Begin(Meta{Project: "p", Kind: "workflow"})
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprint(running.Output(), "live log")
	if err := s.MarkPassed("k"); err != nil {
		t.Fatal(err)
	}

	u, err := s.Usage()
	if err != nil || u.Runs != 1 || u.LogBytes == 0 || u.Passed != 1 {
		t.Fatalf("usage %+v, err %v", u, err)
	}
	if !s.Running(func(int) bool { return true }) || s.Running(func(int) bool { return false }) {
		t.Fatal("running run not seen, or a dead one seen")
	}

	n, err := s.ClearHistory()
	if err != nil || n != 1 {
		t.Fatalf("cleared %d, err %v", n, err)
	}
	list, _ := s.List(10)
	if len(list) != 1 || list[0].ID != running.ID {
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
