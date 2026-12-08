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
