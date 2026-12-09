package cli

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/config"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/testutil"
)

func loadUserConfig(t *testing.T, yml string) config.Config {
	t.Helper()
	i18n.Init("en")
	userDir := t.TempDir()
	if yml != "" {
		p := filepath.Join(userDir, "hugin-ci", "config.yml")
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(yml), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := config.Load("", userDir)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

// recordFetch replaces scanFetch with a recorder for the test.
func recordFetch(t *testing.T) *[]string {
	t.Helper()
	var got []string
	old := scanFetch
	scanFetch = func(_ context.Context, tool string, _ io.Writer) (string, error) {
		got = append(got, tool)
		return "", nil
	}
	t.Cleanup(func() { scanFetch = old })
	return &got
}

func TestScanFetchesByDefault(t *testing.T) {
	recordFetch(t)
	if fetcherFor(loadUserConfig(t, ""), false) == nil {
		t.Fatal("downloads should be on by default")
	}
}

func TestScanNoDownloadFlag(t *testing.T) {
	recordFetch(t)
	if fetcherFor(loadUserConfig(t, ""), true) != nil {
		t.Fatal("--no-download must leave Fetch nil")
	}
	// The flag is accepted by the command itself.
	dir := testutil.NewRepo(t)
	isolate(t)
	hideSecurityTools(t)
	testutil.Commit(t, dir, map[string]string{"go.mod": "module example.com/a\n\ngo 1.22\n", "a.go": "package a\n"})
	chdir(t, dir)
	got := recordFetch(t)
	if r := runCLI(t, "", "scan", "--security", "--no-download", "--out", t.TempDir()); r.code != 0 {
		t.Fatalf("code %d\n%s\n%s", r.code, r.stdout, r.stderr)
	}
	if len(*got) != 0 {
		t.Fatalf("fetched %v with --no-download", *got)
	}
}

func TestScanOfflineNoDownload(t *testing.T) {
	recordFetch(t)
	if fetcherFor(loadUserConfig(t, "security:\n  offline: true\n"), false) != nil {
		t.Fatal("security.offline must leave Fetch nil")
	}
}

func TestScanToolsDownloadFalse(t *testing.T) {
	recordFetch(t)
	if fetcherFor(loadUserConfig(t, "tools:\n  download: false\n"), false) != nil {
		t.Fatal("tools.download: false must leave Fetch nil")
	}
}
