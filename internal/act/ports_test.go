package act

import (
	"context"
	"errors"
	"net"
	"runtime"
	"strconv"
	"syscall"
	"testing"
)

func TestDescribeUse(t *testing.T) {
	for _, tc := range []struct {
		pid           int
		command, goos string
		stop, inspect string
		docker        bool
	}{
		{812, "postgres", "darwin", "kill 812", "lsof -nP -iTCP:5432 -sTCP:LISTEN", false},
		{95, "com.docker.backend", "darwin", "docker stop $(docker ps -q --filter publish=5432)", "lsof -nP -iTCP:5432 -sTCP:LISTEN", true},
		{0, "", "darwin", "", "sudo lsof -nP -iTCP:5432 -sTCP:LISTEN", false},
		{77, "", "windows", "taskkill /PID 77", "netstat -ano | findstr :5432", false},
	} {
		u := describeUse("5432", tc.pid, tc.command, tc.goos)
		if u.Stop != tc.stop || u.Inspect != tc.inspect || u.Docker != tc.docker {
			t.Errorf("%+v: got %+v", tc, u)
		}
	}
	if got := (PortUse{PID: 812, Command: "postgres"}).Owner(); got != "postgres (PID 812)" {
		t.Errorf("owner %q", got)
	}
}

func TestParseLsof(t *testing.T) {
	pid, cmd := parseLsof([]byte("p812\ncpostgres\nf7\np900\ncother\n"))
	if pid != 812 || cmd != "postgres" {
		t.Fatalf("got %d %q", pid, cmd)
	}
	if pid, cmd := parseLsof(nil); pid != 0 || cmd != "" {
		t.Fatalf("empty: %d %q", pid, cmd)
	}
}

func TestBusyPortsSeesAListener(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if errors.Is(err, syscall.EPERM) {
		t.Skip("this sandbox forbids listening on a local port")
	}
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	held := strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	freePort := strconv.Itoa(free.Addr().(*net.TCPAddr).Port)
	free.Close()

	owner := func(context.Context, string) (int, string) { return 42, "probe" }
	uses := busyPorts(context.Background(), []string{held, freePort}, portBusy, owner)
	stop := "kill 42"
	if runtime.GOOS == "windows" {
		stop = "taskkill /PID 42"
	}
	if len(uses) != 1 || uses[0].Port != held || uses[0].Stop != stop {
		t.Fatalf("uses %+v", uses)
	}
}
