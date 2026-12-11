//go:build !windows

package act

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/workflows"
)

// These tests run a fake act shell script (fakeAct, POSIX only).

func TestRunPassesJobFlag(t *testing.T) {
	for _, job := range []string{"deploy", ""} {
		root := fakeAct(t, `echo "$@" > args
`)
		w := Workflow{File: chain(), root: root, Job: job}
		w.Name = "ci.yml"
		t.Setenv("HOME", t.TempDir())
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		if _, err := w.Run(t.Context(), "push", io.Discard, func(Change) {}); err != nil {
			t.Fatal(err)
		}
		data, _ := os.ReadFile(filepath.Join(root, "args"))
		args := strings.TrimSpace(string(data))
		if job != "" && !strings.HasSuffix(args, " -j deploy") || job == "" && slices.Contains(strings.Fields(args), "-j") {
			t.Errorf("Job %q: act args %q", job, args)
		}
	}
}

func TestSharedPortsOnlySelected(t *testing.T) {
	root := fakeAct(t, `echo "$@" > args
`)
	w := Workflow{File: workflows.File{Name: "ci.yml", Jobs: []workflows.Job{
		{ID: "a"},
		{ID: "db1", HostPorts: []string{"5432"}},
		{ID: "db2", HostPorts: []string{"5432"}},
	}}, root: root, Job: "a"}
	if got := w.SharedPorts(); len(got) != 0 {
		t.Fatalf("SharedPorts %v", got)
	}
	if got := w.HostPorts(); len(got) != 0 {
		t.Fatalf("HostPorts %v", got)
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if _, err := w.Run(t.Context(), "push", io.Discard, func(Change) {}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(root, "args"))
	if strings.Contains(string(data), "--concurrent-jobs") {
		t.Fatalf("act args %q", data)
	}
}
