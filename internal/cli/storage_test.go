//go:build !windows

package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/record"
)

// storageFixture isolates the CLI with a fake docker logging its calls and
// one remembered passing check.
func storageFixture(t *testing.T) (calls string) {
	t.Helper()
	isolate(t)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	calls = filepath.Join(t.TempDir(), "docker-calls")
	fakeBin(t, map[string]string{"docker": `echo "$@" >> "` + calls + `"`})
	dataDir, _ := DataDir()
	s, err := record.Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	_ = s.MarkPassed("k")
	s.Close()
	return calls
}

func TestStorageListAndPurgeResults(t *testing.T) {
	storageFixture(t)
	r := runCLI(t, "", "storage")
	if r.code != 0 || !strings.Contains(r.stdout, i18n.T("storage.results.size", 1)) || !strings.Contains(r.stdout, "workflows") {
		t.Fatalf("list %+v", r)
	}
	if r := runCLI(t, "", "storage", "purge", "results"); r.code != 0 || !strings.Contains(r.stdout, i18n.T("storage.purged", i18n.T("storage.results"))) {
		t.Fatalf("purge results %+v", r)
	}
	if r := runCLI(t, "", "storage"); !strings.Contains(r.stdout, i18n.T("storage.results.size", 0)) {
		t.Fatalf("after purge %+v", r)
	}
}

func TestStoragePurgeDocker(t *testing.T) {
	calls := storageFixture(t)
	for _, item := range []string{"workflows", "images"} {
		if r := runCLI(t, "", "storage", "purge", item); r.code != 0 {
			t.Fatalf("purge %s %+v", item, r)
		}
	}
	data, _ := os.ReadFile(calls)
	if !strings.Contains(string(data), "volume rm hugin-ci-packages") || !strings.Contains(string(data), "image rm ") {
		t.Fatalf("docker calls %q", data)
	}
}

func TestStoragePurgeArgs(t *testing.T) {
	storageFixture(t)
	if r := runCLI(t, "", "storage", "purge"); r.code != 2 || !strings.Contains(r.stderr, i18n.T("storage.err.args")) {
		t.Fatalf("no item %+v", r)
	}
	if r := runCLI(t, "", "storage", "purge", "nope"); r.code != 2 || !strings.Contains(r.stderr, i18n.T("storage.unknown", "nope")) {
		t.Fatalf("unknown item %+v", r)
	}
}
