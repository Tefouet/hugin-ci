package tui

import (
	"context"
	"runtime"
	"testing"
	"time"
)

func TestExecLauncherLines(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses /bin/sh")
	}
	p, err := execLauncher{exe: "/bin/sh"}.Start(context.Background(), t.TempDir(), []string{"-c", "echo a; echo b >&2; exit 3"})
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for l := range p.Lines() {
		lines = append(lines, l)
	}
	select {
	case code := <-p.Done():
		if code != 3 {
			t.Fatalf("code %d, want 3", code)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no exit code")
	}
	if len(lines) != 2 || lines[0] != "a" || lines[1] != "b" {
		t.Fatalf("lines %q", lines)
	}
}
