//go:build !windows

package services

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/notify"
	"github.com/Tefouet/hugin-ci/internal/paths"
	"github.com/Tefouet/hugin-ci/internal/record"
	"github.com/Tefouet/hugin-ci/internal/security"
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

func awaitLaunchExit(t *testing.T, l *Launcher, root string) {
	t.Helper()
	l.mu.Lock()
	done := l.runs[root].done
	l.mu.Unlock()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for CLI exit and notification")
	}
}

func TestStartWritesIDAndNotifies(t *testing.T) {
	l, root, n, _ := fakeLauncher(t, `
[ "$#" -eq 5 ] && [ "$1 $2 $3 $4" = 'verify --source app --id-file' ] || exit 3
[ "$(pwd -P)" = "$EXPECTED_ROOT" ] || exit 4
if read -r line; then exit 5; fi
printf 'run-id\n' > "$5"
printf '%s' "$5"
`)
	if err := l.Start(root, "verify"); err != nil {
		t.Fatal(err)
	}
	awaitLaunchExit(t, l, root)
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
	l, root, n, _ := fakeLauncher(t, `cat id > "$5"`)
	dir, err := paths.DataDir()
	if err != nil {
		t.Fatal(err)
	}
	run := begin(t, openWriter(t, dir), record.Meta{Project: "custom project", Source: "app"})
	finish(t, run, 1)
	if err := os.WriteFile(filepath.Join(root, "id"), []byte(run.ID), 0600); err != nil {
		t.Fatal(err)
	}
	if err := l.Start(root, "verify"); err != nil {
		t.Fatal(err)
	}
	awaitLaunchExit(t, l, root)
	if len(n.Calls) != 1 || !strings.HasPrefix(n.Calls[0][1], "custom project · failed · ") {
		t.Fatalf("notifications %v", n.Calls)
	}
}

func TestStartWithoutIDShowsOutput(t *testing.T) {
	l, root, n, _ := fakeLauncher(t, `
printf 'old output'
head -c 70000 /dev/zero | tr '\000' x
echo 'unknown flag' >&2
exit 2
`)
	if err := l.Start(root, "verify"); err != nil {
		t.Fatal(err)
	}
	awaitLaunchExit(t, l, root)
	s := l.State(root)
	if s.Active || s.RunID != "" || s.ExitCode == nil || *s.ExitCode != 2 || len(s.Output) != 64<<10 || !strings.HasSuffix(s.Output, "unknown flag\n") || len(n.Calls) != 0 {
		t.Fatalf("exit code %v, run %q, output length %d, notifications %v", s.ExitCode, s.RunID, len(s.Output), n.Calls)
	}
}

func TestOneLaunchPerProject(t *testing.T) {
	l, root, _, _ := fakeLauncher(t, `exec sleep 30`)
	if err := l.Start(root, "verify"); err != nil {
		t.Fatal(err)
	}
	if err := l.Start(root, "verify"); err == nil {
		t.Fatal("duplicate launch accepted")
	}
	other := t.TempDir()
	if err := l.Start(other, "scan"); err != nil {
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
	if err := l.Start(root, "verify"); err != nil {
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
		if err := l.Start(root, "verify"); err == nil || l.ActiveCount() != 0 || l.State(root).Error == "" {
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
	if err := l.Start(root, "verify"); err != nil {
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

func TestLauncherActArgsAndEarlyRunID(t *testing.T) {
	l, root, notes, changes := fakeLauncher(t, `
[ "$#" -eq 9 ] && [ "$1" = act ] && [ "$9" = 'local CI.yml' ] || exit 2
[ "$2 $3 $4 $5 $6 $8" = '--event pull_request --source app --id-file --' ] || exit 2
echo workflow-id > "$7"
while [ ! -f finish ]; do sleep 0.05; done
exit 1
`)
	if err := l.Start(root, "act", "local CI.yml", "pull_request"); err != nil {
		t.Fatal(err)
	}
	awaitChanges(t, changes, 2, 3*time.Second)
	active := l.State(root)
	if !active.Active || active.Kind != "act" || active.File != "local CI.yml" || active.RunID != "workflow-id" || active.ScanID != "" {
		t.Fatalf("early state %+v", active)
	}
	if err := l.Start(root, "scan"); err == nil {
		t.Fatal("allowed a scan during act")
	}
	if err := os.WriteFile(filepath.Join(root, "finish"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	awaitChanges(t, changes, 1, 3*time.Second)
	s := l.State(root)
	if s.Active || s.Kind != "act" || s.RunID != "workflow-id" || s.ExitCode == nil || *s.ExitCode != 1 {
		t.Fatalf("finished state %+v", s)
	}
	if len(notes.Calls) != 1 || !strings.HasPrefix(notes.Calls[0][1], filepath.Base(root)+" · local CI.yml · failed · ") {
		t.Fatalf("notifications %v", notes.Calls)
	}
}

// The host runner adds --runner host; Docker, the default, adds nothing.
func TestLauncherActHostRunner(t *testing.T) {
	l, root, _, changes := fakeLauncher(t, `
[ "$#" -eq 11 ] && [ "$6 $7" = '--runner host' ] && [ "${11}" = ci.yml ] || exit 2
echo host-id > "$9"
`)
	if err := l.Start(root, "act", "ci.yml", "push", "host"); err != nil {
		t.Fatal(err)
	}
	awaitChanges(t, changes, 2, 3*time.Second)
	awaitLaunchExit(t, l, root)
	if s := l.State(root); s.RunID != "host-id" || s.ExitCode == nil || *s.ExitCode != 0 {
		t.Fatalf("state %+v", s)
	}
	if err := l.Start(root, "act", "ci.yml", "push", "host", "", "extra"); err == nil {
		t.Fatal("accepted five act arguments")
	}
}

func TestLaunchActJobArgs(t *testing.T) {
	l, root, _, changes := fakeLauncher(t, `
[ "$#" -eq 11 ] && [ "$2 $3 $4 $5 $6 $7" = '--event push --source app --job deploy' ] && [ "${11}" = ci.yml ] || exit 2
echo job-id > "$9"
`)
	if err := l.Start(root, "act", "ci.yml", "push", "", "deploy"); err != nil {
		t.Fatal(err)
	}
	awaitChanges(t, changes, 2, 3*time.Second)
	awaitLaunchExit(t, l, root)
	if s := l.State(root); s.Job != "deploy" || s.RunID != "job-id" || s.ExitCode == nil || *s.ExitCode != 0 {
		t.Fatalf("state %+v", s)
	}

	l, root, _, changes = fakeLauncher(t, `
[ "$#" -eq 13 ] && [ "$6 $7 $8 $9" = '--runner host --job deploy' ] && [ "${13}" = ci.yml ] || exit 2
echo host-job-id > "${11}"
`)
	if err := l.Start(root, "act", "ci.yml", "push", "host", "deploy"); err != nil {
		t.Fatal(err)
	}
	awaitChanges(t, changes, 2, 3*time.Second)
	awaitLaunchExit(t, l, root)
	if s := l.State(root); s.Job != "deploy" || s.RunID != "host-job-id" || s.ExitCode == nil || *s.ExitCode != 0 {
		t.Fatalf("host state %+v", s)
	}
	if err := l.Start(root, "act", "ci.yml", "push", "host", "deploy", "extra"); err == nil {
		t.Fatal("accepted a fifth argument other than offline")
	}
}

func TestLauncherActOffline(t *testing.T) {
	l, root, _, changes := fakeLauncher(t, `
[ "$#" -eq 10 ] && [ "$2 $3 $4 $5 $6" = '--event push --source app --offline' ] && [ "${10}" = ci.yml ] || exit 2
echo offline-id > "$8"
`)
	if err := l.Start(root, "act", "ci.yml", "push", "", "", "offline"); err != nil {
		t.Fatal(err)
	}
	awaitChanges(t, changes, 2, 3*time.Second)
	awaitLaunchExit(t, l, root)
	if s := l.State(root); s.RunID != "offline-id" || s.ExitCode == nil || *s.ExitCode != 0 {
		t.Fatalf("state %+v", s)
	}
	err := l.Start(root, "act", "ci.yml", "push", "", "", "offline", "more")
	if err == nil || err.Error() != i18n.T("app.err.launchargs") {
		t.Fatalf("six arguments: %v", err)
	}
}

func TestResultMessageNamesJob(t *testing.T) {
	i18n.Init("en")
	_, root, _, _ := fakeLauncher(t, `true`)
	got := resultMessage(root, LaunchState{Kind: LaunchAct, File: "ci.yml", Job: "deploy"}, 0, time.Second)
	if !strings.Contains(got, "ci.yml · job deploy") {
		t.Fatalf("message %q", got)
	}
}

func TestLauncherScanProfile(t *testing.T) {
	l, root, _, changes := fakeLauncher(t, `
[ "$#" -eq 7 ] && [ "$1 $2 $3 $4 $6" = 'scan --profile full --id-file --progress-file' ] || exit 2
[ "$(dirname "$7")" = "$(dirname "$5")" ] && [ "$(basename "$7")" = progress.jsonl ] || exit 3
echo full-id > "$5"
`)
	if err := l.Start(root, "scan", "full"); err != nil {
		t.Fatal(err)
	}
	awaitChanges(t, changes, 2, 3*time.Second)
	awaitLaunchExit(t, l, root)
	if s := l.State(root); s.ScanID != "full-id" || s.ExitCode == nil || *s.ExitCode != 0 {
		t.Fatalf("state %+v", s)
	}
	if err := l.Start(root, "scan", "full", "extra"); err == nil {
		t.Fatal("accepted two scan arguments")
	}
}

func TestLauncherScanSecurity(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		test string
	}{
		{"with profile", []string{"quick", "--security"}, `[ "$#" -eq 8 ] && [ "$1 $2 $3 $4 $5 $7" = 'scan --profile quick --security --id-file --progress-file' ]`},
		{"project profile", []string{"", "--security"}, `[ "$#" -eq 6 ] && [ "$1 $2 $3 $5" = 'scan --security --id-file --progress-file' ]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l, root, _, changes := fakeLauncher(t, tc.test+` || exit 2
eval "id_file=\${$(($# - 2))}"
echo sec-id > "$id_file"
`)
			if err := l.Start(root, "scan", tc.args...); err != nil {
				t.Fatal(err)
			}
			awaitChanges(t, changes, 2, 3*time.Second)
			awaitLaunchExit(t, l, root)
			if s := l.State(root); s.ScanID != "sec-id" || s.ExitCode == nil || *s.ExitCode != 0 {
				t.Fatalf("state %+v", s)
			}
		})
	}
	l, root, _, _ := fakeLauncher(t, "exit 2\n")
	for _, args := range [][]string{{"quick", "--no-security"}, {"quick", "--security", "--security"}, {"quick", ""}} {
		if err := l.Start(root, "scan", args...); err == nil {
			t.Fatalf("accepted %q", args)
		}
	}
}

func TestLauncherPassesWindowLanguage(t *testing.T) {
	l, root, _, changes := fakeLauncher(t, `
[ "${HUGIN_CI_LANG:-}" = fr ] || exit 2
echo fr-id > "$3"
`)
	i18n.Init("fr")
	if err := l.Start(root, "scan"); err != nil {
		t.Fatal(err)
	}
	awaitChanges(t, changes, 2, 3*time.Second)
	awaitLaunchExit(t, l, root)
	if s := l.State(root); s.ScanID != "fr-id" || s.ExitCode == nil || *s.ExitCode != 0 {
		t.Fatalf("the CLI should get the window's language: state %+v", s)
	}
}

func TestLauncherScanNotifiesScore(t *testing.T) {
	severe := writeJSON(t, map[string]any{"schema": 2, "security": security.Result{Findings: []security.Finding{
		{Severity: security.Critical, New: true},
		{Severity: security.High, New: true},
		{Severity: security.High, New: true, Status: "accepted_risk"},
		{Severity: security.Medium, New: true},
		{Severity: security.Critical},
	}}})
	for _, tc := range []struct {
		name  string
		score *float64
		json  string
		body  string
	}{
		{"score", new(84.0), "", "score 84"},
		{"unmeasured", nil, "", "scan done"},
		{"new severe findings", new(84.0), severe, "score 84 · 2 new high or critical security findings"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l, root, notes, _ := fakeLauncher(t, `
[ "$#" -eq 5 ] && [ "$1 $2 $4" = 'scan --id-file --progress-file' ] || exit 2
echo mine > "$3"
`)
			dir, err := paths.DataDir()
			if err != nil {
				t.Fatal(err)
			}
			s := openWriter(t, dir)
			row := record.ScanRow{ID: "mine", Project: record.ProjectID(root), Profile: "full", At: time.Now(), Score: tc.score, JSONPath: tc.json}
			if err := s.AddScan(row); err != nil {
				t.Fatal(err)
			}
			row.ID, row.Score, row.At = "newer", new(12.0), row.At.Add(time.Second)
			if err := s.AddScan(row); err != nil {
				t.Fatal(err)
			}
			if err := l.Start(root, "scan"); err != nil {
				t.Fatal(err)
			}
			awaitLaunchExit(t, l, root)
			last := l.State(root)
			if last.Active || last.Kind != "scan" || last.ScanID != "mine" || last.RunID != "" || last.Error != "" {
				t.Fatalf("scan state %+v", last)
			}
			if len(notes.Calls) != 1 || notes.Calls[0][1] != filepath.Base(root)+" · "+tc.body {
				t.Fatalf("notifications %v", notes.Calls)
			}
		})
	}
}

// The fake scan writes its plan, starts a phase, then waits: the view shows
// the plan with the running phase, and keeps the final reading after exit.
func TestLauncherScanProgress(t *testing.T) {
	l, root, _, changes := fakeLauncher(t, `
[ "$4" = --progress-file ] || exit 2
p="$5"
at() { printf '"at":"2026-12-09T10:00:0%sZ"' "$1"; }
{
  for ph in history complexity security.deps report; do
    printf '{"phase":"%s","status":"pending","count":0,%s}\n' "$ph" "$(at 0)"
  done
  printf '{"phase":"history","status":"running","count":0,%s}\n' "$(at 1)"
  printf '{"phase":"history","status":"done","count":4,%s}\n' "$(at 2)"
  printf '{"phase":"complexity","status":"running","count":0,%s}\n' "$(at 2)"
  printf 'not json\n'
  printf '{"phase":"security.deps","status":"skip'
} >> "$p"
touch ready
while [ ! -f finish ]; do sleep 0.05; done
{
  printf 'ped","detail":"osv-scanner not found","count":0,%s}\n' "$(at 3)"
  printf '{"phase":"complexity","status":"done","count":2,%s}\n' "$(at 4)"
  printf '{"phase":"report","status":"running","count":0,%s}\n' "$(at 5)"
} >> "$p"
echo scan-id > "$3"
`)
	if v := l.ScanProgress(root); v.Active || len(v.Phases) != 0 {
		t.Fatalf("before any launch: %+v", v)
	}
	if err := l.Start(root, "scan"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(root, "ready")); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("fake scan never became ready")
		}
		time.Sleep(10 * time.Millisecond)
	}
	ms := func(s int) int64 { return time.Date(2026, 12, 9, 10, 0, s, 0, time.UTC).UnixMilli() }
	v := l.ScanProgress(root)
	want := []PhaseView{
		{Phase: "history", Status: "done", Count: 4, Started: ms(1), Ended: ms(2)},
		{Phase: "complexity", Status: "running", Started: ms(2)},
		{Phase: "security.deps", Status: "pending"},
		{Phase: "report", Status: "pending"},
	}
	if !v.Active || v.Done != 1 || v.Total != 4 || v.Started != ms(0) || v.Ended != 0 || !slices.Equal(v.Phases, want) {
		t.Fatalf("running view %+v", v)
	}
	if err := os.WriteFile(filepath.Join(root, "finish"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	awaitChanges(t, changes, 1, 3*time.Second)
	awaitLaunchExit(t, l, root)
	v = l.ScanProgress(root)
	if v.Active || v.Done != 3 || v.Total != 4 || v.Ended == 0 {
		t.Fatalf("final view %+v", v)
	}
	if p := v.Phases[2]; p.Status != "skipped" || p.Detail != "osv-scanner not found" || p.Ended != ms(3) {
		t.Fatalf("skipped phase %+v", p)
	}
	if p := v.Phases[1]; p.Status != "done" || p.Count != 2 {
		t.Fatalf("complexity %+v", p)
	}
	if p := v.Phases[3]; p.Status != "interrupted" || p.Started != ms(5) || p.Ended == 0 {
		t.Fatalf("report %+v", p)
	}
	if s := l.State(root); s.ScanID != "scan-id" {
		t.Fatalf("state %+v", s)
	}
	// The launch dir is gone, the reading stays until the next launch.
	if again := l.ScanProgress(root); !slices.Equal(again.Phases, v.Phases) {
		t.Fatalf("second reading %+v", again)
	}
	l.cliPath = func() string { return "" }
	if err := l.Start(root, "scan"); err == nil {
		t.Fatal("started without a CLI")
	}
	if v := l.ScanProgress(root); len(v.Phases) != 0 || v.Active {
		t.Fatalf("the next launch must clear the progress: %+v", v)
	}
}

func TestLauncherVerifyHasNoProgress(t *testing.T) {
	l, root, _, _ := fakeLauncher(t, `[ "$#" -eq 5 ] || exit 2
echo id > "$5"`)
	if err := l.Start(root, "verify"); err != nil {
		t.Fatal(err)
	}
	awaitLaunchExit(t, l, root)
	if s := l.State(root); s.RunID != "id" {
		t.Fatalf("state %+v", s)
	}
	if v := l.ScanProgress(root); v.Active || len(v.Phases) != 0 {
		t.Fatalf("verify progress %+v", v)
	}
}

func TestBuildProgressPartialLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), ProgressFileName)
	if v := readProgress(path); v.Total != 0 {
		t.Fatalf("missing file %+v", v)
	}
	if err := os.WriteFile(path, []byte(`{"phase":"todos","status":"pending","count":0,"at":"2026-12-09T10:00:00Z"}`+"\n"+`{"phase":"todos","sta`), 0600); err != nil {
		t.Fatal(err)
	}
	v := readProgress(path)
	if v.Total != 1 || v.Done != 0 || v.Phases[0].Status != "pending" {
		t.Fatalf("partial line %+v", v)
	}
	if err := os.WriteFile(path, []byte(`{"phase":"todos","sta`), 0600); err != nil {
		t.Fatal(err)
	}
	if v := readProgress(path); v.Total != 0 {
		t.Fatalf("only a partial line %+v", v)
	}
}
