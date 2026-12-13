//go:build !windows

package act

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The public purges run the docker on PATH and act's folders under
// XDG_CACHE_HOME.
func TestPublicPurgesUseDockerAndActFolders(t *testing.T) {
	bin, cache := t.TempDir(), t.TempDir()
	calls := filepath.Join(t.TempDir(), "calls")
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte("#!/bin/sh\necho \"$@\" >> "+calls+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("XDG_CACHE_HOME", cache)
	if err := os.MkdirAll(filepath.Join(cache, "act"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cache, "act", "a"), []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	if n := WorkflowCacheBytes(); n != 3 {
		t.Fatalf("size %d", n)
	}
	ctx := context.Background()
	for _, purge := range []func(context.Context) error{PurgePackageCache, PurgeWorkflowCaches, PurgeRunnerImages} {
		if err := purge(ctx); err != nil {
			t.Fatal(err)
		}
	}
	data, _ := os.ReadFile(calls)
	for _, want := range []string{"volume rm hugin-ci-packages", "volume rm act-toolcache", "image rm " + RunnerImages()[0]} {
		if !strings.Contains(string(data), want) {
			t.Errorf("missing %q in %q", want, data)
		}
	}
	if WorkflowCacheBytes() != 0 {
		t.Error("act's folder still there")
	}
}
