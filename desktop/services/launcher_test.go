//go:build !windows

package services

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/notify"
	"github.com/Tefouet/hugin-ci/internal/paths"
	"github.com/Tefouet/hugin-ci/internal/record"
)

func fakeLauncher(t *testing.T, script string) (*Launcher, string, *notify.Recorder, <-chan struct{}) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	lang := i18n.Lang()
	t.Cleanup(func() { i18n.Init(lang) })
	i18n.Init("en")
	cli := filepath.Join(t.TempDir(), "fake cli")
	if err := os.WriteFile(cli, []byte("#!/bin/sh\nset -eu\n"+script), 0700); err != nil {
		t.Fatal(err)
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	notes := &notify.Recorder{}
	changes := make(chan struct{}, 8)
	launcher := NewLauncher(func() string { return cli }, append(os.Environ(), "EXPECTED_ROOT="+root), notes, func() {
		changes <- struct{}{}
	})
	t.Cleanup(func() { launcher.StopAll(6 * time.Second) })
	return launcher, root, notes, changes
}

// Wait for every transition, including the exit callback after notification.
func awaitChanges(t *testing.T, changes <-chan struct{}, count int, timeout time.Duration) {
	t.Helper()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for range count {
		select {
		case <-changes:
		case <-timer.C:
			t.Fatal("timed out waiting for launch state changes")
		}
	}
}

func TestStartWritesIDAndNotifies(t *testing.T) {
	l, root, n, changes := fakeLauncher(t, `
[ "$#" -eq 5 ] && [ "$1 $2 $3 $4" = 'verify --source app --id-file' ] || exit 3
[ "$(pwd -P)" = "$EXPECTED_ROOT" ] || exit 4
if read -r line; then exit 5; fi
printf 'run-id\n' > "$5"
printf '%s' "$5"
`)
	if err := l.Start(root); err != nil {
		t.Fatal(err)
	}
	awaitChanges(t, changes, 2, 3*time.Second)
	s := l.State(root)
	if s.Active || s.Stopping || s.RunID != "run-id" || s.ExitCode == nil || *s.ExitCode != 0 || s.Error != "" {
		t.Fatalf("state %+v", s)
	}
	if _, err := os.Stat(s.Output); !os.IsNotExist(err) || s.Output == "" {
		t.Fatalf("temporary ID file %q: %v", s.Output, err)
	}
	if len(n.Calls) != 1 || n.Calls[0][0] != "hugin-ci" || !strings.HasPrefix(n.Calls[0][1], filepath.Base(root)+" · passed · ") {
		t.Fatalf("notifications %v", n.Calls)
	}
}

func TestNotificationUsesStoredResult(t *testing.T) {
	l, root, n, changes := fakeLauncher(t, `cat id > "$5"`)
	dir, err := paths.DataDir()
	if err != nil {
		t.Fatal(err)
	}
	run := begin(t, openWriter(t, dir), record.Meta{Project: "custom project", Source: "app"})
	finish(t, run, 1)
	if err := os.WriteFile(filepath.Join(root, "id"), []byte(run.ID), 0600); err != nil {
		t.Fatal(err)
	}
	if err := l.Start(root); err != nil {
		t.Fatal(err)
	}
	awaitChanges(t, changes, 2, 3*time.Second)
	if len(n.Calls) != 1 || !strings.HasPrefix(n.Calls[0][1], "custom project · failed · ") {
		t.Fatalf("notifications %v", n.Calls)
	}
}

func TestStartWithoutIDShowsOutput(t *testing.T) {
	l, root, n, changes := fakeLauncher(t, `
printf 'old output'
head -c 70000 /dev/zero | tr '\000' x
echo 'unknown flag' >&2
exit 2
`)
	if err := l.Start(root); err != nil {
		t.Fatal(err)
	}
	awaitChanges(t, changes, 2, 3*time.Second)
	s := l.State(root)
	if s.Active || s.RunID != "" || s.ExitCode == nil || *s.ExitCode != 2 || len(s.Output) != 64<<10 || !strings.HasSuffix(s.Output, "unknown flag\n") || len(n.Calls) != 0 {
		t.Fatalf("exit code %v, run %q, output length %d, notifications %v", s.ExitCode, s.RunID, len(s.Output), n.Calls)
	}
}

func TestOneLaunchPerProject(t *testing.T) {
	l, root, _, _ := fakeLauncher(t, `exec sleep 30`)
	if err := l.Start(root); err != nil {
		t.Fatal(err)
	}
	if err := l.Start(root); err == nil {
		t.Fatal("duplicate launch accepted")
	}
	other := t.TempDir()
	if err := l.Start(other); err != nil {
		t.Fatal(err)
	}
	if l.ActiveCount() != 2 || !l.State(root).Active {
		t.Fatal("did not track both projects")
	}
	l.StopAll(6 * time.Second)
	if l.ActiveCount() != 0 || l.State(other).Active {
		t.Fatal("StopAll returned with children active")
	}
	if err := l.Stop(root); err == nil {
		t.Fatal("allowed Stop on finished launch")
	}
}

func TestStopSIGINTThenKill(t *testing.T) {
	l, root, _, changes := fakeLauncher(t, `
trap 'touch interrupted' INT
echo $$ > pid
while :; do sleep 0.05; done
`)
	deadline := time.Now().Add(3 * time.Second)
	if err := l.Start(root); err != nil {
		t.Fatal(err)
	}
	var pid int
	for pid == 0 && time.Now().Before(deadline) {
		data, _ := os.ReadFile(filepath.Join(root, "pid"))
		pid, _ = strconv.Atoi(strings.TrimSpace(string(data)))
		time.Sleep(10 * time.Millisecond)
	}
	if pid == 0 {
		t.Fatal("child never became ready")
	}
	start := time.Now()
	if err := l.Stop(root); err != nil {
		t.Fatal(err)
	}
	if s := l.State(root); !s.Active || !s.Stopping {
		t.Fatalf("stopping: %+v", s)
	}
	awaitChanges(t, changes, 3, 6*time.Second)
	if _, err := os.Stat(filepath.Join(root, "interrupted")); err != nil {
		t.Fatal("child never received SIGINT")
	}
	if elapsed := time.Since(start); elapsed < 5*time.Second || elapsed >= 6*time.Second || record.PIDAlive(pid) {
		t.Fatalf("SIGKILL timing %v, pid %d", elapsed, pid)
	}
}

func TestStartMissingCLI(t *testing.T) {
	for _, path := range []string{"", filepath.Join(t.TempDir(), "missing")} {
		l := NewLauncher(func() string { return path }, nil, nil, nil)
		root := t.TempDir()
		if err := l.Start(root); err == nil || l.ActiveCount() != 0 || l.State(root).Error == "" {
			t.Fatalf("missing CLI: %v, %+v", err, l.State(root))
		}
	}
}

type blockingNotification struct {
	entered chan struct{}
	release chan struct{}
}

func (n blockingNotification) Notify(_, _ string) error {
	close(n.entered)
	<-n.release
	return nil
}

func TestStopAllWaitsForPendingNotification(t *testing.T) {
	l, root, _, _ := fakeLauncher(t, `echo run > "$5"`)
	n := blockingNotification{make(chan struct{}), make(chan struct{})}
	defer close(n.release)
	l.notify = n
	if err := l.Start(root); err != nil {
		t.Fatal(err)
	}
	select {
	case <-n.entered:
	case <-time.After(3 * time.Second):
		t.Fatal("missing notification")
	}
	if l.State(root).Active {
		t.Fatal("exited process still active")
	}
	l.mu.Lock()
	done := l.runs[root].done
	l.mu.Unlock()
	select {
	case <-done:
		t.Fatal("done closed during notification")
	default:
	}
	start := time.Now()
	l.StopAll(40 * time.Millisecond)
	if time.Since(start) < 40*time.Millisecond {
		t.Fatal("StopAll skipped the pending notification")
	}
}
