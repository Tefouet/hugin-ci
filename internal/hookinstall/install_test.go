package hookinstall

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/testutil"
)

var ctx = context.Background()

// setup isolates git (fresh global config) and returns a repo and a data dir.
func setup(t *testing.T) (repo, dataDir string) {
	t.Helper()
	repo = testutil.NewRepo(t) // isolates git first
	dataDir = filepath.Join(t.TempDir(), "data")
	return repo, dataDir
}

func get(t *testing.T, key string) (string, bool) {
	t.Helper()
	v, ok, err := gitx.GlobalGet(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	return v, ok
}

func set(t *testing.T, key, value string) {
	t.Helper()
	if err := gitx.GlobalSet(ctx, key, value); err != nil {
		t.Fatal(err)
	}
}

// modern reports whether the installed Git supports config-based hooks.
func modern(t *testing.T) bool {
	t.Helper()
	major, minor, err := gitx.Version(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return modernSupported(major, minor)
}

// requireModern skips a test that only makes sense on Git >= 2.54.
func requireModern(t *testing.T) {
	t.Helper()
	if !modern(t) {
		t.Skip("needs Git >= 2.54 (config-based hooks)")
	}
}

// wantMode is the mode a plain Install picks with the installed Git.
func wantMode(t *testing.T) Mode {
	t.Helper()
	if modern(t) {
		return ModeModern
	}
	return ModeFallback
}

func skipOnWindows(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("sh scripts as executables: not on windows")
	}
}

// fakeExe writes a sh script standing in for hugin-ci: it appends its
// arguments to <log>/calls and its stdin to <log>/stdin-<hook name>.
func fakeExe(t *testing.T, path, logDir string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\n" +
		"printf '%s\\n' \"$*\" >> '" + logDir + "/calls'\n" +
		"cat >> '" + logDir + "'/stdin-\"$2\"\n" +
		"exit 0\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func writeHook(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestShellEscape(t *testing.T) {
	cases := map[string]string{
		"/usr/bin/hugin-ci":             "/usr/bin/hugin-ci",
		"/tmp/x/CI Locale.app/hugin-ci": "/tmp/x/CI Locale.app/hugin-ci",
		`/a"b`:                          `/a\"b`,
		`/a\b`:                          `/a\\b`,
		"/a$HOME/b":                     `/a\$HOME/b`,
		"/a`id`/b":                      "/a\\`id\\`/b",
		"/it's here":                    "/it's here",
	}
	for in, want := range cases {
		if got := shEscape(in); got != want {
			t.Errorf("shEscape(%q) = %q, want %q", in, got, want)
		}
	}
	if got := q("/tmp/x/CI Locale.app/hugin-ci"); got != `"/tmp/x/CI Locale.app/hugin-ci"` {
		t.Errorf("q = %s", got)
	}
	if runtime.GOOS != "windows" { // backslashes become slashes on windows
		if got := q(`/a"b\c`); got != `"/a\"b\\c"` {
			t.Errorf("q = %s", got)
		}
	}
	for in := range cases {
		if runtime.GOOS == "windows" && strings.Contains(in, `\`) {
			continue // backslashes become slashes on windows
		}
		if got, ok := unquote(q(in) + " hook pre-commit"); !ok || got != in {
			t.Errorf("unquote(q(%q)) = %q %v", in, got, ok)
		}
	}
}

func TestInstallModern(t *testing.T) {
	_, data := setup(t)
	requireModern(t)
	exe := "/opt/hugin/hugin-ci"
	st, err := Install(ctx, Options{Exe: exe, DataDir: data})
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode != ModeModern || st.Exe != exe || st.GitMajor < 2 {
		t.Fatalf("state %+v", st)
	}
	for _, kv := range [][2]string{
		{"hook.hugin-ci-commit.command", `"/opt/hugin/hugin-ci" hook pre-commit`},
		{"hook.hugin-ci-commit.event", "pre-commit"},
		{"hook.hugin-ci-push.command", `"/opt/hugin/hugin-ci" hook pre-push`},
		{"hook.hugin-ci-push.event", "pre-push"},
	} {
		if v, _ := get(t, kv[0]); v != kv[1] {
			t.Errorf("%s = %q, want %q", kv[0], v, kv[1])
		}
	}
	if _, ok := get(t, "core.hooksPath"); ok {
		t.Error("modern mode must not set core.hooksPath")
	}
	// Idempotent.
	if _, err := Install(ctx, Options{Exe: exe, DataDir: data}); err != nil {
		t.Fatal(err)
	}
	if v, _ := get(t, "hook.hugin-ci-commit.command"); v != `"/opt/hugin/hugin-ci" hook pre-commit` {
		t.Fatalf("after second install: %q", v)
	}
	st, err = Uninstall(ctx, Options{DataDir: data})
	if err != nil || st.Mode != ModeNone {
		t.Fatalf("uninstall %+v %v", st, err)
	}
	if s, _ := gitx.GlobalSections(ctx, "hook.hugin-ci"); len(s) != 0 {
		t.Fatalf("sections left: %v", s)
	}
}

func TestExePathWithSpaces(t *testing.T) {
	repo, data := setup(t)
	if _, err := Install(ctx, Options{Exe: "/tmp/x/CI Locale.app/hugin-ci", DataDir: data}); err != nil {
		t.Fatal(err)
	}
	if v, _ := get(t, "hook.hugin-ci-commit.command"); modern(t) && v != `"/tmp/x/CI Locale.app/hugin-ci" hook pre-commit` {
		t.Fatalf("command = %q", v)
	}
	st, err := Inspect(ctx, data)
	if err != nil || st.Exe != "/tmp/x/CI Locale.app/hugin-ci" {
		t.Fatalf("inspect %+v %v", st, err)
	}

	skipOnWindows(t)
	logs := t.TempDir()
	exe := fakeExe(t, filepath.Join(t.TempDir(), "x", "CI Locale.app", "hugin-ci"), logs)
	st, err = Install(ctx, Options{Exe: exe, DataDir: data, ForceFallback: true})
	if err != nil || st.Mode != ModeFallback || st.Exe != exe {
		t.Fatalf("fallback install %+v %v", st, err)
	}
	if s, _ := gitx.GlobalSections(ctx, "hook.hugin-ci"); len(s) != 0 {
		t.Fatalf("modern sections left after switching to fallback: %v", s)
	}
	testutil.Commit(t, repo, map[string]string{"a.txt": "a\n"})
	if got := read(t, filepath.Join(logs, "calls")); got != "hook pre-commit\n" {
		t.Fatalf("calls = %q", got)
	}
}

func TestModernEndToEndWithDollarInPath(t *testing.T) {
	skipOnWindows(t)
	repo, data := setup(t)
	logs := t.TempDir()
	exe := fakeExe(t, filepath.Join(t.TempDir(), "a b$HOME`x`", "hugin-ci"), logs)
	if _, err := Install(ctx, Options{Exe: exe, DataDir: data}); err != nil {
		t.Fatal(err)
	}
	testutil.Commit(t, repo, map[string]string{"a.txt": "a\n"})
	if got := read(t, filepath.Join(logs, "calls")); got != "hook pre-commit\n" {
		t.Fatalf("calls = %q", got)
	}
}

func TestFallbackChainsRepoHook(t *testing.T) {
	skipOnWindows(t)
	repo, data := setup(t)
	logs := t.TempDir()
	exe := fakeExe(t, filepath.Join(t.TempDir(), "bin", "hugin-ci"), logs)
	if _, err := Install(ctx, Options{Exe: exe, DataDir: data, ForceFallback: true}); err != nil {
		t.Fatal(err)
	}
	for _, name := range hookNames {
		fi, err := os.Stat(filepath.Join(data, "hooks", name))
		if err != nil || fi.Mode().Perm() != 0o755 {
			t.Fatalf("hook %s: %v %v", name, fi, err)
		}
	}
	hooks := filepath.Join(repo, ".git", "hooks")
	writeHook(t, filepath.Join(hooks, "commit-msg"), "#!/bin/sh\necho \"$1\" > '"+logs+"/commit-msg'\n")
	writeHook(t, filepath.Join(hooks, "pre-push"), "#!/bin/sh\necho \"$1 $2\" > '"+logs+"/repo-args'\ncat > '"+logs+"/repo-stdin'\n")
	testutil.Commit(t, repo, map[string]string{"a.txt": "a\n"})
	if got := read(t, filepath.Join(logs, "commit-msg")); !strings.Contains(got, "COMMIT_EDITMSG") {
		t.Fatalf("commit-msg arg = %q", got)
	}

	remote := filepath.Join(t.TempDir(), "remote.git")
	testutil.Git(t, repo, "init", "-q", "--bare", remote)
	testutil.Git(t, repo, "push", "-q", remote, "main")
	sha := testutil.Git(t, repo, "rev-parse", "HEAD")
	want := "refs/heads/main " + sha + " refs/heads/main " + strings.Repeat("0", len(sha)) + "\n"
	if got := read(t, filepath.Join(logs, "stdin-pre-push")); got != want {
		t.Fatalf("hugin-ci stdin = %q, want %q", got, want)
	}
	if got := read(t, filepath.Join(logs, "repo-stdin")); got != want {
		t.Fatalf("repo hook stdin = %q, want %q", got, want)
	}
	if got := read(t, filepath.Join(logs, "repo-args")); got != remote+" "+remote+"\n" {
		t.Fatalf("repo hook args = %q", got)
	}
	if got := read(t, filepath.Join(logs, "calls")); got != "hook pre-commit\nhook pre-push "+remote+" "+remote+"\n" {
		t.Fatalf("calls = %q", got)
	}
}

func TestFallbackRepoHookFailureBlocks(t *testing.T) {
	skipOnWindows(t)
	repo, data := setup(t)
	exe := fakeExe(t, filepath.Join(t.TempDir(), "bin", "hugin-ci"), t.TempDir())
	if _, err := Install(ctx, Options{Exe: exe, DataDir: data, ForceFallback: true}); err != nil {
		t.Fatal(err)
	}
	writeHook(t, filepath.Join(repo, ".git", "hooks", "pre-commit"), "#!/bin/sh\nexit 3\n")
	testutil.Write(t, repo, map[string]string{"a.txt": "a\n"})
	testutil.Git(t, repo, "add", "-A")
	cmd := gitx.Repo{Root: repo}
	if _, err := cmd.Git(ctx, "commit", "-q", "-m", "x"); err == nil {
		t.Fatal("a failing repo pre-commit hook must block the commit")
	}
}

func TestUninstallRestoresHooksPath(t *testing.T) {
	_, data := setup(t)
	set(t, "core.hooksPath", "/old")
	st, err := Install(ctx, Options{Exe: "/bin/hugin-ci", DataDir: data, ForceFallback: true})
	if err != nil || st.Mode != ModeFallback || st.Exe != "/bin/hugin-ci" {
		t.Fatalf("install %+v %v", st, err)
	}
	hooksDir := filepath.Join(data, "hooks")
	if v, _ := get(t, "core.hooksPath"); v != filepath.ToSlash(hooksDir) {
		t.Fatalf("hooksPath = %q", v)
	}
	fi, err := os.Stat(filepath.Join(data, "install.json"))
	if err != nil || (runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600) {
		t.Fatalf("install.json: %v %v", fi, err)
	}
	// A second install must not save our own hooks dir as the previous value.
	if _, err := Install(ctx, Options{Exe: "/bin/hugin-ci", DataDir: data, ForceFallback: true}); err != nil {
		t.Fatal(err)
	}
	st, err = Uninstall(ctx, Options{DataDir: data})
	if err != nil || st.Mode != ModeNone {
		t.Fatalf("uninstall %+v %v", st, err)
	}
	if v, _ := get(t, "core.hooksPath"); v != "/old" {
		t.Fatalf("hooksPath after uninstall = %q", v)
	}
	if _, err := os.Stat(hooksDir); !os.IsNotExist(err) {
		t.Fatalf("hooks dir still there: %v", err)
	}
	if _, err := os.Stat(filepath.Join(data, "install.json")); !os.IsNotExist(err) {
		t.Fatalf("install.json still there: %v", err)
	}
}

func TestUninstallUnsetsHooksPathWhenAbsentBefore(t *testing.T) {
	_, data := setup(t)
	if _, err := Install(ctx, Options{Exe: "/bin/hugin-ci", DataDir: data, ForceFallback: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := Uninstall(ctx, Options{DataDir: data}); err != nil {
		t.Fatal(err)
	}
	if v, ok := get(t, "core.hooksPath"); ok {
		t.Fatalf("hooksPath = %q, want unset", v)
	}
}

func TestSwitchFallbackToModern(t *testing.T) {
	_, data := setup(t)
	requireModern(t)
	set(t, "core.hooksPath", "/old")
	if _, err := Install(ctx, Options{Exe: "/bin/hugin-ci", DataDir: data, ForceFallback: true}); err != nil {
		t.Fatal(err)
	}
	st, err := Install(ctx, Options{Exe: "/bin/hugin-ci", DataDir: data})
	if err != nil || st.Mode != ModeModern {
		t.Fatalf("modern install %+v %v", st, err)
	}
	if v, _ := get(t, "core.hooksPath"); v != "/old" {
		t.Fatalf("hooksPath = %q, want /old restored", v)
	}
	if _, err := os.Stat(filepath.Join(data, "hooks")); !os.IsNotExist(err) {
		t.Fatalf("fallback hooks dir left: %v", err)
	}
}

func TestUninstallNothingInstalled(t *testing.T) {
	_, data := setup(t)
	st, err := Uninstall(ctx, Options{DataDir: data})
	if err != nil || st.Mode != ModeNone {
		t.Fatalf("%+v %v", st, err)
	}
}

func setLegacy(t *testing.T) {
	t.Helper()
	set(t, "hook.outils-ci-commit.command", "outils-ci hook pre-commit")
	set(t, "hook.outils-ci-commit.event", "pre-commit")
	set(t, "hook.outils-ci-push.command", "outils-ci hook pre-push")
	set(t, "hook.outils-ci-push.event", "pre-push")
}

func TestLegacyAsk(t *testing.T) {
	_, data := setup(t)
	setLegacy(t)
	st, err := Inspect(ctx, data)
	if err != nil || !st.Legacy || st.Mode != ModeNone {
		t.Fatalf("inspect %+v %v", st, err)
	}
	_, err = Install(ctx, Options{Exe: "/bin/hugin-ci", DataDir: data})
	if !errors.Is(err, ErrLegacyPresent) {
		t.Fatalf("err = %v, want ErrLegacyPresent", err)
	}
	if s, _ := gitx.GlobalSections(ctx, "hook.hugin-ci"); len(s) != 0 {
		t.Fatalf("installed despite legacy: %v", s)
	}
}

func TestLegacyReplace(t *testing.T) {
	_, data := setup(t)
	setLegacy(t)
	st, err := Install(ctx, Options{Exe: "/bin/hugin-ci", DataDir: data, Legacy: LegacyReplace})
	if err != nil || st.Legacy || st.Mode != wantMode(t) {
		t.Fatalf("%+v %v", st, err)
	}
	if s, _ := gitx.GlobalSections(ctx, "hook.outils-ci"); len(s) != 0 {
		t.Fatalf("legacy left: %v", s)
	}
}

func TestLegacyKeep(t *testing.T) {
	_, data := setup(t)
	setLegacy(t)
	st, err := Install(ctx, Options{Exe: "/bin/hugin-ci", DataDir: data, Legacy: LegacyKeep})
	if err != nil || !st.Legacy || st.Mode != wantMode(t) {
		t.Fatalf("%+v %v", st, err)
	}
	if s, _ := gitx.GlobalSections(ctx, "hook.outils-ci"); len(s) != 2 {
		t.Fatalf("legacy sections: %v", s)
	}
}

func TestRepoInstallIdempotent(t *testing.T) {
	repo, data := setup(t)
	hooks := filepath.Join(repo, ".git", "hooks")
	user := "#!/bin/sh\necho user check\n"
	writeHook(t, filepath.Join(hooks, "pre-commit"), user)
	o := Options{Exe: "/tmp/x/CI Locale.app/hugin-ci", DataDir: data, RepoDir: repo}
	for i := 0; i < 2; i++ {
		if _, err := Install(ctx, o); err != nil {
			t.Fatal(err)
		}
	}
	got := read(t, filepath.Join(hooks, "pre-commit"))
	want := "#!/bin/sh\n\"/tmp/x/CI Locale.app/hugin-ci\" hook pre-commit \"$@\" || exit $?  # hugin-ci\necho user check\n"
	if got != want {
		t.Fatalf("pre-commit =\n%s\nwant\n%s", got, want)
	}
	push := read(t, filepath.Join(hooks, "pre-push"))
	if !strings.HasPrefix(push, "#!/bin/sh\n") || strings.Count(push, `"/tmp/x/CI Locale.app/hugin-ci" hook pre-push`) != 1 {
		t.Fatalf("pre-push =\n%s", push)
	}
	if s, _ := gitx.GlobalSections(ctx, "hook.hugin-ci"); len(s) != 0 {
		t.Fatalf("--repo must not touch the global config: %v", s)
	}
	if _, err := Uninstall(ctx, o); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(hooks, "pre-commit")); got != user {
		t.Fatalf("after uninstall =\n%s", got)
	}
	if _, err := os.Stat(filepath.Join(hooks, "pre-push")); !os.IsNotExist(err) {
		t.Fatalf("pre-push created by install should be removed: %v", err)
	}
}

func TestRepoInstallHonorsLocalHooksPath(t *testing.T) {
	repo, data := setup(t)
	testutil.Git(t, repo, "config", "core.hooksPath", "my hooks")
	if _, err := Install(ctx, Options{Exe: "/bin/hugin-ci", DataDir: data, RepoDir: repo}); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(repo, "my hooks", "pre-commit")
	if got := read(t, p); !strings.Contains(got, "# hugin-ci") {
		t.Fatalf("pre-commit = %q", got)
	}
	if runtime.GOOS != "windows" {
		if fi, _ := os.Stat(p); fi.Mode().Perm()&0o100 == 0 {
			t.Fatalf("not executable: %v", fi.Mode())
		}
	}
}

func TestRepoInstallIgnoresGlobalHooksPath(t *testing.T) {
	repo, data := setup(t)
	set(t, "core.hooksPath", filepath.Join(t.TempDir(), "global"))
	if _, err := Install(ctx, Options{Exe: "/bin/hugin-ci", DataDir: data, RepoDir: repo}); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(repo, ".git", "hooks", "pre-commit")); !strings.Contains(got, "# hugin-ci") {
		t.Fatalf("pre-commit = %q", got)
	}
}

func TestRepoInstallRefusesNonShellHook(t *testing.T) {
	repo, data := setup(t)
	p := filepath.Join(repo, ".git", "hooks", "pre-commit")
	writeHook(t, p, "#!/usr/bin/env python3\nprint('hi')\n")
	if _, err := Install(ctx, Options{Exe: "/bin/hugin-ci", DataDir: data, RepoDir: repo}); err == nil {
		t.Fatal("expected an error for a python hook")
	}
	if got := read(t, p); got != "#!/usr/bin/env python3\nprint('hi')\n" {
		t.Fatalf("python hook modified: %q", got)
	}
}

func TestRepoInstallNotARepo(t *testing.T) {
	testutil.IsolateGit(t)
	if _, err := Install(ctx, Options{Exe: "/bin/hugin-ci", DataDir: t.TempDir(), RepoDir: t.TempDir()}); err == nil {
		t.Fatal("expected an error outside a repository")
	}
}

func TestRepoPrePushStdinEndToEnd(t *testing.T) {
	skipOnWindows(t)
	repo, data := setup(t)
	logs := t.TempDir()
	exe := fakeExe(t, filepath.Join(t.TempDir(), "CI Locale.app", "hugin-ci"), logs)
	hooks := filepath.Join(repo, ".git", "hooks")
	writeHook(t, filepath.Join(hooks, "pre-push"), "#!/bin/sh\ncat > '"+logs+"/repo-stdin'\necho \"$1\" > '"+logs+"/repo-args'\n")
	if _, err := Install(ctx, Options{Exe: exe, DataDir: data, RepoDir: repo}); err != nil {
		t.Fatal(err)
	}
	testutil.Commit(t, repo, map[string]string{"a.txt": "a\n"})
	remote := filepath.Join(t.TempDir(), "remote.git")
	testutil.Git(t, repo, "init", "-q", "--bare", remote)
	testutil.Git(t, repo, "push", "-q", remote, "main")
	sha := testutil.Git(t, repo, "rev-parse", "HEAD")
	want := "refs/heads/main " + sha + " refs/heads/main " + strings.Repeat("0", len(sha)) + "\n"
	if got := read(t, filepath.Join(logs, "stdin-pre-push")); got != want {
		t.Fatalf("hugin-ci stdin = %q, want %q", got, want)
	}
	if got := read(t, filepath.Join(logs, "repo-stdin")); got != want {
		t.Fatalf("user hook stdin = %q, want %q", got, want)
	}
	if got := read(t, filepath.Join(logs, "repo-args")); got != remote+"\n" {
		t.Fatalf("user hook args = %q", got)
	}
	if got := read(t, filepath.Join(logs, "calls")); got != "hook pre-commit\nhook pre-push "+remote+" "+remote+"\n" {
		t.Fatalf("calls = %q", got)
	}
}

func TestLegacyReplacePartialFrench(t *testing.T) {
	_, data := setup(t)
	t.Setenv("LC_ALL", "fr_FR.UTF-8")
	t.Setenv("LANG", "fr_FR.UTF-8")
	set(t, "hook.outils-ci-commit.command", "outils-ci hook pre-commit")
	st, err := Install(ctx, Options{Exe: "/bin/hugin-ci", DataDir: data, Legacy: LegacyReplace})
	if err != nil || st.Legacy || st.Mode != wantMode(t) {
		t.Fatalf("%+v %v", st, err)
	}
}

func TestChainDir(t *testing.T) {
	home, _ := os.UserHomeDir()
	cases := []struct {
		saved savedState
		want  string
	}{
		{savedState{}, ""},
		{savedState{HooksPath: "", HadHooksPath: true}, ""},
		{savedState{HooksPath: "/old", HadHooksPath: true}, "/old"},
		{savedState{HooksPath: "~/my hooks", HadHooksPath: true}, filepath.Join(home, "my hooks")},
		{savedState{HooksPath: "rel", HadHooksPath: true}, "rel"},
	}
	for _, c := range cases {
		if got := chainDir(c.saved); got != c.want {
			t.Errorf("chainDir(%+v) = %q, want %q", c.saved, got, c.want)
		}
	}
}

// A global core.hooksPath set before install keeps running (chained), and the
// repository's own hooks, inactive before, stay inactive.
func TestFallbackChainsPreviousGlobalHooksPath(t *testing.T) {
	skipOnWindows(t)
	repo, data := setup(t)
	logs := t.TempDir()
	old := filepath.Join(t.TempDir(), "old $hooks")
	writeHook(t, filepath.Join(old, "commit-msg"), "#!/bin/sh\necho global > '"+logs+"/global'\n")
	writeHook(t, filepath.Join(old, "pre-push"), "#!/bin/sh\ncat > '"+logs+"/global-stdin'\n")
	writeHook(t, filepath.Join(repo, ".git", "hooks", "commit-msg"), "#!/bin/sh\necho repo > '"+logs+"/repo'\n")
	set(t, "core.hooksPath", old)
	exe := fakeExe(t, filepath.Join(t.TempDir(), "bin", "hugin-ci"), logs)
	for i := 0; i < 2; i++ { // the second install must still chain to old
		if _, err := Install(ctx, Options{Exe: exe, DataDir: data, ForceFallback: true}); err != nil {
			t.Fatal(err)
		}
	}
	testutil.Commit(t, repo, map[string]string{"a.txt": "a\n"})
	if got := read(t, filepath.Join(logs, "global")); got != "global\n" {
		t.Fatalf("global hook output = %q", got)
	}
	if _, err := os.Stat(filepath.Join(logs, "repo")); !os.IsNotExist(err) {
		t.Fatal("the repository hook was inactive before install and must stay so")
	}
	remote := filepath.Join(t.TempDir(), "remote.git")
	testutil.Git(t, repo, "init", "-q", "--bare", remote)
	testutil.Git(t, repo, "push", "-q", remote, "main")
	if a, b := read(t, filepath.Join(logs, "stdin-pre-push")), read(t, filepath.Join(logs, "global-stdin")); a != b || a == "" {
		t.Fatalf("stdin hugin-ci %q, global hook %q", a, b)
	}
	if _, err := Uninstall(ctx, Options{DataDir: data}); err != nil {
		t.Fatal(err)
	}
	if v, _ := get(t, "core.hooksPath"); v != old {
		t.Fatalf("hooksPath = %q, want %q", v, old)
	}
}

func TestFallbackChainsRelativeGlobalHooksPath(t *testing.T) {
	skipOnWindows(t)
	repo, data := setup(t)
	logs := t.TempDir()
	writeHook(t, filepath.Join(repo, "team hooks", "commit-msg"), "#!/bin/sh\necho rel > '"+logs+"/rel'\n")
	set(t, "core.hooksPath", "team hooks")
	exe := fakeExe(t, filepath.Join(t.TempDir(), "bin", "hugin-ci"), logs)
	if _, err := Install(ctx, Options{Exe: exe, DataDir: data, ForceFallback: true}); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	testutil.Write(t, repo, map[string]string{"sub/a.txt": "a\n"})
	testutil.Git(t, filepath.Join(repo, "sub"), "add", "-A")
	testutil.Git(t, filepath.Join(repo, "sub"), "commit", "-q", "-m", "x")
	if got := read(t, filepath.Join(logs, "rel")); got != "rel\n" {
		t.Fatalf("relative global hook output = %q", got)
	}
}
