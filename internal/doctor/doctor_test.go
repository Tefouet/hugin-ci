package doctor

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/hookinstall"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/testutil"
)

var ctx = context.Background()

func TestMain(m *testing.M) {
	i18n.Init("en")
	os.Exit(m.Run())
}

// find returns the items of a level whose message contains substr.
func find(ds []Diagnosis, l Level, substr string) []Diagnosis {
	var r []Diagnosis
	for _, d := range ds {
		if d.Level == l && strings.Contains(d.Message, substr) {
			r = append(r, d)
		}
	}
	return r
}

// fakeExe creates an executable file standing for the hugin-ci binary.
func fakeExe(t *testing.T) string {
	t.Helper()
	exe := filepath.Join(t.TempDir(), "hugin-ci")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return exe
}

func install(t *testing.T, dataDir string) string {
	t.Helper()
	exe := fakeExe(t)
	if _, err := hookinstall.Install(ctx, hookinstall.Options{
		Exe: exe, DataDir: dataDir, ForceFallback: true, Legacy: hookinstall.LegacyKeep,
	}); err != nil {
		t.Fatal(err)
	}
	return exe
}

func TestNotInstalled(t *testing.T) {
	repo := testutil.NewRepo(t)
	ds := Diagnose(ctx, repo, filepath.Join(t.TempDir(), "data"))
	errs := find(ds, Error, "not installed")
	if len(errs) != 1 || errs[0].Fix != "Run: hugin-ci install" {
		t.Fatalf("want one not-installed error, got %+v", ds)
	}
	if len(find(ds, OK, "writable")) != 1 {
		t.Fatalf("data dir ok item missing: %+v", ds)
	}
}

func TestFallbackWithLocalHooksPath(t *testing.T) {
	repo := testutil.NewRepo(t)
	data := filepath.Join(t.TempDir(), "data")
	exe := install(t, data)
	if ds := Diagnose(ctx, repo, data); len(find(ds, Warn, "sets its own core.hooksPath")) != 0 {
		t.Fatalf("unexpected hooksPath warning: %+v", ds)
	}
	testutil.Git(t, repo, "config", "--local", "core.hooksPath", ".githooks")
	ds := Diagnose(ctx, repo, data)
	w := find(ds, Warn, "sets its own core.hooksPath")
	if len(w) != 1 || !strings.Contains(w[0].Fix, "install --repo") {
		t.Fatalf("want hooksPath warning, got %+v", ds)
	}
	if len(find(ds, Error, "")) != 0 {
		t.Fatalf("unexpected error: %+v", ds)
	}
	// install --repo clears the warning.
	if _, err := hookinstall.Install(ctx, hookinstall.Options{Exe: exe, DataDir: data, RepoDir: repo}); err != nil {
		t.Fatal(err)
	}
	ds = Diagnose(ctx, repo, data)
	if len(find(ds, Warn, "sets its own core.hooksPath")) != 0 || len(find(ds, OK, "install --repo")) != 1 {
		t.Fatalf("want ok after install --repo, got %+v", ds)
	}
}

func TestLegacyAndModern(t *testing.T) {
	repo := testutil.NewRepo(t)
	data := filepath.Join(t.TempDir(), "data")
	if err := gitx.GlobalSet(ctx, "hook.outils-ci-push.command", "outils-ci push"); err != nil {
		t.Fatal(err)
	}
	install(t, data)
	ds := Diagnose(ctx, repo, data)
	if len(find(ds, Warn, "outils-ci")) != 1 {
		t.Fatalf("want legacy warning, got %+v", ds)
	}
}

// onlyGitOnPath sets PATH to a dir holding only a symlink to git.
func onlyGitOnPath(t *testing.T) {
	t.Helper()
	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	if err := os.Symlink(gitPath, filepath.Join(bin, "git")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func TestMissingCargo(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinked git")
	}
	repo := testutil.NewRepo(t)
	onlyGitOnPath(t)
	testutil.Write(t, repo, map[string]string{"Cargo.toml": "[package]\n"})
	ds := Diagnose(ctx, repo, filepath.Join(t.TempDir(), "data"))
	if len(find(ds, Warn, "cargo")) != 1 {
		t.Fatalf("want cargo warning, got %+v", ds)
	}
}

func TestVenvToolsAndUnsupportedManager(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("posix venv layout")
	}
	repo := testutil.NewRepo(t)
	onlyGitOnPath(t)
	testutil.Write(t, repo, map[string]string{
		"pyproject.toml": "[tool.ruff]\n",
		".venv/bin/ruff": "#!/bin/sh\n",
		"package.json":   `{"packageManager":"foo@1"}`,
	})
	if err := os.Chmod(filepath.Join(repo, ".venv/bin/ruff"), 0o755); err != nil {
		t.Fatal(err)
	}
	ds := Diagnose(ctx, repo, filepath.Join(t.TempDir(), "data"))
	if len(find(ds, OK, "ruff found")) != 1 {
		t.Fatalf("venv ruff should be found: %+v", ds)
	}
	if len(find(ds, Warn, "unsupported package manager")) != 1 {
		t.Fatalf("want unsupported manager warning: %+v", ds)
	}
}

func TestDataDirNotWritable(t *testing.T) {
	repo := testutil.NewRepo(t)
	file := filepath.Join(t.TempDir(), "afile")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	ds := Diagnose(ctx, repo, filepath.Join(file, "data")) // parent is a file
	if len(find(ds, Error, "not writable")) != 1 {
		t.Fatalf("want data dir error: %+v", ds)
	}
}

func TestMissingExecutable(t *testing.T) {
	repo := testutil.NewRepo(t)
	data := filepath.Join(t.TempDir(), "data")
	exe := install(t, data)
	if ds := Diagnose(ctx, repo, data); len(find(ds, Error, "no longer exists")) != 0 {
		t.Fatalf("unexpected missing-exe error: %+v", ds)
	}
	if err := os.Remove(exe); err != nil {
		t.Fatal(err)
	}
	ds := Diagnose(ctx, repo, data)
	errs := find(ds, Error, "no longer exists")
	if len(errs) != 1 || !strings.Contains(errs[0].Message, exe) || errs[0].Fix != "Run: hugin-ci install" {
		t.Fatalf("want one missing-exe error naming %s, got %+v", exe, ds)
	}
}
