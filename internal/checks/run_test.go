package checks

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func sleepCheck(id string, d time.Duration) Check {
	return Check{ID: id, Title: id, Run: func(ctx context.Context, out io.Writer) Outcome {
		time.Sleep(d)
		return Outcome{Status: Passed}
	}}
}

func TestRunsInParallel(t *testing.T) {
	cs := []Check{sleepCheck("a", 200*time.Millisecond), sleepCheck("b", 200*time.Millisecond), sleepCheck("c", 200*time.Millisecond)}
	start := time.Now()
	rep := RunAll(context.Background(), cs, io.Discard, nil)
	if el := time.Since(start); el >= 450*time.Millisecond {
		t.Fatalf("not parallel: %v", el)
	}
	if len(rep.Results) != 3 {
		t.Fatalf("results = %d", len(rep.Results))
	}
	for i, r := range rep.Results {
		if r.Check.ID != cs[i].ID {
			t.Fatalf("result %d is %s, want input order", i, r.Check.ID)
		}
		if r.Duration < 150*time.Millisecond {
			t.Fatalf("duration %v not measured", r.Duration)
		}
	}
}

func lineWriter(id string, n int) Check {
	return Check{ID: id, Title: "Title " + id, Run: func(ctx context.Context, out io.Writer) Outcome {
		for i := 0; i < n; i++ {
			fmt.Fprintf(out, "%s line %d\n", id, i)
		}
		return Outcome{Status: Passed}
	}}
}

func TestOutputNotInterleaved(t *testing.T) {
	var buf bytes.Buffer
	RunAll(context.Background(), []Check{lineWriter("a", 1000), lineWriter("b", 1000)}, &buf, nil)
	var lines []string
	for _, l := range strings.Split(strings.TrimRight(buf.String(), "\n"), "\n") {
		if !strings.HasPrefix(l, "▶ ") { // start lines, checked elsewhere
			lines = append(lines, l)
		}
	}
	// Each block: header + 1000 lines + status line.
	if len(lines) != 2*1002 {
		t.Fatalf("lines = %d", len(lines))
	}
	for blk := 0; blk < 2; blk++ {
		part := lines[blk*1002 : (blk+1)*1002]
		if !strings.HasPrefix(part[0], "── Title ") {
			t.Fatalf("block %d header = %q", blk, part[0])
		}
		id := strings.TrimPrefix(part[0], "── Title ")
		for i := 0; i < 1000; i++ {
			if want := fmt.Sprintf("%s line %d", id, i); part[1+i] != want {
				t.Fatalf("block %d line %d = %q, want %q", blk, i, part[1+i], want)
			}
		}
		if !strings.HasPrefix(part[1001], "✓") {
			t.Fatalf("status line = %q", part[1001])
		}
	}
}

func TestStatusLines(t *testing.T) {
	var buf bytes.Buffer
	RunAll(context.Background(), []Check{
		{ID: "f", Title: "F", Run: func(context.Context, io.Writer) Outcome { return Outcome{Status: Failed, Reason: "boom"} }},
		{ID: "n", Title: "N", Run: func(context.Context, io.Writer) Outcome { return Outcome{Status: NotRun, Reason: "no tool"} }},
	}, &buf, nil)
	s := buf.String()
	for _, want := range []string{"── F\n", "✗ failed: boom (", "── N\n", "– not run: no tool ("} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q in:\n%s", want, s)
		}
	}
}

func TestBlockingStrict(t *testing.T) {
	mk := func(sts ...Status) Report {
		var r Report
		for _, s := range sts {
			r.Results = append(r.Results, Result{Outcome: Outcome{Status: s}})
		}
		return r
	}
	if mk(Passed, Cached).Blocking(true) {
		t.Fatal("passed/cached must not block")
	}
	if mk(Passed, NotRun).Blocking(false) {
		t.Fatal("NotRun must not block when not strict")
	}
	if !mk(Passed, NotRun).Blocking(true) {
		t.Fatal("NotRun must block when strict")
	}
	if !mk(Failed).Blocking(false) {
		t.Fatal("Failed must block")
	}
}

func TestEventsOrder(t *testing.T) {
	type ev struct {
		id     string
		st     Status
		reason string
	}
	var mu sync.Mutex
	var evs []ev
	cs := []Check{
		{ID: "a", Title: "A", Run: func(context.Context, io.Writer) Outcome { return Outcome{Status: Failed, Reason: "r"} }},
		{ID: "b", Title: "B", Run: func(context.Context, io.Writer) Outcome { return Outcome{Status: Passed} }},
	}
	RunAll(context.Background(), cs, io.Discard, func(id string, st Status, reason string) {
		mu.Lock()
		evs = append(evs, ev{id, st, reason})
		mu.Unlock()
	})
	if len(evs) != 4 {
		t.Fatalf("events = %v", evs)
	}
	for _, id := range []string{"a", "b"} {
		var seq []ev
		for _, e := range evs {
			if e.id == id {
				seq = append(seq, e)
			}
		}
		if len(seq) != 2 || seq[0].st != Started {
			t.Fatalf("%s events = %v", id, seq)
		}
		want := Passed
		if id == "a" {
			want = Failed
		}
		if seq[1].st != want {
			t.Fatalf("%s final = %v", id, seq[1])
		}
	}
}

func TestPanicBecomesFailed(t *testing.T) {
	var buf bytes.Buffer
	rep := RunAll(context.Background(), []Check{
		{ID: "p", Title: "P", Run: func(context.Context, io.Writer) Outcome { panic("kaboom") }},
		sleepCheck("ok", time.Millisecond),
	}, &buf, nil)
	if rep.Results[0].Outcome.Status != Failed || !strings.Contains(rep.Results[0].Outcome.Reason, "kaboom") {
		t.Fatalf("outcome = %+v", rep.Results[0].Outcome)
	}
	if rep.Results[1].Outcome.Status != Passed {
		t.Fatal("other check affected")
	}
	if !strings.Contains(buf.String(), "kaboom") {
		t.Fatalf("panic not reported:\n%s", buf.String())
	}
}

func TestConcurrentWritesToBuffer(t *testing.T) {
	c := Check{ID: "w", Title: "W", Run: func(ctx context.Context, out io.Writer) Outcome {
		var wg sync.WaitGroup
		for g := 0; g < 2; g++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := 0; i < 500; i++ {
					fmt.Fprintln(out, "x")
				}
			}()
		}
		wg.Wait()
		return Outcome{Status: Passed}
	}}
	var buf bytes.Buffer
	RunAll(context.Background(), []Check{c}, &buf, nil)
	if n := strings.Count(buf.String(), "x\n"); n != 1000 {
		t.Fatalf("x lines = %d", n)
	}
}

func TestNilEventAndEmpty(t *testing.T) {
	rep := RunAll(context.Background(), nil, io.Discard, nil)
	if len(rep.Results) != 0 || rep.Blocking(true) {
		t.Fatal("empty report")
	}
}

func TestStartLinesBeforeBlocks(t *testing.T) {
	release := make(chan struct{})
	var out syncBuf
	blocking := Check{ID: "slow", Title: "Slow", Run: func(ctx context.Context, w io.Writer) Outcome {
		fmt.Fprintln(w, "slow output")
		<-release
		return Outcome{Status: Passed}
	}}
	done := make(chan struct{})
	go func() {
		RunAll(context.Background(), []Check{blocking, lineWriter("fast", 1)}, &out, nil)
		close(done)
	}()
	// The start line of the running check shows before it ends.
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(out.String(), "▶ Slow\n") {
		if time.Now().After(deadline) {
			t.Fatalf("no start line while running:\n%s", out.String())
		}
		time.Sleep(5 * time.Millisecond)
	}
	if strings.Contains(out.String(), "slow output") {
		t.Fatal("block written before the check ended")
	}
	close(release)
	<-done
	s := out.String()
	for _, title := range []string{"Slow", "Title fast"} {
		start, header := strings.Index(s, "▶ "+title+"\n"), strings.Index(s, "── "+title+"\n")
		if start < 0 || header < 0 || start > header {
			t.Fatalf("%s: start line at %d, block at %d:\n%s", title, start, header, s)
		}
	}
}

func TestLargeOutputSpillsToTempFile(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	t.Setenv("TMP", tmp)
	t.Setenv("TEMP", tmp)
	const lines = 300_000 // ~5.5 MiB, above the 4 MiB threshold
	var sawFile bool
	c := Check{ID: "big", Title: "Big", Run: func(ctx context.Context, out io.Writer) Outcome {
		for i := 0; i < lines; i++ {
			fmt.Fprintf(out, "line %07d xxxxxxxx\n", i)
			if i == lines-1 {
				ents, _ := os.ReadDir(tmp)
				sawFile = len(ents) == 1
			}
		}
		return Outcome{Status: Passed}
	}}
	var buf bytes.Buffer
	RunAll(context.Background(), []Check{c}, &buf, nil)
	if !sawFile {
		t.Fatal("output did not spill to a temp file")
	}
	got := strings.Split(strings.TrimRight(buf.String(), "\n"), "\n")
	// start line + header + lines + status line
	if len(got) != lines+3 || got[0] != "▶ Big" || got[1] != "── Big" || !strings.HasPrefix(got[len(got)-1], "✓") {
		t.Fatalf("got %d lines, first %q %q, last %q", len(got), got[0], got[1], got[len(got)-1])
	}
	for i := 0; i < lines; i++ {
		if want := fmt.Sprintf("line %07d xxxxxxxx", i); got[2+i] != want {
			t.Fatalf("line %d = %q, want %q", i, got[2+i], want)
		}
	}
	if ents, _ := os.ReadDir(tmp); len(ents) != 0 {
		t.Fatalf("temp file not removed: %v", ents)
	}
}

func TestMissingFinalNewline(t *testing.T) {
	var buf bytes.Buffer
	RunAll(context.Background(), []Check{{ID: "n", Title: "N", Run: func(ctx context.Context, out io.Writer) Outcome {
		io.WriteString(out, "no newline")
		return Outcome{Status: Passed}
	}}}, &buf, nil)
	if !strings.Contains(buf.String(), "no newline\n✓") {
		t.Fatalf("output = %q", buf.String())
	}
}

func TestBlockingIgnoresSkipped(t *testing.T) {
	rep := Report{Results: []Result{{Outcome: Outcome{Status: Skipped}}}}
	if rep.Blocking(true) {
		t.Fatal("Skipped must never block")
	}
}
