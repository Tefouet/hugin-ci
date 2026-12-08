package watch

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/record"
)

const testPoll = 5 * time.Millisecond

type followSource struct {
	run    record.RunInfo
	path   string
	onPoll func()
	err    error
}

func (s *followSource) Active(string, int, time.Time) ([]record.RunInfo, error) {
	if s.onPoll != nil {
		s.onPoll()
	}
	return []record.RunInfo{s.run}, s.err
}

func (s *followSource) LogPath(string) (string, error) { return s.path, nil }

func newFollowSource(t *testing.T, contents string) *followSource {
	t.Helper()
	i18n.Init("en")
	path := filepath.Join(t.TempDir(), "run.log")
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	return &followSource{run: liveRun(), path: path}
}

func TestFollowStreamsUntilEnd(t *testing.T) {
	src := newFollowSource(t, "a\n")
	var out strings.Builder
	start := time.Now()
	src.onPoll = func() {
		if time.Since(start) < 20*time.Millisecond || out.Len() == 0 {
			return
		}
		f, err := os.OpenFile(src.path, os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		_, err = f.WriteString("b\n")
		closeErr := f.Close()
		if err != nil || closeErr != nil {
			t.Fatalf("append: %v, close: %v", err, closeErr)
		}
		src.run.Code = new(1)
		src.run.Ended = src.run.Started.Add(time.Second)
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	code := Follow(ctx, src, src.run.ID, &out, testPoll, func(int) bool { return true })
	if code != 1 || out.String() != "a\nb\n── run failed in 1s\n" {
		t.Fatalf("exit %d, output %q", code, &out)
	}
}

func TestFollowInterrupted(t *testing.T) {
	src := newFollowSource(t, "partial")
	var out strings.Builder
	code := Follow(t.Context(), src, src.run.ID, &out, testPoll, func(int) bool { return false })
	if code != 0 || out.String() != "partial\n── run interrupted in -\n" {
		t.Fatalf("exit %d, output %q", code, &out)
	}
}

func TestFollowFinished(t *testing.T) {
	for _, tc := range []struct {
		code    int
		skipped bool
		state   string
	}{{0, true, "skipped"}, {0, false, "passed"}, {17, false, "failed"}} {
		t.Run(tc.state, func(t *testing.T) {
			src := newFollowSource(t, "")
			src.run.Code, src.run.Skipped = &tc.code, tc.skipped
			src.run.Ended = src.run.Started.Add(time.Second)
			var out strings.Builder
			code := Follow(t.Context(), src, src.run.ID, &out, testPoll, nil)
			if code != tc.code || out.String() != "── run "+tc.state+" in 1s\n" {
				t.Fatalf("exit %d, output %q", code, &out)
			}
		})
	}
}

func TestFollowLogRemoved(t *testing.T) {
	src := newFollowSource(t, "first\n")
	var out strings.Builder
	src.onPoll = func() {
		if out.Len() != 0 {
			if err := os.Remove(src.path); err != nil {
				t.Fatal(err)
			}
			src.onPoll = nil
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	code := Follow(ctx, src, src.run.ID, &out, testPoll, func(int) bool { return true })
	if code != 1 || out.String() != "first\nThe log of this run was removed\n" {
		t.Fatalf("exit %d, output %q", code, &out)
	}
}

func TestFollowCancel(t *testing.T) {
	src := newFollowSource(t, "first\n")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	src.onPoll = func() { time.AfterFunc(20*time.Millisecond, cancel) }
	start := time.Now()
	var out strings.Builder
	code := Follow(ctx, src, src.run.ID, &out, 2*time.Second, func(int) bool { return true })
	if code != 0 || time.Since(start) >= time.Second || out.String() != "first\n" {
		t.Fatalf("exit %d after %s, output %q", code, time.Since(start), &out)
	}
}

func TestPickRun(t *testing.T) {
	i18n.Init("en")
	now := time.Now()
	runs := []record.RunInfo{
		{ID: "abc1", Started: now.Add(-time.Hour), Ended: now, Code: new(0)},
		{ID: "abc2", Started: now.Add(-time.Minute), PID: 1, LastActivity: now.Add(-time.Minute)},
		{ID: "de34", Started: now.Add(-time.Second), PID: 2, LastActivity: now.Add(-time.Second)},
	}
	alive := func(pid int) bool { return pid > 0 }
	for _, tc := range []struct {
		name, prefix string
		runs         []record.RunInfo
		id           string
		wait         bool
		errText      string
	}{
		{"unique", " DE3 ", runs, "de34", false, ""},
		{"unknown", "unknown", runs, "", false, "no run matches"},
		{"ambiguous", "AB", runs, "", false, "abc1\n  abc2"},
		{"newest running", "", runs, "de34", false, ""},
		{"newest finished", "", []record.RunInfo{runs[0], {ID: "older", Started: now.Add(-2 * time.Hour), Ended: now.Add(-time.Hour), Code: new(0)}}, "abc1", false, ""},
		{"empty", "", nil, "", true, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id, wait, err := PickRun(tc.runs, tc.prefix, time.Time{}, alive)
			if id != tc.id || wait != tc.wait || (err != nil) != (tc.errText != "") || err != nil && !strings.Contains(err.Error(), tc.errText) {
				t.Fatalf("PickRun returned (%q, %v, %v)", id, wait, err)
			}
		})
	}
}

func TestFollowConfirmsExitAndDrainsTail(t *testing.T) {
	src := newFollowSource(t, "first\n")
	var out strings.Builder
	polls := 0
	src.onPoll = func() { polls++ }
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	code := Follow(ctx, src, src.run.ID, &out, time.Hour, func(int) bool {
		if out.String() != "first\n" {
			t.Fatalf("first drain = %q", &out)
		}
		if err := os.WriteFile(src.path, []byte("first\nlast"), 0600); err != nil {
			t.Fatal(err)
		}
		src.run.Code, src.run.Ended = new(7), src.run.Started.Add(time.Second)
		return false
	})
	if polls != 2 || code != 7 || out.String() != "first\nlast\n── run failed in 1s\n" {
		t.Fatalf("%d reads, exit %d, output %q", polls, code, &out)
	}
}

func TestFollowReopensLogAtOffset(t *testing.T) {
	src := newFollowSource(t, "first\n")
	var out strings.Builder
	src.onPoll = func() {
		if out.Len() == 0 {
			return
		}
		if err := os.Rename(src.path, src.path+".old"); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(src.path, []byte("first\ntail\n"), 0600); err != nil {
			t.Fatal(err)
		}
		src.run.Code, src.run.Ended = new(0), src.run.Started.Add(time.Second)
	}
	code := Follow(t.Context(), src, src.run.ID, &out, testPoll, func(int) bool { return true })
	if code != 0 || out.String() != "first\ntail\n── run passed in 1s\n" {
		t.Fatalf("exit %d, output %q", code, &out)
	}
}

func TestFollowReadErrorChanges(t *testing.T) {
	src := newFollowSource(t, "")
	locked, busy := errors.New("locked"), errors.New("busy")
	errs := []error{locked, locked, busy, busy, nil, busy, nil}
	src.onPoll = func() {
		src.err, errs = errs[0], errs[1:]
		if len(errs) == 0 {
			src.run.Code, src.run.Ended = new(0), src.run.Started.Add(time.Second)
		}
	}
	var out strings.Builder
	code := Follow(t.Context(), src, src.run.ID, &out, testPoll, func(int) bool { return true })
	want := "cannot read the log of run r: locked\ncannot read the log of run r: busy\ncannot read the log of run r: busy\n── run passed in 1s\n"
	if code != 0 || out.String() != want {
		t.Fatalf("exit %d, output %q", code, &out)
	}
}

func TestFollowFrenchSummary(t *testing.T) {
	for _, tc := range []struct {
		code    *int
		skipped bool
		want    string
	}{{new(7), false, "échouée en 1s"}, {new(0), false, "réussie en 1s"}, {new(0), true, "ignorée en 1s"}, {nil, false, "interrompue en -"}} {
		t.Run(tc.want, func(t *testing.T) {
			src := newFollowSource(t, "")
			i18n.Init("fr")
			t.Cleanup(func() { i18n.Init("en") })
			src.run.Code, src.run.Skipped = tc.code, tc.skipped
			if tc.code != nil {
				src.run.Ended = src.run.Started.Add(time.Second)
			}
			var out strings.Builder
			Follow(t.Context(), src, src.run.ID, &out, testPoll, func(int) bool { return false })
			if out.String() != "── exécution "+tc.want+"\n" {
				t.Fatalf("output = %q", &out)
			}
		})
	}
}

func TestPickRunAfterWait(t *testing.T) {
	since := time.Now()
	old := record.RunInfo{ID: "old", Started: since.Add(-time.Second)}
	first := record.RunInfo{ID: "first", Started: since.Add(time.Second), Code: new(7)}
	second := record.RunInfo{ID: "second", Started: since.Add(2 * time.Second)}
	alive := func(int) bool { return true }
	for _, tc := range []struct {
		runs []record.RunInfo
		want string
	}{
		{[]record.RunInfo{second, old, first}, "first"},
		{[]record.RunInfo{old, {ID: "boundary", Started: since}}, ""},
	} {
		id, wait, err := PickRun(tc.runs, "", since, alive)
		if err != nil || id != tc.want || wait != (tc.want == "") {
			t.Fatalf("after wait: got (%q, %v, %v), want %q", id, wait, err, tc.want)
		}
	}
}
