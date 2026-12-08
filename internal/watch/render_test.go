package watch

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/record"
)

func sketch() Snapshot {
	now := time.Date(2026, 12, 8, 14, 2, 31, 0, time.Local)
	return Snapshot{
		Now: now,
		Running: []RunView{{Project: "hugin-ci", Branch: "main", Kind: "pre-push", State: "running", Duration: 42 * time.Second,
			Checks: []CheckView{
				{ID: "actionlint", Status: record.StatusPassed, Final: true, Elapsed: 340 * time.Millisecond},
				{ID: "go", Status: record.StatusStarted, Elapsed: 18 * time.Second},
				{ID: "quality", Status: record.StatusPlanned},
			}}},
		Recent: []RunView{{Project: "api", Branch: "main", Kind: "pre-push", State: "failed", End: now.Add(-11 * time.Minute), Duration: 34 * time.Second, HasDuration: true}},
	}
}

func TestScreenSketch(t *testing.T) {
	i18n.Init("en")
	var out strings.Builder
	RenderScreen(&out, sketch(), 80, false)
	for _, want := range []string{"1 running · refreshed 14:02:31", "● hugin-ci  main  pre-push  0:42", "    ● go           running 0:18", "300ms", "○ quality", "\n\nRecent\n", "✗ api", "failed", "34s", "13:51"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in frame:\n%s", want, &out)
		}
	}
	if strings.Contains(out.String(), "\x1b") {
		t.Errorf("escape in plain frame: %q", &out)
	}
}

func TestScreenColor(t *testing.T) {
	i18n.Init("en")
	var out strings.Builder
	RenderScreen(&out, sketch(), 80, true)
	for _, want := range []string{"\x1b[32m✓\x1b[0m", "\x1b[31m✗\x1b[0m", "\x1b[33m●\x1b[0m"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in %q", want, &out)
		}
	}
}

func TestScreenWidth(t *testing.T) {
	i18n.Init("fr")
	s := sketch()
	s.Running[0].Project = strings.Repeat("été", 30)
	s.Running[0].Branch = strings.Repeat("à", 30)
	var out strings.Builder
	RenderScreen(&out, s, 30, false)
	for line := range strings.SplitSeq(out.String(), "\n") {
		if !utf8.ValidString(line) || utf8.RuneCountInString(line) > 30 {
			t.Errorf("invalid or too wide: %q", line)
		}
	}
	if !strings.Contains(out.String(), "…  pre-push  0:42") || !strings.Contains(out.String(), "Récents") {
		t.Errorf("missing shortened names or French heading:\n%s", &out)
	}
}

func TestScreenNone(t *testing.T) {
	i18n.Init("en")
	s := sketch()
	s.Running = nil
	var out strings.Builder
	RenderScreen(&out, s, 0, false)
	if !strings.Contains(out.String(), "No check running\n\nRecent\n") || !strings.Contains(out.String(), "✗ api") {
		t.Fatalf("empty running section or recent run missing:\n%s", &out)
	}
}

func liveRun() record.RunInfo {
	return record.RunInfo{ID: "r", Project: "api", Branch: "main", Kind: "verify", Started: sketch().Now}
}

func TestLinesEveryTransition(t *testing.T) {
	i18n.Init("en")
	r := liveRun()
	at := r.Started
	var out strings.Builder
	lines := NewLines(&out, at)
	runs := []record.RunInfo{r}
	alive := func(int) bool { return true }
	lines.Update(runs, nil, alive, at)
	out.Reset()
	events := []record.Event{
		{Seq: 1, RunID: r.ID, At: at, Check: "go", Status: record.StatusPlanned},
		{Seq: 2, RunID: r.ID, At: at, Check: "go", Status: record.StatusStarted},
		{Seq: 3, RunID: r.ID, At: at.Add(260 * time.Millisecond), Check: "go", Status: record.StatusPassed},
	}
	if seq := lines.Update(runs, events, alive, at.Add(time.Second)); seq != 3 {
		t.Errorf("cursor = %d", seq)
	}
	want := "14:02:31 api main verify go planned\n14:02:31 api main verify go running 0:00\n14:02:31 api main verify go passed 300ms\n"
	if out.String() != want {
		t.Errorf("lines = %q, want %q", &out, want)
	}
	out.Reset()
	for _, batch := range [][]record.Event{nil, events} {
		if seq := lines.Update(runs, batch, alive, at.Add(time.Second)); seq != 3 || out.Len() != 0 {
			t.Errorf("repeated poll: cursor %d, output %q", seq, &out)
		}
	}
}

func TestLinesRunStartEnd(t *testing.T) {
	i18n.Init("en")
	r := liveRun()
	at := r.Started
	var out strings.Builder
	lines := NewLines(&out, at)
	code := 1
	old := record.RunInfo{ID: "old", Code: &code, Ended: at.Add(-time.Second)}
	alive := func(int) bool { return true }
	lines.Update([]record.RunInfo{r, old}, nil, alive, at)
	r.Code, r.Ended = &code, at.Add(3*time.Second)
	quick := r
	quick.ID, quick.Project = "new", "web"
	lines.Update([]record.RunInfo{r, quick}, nil, alive, r.Ended)
	lines.Update([]record.RunInfo{r, quick}, nil, alive, r.Ended)
	want := "14:02:31 api main verify running\n14:02:34 api main verify failed 3s\n14:02:34 web main verify failed 3s\n"
	if out.String() != want {
		t.Errorf("lines = %q, want %q", &out, want)
	}
}

func TestLinesInterrupted(t *testing.T) {
	i18n.Init("en")
	r := liveRun()
	var out strings.Builder
	lines := NewLines(&out, r.Started)
	for _, alive := range []bool{true, false, false} {
		lines.Update([]record.RunInfo{r}, nil, func(int) bool { return alive }, r.Started)
	}
	want := "14:02:31 api main verify running\n14:02:31 api main verify interrupted\n"
	if out.String() != want {
		t.Errorf("lines = %q, want %q", &out, want)
	}
}

func TestLinesRunAppearsBetweenQueries(t *testing.T) {
	i18n.Init("en")
	r := liveRun()
	events := []record.Event{{Seq: 12, RunID: r.ID, At: r.Started, Check: "go", Status: record.StatusPlanned}}
	var out strings.Builder
	lines := NewLines(&out, r.Started)
	alive := func(int) bool { return true }
	if seq := lines.Update(nil, events, alive, r.Started); seq != 0 || out.Len() != 0 {
		t.Fatalf("consumed event before its run was visible: cursor %d, output %q", seq, &out)
	}
	if seq := lines.Update([]record.RunInfo{r}, events, alive, r.Started); seq != 12 ||
		out.String() != "14:02:31 api main verify running\n14:02:31 api main verify go planned\n" {
		t.Errorf("retry: cursor %d, output %q", seq, &out)
	}
}

func TestLinesOrphanEventRetriedOnce(t *testing.T) {
	i18n.Init("en")
	r := liveRun()
	events := []record.Event{
		{Seq: 7, RunID: "missing", At: r.Started, Check: "go", Status: record.StatusPlanned},
		{Seq: 8, RunID: r.ID, At: r.Started, Check: "node", Status: record.StatusPlanned},
	}
	for _, next := range [][]record.Event{events, events[1:]} {
		var out strings.Builder
		lines := NewLines(&out, r.Started)
		runs := []record.RunInfo{r}
		alive := func(int) bool { return true }
		lines.Update(runs, nil, alive, r.Started)
		out.Reset()
		if seq := lines.Update(runs, events, alive, r.Started); seq >= 7 || out.Len() != 0 {
			t.Fatalf("first poll: cursor %d, output %q", seq, &out)
		}
		if seq := lines.Update(runs, next, alive, r.Started); seq != 8 {
			t.Fatalf("retry: cursor %d, want 8", seq)
		}
		lines.Update(runs, next, alive, r.Started)
		want := "14:02:31 - - - go planned\n14:02:31 api main verify node planned\n"
		if out.String() != want {
			t.Errorf("output = %q, want %q", &out, want)
		}
	}
}

func TestLinesConfirmExitOnNextPoll(t *testing.T) {
	i18n.Init("en")
	r := liveRun()
	var out strings.Builder
	lines := NewLines(&out, r.Started)
	runs := []record.RunInfo{r}
	lines.Update(runs, nil, func(int) bool { return true }, r.Started)
	out.Reset()
	lines.Update(runs, nil, func(int) bool { return false }, r.Started)
	if out.Len() != 0 {
		t.Errorf("unconfirmed end: %q", &out)
	}
	runs[0].Code, runs[0].Ended = new(7), r.Started.Add(time.Second)
	lines.Update(runs, nil, nil, runs[0].Ended)
	if out.String() != "14:02:32 api main verify failed 1s\n" {
		t.Errorf("confirmed end: %q", &out)
	}
}

func TestLinesRunBetweenPolls(t *testing.T) {
	i18n.Init("en")
	for _, finished := range []bool{true, false} {
		r := liveRun()
		var out strings.Builder
		lines := NewLines(&out, r.Started.Add(-time.Second))
		now := r.Started.Add(time.Second)
		if finished {
			r.Code, r.Ended = new(0), now
		}
		runs := []record.RunInfo{r}
		dead := func(int) bool { return false }
		lines.Update(runs, nil, dead, now)
		want := "14:02:31 api main verify running\n"
		if finished {
			want += "14:02:32 api main verify passed 1s\n"
		}
		if out.String() != want {
			t.Errorf("first poll (finished=%v): %q", finished, &out)
		}
		lines.Update(runs, nil, dead, now.Add(time.Second))
		lines.Update(runs, nil, dead, now.Add(2*time.Second))
		if !finished {
			want += "14:02:33 api main verify interrupted\n"
		}
		if out.String() != want {
			t.Errorf("later polls (finished=%v): %q", finished, &out)
		}
	}
}

func TestLinesForgetPrunedRun(t *testing.T) {
	r := liveRun()
	r.Code, r.Ended = new(0), r.Started.Add(time.Second)
	var out strings.Builder
	lines := NewLines(&out, r.Started)
	lines.Update([]record.RunInfo{r}, nil, nil, r.Ended)
	lines.Update(nil, nil, nil, r.Ended)
	if _, ok := lines.states[r.ID]; ok {
		t.Fatal("retained pruned run")
	}
}
