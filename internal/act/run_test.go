//go:build !windows

package act

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/testutil"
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
