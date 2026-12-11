package hook

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/internal/checks"
	"github.com/Tefouet/hugin-ci/internal/record"
	"github.com/Tefouet/hugin-ci/internal/testutil"
	"github.com/Tefouet/hugin-ci/internal/toolget"
)

func fakeTool(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestToolUsesSources(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX scripts")
	}
	root, bin := t.TempDir(), t.TempDir()
	fakeTool(t, filepath.Join(root, "node_modules", ".bin"), "eslint", "echo 'fake 1.2.3'\n")
	fakeTool(t, bin, "cargo", "echo; echo 'cargo 1.90.0 (abc 2026-10-01)'\n")
	fakeTool(t, bin, "slow", "sleep 5\n")
	fakeTool(t, bin, "long", "echo "+strings.Repeat("x", 300)+"\n")
	t.Setenv("PATH", bin)
	oldLocate, oldPin := locateDownloaded, pinnedVersion
	t.Cleanup(func() { locateDownloaded, pinnedVersion = oldLocate, oldPin })
	locateDownloaded = func(tool string) (string, toolget.State) {
		if tool == "gosec" {
			return filepath.Join(bin, "never-run"), toolget.OK
		}
		return "", toolget.Missing
	}
	pinnedVersion = func(string) string { return "2.30.0" }

	start := time.Now()
	got := toolUses(context.Background(), root, []checks.Requirement{
		{CheckID: "node", Tools: []string{"eslint"}},
		{CheckID: "rust", Tools: []string{"cargo"}},
		{CheckID: "go", Tools: []string{"gosec", "missing-tool"}},
		{CheckID: "x", Tools: []string{"slow", "long"}},
	})
	if d := time.Since(start); d > 4500*time.Millisecond {
		t.Errorf("took %v: the version lookups must run with a 3 s limit, in parallel", d)
	}
	want := []record.ToolUse{
		{Check: "node", Tool: "eslint", Version: "fake 1.2.3", Source: "project"},
		{Check: "rust", Tool: "cargo", Version: "cargo 1.90.0 (abc 2026-10-01)", Source: "path"},
		{Check: "go", Tool: "gosec", Version: "2.30.0", Source: "downloaded"},
		{Check: "x", Tool: "slow", Version: "", Source: "path"},
		{Check: "x", Tool: "long", Version: strings.Repeat("x", 80), Source: "path"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
}

func provenanceOf(t *testing.T, dataDir string) record.Provenance {
	t.Helper()
	r := runs(t, dataDir)
	if len(r) == 0 {
		t.Fatal("no run")
	}
	s, err := record.Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	p, err := s.Provenance(r[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPrePushRecordsProvenance(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "marker")
	dir := trustRepo(t, marker, "")
	h := trustHarness(t, dir, "")
	PrePush(context.Background(), h.env)
	p := provenanceOf(t, h.env.DataDir)
	head := testutil.Git(t, dir, "rev-parse", "HEAD")
	if !p.Recorded || p.Info.Commit != head || p.Info.Dirty || p.Info.Version != "test" {
		t.Fatalf("%+v (head %s)", p, head)
	}
	testutil.Write(t, dir, map[string]string{"new.txt": "x\n"})
	h2 := trustHarness(t, dir, "")
	h2.env.DataDir = h.env.DataDir
	Verify(context.Background(), h2.env)
	if p := provenanceOf(t, h.env.DataDir); !p.Info.Dirty {
		t.Fatalf("dirty tree not recorded: %+v", p)
	}
}

func TestActRecordsImages(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX scripts")
	}
	h := actJobHarness(t, jobsWorkflow)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "xdg"))
	act, err := exec.LookPath("act")
	if err != nil {
		t.Fatal(err)
	}
	fakeTool(t, filepath.Dir(act), "act", `[ "$1" = --version ] && echo 'act version 0.2.99'; exit 0`+"\n")
	Act(context.Background(), h.env, "ci.yml", "push", "")
	p := provenanceOf(t, h.env.DataDir)
	want := []record.ToolUse{
		{Check: "act", Tool: "ubuntu-latest", Version: "catthehacker/ubuntu:act-latest", Source: "pinned"},
		{Check: "act", Tool: "ubuntu-24.04", Version: "catthehacker/ubuntu:act-24.04", Source: "pinned"},
		{Check: "act", Tool: "ubuntu-22.04", Version: "catthehacker/ubuntu:act-22.04", Source: "pinned"},
		{Check: "act", Tool: "ubuntu-20.04", Version: "catthehacker/ubuntu:act-20.04", Source: "pinned"},
		{Check: "act", Tool: "act", Version: "act version 0.2.99", Source: "path"},
	}
	if !slices.Equal(p.Tools, want) || p.Info.Commit == "" {
		t.Fatalf("got  %+v\nwant %+v", p, want)
	}
}
