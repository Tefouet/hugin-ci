package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/internal/i18n"
)

// layout writes the optional user and repo config files and returns the two
// directories to pass to Load.
func layout(t *testing.T, user, repo string) (repoRoot, userDir string, userFile, repoFile string) {
	t.Helper()
	i18n.Init("en")
	repoRoot, userDir = t.TempDir(), t.TempDir()
	if user != "" {
		userFile = filepath.Join(userDir, "hugin-ci", "config.yml")
		if err := os.MkdirAll(filepath.Dir(userFile), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(userFile, []byte(user), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if repo != "" {
		repoFile = filepath.Join(repoRoot, ".hugin-ci.yml")
		if err := os.WriteFile(repoFile, []byte(repo), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return
}

func mustLoad(t *testing.T, user, repo string) Config {
	t.Helper()
	r, u, _, _ := layout(t, user, repo)
	cfg, err := Load(r, u)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return cfg
}

func TestDefaults(t *testing.T) {
	cfg := mustLoad(t, "", "")
	if cfg.Notify != "always" || cfg.PushMode != "worktree" || cfg.Timeout != 15*time.Minute {
		t.Fatalf("defaults = %+v", cfg)
	}
	if cfg.Strict || cfg.Lang != "" || len(cfg.Disabled) != 0 || len(cfg.Commands) != 0 {
		t.Fatalf("unexpected non-zero defaults: %+v", cfg)
	}
}

func TestEmptyDirsSkipLayers(t *testing.T) {
	cfg, err := Load("", "")
	if err != nil || cfg.Notify != "always" {
		t.Fatalf("Load(\"\", \"\") = %+v, %v", cfg, err)
	}
}

func TestEmptyFileIsFine(t *testing.T) {
	r, u, _, _ := layout(t, "# nothing\n", "# nothing\n")
	if _, err := Load(r, u); err != nil {
		t.Fatalf("Load: %v", err)
	}
}

func TestRepoOverridesUser(t *testing.T) {
	cfg := mustLoad(t, "notify: never\n", "notify: failures\n")
	if cfg.Notify != "failures" {
		t.Fatalf("Notify = %q", cfg.Notify)
	}
}

func TestUserLayerApplies(t *testing.T) {
	cfg := mustLoad(t, "lang: fr\ntimeout: 2m\n", "")
	if cfg.Lang != "fr" || cfg.Timeout != 2*time.Minute {
		t.Fatalf("cfg = %+v", cfg)
	}
}

func TestZeroValueInHigherLayerOverrides(t *testing.T) {
	cfg := mustLoad(t, "strict: true\n", "strict: false\n")
	if cfg.Strict {
		t.Fatal("repo strict: false must beat user strict: true")
	}
	cfg = mustLoad(t, "lang: fr\n", "lang: \"\"\n")
	if cfg.Lang != "" {
		t.Fatalf("Lang = %q, want empty", cfg.Lang)
	}
}

func TestListsAndMapsReplace(t *testing.T) {
	cfg := mustLoad(t,
		"disable: [gitleaks, go]\ncommands:\n  node: [\"npm test\"]\n  go: [\"go vet ./...\"]\n",
		"disable: [rust]\ncommands:\n  node: [\"pnpm test\", \"pnpm lint\"]\n")
	if !reflect.DeepEqual(cfg.Disabled, map[string]bool{"rust": true}) {
		t.Fatalf("Disabled = %v", cfg.Disabled)
	}
	want := map[string][]string{"node": {"pnpm test", "pnpm lint"}}
	if !reflect.DeepEqual(cfg.Commands, want) {
		t.Fatalf("Commands = %v", cfg.Commands)
	}
}

func TestUnknownKeyIsError(t *testing.T) {
	r, u, _, repoFile := layout(t, "", "colour: red\n")
	_, err := Load(r, u)
	if err == nil {
		t.Fatal("want error")
	}
	if !strings.Contains(err.Error(), repoFile) || !strings.Contains(err.Error(), "colour") {
		t.Fatalf("error must name file and key: %v", err)
	}
}

func TestMalformedYAMLNamesFile(t *testing.T) {
	r, u, userFile, _ := layout(t, "notify: [unclosed\n", "")
	_, err := Load(r, u)
	if err == nil || !strings.Contains(err.Error(), userFile) {
		t.Fatalf("err = %v", err)
	}
}

func TestCommitsModeNotYet(t *testing.T) {
	r, u, _, repoFile := layout(t, "", "push:\n  mode: commits\n")
	_, err := Load(r, u)
	if err == nil || !strings.Contains(err.Error(), "phase 2") || !strings.Contains(err.Error(), repoFile) {
		t.Fatalf("err = %v", err)
	}
}

func TestUnknownPushMode(t *testing.T) {
	r, u, _, _ := layout(t, "", "push:\n  mode: yolo\n")
	if _, err := Load(r, u); err == nil {
		t.Fatal("want error")
	}
}

func TestInvalidNotify(t *testing.T) {
	r, u, userFile, _ := layout(t, "notify: sometimes\n", "")
	_, err := Load(r, u)
	if err == nil || !strings.Contains(err.Error(), userFile) || !strings.Contains(err.Error(), "sometimes") {
		t.Fatalf("err = %v", err)
	}
}

func TestInvalidLang(t *testing.T) {
	r, u, _, _ := layout(t, "", "lang: de\n")
	if _, err := Load(r, u); err == nil {
		t.Fatal("want error")
	}
}

func TestInvalidTimeouts(t *testing.T) {
	for _, v := range []string{"soon", "0s", "-5m", "15"} {
		r, u, _, repoFile := layout(t, "", "timeout: \""+v+"\"\n")
		_, err := Load(r, u)
		if err == nil || !strings.Contains(err.Error(), repoFile) {
			t.Errorf("timeout %q: err = %v", v, err)
		}
	}
}

func TestHash(t *testing.T) {
	a := mustLoad(t, "", "commands:\n  node: [a]\n  go: [b]\ndisable: [go, rust]\n")
	b := mustLoad(t, "", "disable: [rust, go]\ncommands:\n  go: [b]\n  node: [a]\n")
	if a.Hash() != b.Hash() || len(a.Hash()) != 64 {
		t.Fatalf("hash not deterministic: %s vs %s", a.Hash(), b.Hash())
	}
	c := mustLoad(t, "", "strict: true\n")
	if c.Hash() == mustLoad(t, "", "").Hash() {
		t.Fatal("hash must change with the config")
	}
}

func TestQualityDefaults(t *testing.T) {
	cfg := mustLoad(t, "", "")
	q := cfg.Quality
	if q.Coverage != 80 || q.Complexity != 12 || q.Duplication != 50 || !q.DeadCode || len(q.Ignore) != 4 {
		t.Fatalf("quality defaults = %+v", q)
	}
	if len(q.CoverageReports) != 0 {
		t.Fatalf("coverage reports = %v", q.CoverageReports)
	}
	if cfg.Budgets.Tests != 0 || len(cfg.Budgets.Files) != 0 {
		t.Fatalf("budgets must be zero: %+v", cfg.Budgets)
	}
}

func TestQualityOverride(t *testing.T) {
	cfg := mustLoad(t, "", "quality: {coverage: 0, deadcode: false}\n")
	q := cfg.Quality
	if q.Coverage != 0 || q.DeadCode || q.Complexity != 12 {
		t.Fatalf("quality = %+v", q)
	}
	cfg = mustLoad(t, "", "quality: {ignore: [gen/**], coverage_reports: [cov.out]}\n")
	if !reflect.DeepEqual(cfg.Quality.Ignore, []string{"gen/**"}) ||
		!reflect.DeepEqual(cfg.Quality.CoverageReports, []string{"cov.out"}) {
		t.Fatalf("lists must replace: %+v", cfg.Quality)
	}
}

func TestBudgetsParse(t *testing.T) {
	cfg := mustLoad(t, "", "budgets: {tests: 90s, files: [{path: \"bin/*\", max: 2MB}]}\n")
	if cfg.Budgets.Tests != 90*time.Second {
		t.Fatalf("tests = %v", cfg.Budgets.Tests)
	}
	want := []FileBudget{{Path: "bin/*", MaxBytes: 2 << 20}}
	if !reflect.DeepEqual(cfg.Budgets.Files, want) {
		t.Fatalf("files = %+v", cfg.Budgets.Files)
	}
}

func TestParseSize(t *testing.T) {
	for in, want := range map[string]int64{"512": 512, "10B": 10, "250KB": 250 << 10, "1MB": 1 << 20} {
		got, err := parseSize(in)
		if err != nil || got != want {
			t.Errorf("parseSize(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"", "12XB", "KB", "-1", "1.5MB"} {
		if _, err := parseSize(in); err == nil {
			t.Errorf("parseSize(%q): want error", in)
		}
	}
}

func TestQualityInvalid(t *testing.T) {
	for _, body := range []string{
		"quality: {coverage: 120}\n",
		"quality: {coverage: -1}\n",
		"quality: {coverage: .nan}\n",
		"quality: {coverage: .inf}\n",
		"quality: {coverage: -.inf}\n",
		"quality: {complexity: -3}\n",
		"quality: {duplication: -1}\n",
		"budgets: {files: [{path: \"a\", max: 12XB}]}\n",
		"budgets: {tests: abc}\n",
	} {
		r, u, _, repoFile := layout(t, "", body)
		_, err := Load(r, u)
		if err == nil || !strings.Contains(err.Error(), repoFile) {
			t.Errorf("%q: err = %v", body, err)
		}
	}
}

func TestHashChangesWithQuality(t *testing.T) {
	a := mustLoad(t, "", "")
	b := mustLoad(t, "", "quality: {complexity: 20}\n")
	if a.Hash() == b.Hash() {
		t.Fatal("hash must change with Quality.Complexity")
	}
}

func TestScanDefaults(t *testing.T) {
	cfg := mustLoad(t, "", "")
	want := Scan{Period: 182 * 24 * time.Hour, Hotspots: 10, Profile: "quick"}
	if cfg.Scan != want {
		t.Fatalf("Scan = %+v, want %+v", cfg.Scan, want)
	}
}

func TestScanFromFile(t *testing.T) {
	cfg := mustLoad(t, "scan: {period: 1y, hotspots: 7, profile: release}\n", "scan: {period: 2w, hotspots: 3, profile: full}\n")
	want := Scan{Period: 14 * 24 * time.Hour, Hotspots: 3, Profile: "full"}
	if cfg.Scan != want {
		t.Fatalf("Scan = %+v, want %+v", cfg.Scan, want)
	}
	// the global file alone applies too
	cfg = mustLoad(t, "scan: {hotspots: 7}\n", "")
	if cfg.Scan.Hotspots != 7 || cfg.Scan.Profile != "quick" {
		t.Fatalf("global Scan = %+v", cfg.Scan)
	}
}

func TestParsePeriod(t *testing.T) {
	day := 24 * time.Hour
	ok := map[string]time.Duration{"10d": 10 * day, "2w": 14 * day, "3mo": 90 * day, "1y": 365 * day}
	for in, want := range ok {
		got, err := ParsePeriod(in)
		if err != nil || got != want {
			t.Errorf("ParsePeriod(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, in := range []string{"0d", "5", "2h", "-1w", "", "d", "1.5d"} {
		if _, err := ParsePeriod(in); err == nil {
			t.Errorf("ParsePeriod(%q): expected error", in)
		}
	}
}

func TestScanBadValues(t *testing.T) {
	for _, tc := range []struct{ yml, key string }{
		{"scan: {profile: slow}\n", "scan.profile"},
		{"scan: {hotspots: 0}\n", "scan.hotspots"},
		{"scan: {period: 2h}\n", "scan.period"},
	} {
		r, u, _, _ := layout(t, "", tc.yml)
		_, err := Load(r, u)
		if err == nil || !strings.Contains(err.Error(), tc.key) {
			t.Errorf("%q: err = %v, want mention of %s", tc.yml, err, tc.key)
		}
	}
}

func TestHashIgnoresScan(t *testing.T) {
	a, b := mustLoad(t, "", ""), mustLoad(t, "", "")
	b.Scan = Scan{Period: time.Hour, Hotspots: 99, Profile: "release"}
	if a.Hash() != b.Hash() {
		t.Fatal("Hash must not depend on Scan")
	}
}

func TestTestsJUnit(t *testing.T) {
	const user = "tests: {junit: [user.xml]}\n"
	cfg := mustLoad(t, user, "tests:\n  junit: [web/reports/junit.xml, \"out/**/*.xml\"]\n")
	want := []string{"web/reports/junit.xml", "out/**/*.xml"}
	if !reflect.DeepEqual(cfg.Tests.JUnit, want) {
		t.Fatalf("Tests.JUnit = %v, want %v", cfg.Tests.JUnit, want)
	}
	cfg = mustLoad(t, user, "tests: {}\n")
	if !reflect.DeepEqual(cfg.Tests.JUnit, []string{"user.xml"}) {
		t.Fatalf("omitting junit should preserve user.xml, got %v", cfg.Tests.JUnit)
	}
	cfg = mustLoad(t, user, "tests: {junit: []}\n")
	if len(cfg.Tests.JUnit) != 0 {
		t.Fatalf("empty junit list should clear user settings, got %v", cfg.Tests.JUnit)
	}
	if got := defaults().Tests.JUnit; len(got) != 0 {
		t.Fatalf("default Tests.JUnit = %v, want empty", got)
	}
}

func TestTestsJUnitNotInHash(t *testing.T) {
	a, b := defaults(), defaults()
	b.Tests.JUnit = []string{"x.xml"}
	if a.Hash() != b.Hash() {
		t.Fatal("Tests.JUnit changed the config hash")
	}
}

func TestSecurityConfig(t *testing.T) {
	cfg := mustLoad(t, "", "")
	if cfg.Scan.Security || cfg.Security.Offline || len(cfg.Security.Ignore) != 0 ||
		len(cfg.Security.Licenses.Deny) != 0 || len(cfg.Security.Accept) != 0 {
		t.Fatalf("security defaults = %+v, scan = %+v", cfg.Security, cfg.Scan)
	}
	cfg = mustLoad(t, "security: {offline: true, ignore: [user/**]}\n", `scan: {security: true}
security:
  ignore: [fixtures/**]
  licenses:
    deny: [AGPL-3.0-only]
  accept:
    - fingerprint: 3f2a
      status: false_positive
      reason: test fixture key
    - fingerprint: 9b1c
      status: accepted_risk
      reason: internal only
`)
	want := Security{
		Offline:  true,
		Ignore:   []string{"fixtures/**"},
		Licenses: SecurityLicenses{Deny: []string{"AGPL-3.0-only"}},
		Accept: []Accept{
			{Fingerprint: "3f2a", Status: "false_positive", Reason: "test fixture key"},
			{Fingerprint: "9b1c", Status: "accepted_risk", Reason: "internal only"},
		},
	}
	if !cfg.Scan.Security || !reflect.DeepEqual(cfg.Security, want) {
		t.Fatalf("security = %+v, scan = %+v", cfg.Security, cfg.Scan)
	}
}

func TestSecurityAcceptInvalid(t *testing.T) {
	for _, yml := range []string{
		"security: {accept: [{fingerprint: a, status: ok}]}\n",
		"security: {accept: [{status: false_positive}]}\n",
		"security: {nope: 1}\n",
	} {
		r, u, _, _ := layout(t, "", yml)
		if _, err := Load(r, u); err == nil {
			t.Errorf("%q: expected an error", yml)
		}
	}
}

func TestHashIgnoresSecurity(t *testing.T) {
	a, b := defaults(), defaults()
	b.Security.Offline = true
	b.Security.Accept = []Accept{{Fingerprint: "x", Status: "accepted_risk"}}
	if a.Hash() != b.Hash() {
		t.Fatal("Hash must not depend on Security")
	}
}

func TestToolsDownloadDefaultTrue(t *testing.T) {
	if cfg := mustLoad(t, "", ""); !cfg.Tools.Download {
		t.Fatal("tools.download should default to true")
	}
}

func TestToolsDownloadUserFileFalse(t *testing.T) {
	if cfg := mustLoad(t, "tools:\n  download: false\n", ""); cfg.Tools.Download {
		t.Fatal("the user file should turn downloads off")
	}
}

func TestToolsInRepoFileIgnored(t *testing.T) {
	if cfg := mustLoad(t, "", "tools:\n  download: false\n"); !cfg.Tools.Download {
		t.Fatal("a repo file must not turn downloads off")
	}
	if cfg := mustLoad(t, "tools:\n  download: true\n", "tools:\n  download: false\n"); !cfg.Tools.Download {
		t.Fatal("a repo file must not override the user file")
	}
}

func TestConfigHooksTrust(t *testing.T) {
	if cfg := mustLoad(t, "", ""); cfg.Hooks.Trust != "warn" {
		t.Fatalf("default %q", cfg.Hooks.Trust)
	}
	if cfg := mustLoad(t, "hooks:\n  trust: ask\n", ""); cfg.Hooks.Trust != "ask" {
		t.Fatalf("user ask: %q", cfg.Hooks.Trust)
	}
	if cfg := mustLoad(t, "hooks:\n  trust: ask\n", "hooks:\n  trust: off\n"); cfg.Hooks.Trust != "ask" {
		t.Fatalf("repo must not override: %q", cfg.Hooks.Trust)
	}
	if cfg := mustLoad(t, "", "hooks:\n  trust: off\n"); cfg.Hooks.Trust != "warn" {
		t.Fatalf("repo must be ignored: %q", cfg.Hooks.Trust)
	}
	r, u, _, _ := layout(t, "hooks:\n  trust: maybe\n", "")
	if _, err := Load(r, u); err == nil || !strings.Contains(err.Error(), "maybe") {
		t.Fatalf("err %v", err)
	}
}

func TestConfigActNetwork(t *testing.T) {
	if cfg := mustLoad(t, "", ""); cfg.Act.Network != "host" {
		t.Fatalf("default %q", cfg.Act.Network)
	}
	if cfg := mustLoad(t, "", "act:\n  network: none\n"); cfg.Act.Network != "none" {
		t.Fatalf("project none: %q", cfg.Act.Network)
	}
	if cfg := mustLoad(t, "act:\n  network: none\n", "act:\n  network: host\n"); cfg.Act.Network != "none" {
		t.Fatalf("user none, project host: %q", cfg.Act.Network)
	}
	if cfg := mustLoad(t, "act:\n  network: host\n", "act:\n  network: none\n"); cfg.Act.Network != "none" {
		t.Fatalf("user host, project none: %q", cfg.Act.Network)
	}
	r, u, _, _ := layout(t, "", "act:\n  network: bridge\n")
	if _, err := Load(r, u); err == nil || err.Error() != i18n.T("config.err.actnetwork", filepath.Join(r, ".hugin-ci.yml"), "bridge") {
		t.Fatalf("err %v", err)
	}
}

func TestConfigActPackageCache(t *testing.T) {
	if cfg := mustLoad(t, "", ""); !cfg.Act.PackageCache {
		t.Fatal("default off")
	}
	for _, c := range []struct{ user, project string }{
		{"act:\n  package_cache: false\n", ""},
		{"", "act:\n  package_cache: false\n"},
		{"act:\n  package_cache: false\n", "act:\n  package_cache: true\n"},
		{"act:\n  package_cache: true\n", "act:\n  package_cache: false\n"},
	} {
		if cfg := mustLoad(t, c.user, c.project); cfg.Act.PackageCache {
			t.Errorf("user %q, project %q: still on", c.user, c.project)
		}
	}
}
