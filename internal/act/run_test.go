//go:build !windows

package act

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/testutil"
	"github.com/Tefouet/hugin-ci/internal/workflows"
)

func fakeAct(t *testing.T, body string) string {
	t.Helper()
	root, bin := t.TempDir(), t.TempDir()
	testutil.Write(t, root, map[string]string{".github/workflows/ci.yml": "on: push\njobs:\n  a:\n    runs-on: linux\n    steps:\n      - run: test\n"})
	if err := os.WriteFile(filepath.Join(bin, "act"), []byte("#!/bin/sh\n"+body), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	return root
}

func TestActRunCancelKillsGroup(t *testing.T) {
	root := fakeAct(t, `trap 'echo interrupted > signal; exit 0' INT
(trap '' INT; exec /bin/sleep 60) </dev/null >/dev/null 2>&1 &
echo "$$ $!" > pids
wait
`)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan int, 1)
	go func() {
		code, _ := Run(ctx, root, "ci.yml", "push", io.Discard, func(Change) {})
		done <- code
	}()
	var pids []string
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); {
		data, _ := os.ReadFile(filepath.Join(root, "pids"))
		pids = strings.Fields(string(data))
		if len(pids) == 2 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(pids) != 2 {
		t.Fatal("fake act did not start its child")
	}
	cancel()
	deadline := time.Now().Add(4 * time.Second)
	select {
	case code := <-done:
		if code == 0 {
			t.Error("cancelled act succeeded")
		}
	case <-time.After(time.Until(deadline)):
		t.Fatal("runner did not stop in four seconds")
	}
	if _, err := os.Stat(filepath.Join(root, "signal")); err != nil {
		t.Error("act did not receive SIGINT")
	}
	for _, raw := range pids {
		pid, err := strconv.Atoi(raw)
		if err != nil || pid <= 1 {
			t.Fatalf("invalid PID %q", raw)
		}
		for syscall.Kill(pid, 0) == nil {
			state, _ := exec.Command("/bin/ps", "-o", "stat=", "-p", raw).Output()
			if strings.HasPrefix(strings.TrimSpace(string(state)), "Z") {
				break
			}
			if time.Now().After(deadline) {
				_ = syscall.Kill(pid, syscall.SIGKILL)
				t.Fatalf("PID %d survived cancellation", pid)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
}

func TestActRunContinuesAfterLongLine(t *testing.T) {
	root := fakeAct(t, `/bin/cat output
echo '{"jobID":"a","msg":"end","jobResult":"success"}' >&2
`)
	if err := os.WriteFile(filepath.Join(root, "output"), []byte(strings.Repeat("x", 2<<20)+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	var changes []Change
	code, err := Run(t.Context(), root, "ci.yml", "push", &out, func(c Change) { changes = append(changes, c) })
	if err != nil || code != 0 || out.String() != strings.Repeat("x", 1<<20)+"\n[a] end\n" || len(changes) != 2 || changes[1].Status != "passed" {
		t.Fatalf("code %d, err %v, log length %d, changes %v", code, err, out.Len(), changes)
	}
}

func TestPreflightDockerDeadline(t *testing.T) {
	before := time.Now()
	_, ok := Preflight(t.Context(), func(string) (string, error) { return "/fake/act", nil }, func(ctx context.Context) error {
		deadline, ok := ctx.Deadline()
		if !ok || deadline.Before(before.Add(4900*time.Millisecond)) || deadline.After(time.Now().Add(5*time.Second)) {
			t.Fatalf("probe deadline %v", deadline)
		}
		return context.DeadlineExceeded
	})
	if ok {
		t.Fatal("unavailable Docker passed preflight")
	}
}

func TestPlatformArgsOnlyWithoutConfig(t *testing.T) {
	none := func(string) bool { return false }
	args := platformArgs("/repo", "/home/u", "/home/u/Library/Application Support", "", none)
	if len(args) != 2*len(defaultPlatforms) || args[0] != "-P" || args[1] != defaultPlatforms[0] {
		t.Fatalf("args without config = %v", args)
	}
	for _, config := range []string{
		"/repo/.actrc", "/home/u/.actrc", "/home/u/.config/act/actrc",
		"/home/u/Library/Application Support/act/actrc", "/xdg/act/actrc",
	} {
		only := func(path string) bool { return path == config }
		if got := platformArgs("/repo", "/home/u", "/home/u/Library/Application Support", "/xdg", only); got != nil {
			t.Errorf("with %s: %v", config, got)
		}
	}
}

func TestPullArgsKeepLocalImagesUnlessConfigured(t *testing.T) {
	files := map[string]string{}
	read := fakeRead(files)
	pull := func() []string { return pullArgs("/repo", "/home/u", "/cfg", "", read) }
	if got := pull(); len(got) != 1 || got[0] != "--pull=false" {
		t.Fatalf("no config: %v", got)
	}
	files["/home/u/.actrc"] = "-P ubuntu-latest=img\n--container-architecture=linux/amd64\n"
	if got := pull(); len(got) != 1 {
		t.Fatalf("config without pull: %v", got)
	}
	for _, line := range []string{"--pull=true", "--pull", "  -p false", "-p=true"} {
		files["/repo/.actrc"] = "-P x=y\n" + line + "\n"
		if got := pull(); got != nil {
			t.Errorf("%q: %v", line, got)
		}
	}
}

// optistore's case: release.yml calls quality.yml, whose jobs each publish
// Postgres on 5432. Run side by side on one Docker, all but one fail.
func TestSharedPortsFollowCalledWorkflows(t *testing.T) {
	root := t.TempDir()
	testutil.Write(t, root, map[string]string{
		".github/workflows/release.yml": `on: push
jobs:
  quality:
    uses: ./.github/workflows/quality.yml
  publish:
    needs: quality
    runs-on: ubuntu-latest
    steps:
      - run: echo
`,
		".github/workflows/quality.yml": `on: [push, workflow_call]
jobs:
  api:
    runs-on: ubuntu-latest
    services:
      postgres:
        image: postgres:16
        ports: ["5432:5432", "6379"]
    steps:
      - run: echo
  e2e:
    runs-on: ubuntu-latest
    services:
      db:
        image: postgres:16
        ports: ["127.0.0.1:5432:5432/tcp"]
    steps:
      - run: echo
  web:
    runs-on: ubuntu-latest
    strategy:
      matrix:
        browser: [a, b]
    container:
      image: node
      ports: ["3000:3000"]
    steps:
      - run: echo
`,
		".github/workflows/lone.yml": `on: push
jobs:
  only:
    runs-on: ubuntu-latest
    services:
      db:
        image: postgres:16
        ports: ["5432:5432"]
    steps:
      - run: echo
`,
	})
	for file, want := range map[string]string{"release.yml": "3000 5432", "quality.yml": "3000 5432", "lone.yml": ""} {
		w, err := LoadWorkflow(root, file)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(w.SharedPorts(), " "); got != want {
			t.Errorf("%s: shared ports %q, want %q", file, got, want)
		}
	}
}

func TestHostArgsMapRunnersToThisMachine(t *testing.T) {
	args := hostArgs([]workflows.Job{
		{RunsOn: []string{"ubuntu-latest"}},
		{RunsOn: []string{"self-hosted", "linux"}},
		{RunsOn: []string{"windows-latest"}},
		{RunsOn: []string{"${{ matrix.os }}"}},
	})
	joined := strings.Join(args, " ")
	for _, want := range []string{"-P ubuntu-latest=-self-hosted", "-P macos-latest=-self-hosted", "-P self-hosted=-self-hosted", "-P linux=-self-hosted"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q in %s", want, joined)
		}
	}
	if strings.Contains(joined, "windows") || strings.Contains(joined, "matrix") || strings.Count(joined, "ubuntu-latest") != 1 {
		t.Fatalf("args %s", joined)
	}
}

func TestActRunExplainsAnEarlyStop(t *testing.T) {
	root := fakeAct(t, `echo 'Please choose the default image'
echo '{"level":"fatal","msg":"EOF","time":"now"}' >&2
exit 1
`)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var out bytes.Buffer
	var changes []Change
	code, _ := Run(t.Context(), root, "ci.yml", "push", &out, func(c Change) { changes = append(changes, c) })
	if code != 1 || !strings.HasSuffix(out.String(), "✗ "+i18n.T("act.stopped", "EOF")+"\n") {
		t.Fatalf("code %d, log %q", code, out.String())
	}
	if len(changes) != 1 || changes[0].Reason != "act.reason.stopped" {
		t.Fatalf("changes %v", changes)
	}
}

func TestErrorMessage(t *testing.T) {
	for raw, want := range map[string]string{
		`{"level":"fatal","msg":"EOF"}`:                       "EOF",
		`{"level":"info","msg":"fine"}`:                       "",
		`time="x" level=fatal msg=EOF`:                        "EOF",
		`time="x" level=error msg="Cannot connect to Docker"`: "Cannot connect to Docker",
		`plain output`: "",
	} {
		if got := errorMessage(ParseLine([]byte(raw))); got != want {
			t.Errorf("%s: %q, want %q", raw, got, want)
		}
	}
}

func TestActRunPassesPlatformsWithoutConfig(t *testing.T) {
	root := fakeAct(t, `echo "$@" > args
echo '{"jobID":"a","msg":"end","jobResult":"success"}'
`)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if _, err := Run(t.Context(), root, "ci.yml", "push", io.Discard, func(Change) {}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(root, "args"))
	if !strings.Contains(string(data), "-P "+defaultPlatforms[0]) {
		t.Fatalf("act args %q", data)
	}
}

func TestActStepsRedacted(t *testing.T) {
	root := fakeAct(t, `printf '%s\n' '{"jobID":"a","stage":"Main","step":"test","stepID":["0"],"msg":"token SECRETVALUE42","raw_output":true}' >&2
echo 'plain SECRETVALUE42'
echo '{"jobID":"a","msg":"end","jobResult":"success"}' >&2
`)
	w, err := LoadWorkflow(root, "ci.yml")
	if err != nil {
		t.Fatal(err)
	}
	var out, steps bytes.Buffer
	w.Steps = &steps
	w.Redact = func(s string) string { return strings.ReplaceAll(s, "SECRETVALUE42", "REDACTED(X)") }
	if _, err := w.Run(t.Context(), "push", &out, func(Change) {}); err != nil {
		t.Fatal(err)
	}
	for name, got := range map[string]string{"out": out.String(), "steps": steps.String()} {
		if strings.Contains(got, "SECRETVALUE42") || !strings.Contains(got, "REDACTED(X)") {
			t.Errorf("%s not redacted:\n%s", name, got)
		}
	}
}

func TestActArgsNetworkNone(t *testing.T) {
	for _, tc := range []struct {
		network string
		host    bool
		want    bool
	}{{"none", false, true}, {"", false, false}, {"host", false, false}, {"none", true, false}} {
		root := fakeAct(t, `echo "$@" > args
echo '{"jobID":"a","msg":"end","jobResult":"success"}'
`)
		t.Setenv("HOME", t.TempDir())
		w, err := LoadWorkflow(root, "ci.yml")
		if err != nil {
			t.Fatal(err)
		}
		w.Network, w.Host = tc.network, tc.host
		if _, err := w.Run(t.Context(), "push", io.Discard, func(Change) {}); err != nil {
			t.Fatal(err)
		}
		data, _ := os.ReadFile(filepath.Join(root, "args"))
		if got := strings.Contains(string(data), "--network none"); got != tc.want || (tc.host && strings.Contains(string(data), "--network")) {
			t.Errorf("network %q host %v: args %q", tc.network, tc.host, data)
		}
	}
}

// fakeRead reads the files of the map: an actrc in a test.
func fakeRead(files map[string]string) func(string) ([]byte, error) {
	return func(path string) ([]byte, error) {
		if s, ok := files[path]; ok {
			return []byte(s), nil
		}
		return nil, os.ErrNotExist
	}
}

func cacheArgs(jobs []workflows.Job, actrc string) []string {
	files := map[string]string{}
	if actrc != "" {
		files["/home/u/.actrc"] = actrc
	}
	return packageCacheArgs(jobs, "/repo", "/home/u", "/cfg", "", fakeRead(files))
}

var plainJobs = []workflows.Job{{ID: "a"}}

func TestPackageCacheArgs(t *testing.T) {
	args := cacheArgs(plainJobs, "")
	if len(args) < 2 || args[0] != "--container-options" || args[1] != "-v hugin-ci-packages:/var/cache/hugin-ci" {
		t.Fatalf("no actrc: %v", args)
	}
	for _, env := range []string{
		"npm_config_cache=/var/cache/hugin-ci/npm",
		"npm_config_store_dir=/var/cache/hugin-ci/pnpm",
		"YARN_CACHE_FOLDER=/var/cache/hugin-ci/yarn",
		"GOMODCACHE=/var/cache/hugin-ci/go/mod",
		"GOCACHE=/var/cache/hugin-ci/go/build",
		"PIP_CACHE_DIR=/var/cache/hugin-ci/pip",
	} {
		if i := slices.Index(args, env); i < 1 || args[i-1] != "--env" {
			t.Errorf("missing --env %s in %v", env, args)
		}
	}
}

// A job in a container of its own gets neither the volume nor, safely, the
// variables: act passes --env to every job.
func TestPackageCacheArgsContainerJob(t *testing.T) {
	if got := cacheArgs([]workflows.Job{{ID: "a"}, {ID: "b", Container: true}}, ""); got != nil {
		t.Errorf("container job: %v", got)
	}
}

func TestPackageCacheArgsKeepWorkflowEnv(t *testing.T) {
	got := cacheArgs([]workflows.Job{{ID: "a", Env: []string{"GOCACHE"}}, {ID: "b"}}, "")
	if slices.Contains(got, "GOCACHE=/var/cache/hugin-ci/go/build") || !slices.Contains(got, "GOMODCACHE=/var/cache/hugin-ci/go/mod") {
		t.Errorf("workflow env: %v", got)
	}
}

// Own container options keep the user's setup; so do runner images that run
// as a user who cannot write to the volume.
func TestPackageCacheArgsActrc(t *testing.T) {
	for _, line := range []string{"--container-options=--cpus 2", `--container-options "-m 1g"`, "-P ubuntu-latest=ghcr.io/catthehacker/ubuntu:runner-22.04", "--platform=ubuntu-latest=catthehacker/ubuntu:runner-latest"} {
		if got := cacheArgs(plainJobs, line+"\n"); got != nil {
			t.Errorf("%q: %v", line, got)
		}
	}
	if cacheArgs(plainJobs, "--container-architecture linux/amd64\n-P ubuntu-latest=catthehacker/ubuntu:act-latest\n") == nil {
		t.Error("a root image turned the cache off")
	}
}
