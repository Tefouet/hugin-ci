// Package testutil holds helpers for tests that run real git in temp dirs.
package testutil

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// IsolateGit makes every git process started by the test ignore the user's and
// the system's configuration and any ambient repository selection. It returns
// the path of the (empty) global config file. Everything is restored when the
// test ends.
func IsolateGit(t testing.TB) string {
	t.Helper()
	home := t.TempDir()
	xdg := t.TempDir()
	global := filepath.Join(t.TempDir(), "gitconfig")
	system := filepath.Join(t.TempDir(), "gitconfig-system")
	for _, f := range []string{global, system} {
		if err := os.WriteFile(f, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", xdg)
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	t.Setenv("GIT_CONFIG_SYSTEM", system)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	// Variables that must be absent, not empty (an empty GIT_DIR is an error).
	// t.Setenv first so the original value is restored at cleanup.
	for _, k := range []string{
		"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY",
		"GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_COMMON_DIR", "GIT_NAMESPACE",
		"GIT_CEILING_DIRECTORIES", "GIT_PREFIX",
		"GIT_CONFIG", "GIT_CONFIG_PARAMETERS", "GIT_CONFIG_COUNT",
	} {
		t.Setenv(k, "")
		_ = os.Unsetenv(k)
	}
	return global
}

// NewRepo creates an isolated, empty repository in a fresh temp dir.
func NewRepo(t testing.TB) string {
	t.Helper()
	return NewRepoAt(t, t.TempDir())
}

// NewRepoAt isolates git and initialises a repository in dir (created if needed).
func NewRepoAt(t testing.TB, dir string) string {
	t.Helper()
	IsolateGit(t)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	Git(t, dir, "init", "-q")
	Git(t, dir, "symbolic-ref", "HEAD", "refs/heads/main")
	Git(t, dir, "config", "user.name", "Test User")
	Git(t, dir, "config", "user.email", "test@example.com")
	Git(t, dir, "config", "commit.gpgsign", "false")
	return dir
}

// Git runs git in dir and fails the test on error. It returns trimmed stdout.
func Git(t testing.TB, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// Write creates the files (relative path -> content) under dir without staging.
func Write(t testing.TB, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// Commit writes the files, stages everything and commits.
func Commit(t testing.TB, dir string, files map[string]string) {
	t.Helper()
	Write(t, dir, files)
	Git(t, dir, "add", "-A")
	Git(t, dir, "commit", "-q", "-m", "test commit")
}

// GitOnlyPath makes bin a PATH directory where git is found and returns the
// PATH value to set: bin alone holding a symlink to git, or on Windows bin
// then git's own directory (a symlinked git.exe would not find the rest of
// its installation). Tools the test puts in bin come first.
func GitOnlyPath(t testing.TB, bin string) string {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		return bin + string(os.PathListSeparator) + filepath.Dir(git)
	}
	if err := os.Symlink(git, filepath.Join(bin, "git")); err != nil {
		t.Fatal(err)
	}
	return bin
}
