package cli

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/internal/record"
)

func watchStore(t *testing.T) (string, *record.Store) {
	t.Helper()
	dir, _ := isolate(t)
	s, err := record.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return dir, s
}

func watchRun(t *testing.T, s *record.Store, project string) *record.Run {
	t.Helper()
	r, err := s.Begin(record.Meta{Project: project, Branch: "main", Kind: "verify"})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestWatchOnceNoHistory(t *testing.T) {
	dir, _ := isolate(t)
	got := runCLI(t, "", "watch", "--once")
	if got.code != 0 || got.stdout != "No run recorded yet\n" {
		t.Fatalf("watch --once = %+v", got)
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("data dir: want missing, got %v", err)
	}
}

func TestWatchOnceShowsRun(t *testing.T) {
	_, s := watchStore(t)
	r := watchRun(t, s, "demo")
	defer r.Finish(0)
	r.Event("go", record.StatusPlanned, "")
	r.Event("go", record.StatusStarted, "")
	got := runCLI(t, "", "watch", "--once")
	if got.code != 0 || !strings.Contains(got.stdout, "demo") || !strings.Contains(got.stdout, "● go") || !strings.Contains(got.stdout, "running") || strings.Contains(got.stdout, "\x1b") {
		t.Fatalf("watch --once = %+v", got)
	}
}

func TestWatchOnceProject(t *testing.T) {
	_, s := watchStore(t)
	for _, name := range []string{"demo", "OtherApp"} {
		r := watchRun(t, s, name)
		defer r.Finish(0)
	}
	got := runCLI(t, "", "watch", "--once", "--project", "other")
	if got.code != 0 || !strings.Contains(got.stdout, "OtherApp") || strings.Contains(got.stdout, "demo") {
		t.Fatalf("filtered snapshot = %+v", got)
	}
}

func TestWatchLogOnceConflict(t *testing.T) {
	isolate(t)
	got := runCLI(t, "", "watch", "--log", "--once")
	if got.code != 1 || !strings.Contains(got.stderr, "--log and --once cannot be combined") {
		t.Fatalf("conflicting flags = %+v", got)
	}
}

func TestWatchLogFinished(t *testing.T) {
	_, s := watchStore(t)
	for _, code := range []int{0, 7} {
		r := watchRun(t, s, "demo")
		io.WriteString(r.Output(), "hello\n")
		if err := r.Finish(code); err != nil {
			t.Fatal(err)
		}
		got := runCLI(t, "", "watch", "--log", r.ID[:8])
		state := "passed"
		if code != 0 {
			state = "failed"
		}
		if got.code != code || !strings.HasPrefix(got.stdout, "hello\n── run "+state+" in ") {
			t.Fatalf("finished log = %+v", got)
		}
	}
}

func TestWatchReadOnly(t *testing.T) {
	dir, s := watchStore(t)
	r := watchRun(t, s, "demo")
	r.Event("go", record.StatusPassed, "")
	if err := r.Finish(0); err != nil {
		t.Fatal(err)
	}
	got := runCLI(t, "", "watch", "--once")
	if got.code != 0 {
		t.Fatalf("snapshot = %+v", got)
	}
	if runs, err := s.List(-1); err != nil || len(runs) != 1 || runs[0].ID != r.ID {
		t.Fatalf("runs = %v, %v", runs, err)
	}
	if events, err := s.EventsAfter(0, ""); err != nil || len(events) != 1 {
		t.Fatalf("events = %v, %v", events, err)
	}
	if logs, err := os.ReadDir(filepath.Join(dir, "logs")); err != nil || len(logs) != 1 || logs[0].Name() != r.ID+".log" {
		t.Fatalf("logs = %v, %v", logs, err)
	}
}

type watchWriter func([]byte) (int, error)

func (w watchWriter) Write(p []byte) (int, error) { return w(p) }

func TestWatchStreamSkipsHistory(t *testing.T) {
	_, s := watchStore(t)
	r := watchRun(t, s, "demo")
	defer r.Finish(0)
	r.Event("old-check", record.StatusPassed, "")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	root := newRootCmd()
	root.SetArgs([]string{"watch"})
	var output strings.Builder
	root.SetOut(watchWriter(func(p []byte) (int, error) {
		if output.Len() == 0 {
			r.Event("new-check", record.StatusPassed, "")
		}
		n, err := output.Write(p)
		if strings.Contains(output.String(), "new-check") {
			cancel()
		}
		return n, err
	}))
	if err := root.ExecuteContext(ctx); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "new-check") || strings.Contains(output.String(), "old-check") {
		t.Fatalf("stream = %q", &output)
	}
}

func TestWatchStreamAfterOpenRetry(t *testing.T) {
	dir, _ := isolate(t)
	// A directory in place of the database makes the first open fail.
	path := filepath.Join(dir, "history.db")
	if err := os.MkdirAll(path, 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	var out strings.Builder
	writer := watchWriter(func(p []byte) (int, error) {
		if out.Len() == 0 {
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			s, err := record.Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			r := watchRun(t, s, "demo")
			r.Event("during-retry", record.StatusPassed, "")
			if err := r.Finish(0); err != nil {
				t.Fatal(err)
			}
		}
		n, err := out.Write(p)
		if strings.Contains(out.String(), "during-retry") {
			cancel()
		}
		return n, err
	})
	if err := runWatch(ctx, writer, dir, watchOptions{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "during-retry") {
		t.Fatalf("lost event before first successful open: %q", &out)
	}
}

func TestWatchLogWaitsForFirstMatch(t *testing.T) {
	for _, history := range []string{"empty", "missing"} {
		t.Run(history, func(t *testing.T) {
			dir, _ := isolate(t)
			if history == "empty" {
				s, err := record.Open(dir)
				if err != nil {
					t.Fatal(err)
				}
				s.Close()
			}
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			var out strings.Builder
			writer := watchWriter(func(p []byte) (int, error) {
				if out.Len() == 0 {
					s, err := record.Open(dir)
					if err != nil {
						t.Fatal(err)
					}
					defer s.Close()
					for _, name := range []string{"other", "demo-first", "demo-second"} {
						r := watchRun(t, s, name)
						if _, err := io.WriteString(r.Output(), name+"\n"); err != nil {
							t.Fatal(err)
						}
						if err := r.Finish(0); err != nil {
							t.Fatal(err)
						}
					}
				}
				return out.Write(p)
			})
			if err := runWatch(ctx, writer, dir, watchOptions{log: true, project: "demo"}); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out.String(), "\ndemo-first\n") || strings.Contains(out.String(), "demo-second") {
				t.Fatalf("followed the wrong run: %q", &out)
			}
		})
	}
}
