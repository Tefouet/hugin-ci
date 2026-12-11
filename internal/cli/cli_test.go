package cli

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/notify"
	"github.com/Tefouet/hugin-ci/internal/record"
	"github.com/Tefouet/hugin-ci/internal/scan"
	"github.com/Tefouet/hugin-ci/internal/security"
	"github.com/Tefouet/hugin-ci/internal/testutil"
)

// Obviously fake key, taken from the fixtures of gitleaks' own tests.
// Split so that secret scanners do not flag this source file itself.
const fakeKey = "AKIA" + "Z3MSJV4WWNKWW5FG"

// isolate points Git, the data dir and the config dir at temp dirs and
// replaces the system notifier with a recorder. It returns the data dir.
func isolate(t *testing.T) (string, *notify.Recorder) {
	t.Helper()
	testutil.IsolateGit(t)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("LOCALAPPDATA", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("LC_ALL", "en_US.UTF-8")
	rec := &notify.Recorder{}
	oldNotifier := newNotifier
	newNotifier = func() notify.Notifier { return rec }
	t.Cleanup(func() { newNotifier = oldNotifier })
	dir, err := DataDir()
	if err != nil {
		t.Fatal(err)
	}
	return dir, rec
}

type result struct {
	code           int
	stdout, stderr string
}

func runCLI(t *testing.T, stdin string, args ...string) result {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(args, strings.NewReader(stdin), &out, &errb)
	return result{code, out.String(), errb.String()}
}

func chdir(t *testing.T, dir string) {
	t.Helper()
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
}

func TestHistoryAndLogsCommands(t *testing.T) {
	dataDir, _ := isolate(t)
	s, err := record.Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	failed, err := s.Begin(record.Meta{Project: "demo", Branch: "main", Kind: "pre-push", Source: "git"})
	if err != nil {
		t.Fatal(err)
	}
	failed.Output().Write([]byte("hello from the log\n"))
	if err := failed.Finish(1); err != nil {
		t.Fatal(err)
	}
	running, err := s.Begin(record.Meta{Project: "other", Branch: "dev", Kind: "verify", Source: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	_ = running // not finished: this process is alive, so it is "running"
	s.Close()

	r := runCLI(t, "", "history")
	if r.code != 0 {
		t.Fatalf("history exit %d: %s", r.code, r.stderr)
	}
	for _, want := range []string{failed.ID[:8], "demo", "main", "pre-push", "failed", running.ID[:8], "running", "PROJECT"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("history output lacks %q:\n%s", want, r.stdout)
		}
	}
	if strings.Contains(r.stdout, failed.ID) {
		t.Errorf("history should print only the first 8 characters of the id:\n%s", r.stdout)
	}

	r = runCLI(t, "", "history", "--limit", "1")
	if strings.Contains(r.stdout, "demo") || !strings.Contains(r.stdout, "other") {
		t.Errorf("--limit 1 should keep only the newest run:\n%s", r.stdout)
	}

	r = runCLI(t, "", "logs", failed.ID[:6])
	if r.code != 0 || !strings.Contains(r.stdout, "hello from the log") {
		t.Fatalf("logs exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}

	r = runCLI(t, "", "logs", "zzzz")
	if r.code == 0 || !strings.Contains(r.stderr, "zzzz") {
		t.Errorf("unknown prefix: exit %d, stderr %q", r.code, r.stderr)
	}
	r = runCLI(t, "", "logs", "")
	if r.code == 0 {
		t.Errorf("empty prefix should fail")
	}
}

func TestLogsAmbiguousPrefix(t *testing.T) {
	dataDir, _ := isolate(t)
	s, err := record.Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	// 17 random hex ids: two of them share their first character.
	byFirst := map[byte][]string{}
	for i := 0; i < 17; i++ {
		run, err := s.Begin(record.Meta{Project: "p", Kind: "verify", Source: "manual"})
		if err != nil {
			t.Fatal(err)
		}
		run.Finish(0)
		byFirst[run.ID[0]] = append(byFirst[run.ID[0]], run.ID)
	}
	s.Close()
	for first, ids := range byFirst {
		if len(ids) < 2 {
			continue
		}
		r := runCLI(t, "", "logs", string(first))
		if r.code == 0 {
			t.Fatalf("ambiguous prefix %q should fail", first)
		}
		for _, id := range ids {
			if !strings.Contains(r.stderr, id) {
				t.Errorf("error should list %s: %q", id, r.stderr)
			}
		}
		return
	}
	t.Fatal("no shared prefix found")
}

func TestHistoryShowsSkippedRun(t *testing.T) {
	dataDir, _ := isolate(t)
	repo := t.TempDir()
	testutil.Git(t, repo, "init", "-q") // NewRepo would isolate again and move HOME
	chdir(t, repo)
	t.Setenv("HUGIN_CI_SKIP", "1")
	if r := runCLI(t, "", "hook", "pre-commit"); r.code != 0 {
		t.Fatalf("hook exit %d: %s", r.code, r.stderr)
	}
	s, err := record.Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	runs, err := s.List(10)
	s.Close()
	if err != nil || len(runs) != 1 || !runs[0].Skipped {
		t.Fatalf("runs = %+v, %v; want one skipped run", runs, err)
	}
	r := runCLI(t, "", "history")
	if !strings.Contains(r.stdout, "skipped") || strings.Contains(r.stdout, "passed") {
		t.Errorf("history should show the run as skipped:\n%s", r.stdout)
	}
	r = runCLI(t, "", "logs", runs[0].ID[:8])
	if !strings.Contains(r.stdout, "HUGIN_CI_SKIP=1") {
		t.Errorf("log should record the skip:\n%s", r.stdout)
	}
}

func setLegacy(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	testutil.Git(t, dir, "config", "--global", "hook.outils-ci-commit.command", "outils-ci-hook")
	testutil.Git(t, dir, "config", "--global", "hook.outils-ci-commit.event", "pre-commit")
}

func globalConfig(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(os.Getenv("GIT_CONFIG_GLOBAL"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func withTTY(t *testing.T, tty bool) {
	t.Helper()
	old := isTerminal
	isTerminal = func() bool { return tty }
	t.Cleanup(func() { isTerminal = old })
}

// installedMark is what the global config holds once hugin-ci is installed
// with the installed Git: config-based hooks on Git >= 2.54, else the
// fallback core.hooksPath.
func installedMark(t *testing.T) string {
	t.Helper()
	major, minor, err := gitx.Version(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if major > 2 || (major == 2 && minor >= 54) {
		return "hugin-ci-push"
	}
	return "hooksPath"
}

func TestInstallNoTTYLegacy(t *testing.T) {
	isolate(t)
	setLegacy(t)
	withTTY(t, false)
	r := runCLI(t, "", "install")
	if r.code == 0 {
		t.Fatalf("expected a failure, stdout %q", r.stdout)
	}
	for _, flag := range []string{"--replace-legacy", "--keep-legacy"} {
		if !strings.Contains(r.stderr, flag) {
			t.Errorf("stderr should mention %s: %q", flag, r.stderr)
		}
	}
	if strings.Contains(globalConfig(t), "hugin-ci") {
		t.Error("nothing should be installed")
	}
}

func TestInstallTTYLegacyReplace(t *testing.T) {
	isolate(t)
	setLegacy(t)
	withTTY(t, true)
	r := runCLI(t, "y\n", "install")
	if r.code != 0 {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
	cfg := globalConfig(t)
	if strings.Contains(cfg, "outils-ci") || !strings.Contains(cfg, installedMark(t)) {
		t.Errorf("legacy should be replaced:\n%s", cfg)
	}
}

func TestInstallTTYLegacyKeep(t *testing.T) {
	isolate(t)
	setLegacy(t)
	withTTY(t, true)
	r := runCLI(t, "\n", "install")
	if r.code != 0 {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
	cfg := globalConfig(t)
	if !strings.Contains(cfg, "outils-ci") || !strings.Contains(cfg, installedMark(t)) {
		t.Errorf("legacy should be kept alongside:\n%s", cfg)
	}
}

func TestInstallBothLegacyFlagsFail(t *testing.T) {
	isolate(t)
	r := runCLI(t, "", "install", "--replace-legacy", "--keep-legacy")
	if r.code == 0 {
		t.Fatal("expected a failure")
	}
}

func TestInstallRepoFallbackFails(t *testing.T) {
	isolate(t)
	r := runCLI(t, "", "install", "--repo", "--fallback")
	if r.code == 0 || !strings.Contains(r.stderr, "--repo and --fallback") {
		t.Fatalf("exit %d, stderr %q: want the combination rejected", r.code, r.stderr)
	}
	if strings.Contains(globalConfig(t), "hugin-ci") {
		t.Error("nothing should be installed")
	}
}

func TestInstallAndUninstall(t *testing.T) {
	isolate(t)
	withTTY(t, false)
	exe, err := executable()
	if err != nil {
		t.Fatal(err)
	}
	r := runCLI(t, "", "install", "--fallback")
	if r.code != 0 {
		t.Fatalf("install exit %d: %s", r.code, r.stderr)
	}
	if !strings.Contains(r.stdout, "fallback") || !strings.Contains(r.stdout, exe) {
		t.Errorf("install output should give the mode and the exe:\n%s", r.stdout)
	}
	r = runCLI(t, "", "uninstall")
	if r.code != 0 {
		t.Fatalf("uninstall exit %d: %s", r.code, r.stderr)
	}
	if !strings.Contains(r.stdout, "core.hooksPath") {
		t.Errorf("uninstall should say what it removed:\n%s", r.stdout)
	}
	if strings.Contains(globalConfig(t), "hugin-ci") {
		t.Errorf("config still mentions hugin-ci:\n%s", globalConfig(t))
	}
	r = runCLI(t, "", "uninstall")
	if r.code != 0 || r.stdout == "" {
		t.Errorf("second uninstall: exit %d, stdout %q", r.code, r.stdout)
	}
}

func TestHookPreCommitBlocksSecret(t *testing.T) {
	_, rec := isolate(t)
	dir := testutil.NewRepoAt(t, t.TempDir())
	testutil.Write(t, dir, map[string]string{"config.js": "const key = \"" + fakeKey + "\";\n"})
	testutil.Git(t, dir, "add", "-A")
	chdir(t, dir)
	r := runCLI(t, "", "hook", "pre-commit")
	if r.code != 1 {
		t.Fatalf("exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
	if strings.Contains(r.stdout, fakeKey) {
		t.Error("the secret must be redacted")
	}
	if len(rec.Calls) != 1 || !strings.HasPrefix(rec.Calls[0][1], "Secret detected, commit blocked — ") {
		t.Errorf("notifications = %v", rec.Calls)
	}
	r = runCLI(t, "", "history")
	if !strings.Contains(r.stdout, "pre-commit") || !strings.Contains(r.stdout, "failed") {
		t.Errorf("history:\n%s", r.stdout)
	}
}

func TestVerifyOutsideRepo(t *testing.T) {
	isolate(t)
	chdir(t, t.TempDir())
	if r := runCLI(t, "", "verify"); r.code == 0 {
		t.Fatal("verify outside a repository should fail")
	}
}

func TestDoctorReportsMissingHooks(t *testing.T) {
	isolate(t)
	chdir(t, t.TempDir())
	r := runCLI(t, "", "doctor")
	if r.code != 1 {
		t.Fatalf("exit %d, stdout %q", r.code, r.stdout)
	}
	if !strings.Contains(r.stdout, "hugin-ci install") {
		t.Errorf("doctor should give the fix:\n%s", r.stdout)
	}
}

func TestHelpIsLocalizedLANG(t *testing.T) {
	t.Setenv("LC_ALL", "")
	t.Setenv("LC_MESSAGES", "")
	t.Setenv("LANG", "fr_FR.UTF-8")
	r := runCLI(t, "", "--help")
	if r.code != 0 {
		t.Fatalf("exit %d", r.code)
	}
	for _, want := range []string{
		"Installer les hooks Git globaux", // install
		"Afficher l'historique",           // history
		"Commandes disponibles",           // usage template
		"Aide sur une commande",           // help command
		"aide pour hugin-ci",              // --help flag
	} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("help lacks %q:\n%s", want, r.stdout)
		}
	}
	if strings.Contains(r.stdout, "completion") || strings.Contains(r.stdout, "pre-commit") {
		t.Errorf("hidden or disabled commands are listed:\n%s", r.stdout)
	}
	r = runCLI(t, "", "install", "--help")
	if !strings.Contains(r.stdout, "Remplacer les hooks outils-ci") {
		t.Errorf("install flags are not localized:\n%s", r.stdout)
	}
}

func TestAcceptCommandRegistered(t *testing.T) {
	isolate(t)
	r := runCLI(t, "", "accept", "--help")
	if r.code != 0 {
		t.Fatalf("exit %d\n%s", r.code, r.stderr)
	}
	if !strings.Contains(r.stdout, "Accept the current quality degradations (committed exceptions)") {
		t.Errorf("help lacks the short text:\n%s", r.stdout)
	}
	if r = runCLI(t, "", "accept", "extra"); r.code == 0 {
		t.Error("accept takes no arguments")
	}
}

func TestScanCmdBadProfile(t *testing.T) {
	dir := testutil.NewRepo(t)
	isolate(t)
	chdir(t, dir)
	r := runCLI(t, "", "scan", "--profile", "slow")
	if r.code != 1 || !strings.Contains(r.stderr, "slow") {
		t.Fatalf("code %d, stderr %q", r.code, r.stderr)
	}
}

func TestScanCmdNotRepo(t *testing.T) {
	isolate(t)
	chdir(t, t.TempDir())
	if r := runCLI(t, "", "scan"); r.code != 1 || r.stderr == "" {
		t.Fatalf("code %d, stderr %q", r.code, r.stderr)
	}
}

func TestScanCmdSummary(t *testing.T) {
	dir := testutil.NewRepo(t)
	dataDir, _ := isolate(t) // after NewRepo, which resets HOME
	testutil.Commit(t, dir, map[string]string{
		"go.mod": "module example.com/a\n\ngo 1.22\n",
		"a.go":   "package a\n\n// TODO: x\nfunc F(a int) int {\n\tif a > 0 {\n\t\treturn 1\n\t}\n\treturn 0\n}\n",
	})
	chdir(t, dir)
	r := runCLI(t, "", "scan")
	if r.code != 0 {
		t.Fatalf("code %d\n%s\n%s", r.code, r.stdout, r.stderr)
	}
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	scans := filepath.Join(dataDir, "scans", record.ProjectID(root))
	latest := filepath.Join(scans, "latest.html")
	if _, err := os.Stat(latest); err != nil {
		t.Fatalf("%v\n%s", err, r.stdout)
	}
	for _, want := range []string{"Score", "Hotspots", "a.go", "TODO/FIXME: 1", "Not run", scans} {
		if !strings.Contains(r.stdout, want) {
			t.Fatalf("summary lacks %q:\n%s", want, r.stdout)
		}
	}
}

func TestScanIDFileWrittenAfterInsert(t *testing.T) {
	dir := testutil.NewRepo(t)
	dataDir, _ := isolate(t)
	chdir(t, dir)
	// The root as the CLI finds it (git's long path; on Windows os.Getwd
	// may give a short 8.3 name, hence another project ID).
	root := filepath.FromSlash(testutil.Git(t, dir, "rev-parse", "--show-toplevel"))
	project := record.ProjectID(root)
	store, err := record.Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	// Force pruning to fail after the CLI inserts its row.
	for i := range 100 {
		if err := store.AddScan(record.ScanRow{ID: strconv.Itoa(i), Project: project, Profile: "quick", At: time.Unix(int64(i), 0)}); err != nil {
			t.Fatal(err)
		}
	}
	db, err := sql.Open("sqlite", filepath.Join(dataDir, "history.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TRIGGER keep_old BEFORE DELETE ON scans BEGIN SELECT RAISE(ABORT, 'prune blocked'); END`); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(t.TempDir(), "scan-id")
	if err := os.WriteFile(path, []byte("previous"), 0o600); err != nil {
		t.Fatal(err)
	}
	old, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	// On Windows the file's ID is read from its path on the first SameFile
	// call, not by Stat: read it now, before the scan replaces the file.
	os.SameFile(old, old)
	help := runCLI(t, "", "scan", "--help")
	if help.code != 0 || strings.Contains(help.stdout, "--id-file") {
		t.Fatal(help)
	}
	r := runCLI(t, "", "scan", "--profile", "quick", "--id-file", path)
	if r.code != 0 || !strings.Contains(r.stdout, "prune blocked") {
		t.Fatal(r)
	}
	row, ok, err := store.LastScan(project, "quick")
	if err != nil || !ok {
		t.Fatalf("latest scan: %+v, %v, %v", row, ok, err)
	}
	id, err := os.ReadFile(path)
	if err != nil || string(id) != row.ID+"\n" {
		t.Fatalf("published %q, want ID %q and newline, err %v", id, row.ID, err)
	}
	info, err := os.Stat(path)
	if err != nil || os.SameFile(old, info) {
		t.Fatalf("expected atomic replacement of ID file: %v", err)
	}

	if _, err := db.Exec(`CREATE TRIGGER reject_new BEFORE INSERT ON scans BEGIN SELECT RAISE(ABORT, 'insert blocked'); END`); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(t.TempDir(), "scan-id")
	r = runCLI(t, "", "scan", "--id-file", missing)
	if r.code != 0 || !strings.Contains(r.stdout, "insert blocked") {
		t.Fatal(r)
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatalf("insert failed but ID file stat returned %v", err)
	}
}

func TestScanCmdComplexityOff(t *testing.T) {
	dir := testutil.NewRepo(t)
	isolate(t)
	testutil.Commit(t, dir, map[string]string{
		".hugin-ci.yml": "quality:\n  complexity: 0\n",
		"go.mod":        "module example.com/a\n\ngo 1.22\n",
		"a.go":          "package a\n\nfunc F(a int) int {\n\tif a > 0 {\n\t\treturn 1\n\t}\n\treturn 0\n}\n",
	})
	chdir(t, dir)
	r := runCLI(t, "", "scan", "--out", t.TempDir())
	if r.code != 0 {
		t.Fatalf("code %d\n%s\n%s", r.code, r.stdout, r.stderr)
	}
	if strings.Contains(r.stdout, "functions above") || !strings.Contains(r.stdout, "quality.complexity is 0") {
		t.Fatalf("summary:\n%s", r.stdout)
	}
}

// The README examples must not write inside the repository: every
// `hugin-ci scan --out DIR` example uses an absolute or home path.
func TestReadmeScanOutOutsideRepo(t *testing.T) {
	for _, name := range []string{"README.md", "README.fr.md"} {
		b, err := os.ReadFile(filepath.Join("..", "..", name))
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, line := range strings.Split(string(b), "\n") {
			f := strings.Fields(line)
			if len(f) < 2 || f[0] != "hugin-ci" || f[1] != "scan" {
				continue
			}
			for i, w := range f {
				if w == "--out" && i+1 < len(f) {
					found = true
					if dir := f[i+1]; !strings.HasPrefix(dir, "/") && !strings.HasPrefix(dir, "~/") {
						t.Errorf("%s: %q writes inside the repository", name, strings.TrimSpace(line))
					}
				}
			}
		}
		if !found {
			t.Errorf("%s: no `hugin-ci scan --out` example", name)
		}
	}
}

func TestScanCmdOpenFailureIsAHint(t *testing.T) {
	dir := testutil.NewRepo(t)
	isolate(t)
	testutil.Commit(t, dir, map[string]string{"README.md": "# x\n"})
	chdir(t, dir)
	var opened string
	old := openReport
	openReport = func(p string) error { opened = p; return errors.New("no opener") }
	t.Cleanup(func() { openReport = old })
	out := t.TempDir()
	r := runCLI(t, "", "scan", "--out", out, "--open")
	if r.code != 0 {
		t.Fatalf("code %d\n%s\n%s", r.code, r.stdout, r.stderr)
	}
	if opened != filepath.Join(out, "report.html") || !strings.Contains(r.stderr, "no opener") {
		t.Fatalf("opened %q, stderr %q", opened, r.stderr)
	}
}

func TestScanCmdUnwritableOut(t *testing.T) {
	dir := testutil.NewRepo(t)
	isolate(t)
	testutil.Commit(t, dir, map[string]string{"README.md": "# x\n"})
	chdir(t, dir)
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if r := runCLI(t, "", "scan", "--out", filepath.Join(file, "sub")); r.code != 1 || r.stderr == "" {
		t.Fatalf("code %d, stderr %q", r.code, r.stderr)
	}
}

func TestScanSummaryFlaky(t *testing.T) {
	i18n.Init("en")
	var out bytes.Buffer
	writeScanSummary(&out, scan.Result{Flaky: []record.FlakyTest{{TestID: "TestA"}}}, 10, "report.html")
	if !strings.Contains(out.String(), "Flaky tests: 1\n") {
		t.Errorf("summary missing flaky count: %s", &out)
	}
}

func TestScanCmdSecurityFlagsExclusive(t *testing.T) {
	dir := testutil.NewRepo(t)
	isolate(t)
	chdir(t, dir)
	r := runCLI(t, "", "scan", "--security", "--no-security")
	if r.code != 1 || !strings.Contains(r.stderr, "--security") {
		t.Fatalf("code %d, stderr %q", r.code, r.stderr)
	}
}

// hideSecurityTools keeps the real security tools of the machine out of a
// CLI test: they would download databases or scan for real.
func hideSecurityTools(t *testing.T) {
	t.Helper()
	old := scanLookPath
	scanLookPath = func(name string) (string, error) {
		switch name {
		case "osv-scanner", "trivy", "gosec", "bandit", "semgrep", "opengrep", "hadolint", "zizmor":
			return "", exec.ErrNotFound
		}
		return old(name)
	}
	t.Cleanup(func() { scanLookPath = old })
}

func TestScanCmdSecurity(t *testing.T) {
	dir := testutil.NewRepo(t)
	isolate(t)
	hideSecurityTools(t)
	testutil.Commit(t, dir, map[string]string{"go.mod": "module example.com/a\n\ngo 1.22\n", "a.go": "package a\n"})
	chdir(t, dir)
	out := t.TempDir()
	r := runCLI(t, "", "scan", "--security", "--out", out)
	if r.code != 0 {
		t.Fatalf("code %d\n%s\n%s", r.code, r.stdout, r.stderr)
	}
	for _, want := range []string{"osv-scanner", i18n.T("scan.summary.security.new", 0)} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("stdout lacks %q:\n%s", want, r.stdout)
		}
	}
	b, err := os.ReadFile(filepath.Join(out, "report.json"))
	if err != nil || !strings.Contains(string(b), `"security"`) {
		t.Fatalf("report.json lacks security: %v\n%s", err, b)
	}

	// scan.security: true in the config, --no-security overrides it.
	testutil.Commit(t, dir, map[string]string{".hugin-ci.yml": "scan: {security: true}\n"})
	out = t.TempDir()
	if r := runCLI(t, "", "scan", "--no-security", "--out", out); r.code != 0 {
		t.Fatalf("code %d\n%s", r.code, r.stderr)
	}
	b, _ = os.ReadFile(filepath.Join(out, "report.json"))
	if strings.Contains(string(b), `"security"`) {
		t.Fatal("--no-security must leave the security part out")
	}
	out = t.TempDir()
	if r := runCLI(t, "", "scan", "--out", out); r.code != 0 {
		t.Fatalf("code %d\n%s", r.code, r.stderr)
	}
	b, _ = os.ReadFile(filepath.Join(out, "report.json"))
	if !strings.Contains(string(b), `"security"`) {
		t.Fatal("scan.security: true must include the security part")
	}
}

func TestScanSummarySecurity(t *testing.T) {
	i18n.Init("en")
	var out bytes.Buffer
	sec := &security.Result{Counts: map[security.Severity]int{security.Critical: 2, security.High: 0, security.Low: 1}, New: 1, Fixed: 3, Unchecked: 2}
	writeScanSummary(&out, scan.Result{Profile: "quick", Security: sec}, 10, "report.html")
	s := out.String()
	for _, want := range []string{
		i18n.T("scan.summary.security.severity", i18n.T("security.severity.critical"), 2),
		i18n.T("scan.summary.security.severity", i18n.T("security.severity.low"), 1),
		i18n.T("scan.summary.security.new", 1),
		i18n.T("scan.summary.security.fixed", 3),
		i18n.T("scan.summary.security.unchecked", 2),
	} {
		if !strings.Contains(s, want) {
			t.Errorf("summary lacks %q:\n%s", want, s)
		}
	}
	if strings.Contains(s, i18n.T("security.severity.high")+":") {
		t.Errorf("summary lists a zero severity:\n%s", s)
	}
	out.Reset()
	writeScanSummary(&out, scan.Result{Profile: "quick", Security: &security.Result{Counts: map[security.Severity]int{}}}, 10, "report.html")
	if strings.Contains(out.String(), i18n.T("scan.summary.security.unchecked", 0)) {
		t.Errorf("summary lists zero unchecked findings:\n%s", out.String())
	}
}

func TestScanProgressFile(t *testing.T) {
	dir := testutil.NewRepo(t)
	isolate(t)
	hideSecurityTools(t)
	testutil.Commit(t, dir, map[string]string{"go.mod": "module example.com/a\n\ngo 1.22\n", "a.go": "package a\n\n// TODO: x\n"})
	chdir(t, dir)
	if help := runCLI(t, "", "scan", "--help"); help.code != 0 || strings.Contains(help.stdout, "--progress-file") {
		t.Fatal(help)
	}
	path := filepath.Join(t.TempDir(), "progress.jsonl")
	if err := os.WriteFile(path, []byte("stale line that must go\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := runCLI(t, "", "scan", "--profile", "quick", "--security", "--out", t.TempDir(), "--progress-file", path)
	if r.code != 0 {
		t.Fatalf("code %d\n%s\n%s", r.code, r.stdout, r.stderr)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	var events []scan.Event
	for _, line := range lines {
		var e scan.Event
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatalf("line %q: %v", line, err)
		}
		events = append(events, e)
	}
	plan := scan.Plan("quick", true)
	if len(events) <= len(plan) || events[0].Phase != plan[0] || events[0].Status != scan.StatusPending {
		t.Fatalf("events %+v", events)
	}
	if last := events[len(events)-1]; last.Phase != scan.PhaseReport || last.Status != scan.StatusDone {
		t.Fatalf("last event %+v", last)
	}
	if st, err := os.Stat(path); err == nil && runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", st.Mode().Perm())
	}
	if r := runCLI(t, "", "scan", "--progress-file", filepath.Join(path, "sub")); r.code != 1 || r.stderr == "" {
		t.Fatalf("unwritable progress file: %+v", r)
	}
}
