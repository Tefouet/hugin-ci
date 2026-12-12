//go:build !windows

package cli

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/internal/act"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/record"
	"github.com/Tefouet/hugin-ci/internal/testutil"
)

// The run's steps file holds act's step lines, next to the log, for the app's
// step view; job-level lines stay in the log only.
func TestHookActRecordsSteps(t *testing.T) {
	_, data := actFixture(t, `echo '{"jobID":"a","job":"CI/a","step":"Set up job","stepid":["--setup-job"],"msg":"⭐ Run Set up job","time":"2026-12-09T10:00:00Z"}'
echo '{"jobID":"a","job":"CI/a","step":"Set up job","stepid":["--setup-job"],"stepResult":"success","msg":"  ✅  Success - Set up job","time":"2026-12-09T10:00:01Z"}'
printf '%s\n' '{"jobID":"a","job":"CI/a","stage":"Main","step":"make","stepID":["0"],"raw_output":true,"msg":"compiled\n","time":"2026-12-09T10:00:02Z"}'
echo '{"jobID":"a","job":"CI/a","stage":"Main","step":"make","stepID":["0"],"stepResult":"failure","executionTime":2000000000,"msg":"  ❌  Failure - Main make","time":"2026-12-09T10:00:03Z"}'
echo '{"jobID":"a","job":"CI/a","jobResult":"failure","msg":"🏁  Job failed","time":"2026-12-09T10:00:03Z"}'
echo '{"jobID":"b","job":"CI/b","jobResult":"success","msg":"🏁  Job succeeded","time":"2026-12-09T10:00:03Z"}'
exit 1`, `exit 0`)
	if r := runCLI(t, "", "act", "ci.yml"); r.code != 1 {
		t.Fatalf("CLI %+v", r)
	}
	row, _ := actHistory(t, data, 1)
	f, err := os.Open(filepath.Join(data, "logs", row.ID+".steps.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	steps := act.ReadSteps(f)
	if len(steps.Jobs) != 1 || steps.Jobs[0].ID != "a" || len(steps.Jobs[0].Variants) != 1 {
		t.Fatalf("steps %+v", steps)
	}
	got := steps.Jobs[0].Variants[0].Steps
	if len(got) != 2 || got[0].Result != "success" || got[1].Name != "make" || got[1].Result != "failure" ||
		got[1].DurationMS != 2000 || got[1].Lines[0].Text != "compiled" || !got[1].Lines[0].Raw {
		t.Fatalf("steps %+v", got)
	}
}

func actFixture(t *testing.T, act, docker string) (dir, data string) {
	t.Helper()
	dir = testutil.NewRepo(t)
	data, _ = isolate(t)
	// An actrc in the temporary HOME keeps the default -P platforms out of the
	// argument checks below; internal/act covers the run without one.
	if err := os.WriteFile(filepath.Join(os.Getenv("HOME"), ".actrc"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	testutil.Write(t, dir, map[string]string{".github/workflows/ci.yml": `on: [push, pull_request]
jobs:
  a:
    runs-on: linux
    steps:
      - run: test
  b:
    runs-on: linux
    steps:
      - run: test
`})
	chdir(t, dir)
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	if err = os.Symlink(git, filepath.Join(bin, "git")); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"act": act, "docker": docker} {
		if body != "" {
			if err = os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body), 0755); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Setenv("PATH", bin)
	t.Setenv("HUGIN_CI_SKIP", "1")
	return dir, data
}

func actHistory(t *testing.T, data string, code int) (record.RunInfo, []record.Event) {
	t.Helper()
	s, err := record.OpenReadOnly(data)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	rows, err := s.List(2)
	if err != nil || len(rows) != 1 || rows[0].Code == nil || *rows[0].Code != code || rows[0].Kind != "workflow" {
		t.Fatalf("history %v, err %v", rows, err)
	}
	events, err := s.Events([]string{rows[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	return rows[0], events
}

func TestHookActRecordsJobs(t *testing.T) {
	_, data := actFixture(t, `[ "$#" = 20 ] && [ "$*" = 'pull_request -W .github/workflows/ci.yml --json --action-offline-mode --pull=false --container-options -v hugin-ci-packages:/var/cache/hugin-ci --env npm_config_cache=/var/cache/hugin-ci/npm --env npm_config_store_dir=/var/cache/hugin-ci/pnpm --env YARN_CACHE_FOLDER=/var/cache/hugin-ci/yarn --env GOMODCACHE=/var/cache/hugin-ci/go/mod --env GOCACHE=/var/cache/hugin-ci/go/build --env PIP_CACHE_DIR=/var/cache/hugin-ci/pip' ] && [ -f .github/workflows/ci.yml ] || exit 8
echo '{"jobID":"a","msg":"compiled","jobResult":"success"}'
echo '{"jobID":"inner","msg":"called job","jobResult":"failure"}'
echo 'plain diagnostic' >&2
echo '{"jobID":"b","msg":"tests failed","jobResult":"failure"}'
exit 17`, `[ "$*" = info ]`)
	r := runCLI(t, "", "act", "ci.yml", "--event", "pull_request")
	if r.code != 1 {
		t.Fatalf("CLI %+v", r)
	}
	row, events := actHistory(t, data, 1)
	if row.Source != "manual" || row.Branch != "main" {
		t.Fatal(row)
	}
	var got []string
	for _, e := range events {
		got = append(got, e.Check+":"+string(e.Status))
	}
	want := []string{"a:planned", "b:planned", "a:started", "a:passed", "b:started", "b:failed"}
	if !slices.Equal(got, want) {
		t.Fatalf("events %v, want %v", got, want)
	}
	log, err := os.ReadFile(filepath.Join(data, "logs", row.ID+".log"))
	if err != nil || !strings.Contains(string(log), "[a] compiled\n[inner] called job\nplain diagnostic\n[b] tests failed") {
		t.Fatalf("log %q, err %v", log, err)
	}
}

// A host port already held stops the run before act: every job is not run,
// and the log says who holds the port and how to free it.
func TestHookActRefusesABusyPort(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if errors.Is(err, syscall.EPERM) {
		t.Skip("this sandbox forbids listening on a local port")
	}
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	port := strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
	dir, data := actFixture(t, `exit 8`, `exit 0`)
	testutil.Write(t, dir, map[string]string{".github/workflows/ci.yml": `on: push
jobs:
  a:
    runs-on: linux
    services:
      db:
        image: postgres:16
        ports: ["` + port + `:5432"]
    steps:
      - run: test
`})
	r := runCLI(t, "", "act", "ci.yml")
	if r.code != 2 {
		t.Fatalf("CLI %+v", r)
	}
	row, events := actHistory(t, data, 2)
	if len(events) != 2 || events[1].Status != record.StatusNotRun {
		t.Fatalf("events %+v", events)
	}
	log, err := os.ReadFile(filepath.Join(data, "logs", row.ID+".log"))
	if err != nil || !strings.Contains(string(log), port) || !strings.Contains(string(log), "lsof -nP -iTCP:"+port) {
		t.Fatalf("log %q, err %v", log, err)
	}
	// On this machine's own runner no container publishes the port.
	if r := runCLI(t, "", "act", "ci.yml", "--runner", "host"); r.code == 2 {
		t.Fatalf("host runner refused a busy port: %+v", r)
	}
}

// On the host runner act gets the labels mapped to this machine, and the run
// neither asks Docker nor needs it.
func TestHookActOnHostSkipsDocker(t *testing.T) {
	_, data := actFixture(t, `case "$*" in *"-P ubuntu-latest=-self-hosted"*"-P linux=-self-hosted"*) ;; *) exit 8 ;; esac
case "$*" in *--pull*) exit 9 ;; esac
echo '{"jobID":"a","msg":"compiled","jobResult":"success"}'
echo '{"jobID":"b","msg":"done","jobResult":"success"}'`, `exit 7`)
	r := runCLI(t, "", "act", "ci.yml", "--runner", "host")
	if r.code != 0 {
		t.Fatalf("CLI %+v", r)
	}
	row, _ := actHistory(t, data, 0)
	log, err := os.ReadFile(filepath.Join(data, "logs", row.ID+".log"))
	if err != nil || !strings.Contains(string(log), i18n.T("act.host")) {
		t.Fatalf("log %q, err %v", log, err)
	}
	if r := runCLI(t, "", "act", "ci.yml", "--runner", "vm"); r.code != 2 {
		t.Fatalf("unknown runner %+v", r)
	}
}

func TestHookActPreflightNotRun(t *testing.T) {
	for _, tc := range []struct{ name, act, docker, reason string }{
		{"missing act", "", "exit 0", "act"},
		{"docker offline", "exit 99", "exit 1", "Docker"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, data := actFixture(t, tc.act, tc.docker)
			r := runCLI(t, "", "act", "ci.yml")
			if r.code != 2 {
				t.Fatal(r)
			}
			_, ev := actHistory(t, data, 2)
			if len(ev) != 4 {
				t.Fatal(ev)
			}
			for i, id := range []string{"a", "b"} {
				if ev[i].Check != id || ev[i].Status != record.StatusPlanned || ev[i+2].Check != id || ev[i+2].Status != record.StatusNotRun || !strings.Contains(ev[i+2].Reason, tc.reason) || !strings.Contains(r.stdout+r.stderr, ev[i+2].Reason) {
					t.Fatal(ev, r)
				}
			}
		})
	}
}

func TestHookActValidation(t *testing.T) {
	_, data := actFixture(t, "exit 99", "exit 99")
	for _, args := range [][]string{{"../x.yml"}, {`..\x.yml`}, {"missing.yml"}, {"ci.yml", "--event", "release"}, {"ci.yml", "--source", "manual"}, {}} {
		r := runCLI(t, "", append([]string{"act"}, args...)...)
		if r.code != 2 || r.stderr == "" {
			t.Fatalf("args %v: %+v", args, r)
		}
	}
	if _, err := os.Stat(filepath.Join(data, "history.db")); !os.IsNotExist(err) {
		t.Fatalf("validation created history: %v", err)
	}
}

// act stops with "Could not find any stages to run" for an event the workflow
// does not declare, so hugin-ci refuses it before recording a run.
func TestHookActUndeclaredEvent(t *testing.T) {
	dir, data := actFixture(t, "exit 99", "exit 99")
	testutil.Write(t, dir, map[string]string{".github/workflows/deploy.yml": `on:
  deployment_status:
jobs:
  submit:
    runs-on: linux
    steps:
      - run: test
`})
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"ci.yml", "--event", "workflow_dispatch"}, "push, pull_request"},
		{[]string{"deploy.yml"}, "deployment_status"},
		{[]string{"deploy.yml", "--event", "workflow_dispatch"}, "deployment_status"},
	} {
		r := runCLI(t, "", append([]string{"act"}, tc.args...)...)
		if r.code != 2 || !strings.Contains(r.stderr, tc.want) {
			t.Fatalf("args %v: %+v", tc.args, r)
		}
	}
	if _, err := os.Stat(filepath.Join(data, "history.db")); !os.IsNotExist(err) {
		t.Fatalf("an undeclared event created history: %v", err)
	}
}

func TestActIDFile(t *testing.T) {
	_, data := actFixture(t, `[ "$1" = push ] && [ -s "$RUN_ID_FILE" ]`, "exit 0")
	path := filepath.Join(t.TempDir(), "run-id")
	t.Setenv("RUN_ID_FILE", path)
	help := runCLI(t, "", "act", "--help")
	if help.code != 0 || strings.Contains(help.stdout, "--source") || strings.Contains(help.stdout, "--id-file") {
		t.Fatal(help)
	}
	r := runCLI(t, "", "act", "ci.yml", "--source", "app", "--id-file", path)
	if r.code != 0 {
		t.Fatal(r)
	}
	row, events := actHistory(t, data, 0)
	id, err := os.ReadFile(path)
	if err != nil || string(id) != row.ID+"\n" || row.Source != "app" {
		t.Fatal(row, string(id), err)
	}
	if len(events) != 4 || events[2].Status != record.StatusNotRun || events[3].Reason != "no result from act" {
		t.Fatal(events)
	}
}

func TestHookActCanceledRunFinishes(t *testing.T) {
	dir, data := actFixture(t, `echo running > ready
exec /bin/sleep 60`, "exit 0")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	cmd := newRootCmd()
	cmd.SetArgs([]string{"act", "ci.yml"})
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	done := make(chan error, 1)
	go func() { done <- cmd.ExecuteContext(ctx) }()
	for deadline := time.Now().Add(3 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(filepath.Join(dir, "ready")); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("act did not start")
		}
	}
	cancel()
	select {
	case err := <-done:
		if err != exitCode(1) {
			t.Fatalf("cancelled command: %v", err)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("run did not finish")
	}
	actHistory(t, data, 1)
}

func TestHookActJobFlag(t *testing.T) {
	_, data := actFixture(t, `[ "$#" = 22 ] && [ "$*" = 'push -W .github/workflows/ci.yml --json --action-offline-mode --pull=false --container-options -v hugin-ci-packages:/var/cache/hugin-ci --env npm_config_cache=/var/cache/hugin-ci/npm --env npm_config_store_dir=/var/cache/hugin-ci/pnpm --env YARN_CACHE_FOLDER=/var/cache/hugin-ci/yarn --env GOMODCACHE=/var/cache/hugin-ci/go/mod --env GOCACHE=/var/cache/hugin-ci/go/build --env PIP_CACHE_DIR=/var/cache/hugin-ci/pip -j b' ] || exit 8
echo '{"jobID":"b","msg":"ok","jobResult":"success"}'`, `exit 0`)
	if r := runCLI(t, "", "act", "ci.yml", "--job", "b"); r.code != 0 {
		t.Fatalf("CLI %+v", r)
	}
	_, events := actHistory(t, data, 0)
	var got []string
	for _, e := range events {
		got = append(got, e.Check+":"+string(e.Status))
	}
	if want := []string{"b:planned", "a:skipped", "b:started", "b:passed"}; !slices.Equal(got, want) {
		t.Fatalf("events %v", got)
	}
	if r := runCLI(t, "", "act", "ci.yml", "--job", "nope"); r.code != 2 || !strings.Contains(r.stderr, "a, b") {
		t.Fatalf("CLI %+v", r)
	}
}

func TestHookActOfflineFlag(t *testing.T) {
	_, data := actFixture(t, `[ "$1" = --version ] && exit 0
case "$*" in *"--network none"*) ;; *) exit 9 ;; esac
echo '{"jobID":"a","msg":"ok","jobResult":"success"}'
echo '{"jobID":"b","msg":"ok","jobResult":"success"}'
exit 0`, `exit 0`)
	if r := runCLI(t, "", "act", "ci.yml", "--offline"); r.code != 0 {
		t.Fatalf("CLI %+v", r)
	}
	actHistory(t, data, 0)
	if r := runCLI(t, "", "act", "ci.yml", "--offline", "--runner", "host"); r.code != 2 {
		t.Fatalf("host + offline %+v", r)
	}
}

func TestActPurgeCache(t *testing.T) {
	actFixture(t, "exit 0", `echo "$@" >> "$HOME/docker-args"
exit 0`)
	r := runCLI(t, "", "act", "--purge-cache")
	if r.code != 0 || !strings.Contains(r.stdout, i18n.T("act.cache.purged")) {
		t.Fatalf("CLI %+v", r)
	}
	data, _ := os.ReadFile(filepath.Join(os.Getenv("HOME"), "docker-args"))
	if strings.TrimSpace(string(data)) != "volume rm "+act.PackageVolume {
		t.Fatalf("docker args %q", data)
	}
	if r := runCLI(t, "", "act", "--purge-cache", "ci.yml"); r.code != 2 || !strings.Contains(r.stderr, i18n.T("act.err.purgeargs")) {
		t.Fatalf("with a workflow %+v", r)
	}
}

func TestActPurgeCacheInUse(t *testing.T) {
	actFixture(t, "exit 0", `echo "Error response from daemon: remove hugin-ci-packages: volume is in use - [3f2a]" >&2
exit 1`)
	if r := runCLI(t, "", "act", "--purge-cache"); r.code != 1 || !strings.Contains(r.stderr, i18n.T("act.cache.inuse")) {
		t.Fatalf("CLI %+v", r)
	}
}
