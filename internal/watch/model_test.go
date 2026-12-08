package watch

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/internal/record"
)

func TestBuildRunning(t *testing.T) {
	now := time.Unix(1000, 0)
	start := now.Add(-30 * time.Second)
	runs := []record.RunInfo{
		{ID: "older", Started: start.Add(-time.Minute), PID: 10},
		{ID: "live", Project: "hugin", Branch: "main", Kind: "verify", Started: start, PID: 11},
	}
	events := []record.Event{
		{RunID: "live", Check: "go", Status: record.StatusPlanned, At: start},
		{RunID: "live", Check: "node", Status: record.StatusStarted, At: start},
		{RunID: "live", Check: "quality", Status: record.StatusPlanned, At: start},
		{RunID: "live", Check: "go", Status: record.StatusStarted, At: now.Add(-18 * time.Second)},
		{RunID: "older", Check: "go", Status: record.StatusFailed, At: now},
		{RunID: "live", Check: "node", Status: record.StatusPassed, At: start.Add(12400 * time.Millisecond)},
	}
	got := Build(runs, events, now, func(pid int) bool { return pid == 10 || pid == 11 })
	if !got.Now.Equal(now) || len(got.Recent) != 0 || len(got.Running) != 2 || got.Running[1].ID != "older" {
		t.Fatalf("unexpected snapshot: %+v", got)
	}
	want := RunView{
		ID: "live", Project: "hugin", Branch: "main", Kind: "verify", State: "running",
		Started: start, Duration: 30 * time.Second, HasDuration: true,
		Checks: []CheckView{
			{ID: "go", Status: record.StatusStarted, Started: now.Add(-18 * time.Second), Elapsed: 18 * time.Second},
			{ID: "node", Status: record.StatusPassed, Started: start, Elapsed: 12400 * time.Millisecond, Final: true},
			{ID: "quality", Status: record.StatusPlanned},
		},
	}
	if !reflect.DeepEqual(got.Running[0], want) {
		t.Errorf("running view = %+v, want %+v", got.Running[0], want)
	}
}

func TestBuildInterrupted(t *testing.T) {
	start := time.Unix(1000, 0)
	last := start.Add(40 * time.Second)
	runs := []record.RunInfo{{ID: "lost", Started: start, LastActivity: last}}
	events := []record.Event{{RunID: "lost", At: last, Check: "go", Status: record.StatusStarted}}
	got := Build(runs, events, last.Add(time.Minute), func(int) bool { return false })
	if len(got.Running) != 0 || len(got.Recent) != 1 {
		t.Fatalf("unexpected snapshot: %+v", got)
	}
	run := got.Recent[0]
	if run.State != "interrupted" || !run.End.Equal(last) || run.HasDuration {
		t.Errorf("interrupted view = %+v", run)
	}
}

func TestBuildRecentOrderAndCap(t *testing.T) {
	start := time.Unix(1000, 0)
	code := 0
	runs := []record.RunInfo{{ID: "lost", Started: start, LastActivity: start.Add(45 * time.Second)}}
	for i, id := range []string{"a", "b", "c", "d", "e", "f"} {
		end := start.Add(time.Duration(i+1) * 10 * time.Second)
		runs = append(runs, record.RunInfo{ID: id, Started: start, Ended: end, Code: &code})
	}
	got := Build(runs, nil, start.Add(time.Hour), func(int) bool { return false })
	var ids []string
	for _, run := range got.Recent {
		ids = append(ids, run.ID)
	}
	if want := []string{"f", "e", "lost", "d", "c"}; !slices.Equal(ids, want) {
		t.Fatalf("recent IDs = %v, want %v", ids, want)
	}
	if run := got.Recent[0]; run.State != "passed" || !run.HasDuration || run.Duration != time.Minute || !run.End.Equal(start.Add(time.Minute)) {
		t.Errorf("finished view = %+v", run)
	}
}

func TestBuildCached(t *testing.T) {
	start := time.Unix(1000, 0)
	runs := []record.RunInfo{{ID: "r", Started: start}}
	events := []record.Event{
		{RunID: "r", Check: "go", Status: record.StatusPlanned, At: start},
		{RunID: "r", Check: "go", Status: record.StatusCached, At: start.Add(time.Second)},
	}
	got := Build(runs, events, start.Add(time.Minute), func(int) bool { return true })
	want := []CheckView{{ID: "go", Status: record.StatusCached, Final: true}}
	if len(got.Running) != 1 || !slices.Equal(got.Running[0].Checks, want) {
		t.Errorf("running = %+v, want checks %+v", got.Running, want)
	}
}

func TestBuildIgnoresEmptyCheck(t *testing.T) {
	start := time.Unix(1000, 0)
	code := 0
	runs := []record.RunInfo{{ID: "r", Started: start, Ended: start, Code: &code, Skipped: true}}
	events := []record.Event{{RunID: "r", Status: record.StatusSkipped, At: start}}
	got := Build(runs, events, start, func(int) bool { return false })
	if len(got.Recent) != 1 || got.Recent[0].State != "skipped" || len(got.Recent[0].Checks) != 0 {
		t.Errorf("expected a skipped run without checks, got %+v", got.Recent)
	}
}
