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
	"github.com/Tefouet/hugin-ci/internal/toolget"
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

func TestDoctorSuggestsQualityTools(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinked git")
	}
	repo := testutil.NewRepo(t)
	onlyGitOnPath(t)
	testutil.Write(t, repo, map[string]string{"go.mod": "module x\n", "a.go": "package main\n\nfunc main() {}\n"})
	testutil.Git(t, repo, "add", "-A")
	ds := Diagnose(ctx, repo, filepath.Join(t.TempDir(), "data"))
	got := find(ds, Info, "deadcode")
	if len(got) != 1 || !strings.Contains(got[0].Fix, "go install golang.org/x/tools/cmd/deadcode@v") {
		t.Fatalf("want one deadcode suggestion, got %+v", ds)
	}
	for _, other := range []string{"lizard", "knip", "vulture"} {
		if len(find(ds, Info, other)) != 0 {
			t.Fatalf("%s does not apply to a Go repository: %+v", other, ds)
		}
	}
}

func TestQualityToolSuggestionsFollowTheRepository(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinked git")
	}
	suggested := func(files map[string]string, cfg string) map[string]string {
		repo := testutil.NewRepo(t)
		onlyGitOnPath(t)
		if cfg != "" {
			files[".hugin-ci.yml"] = cfg
		}
		testutil.Write(t, repo, files)
		testutil.Git(t, repo, "add", "-A")
		out := map[string]string{}
		for _, d := range Diagnose(ctx, repo, filepath.Join(t.TempDir(), "data")) {
			if d.Level != Info {
				continue
			}
			for _, tool := range []string{"lizard", "deadcode", "knip", "vulture"} {
				if strings.HasPrefix(d.Message, tool) {
					out[tool] = d.Fix
				}
			}
		}
		return out
	}
	js := suggested(map[string]string{"package.json": "{}", "a.ts": "export {}\n"}, "")
	// lizard and vulture come from pipx, or uv when only uv is installed.
	if len(js) != 2 || !strings.Contains(js["knip"], "npm install --save-dev knip") || !strings.Contains(js["lizard"], " install lizard==") {
		t.Fatalf("JS/TS wants knip and lizard, got %v", js)
	}
	py := suggested(map[string]string{"main.py": "x = 1\n"}, "")
	if len(py) != 2 || !strings.Contains(py["vulture"], " install vulture==") || py["lizard"] == "" {
		t.Fatalf("Python wants vulture and lizard, got %v", py)
	}
	rs := suggested(map[string]string{"Cargo.toml": "[package]\n", "src/lib.rs": "\n"}, "")
	if len(rs) != 1 || rs["lizard"] == "" {
		t.Fatalf("Rust wants lizard only, got %v", rs)
	}
	off := suggested(map[string]string{"go.mod": "module x\n", "main.py": "x = 1\n"}, "quality:\n  deadcode: false\n  complexity: 0\n")
	if len(off) != 0 {
		t.Fatalf("rules turned off need no tool, got %v", off)
	}
	gone := suggested(map[string]string{"go.mod": "module x\n"}, "disable: [quality]\n")
	if len(gone) != 0 {
		t.Fatalf("a disabled gate needs no tool, got %v", gone)
	}
	// knip installed as a dev dependency is not suggested again.
	installed := suggested(map[string]string{"package.json": "{}", "node_modules/.bin/knip": "x"}, "quality:\n  complexity: 0\n")
	if len(installed) != 0 {
		t.Fatalf("knip is installed, got %v", installed)
	}
}

func TestDoctorActInfo(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinked git")
	}
	repo := testutil.NewRepo(t)
	onlyGitOnPath(t)
	items := find(Diagnose(ctx, repo, t.TempDir()), Info, "act")
	if len(items) != 1 || (runtime.GOOS == "darwin" && items[0].Fix != "brew install act") || (runtime.GOOS != "darwin" && !strings.Contains(items[0].Fix, "https://")) {
		t.Fatalf("act installation hint: %v", items)
	}
}

// securitySuggestions runs doctor on a repository holding files, with PATH
// holding git and the given fake tools, and returns the security tool
// suggestions by tool, with their fix.
func securitySuggestions(t *testing.T, files map[string]string, tools ...string) map[string]string {
	t.Helper()
	repo := testutil.NewRepo(t)
	onlyGitOnPath(t)
	bin := filepath.SplitList(os.Getenv("PATH"))[0]
	for _, tool := range tools {
		if err := os.WriteFile(filepath.Join(bin, tool), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	testutil.Write(t, repo, files)
	testutil.Git(t, repo, "add", "-A")
	out := map[string]string{}
	for _, d := range Diagnose(ctx, repo, filepath.Join(t.TempDir(), "data")) {
		if d.Level != Info {
			continue
		}
		for _, tool := range []string{"gosec", "osv-scanner", "bandit", "semgrep", "trivy", "hadolint", "zizmor"} {
			if strings.HasPrefix(d.Message, tool+":") {
				if !strings.Contains(d.Message, "security scan") {
					t.Errorf("%s: the line says what the tool enables: %q", tool, d.Message)
				}
				out[tool] = d.Fix
			}
		}
	}
	return out
}

func TestSecurityToolSuggestionsFollowTheRepository(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinked git")
	}
	keys := func(m map[string]string) string {
		var ks []string
		for _, tool := range []string{"gosec", "osv-scanner", "bandit", "semgrep", "trivy", "hadolint", "zizmor"} {
			if _, ok := m[tool]; ok {
				ks = append(ks, tool)
			}
		}
		return strings.Join(ks, " ")
	}
	cases := []struct {
		name  string
		files map[string]string
		tools []string
		want  string
	}{
		{"empty", map[string]string{"README.md": "x\n"}, nil, ""},
		{"go", map[string]string{"go.mod": "module x\n", "go.sum": "x\n"}, nil, "gosec osv-scanner trivy"},
		{"python", map[string]string{"main.py": "x = 1\n", "requirements-dev.txt": "x\n"}, nil, "osv-scanner bandit trivy"},
		{"dockerfile", map[string]string{"Dockerfile": "FROM scratch\n"}, nil, "trivy hadolint"},
		{"workflows", map[string]string{".github/workflows/ci.yml": "on: push\n"}, nil, "zizmor"},
		{"lockfile with trivy", map[string]string{"yarn.lock": "x\n"}, []string{"trivy"}, ""},
		{"installed", map[string]string{"Dockerfile": "FROM scratch\n"}, []string{"hadolint", "trivy"}, ""},
		// Security suggestions do not depend on the quality gate.
		{"quality off", map[string]string{"go.mod": "module x\n", ".hugin-ci.yml": "disable: [quality]\n"}, nil, "gosec"},
	}
	for _, c := range cases {
		got := securitySuggestions(t, c.files, c.tools...)
		if keys(got) != c.want {
			t.Errorf("%s: got %q, want %q (%v)", c.name, keys(got), c.want, got)
		}
	}
}

func TestSecurityToolFixes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinked git")
	}
	files := map[string]string{"go.mod": "module x\n", "Dockerfile": "FROM scratch\n", "a.py": "x = 1\n"}
	// Without brew, the Homebrew tools point to their site.
	got := securitySuggestions(t, files)
	if got["hadolint"] != "https://github.com/hadolint/hadolint" || got["trivy"] != "https://trivy.dev" {
		t.Fatalf("without brew, want the sites: %v", got)
	}
	if !strings.HasPrefix(got["gosec"], "go install github.com/securego/gosec/v2/cmd/gosec@v") || !strings.HasPrefix(got["bandit"], "pipx install bandit==") {
		t.Fatalf("install commands: %v", got)
	}
	got = securitySuggestions(t, files, "brew", "uv")
	if got["hadolint"] != "brew install hadolint" || got["trivy"] != "brew install trivy" || !strings.HasPrefix(got["bandit"], "uv tool install bandit==") {
		t.Fatalf("with brew and uv: %v", got)
	}
}

// A security tool found in PATH says where; a verified download is listed
// once, by its own line.
func TestDoctorShowsSecurityToolInPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinked git")
	}
	i18n.Init("en")
	fakePins(t, toolget.OK) // trivy is a verified download
	repo := testutil.NewRepo(t)
	onlyGitOnPath(t)
	bin := filepath.SplitList(os.Getenv("PATH"))[0]
	for _, tool := range []string{"hadolint", "trivy"} {
		if err := os.WriteFile(filepath.Join(bin, tool), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	testutil.Write(t, repo, map[string]string{"Dockerfile": "FROM scratch\n"})
	testutil.Git(t, repo, "add", "-A")
	ds := Diagnose(ctx, repo, filepath.Join(t.TempDir(), "data"))
	want := i18n.T("doctor.tool.path", "hadolint", filepath.Join(bin, "hadolint"))
	if got := find(ds, OK, want); len(got) != 1 {
		t.Fatalf("want %q once, got %+v", want, ds)
	}
	if got := find(ds, OK, "trivy"); len(got) != 1 || !strings.Contains(got[0].Message, "0.65.0") {
		t.Fatalf("trivy: want only its download line, got %+v", got)
	}
}

// fakePins makes tools pinned on this platform, with the given locate state.
func fakePins(t *testing.T, state toolget.State) toolget.Asset {
	t.Helper()
	asset := toolget.Asset{URL: "https://example.test/trivy.tar.gz", BinarySHA256: "abc123"}
	pin := toolget.Pin{Tool: "trivy", Version: "0.65.0", License: "Apache-2.0"}
	savedP, savedF, savedL := pinnedTools, pinFor, locateTool
	t.Cleanup(func() { pinnedTools, pinFor, locateTool = savedP, savedF, savedL })
	pinnedTools = func() []toolget.Pin { return []toolget.Pin{pin} }
	pinFor = func(tool string) (toolget.Pin, toolget.Asset, bool) { return pin, asset, tool == "trivy" }
	locateTool = func(string) (string, toolget.State) { return "/data/tools/trivy", state }
	return asset
}

func TestDoctorShowsDownloadedTool(t *testing.T) {
	asset := fakePins(t, toolget.OK)
	dir := t.TempDir()
	got := find(DiagnoseVerbose(ctx, false, dir, filepath.Join(t.TempDir(), "data")), OK, "trivy 0.65.0")
	if len(got) != 1 || !strings.Contains(got[0].Message, "downloaded") {
		t.Fatalf("want one downloaded line, got %+v", got)
	}
	if strings.Contains(got[0].Message, "Apache-2.0") || strings.Contains(got[0].Message, asset.BinarySHA256) {
		t.Errorf("the short line must not carry the details: %q", got[0].Message)
	}
	got = find(DiagnoseVerbose(ctx, true, dir, filepath.Join(t.TempDir(), "data")), OK, "trivy 0.65.0")
	if len(got) != 1 {
		t.Fatalf("verbose: %+v", got)
	}
	for _, want := range []string{"Apache-2.0", "abc123", "https://example.test/trivy.tar.gz"} {
		if !strings.Contains(got[0].Message, want) {
			t.Errorf("verbose line should show %q: %q", want, got[0].Message)
		}
	}
}

func TestDoctorFlagsMismatch(t *testing.T) {
	fakePins(t, toolget.Mismatch)
	got := find(Diagnose(ctx, t.TempDir(), filepath.Join(t.TempDir(), "data")), Warn, "trivy 0.65.0")
	if len(got) != 1 || got[0].Fix == "" {
		t.Fatalf("want one warning with a fix, got %+v", got)
	}
}

func TestDoctorSaysNothingOfMissingDownload(t *testing.T) {
	fakePins(t, toolget.Missing)
	ds := Diagnose(ctx, t.TempDir(), filepath.Join(t.TempDir(), "data"))
	if got := find(ds, OK, "trivy 0.65.0"); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestDoctorTrustHint(t *testing.T) {
	ctx := context.Background()
	dir, data := t.TempDir(), filepath.Join(t.TempDir(), "data")
	user := t.TempDir()
	ds := Diagnose(ctx, dir, data, user)
	hint := find(ds, Info, i18n.T("doctor.trust.ask"))
	if len(hint) != 1 || hint[0].Fix != "hooks: { trust: ask }" {
		t.Fatalf("warn mode: %+v", ds)
	}
	testutil.Write(t, user, map[string]string{"hugin-ci/config.yml": "hooks:\n  trust: ask\n"})
	ds = Diagnose(ctx, dir, data, user)
	if len(find(ds, OK, i18n.T("doctor.trust.ok"))) != 1 {
		t.Fatalf("ask mode: %+v", ds)
	}
}

func TestDoctorActImages(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX script")
	}
	ctx := context.Background()
	bin := t.TempDir()
	testutil.Write(t, bin, map[string]string{"act": "#!/bin/sh\nexit 0\n"})
	if err := os.Chmod(filepath.Join(bin, "act"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "xdg"))
	dir, data := t.TempDir(), filepath.Join(t.TempDir(), "data")
	ds := Diagnose(ctx, dir, data, t.TempDir())
	if len(find(ds, OK, i18n.T("doctor.act.images.pinned"))) != 1 {
		t.Fatalf("no actrc: %+v", ds)
	}
	testutil.Write(t, home, map[string]string{".actrc": "-P ubuntu-latest=node:20\n"})
	ds = Diagnose(ctx, dir, data, t.TempDir())
	if len(find(ds, Info, i18n.T("doctor.act.images.actrc"))) != 1 {
		t.Fatalf("actrc: %+v", ds)
	}
}
