package scan

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/testutil"
)

// fakeTool writes an executable shell script named name in a temp dir and
// returns a lookPath that finds only the fake tools.
func fakeTools(t *testing.T, scripts map[string]string) func(string) (string, error) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell scripts")
	}
	dir := t.TempDir()
	for name, body := range scripts {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return func(name string) (string, error) {
		p := filepath.Join(dir, name)
		if _, err := os.Stat(p); err != nil {
			return "", errors.New("not found")
		}
		return p, nil
	}
}

func TestFindOutdatedNPM(t *testing.T) {
	i18n.Init("en")
	root := t.TempDir()
	testutil.Write(t, root, map[string]string{"package.json": "{}"})
	look := fakeTools(t, map[string]string{"npm": `echo '{"left-pad":{"current":"1.0.0","latest":"1.3.0"}}'; exit 1`})
	deps, notRun := FindOutdated(t.Context(), root, look, os.Environ())
	want := Outdated{"npm", "left-pad", "1.0.0", "1.3.0"}
	if len(deps) != 1 || deps[0] != want || len(notRun) != 0 {
		t.Fatalf("deps = %v notRun = %v", deps, notRun)
	}
}

func TestFindOutdatedGo(t *testing.T) {
	i18n.Init("en")
	root := t.TempDir()
	testutil.Write(t, root, map[string]string{"go.mod": "module x\n"})
	look := fakeTools(t, map[string]string{"go": `cat <<'JSON'
{"Path":"x","Main":true,"Version":""}
{"Path":"example.com/a","Version":"v1.0.0","Update":{"Path":"example.com/a","Version":"v1.2.0"}}
{"Path":"example.com/b","Version":"v2.0.0"}
JSON`})
	deps, notRun := FindOutdated(t.Context(), root, look, os.Environ())
	want := Outdated{"go", "example.com/a", "v1.0.0", "v1.2.0"}
	if len(deps) != 1 || deps[0] != want || len(notRun) != 0 {
		t.Fatalf("deps = %v notRun = %v", deps, notRun)
	}
}

func TestFindOutdatedPythonRust(t *testing.T) {
	i18n.Init("en")
	root := t.TempDir()
	testutil.Write(t, root, map[string]string{"requirements.txt": "", "Cargo.toml": ""})
	look := fakeTools(t, map[string]string{
		"pip":            `echo '[{"name":"requests","version":"2.0","latest_version":"2.9"}]'`,
		"cargo":          `echo '{"dependencies":[{"name":"serde","project":"1.0.1","latest":"1.0.9"}]}'`,
		"cargo-outdated": `exit 0`,
	})
	deps, notRun := FindOutdated(t.Context(), root, look, os.Environ())
	if len(deps) != 2 || deps[0] != (Outdated{"python", "requests", "2.0", "2.9"}) || deps[1] != (Outdated{"rust", "serde", "1.0.1", "1.0.9"}) || len(notRun) != 0 {
		t.Fatalf("deps = %v notRun = %v", deps, notRun)
	}
}

func TestFindOutdatedCargoMissing(t *testing.T) {
	i18n.Init("en")
	root := t.TempDir()
	testutil.Write(t, root, map[string]string{"Cargo.toml": ""})
	deps, notRun := FindOutdated(t.Context(), root, noTools, os.Environ())
	if len(deps) != 0 || len(notRun) != 1 || !strings.Contains(notRun[0], "cargo-outdated") {
		t.Fatalf("deps = %v notRun = %v", deps, notRun)
	}
}

func TestFindOutdatedUnparsable(t *testing.T) {
	i18n.Init("en")
	root := t.TempDir()
	testutil.Write(t, root, map[string]string{"package.json": "{}"})
	look := fakeTools(t, map[string]string{"npm": `echo 'not json'`})
	deps, notRun := FindOutdated(t.Context(), root, look, os.Environ())
	if len(deps) != 0 || len(notRun) != 1 {
		t.Fatalf("deps = %v notRun = %v", deps, notRun)
	}
}

func TestFindOutdatedTimeout(t *testing.T) {
	i18n.Init("en")
	old := outdatedTimeout
	outdatedTimeout = 300 * time.Millisecond
	t.Cleanup(func() { outdatedTimeout = old })
	root := t.TempDir()
	testutil.Write(t, root, map[string]string{"package.json": "{}"})
	look := fakeTools(t, map[string]string{"npm": `sleep 30`})
	start := time.Now()
	deps, notRun := FindOutdated(t.Context(), root, look, os.Environ())
	if len(deps) != 0 || len(notRun) != 1 {
		t.Fatalf("deps = %v notRun = %v", deps, notRun)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("took %v", d)
	}
}

func TestFindOutdatedMissing(t *testing.T) {
	i18n.Init("en")
	root := t.TempDir()
	testutil.Write(t, root, map[string]string{"package.json": "{}"})
	deps, notRun := FindOutdated(t.Context(), root, noTools, os.Environ())
	if len(deps) != 0 || len(notRun) != 1 || !strings.Contains(notRun[0], "npm") {
		t.Fatalf("deps = %v notRun = %v", deps, notRun)
	}
}

func TestFindOutdatedNPMErrorPayload(t *testing.T) {
	i18n.Init("en")
	root := t.TempDir()
	testutil.Write(t, root, map[string]string{"package.json": "{}"})
	look := fakeTools(t, map[string]string{"npm": `echo '{"error":{"code":"ENOTFOUND","summary":"x"}}'; exit 1`})
	deps, notRun := FindOutdated(t.Context(), root, look, os.Environ())
	if len(deps) != 0 || len(notRun) != 1 || !strings.Contains(notRun[0], "npm") {
		t.Fatalf("deps = %v notRun = %v", deps, notRun)
	}
}

func TestFindOutdatedNPMSkipsBadEntries(t *testing.T) {
	i18n.Init("en")
	root := t.TempDir()
	testutil.Write(t, root, map[string]string{"package.json": "{}"})
	look := fakeTools(t, map[string]string{"npm": `echo '{"a":"str","b":{"current":"1","latest":""},"c":{"current":"1","latest":"2"}}'; exit 1`})
	deps, _ := FindOutdated(t.Context(), root, look, os.Environ())
	if len(deps) != 1 || deps[0].Name != "c" {
		t.Fatalf("deps = %v", deps)
	}
}

func TestFindOutdatedNPMPackageNamedError(t *testing.T) {
	i18n.Init("en")
	root := t.TempDir()
	testutil.Write(t, root, map[string]string{"package.json": "{}"})
	look := fakeTools(t, map[string]string{"npm": `echo '{"error":{"current":"1.0.0","wanted":"1.0.0","latest":"2.0.0"}}'; exit 1`})
	deps, notRun := FindOutdated(t.Context(), root, look, os.Environ())
	if len(deps) != 1 || deps[0] != (Outdated{"npm", "error", "1.0.0", "2.0.0"}) || len(notRun) != 0 {
		t.Fatalf("deps = %v notRun = %v", deps, notRun)
	}
}

// The parse errors end up in translated not-run lines: their own text is
// translated too.
func TestOutdatedParseErrorsTranslated(t *testing.T) {
	i18n.Init("fr")
	t.Cleanup(func() { i18n.Init("en") })
	for _, k := range []string{"scan.err.outdated.unreadable", "scan.err.outdated.npm"} {
		if i18n.T(k, "") == k {
			t.Fatalf("missing key %s", k)
		}
	}
	unreadable := i18n.T("scan.err.outdated.unreadable", "")
	for name, parse := range map[string]func([]byte) ([]Outdated, error){
		"npm": parseNPM, "go": parseGo, "pip": parsePip, "cargo": parseCargo,
	} {
		_, err := parse([]byte("not json"))
		if err == nil || !strings.HasPrefix(err.Error(), unreadable) {
			t.Errorf("%s: err = %v, want prefix %q", name, err, unreadable)
		}
	}
	payload := `{"code":"E404"}`
	_, err := parseNPM([]byte(`{"error":` + payload + `}`))
	if want := i18n.T("scan.err.outdated.npm", payload); err == nil || err.Error() != want {
		t.Errorf("npm payload: err = %v, want %q", err, want)
	}
}
