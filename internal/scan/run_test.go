package scan

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/record"
	"github.com/Tefouet/hugin-ci/internal/testutil"
)

const runGoMod = "module example.com/a\n\ngo 1.22\n"

func goRepo(t *testing.T) string {
	t.Helper()
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{
		"go.mod": runGoMod,
		"a.go":   goBody + "// TODO: tidy\n",
	})
	return dir
}

func openStoreAt(t *testing.T, dataDir string) *record.Store {
	t.Helper()
	s, err := record.Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func quickOptions(log *bytes.Buffer) Options {
	return Options{Profile: "quick", Now: time.Now(), LookPath: noTools, Env: os.Environ(), Log: log}
}

func mustExist(t *testing.T, p string) os.FileInfo {
	t.Helper()
	st, err := os.Stat(p)
	if err != nil {
		t.Fatalf("%s: %v", p, err)
	}
	return st
}

func TestRunQuickWritesFiles(t *testing.T) {
	i18n.Init("en")
	dir := goRepo(t)
	dataDir := t.TempDir()
	store := openStoreAt(t, dataDir)
	var log bytes.Buffer
	repo := openRepo(t, dir)
	res, htmlPath, err := Run(context.Background(), repo, loadConfig(t, dir), store, dataDir, quickOptions(&log))
	if err != nil {
		t.Fatal(err)
	}
	if res.Schema != 2 || res.Profile != "quick" || res.Commit == "" || res.Score == nil {
		t.Fatalf("result = %+v", res)
	}
	if res.TodoTotal != 1 {
		t.Fatalf("todo total = %d", res.TodoTotal)
	}
	scans := filepath.Join(dataDir, "scans", record.ProjectID(repo.Root))
	if filepath.Dir(htmlPath) != scans || !strings.HasSuffix(htmlPath, "-quick.html") {
		t.Fatalf("html path = %s", htmlPath)
	}
	jsonPath := strings.TrimSuffix(htmlPath, ".html") + ".json"
	for _, p := range []string{htmlPath, jsonPath, filepath.Join(scans, "latest.html"), filepath.Join(scans, "latest.json")} {
		st := mustExist(t, p)
		if runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
			t.Fatalf("%s mode = %v", p, st.Mode().Perm())
		}
	}
	if st := mustExist(t, scans); runtime.GOOS != "windows" && st.Mode().Perm() != 0o700 {
		t.Fatalf("scans dir mode = %v", st.Mode().Perm())
	}
	b, _ := os.ReadFile(jsonPath)
	if !strings.Contains(string(b), `"schema": 2`) {
		t.Fatalf("json lacks schema:\n%s", b)
	}
	if res.Security != nil || strings.Contains(string(b), `"security"`) {
		t.Fatalf("a scan without --security must have no security part:\n%s", b)
	}
	row, ok, err := store.LastScan(record.ProjectID(repo.Root), "quick")
	if err != nil || !ok {
		t.Fatalf("no scan row: %v", err)
	}
	if row.HTMLPath != htmlPath || row.JSONPath != jsonPath || row.TodoTotal != 1 || row.Parts == "" {
		t.Fatalf("row = %+v", row)
	}

	// A second scan compares with the first.
	res2, _, err := Run(context.Background(), repo, loadConfig(t, dir), store, dataDir, quickOptions(&log))
	if err != nil {
		t.Fatal(err)
	}
	if !res2.Trend.HasPrevious || !res2.Trend.Comparable {
		t.Fatalf("trend = %+v", res2.Trend)
	}
}

func TestRunOutDir(t *testing.T) {
	i18n.Init("en")
	dir := goRepo(t)
	dataDir := t.TempDir()
	store := openStoreAt(t, dataDir)
	out := filepath.Join(t.TempDir(), "reports")
	o := quickOptions(&bytes.Buffer{})
	o.Out = out
	repo := openRepo(t, dir)
	_, htmlPath, err := Run(context.Background(), repo, loadConfig(t, dir), store, dataDir, o)
	if err != nil {
		t.Fatal(err)
	}
	if htmlPath != filepath.Join(out, "report.html") {
		t.Fatalf("html path = %s", htmlPath)
	}
	mustExist(t, filepath.Join(out, "report.html"))
	mustExist(t, filepath.Join(out, "report.json"))
	if _, err := os.Stat(filepath.Join(dataDir, "scans")); !os.IsNotExist(err) {
		t.Fatalf("nothing must be written under the data dir scans/: %v", err)
	}
	row, ok, err := store.LastScan(record.ProjectID(repo.Root), "quick")
	if err != nil || !ok {
		t.Fatalf("no scan row: %v", err)
	}
	if row.HTMLPath != "" || row.JSONPath != "" {
		t.Fatalf("row paths = %q %q", row.HTMLPath, row.JSONPath)
	}
}

func TestRunNoStore(t *testing.T) {
	i18n.Init("en")
	dir := goRepo(t)
	res, _, err := Run(context.Background(), openRepo(t, dir), loadConfig(t, dir), nil, t.TempDir(), quickOptions(&bytes.Buffer{}))
	if err != nil {
		t.Fatal(err)
	}
	want := i18n.T("scan.notrun.history")
	found := false
	for _, l := range res.NotRun {
		if strings.HasPrefix(l, want) {
			found = true
		}
	}
	if !found || !strings.Contains(want, "no trend") {
		t.Fatalf("not run = %q, want %q", res.NotRun, want)
	}
}

func TestRunEmptyRepo(t *testing.T) {
	i18n.Init("en")
	for name, setup := range map[string]func(string){
		"no commit":   func(string) {},
		"readme only": func(dir string) { testutil.Commit(t, dir, map[string]string{"README.md": "# x\n"}) },
	} {
		t.Run(name, func(t *testing.T) {
			dir := testutil.NewRepo(t)
			setup(dir)
			dataDir := t.TempDir()
			res, htmlPath, err := Run(context.Background(), openRepo(t, dir), loadConfig(t, dir), openStoreAt(t, dataDir), dataDir, quickOptions(&bytes.Buffer{}))
			if err != nil {
				t.Fatal(err)
			}
			if res.Score != nil {
				t.Fatalf("score = %v, want nil", *res.Score)
			}
			if len(res.NotRun) == 0 {
				t.Fatal("NotRun must not be empty")
			}
			mustExist(t, htmlPath)
		})
	}
}

func TestRunStaleReport(t *testing.T) {
	i18n.Init("en")
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{
		"package.json": "{}\n",
		"src/a.js":     "function f(a) { return a + 1 }\n",
	})
	lcov := filepath.Join(dir, "coverage", "lcov.info")
	testutil.Write(t, dir, map[string]string{"coverage/lcov.info": "SF:src/a.js\nDA:1,1\nend_of_record\n"})
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(lcov, old, old); err != nil {
		t.Fatal(err)
	}
	res, _, err := Run(context.Background(), openRepo(t, dir), loadConfig(t, dir), nil, t.TempDir(), quickOptions(&bytes.Buffer{}))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Reports) != 1 || !res.Reports[0].Stale {
		t.Fatalf("reports = %+v", res.Reports)
	}
}

func TestRunReleaseAnnounces(t *testing.T) {
	i18n.Init("en")
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"package.json": "{}\n", "a.js": "var a = 1\n"})
	look := fakeTools(t, map[string]string{"npm": `echo '{}'`})
	// The project checks find npm on PATH: put the fake first.
	npm, _ := look("npm")
	t.Setenv("PATH", filepath.Dir(npm)+string(os.PathListSeparator)+os.Getenv("PATH"))
	var log bytes.Buffer
	o := Options{Profile: "release", Now: time.Now(), LookPath: look, Env: os.Environ(), Log: &log}
	if _, _, err := Run(context.Background(), openRepo(t, dir), loadConfig(t, dir), nil, t.TempDir(), o); err != nil {
		t.Fatal(err)
	}
	first, _, _ := strings.Cut(log.String(), "\n")
	if first != i18n.T("scan.network") {
		t.Fatalf("first log line = %q\n%s", first, log.String())
	}
}

func TestRunBadProfile(t *testing.T) {
	i18n.Init("en")
	dir := goRepo(t)
	o := quickOptions(&bytes.Buffer{})
	o.Profile = "slow"
	if _, _, err := Run(context.Background(), openRepo(t, dir), loadConfig(t, dir), nil, t.TempDir(), o); err == nil {
		t.Fatal("an unknown profile must fail")
	}
}

// quality.complexity: 0 leaves the complexity part out, lists no function
// and says so; hotspots still use the measured complexity.
func TestRunComplexityOff(t *testing.T) {
	i18n.Init("en")
	dir := goRepo(t)
	cfg := loadConfig(t, dir)
	cfg.Quality.Complexity = 0
	var log bytes.Buffer
	o := quickOptions(&log)
	o.Out = t.TempDir()
	res, _, err := Run(context.Background(), openRepo(t, dir), cfg, nil, "", o)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range res.Parts {
		if p.Name == "complexity" {
			t.Fatalf("parts = %+v", res.Parts)
		}
	}
	if len(res.Complex) != 0 {
		t.Fatalf("complex = %+v", res.Complex)
	}
	if !slices.Contains(res.NotRun, i18n.T("scan.notrun.complexity.off")) {
		t.Fatalf("not run = %q", res.NotRun)
	}
	if !slices.Contains(res.Gaps, Gap{Part: "complexity", Kind: "off"}) {
		t.Fatalf("gaps = %+v", res.Gaps)
	}
	if len(res.Hotspots) != 1 || res.Hotspots[0].Complexity < 2 {
		t.Fatalf("hotspots = %+v", res.Hotspots)
	}
}

// A quick scan says, part by part, what it left out of the score and why:
// the app shows these instead of a bare score.
func TestRunQuickRecordsGaps(t *testing.T) {
	i18n.Init("en")
	dir := goRepo(t)
	o := quickOptions(&bytes.Buffer{})
	o.Out = t.TempDir()
	res, _, err := Run(context.Background(), openRepo(t, dir), loadConfig(t, dir), nil, "", o)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []Gap{
		{Part: "checks", Kind: "profile"},
		{Part: "coverage", Lang: "go", Kind: "noreport"},
	} {
		if !slices.Contains(res.Gaps, want) {
			t.Errorf("gaps = %+v, want %+v", res.Gaps, want)
		}
	}
	names := map[string]bool{}
	for _, c := range Criteria {
		names[c.Name] = true
	}
	for _, g := range res.Gaps {
		if !names[g.Part] {
			t.Errorf("gap %+v names no criterion", g)
		}
	}
}

func TestCriteriaWeighOneHundred(t *testing.T) {
	sum := 0.0
	for _, c := range Criteria {
		sum += c.Weight
	}
	if sum != 100 {
		t.Fatalf("weights sum to %v", sum)
	}
}

// Outside release, the analysis tools (deadcode, which loads packages with
// go list) run with the network off: GOPROXY=off and GOTOOLCHAIN=local.
// release keeps the caller's env.
func TestRunDeadcodeOffline(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script tool")
	}
	i18n.Init("en")
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"go.mod": runGoMod, "main.go": "package main\n\nfunc main() {}\n"})
	tools := t.TempDir()
	for _, profile := range []string{"quick", "full", "release"} {
		envFile := filepath.Join(tools, profile+".env")
		script := filepath.Join(tools, "deadcode-"+profile)
		if err := os.WriteFile(script, []byte("#!/bin/sh\nenv > '"+envFile+"'\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		look := func(name string) (string, error) {
			if name == "deadcode" {
				return script, nil
			}
			return noTools(name)
		}
		cfg := loadConfig(t, dir)
		cfg.Commands["go"] = []string{"true"}
		o := Options{Profile: profile, Out: t.TempDir(), LookPath: look, Env: []string{"PATH=" + os.Getenv("PATH"), "GOPROXY=https://proxy.example"}}
		if _, _, err := Run(context.Background(), openRepo(t, dir), cfg, nil, "", o); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(envFile)
		if err != nil {
			t.Fatalf("%s: deadcode did not run: %v", profile, err)
		}
		env := strings.Split(strings.TrimSpace(string(b)), "\n")
		offline := slices.Contains(env, "GOPROXY=off") && slices.Contains(env, "GOTOOLCHAIN=local") &&
			!slices.Contains(env, "GOPROXY=https://proxy.example")
		if offline != (profile != "release") {
			t.Fatalf("%s: deadcode env = %q", profile, env)
		}
	}
}

func TestRunSecurity(t *testing.T) {
	i18n.Init("en")
	dir := goRepo(t)
	cfg := loadConfig(t, dir)
	var log bytes.Buffer
	o := quickOptions(&log)
	o.Out = t.TempDir()
	o.Security = true
	res, _, err := Run(context.Background(), openRepo(t, dir), cfg, nil, "", o)
	if err != nil {
		t.Fatal(err)
	}
	if res.Security == nil {
		t.Fatal("no security part")
	}
	b, err := os.ReadFile(filepath.Join(o.Out, "report.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"security": {`) {
		t.Fatalf("json lacks security:\n%s", b)
	}
	h, _ := os.ReadFile(filepath.Join(o.Out, "report.html"))
	if !strings.Contains(string(h), `id="security"`) {
		t.Fatal("html lacks the security section")
	}
	if !strings.Contains(log.String(), "osv-scanner") {
		t.Fatalf("no network notice:\n%s", log.String())
	}

	// Offline: no tool may download, so no notice.
	log.Reset()
	cfg.Security.Offline = true
	o.Out = t.TempDir()
	if _, _, err := Run(context.Background(), openRepo(t, dir), cfg, nil, "", o); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(log.String(), "osv-scanner") {
		t.Fatalf("offline scan announces downloads:\n%s", log.String())
	}
}

func TestRunReleaseIncludesSecurity(t *testing.T) {
	i18n.Init("en")
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"README.md": "# x\n"})
	o := Options{Profile: "release", Out: t.TempDir(), LookPath: noTools, Env: os.Environ(), Log: &bytes.Buffer{}}
	res, _, err := Run(context.Background(), openRepo(t, dir), loadConfig(t, dir), nil, "", o)
	if err != nil {
		t.Fatal(err)
	}
	if res.Security == nil {
		t.Fatal("release must include the security part")
	}
}

func TestRunSecurityNeverShowsSecrets(t *testing.T) {
	i18n.Init("en")
	// Fake AWS keys built at run time: no secret-looking literal is committed.
	removed := "AKIA" + "Z3MSJV4WWNKWW5FG"
	present := "AKIA" + "QYLPMN5HHHFPZAM2"
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{
		"go.mod": runGoMod,
		"a.go":   goBody,
		"old.js": "const key = \"" + removed + "\";\n",
		"cfg.js": "const key = \"" + present + "\";\n",
	})
	testutil.Git(t, dir, "rm", "-q", "old.js")
	testutil.Git(t, dir, "commit", "-q", "-m", "remove the key")

	dataDir := t.TempDir()
	store := openStoreAt(t, dataDir)
	var log bytes.Buffer
	o := quickOptions(&log)
	o.Security = true
	res, _, err := Run(context.Background(), openRepo(t, dir), loadConfig(t, dir), store, dataDir, o)
	if err != nil {
		t.Fatal(err)
	}
	if res.Security == nil {
		t.Fatal("no security part")
	}
	sev := map[string]string{}
	for _, f := range res.Security.Findings {
		if f.Category == "secrets" {
			sev[f.File] = string(f.Severity)
		}
	}
	if sev["old.js"] != "high" || sev["cfg.js"] != "critical" {
		t.Fatalf("secret findings = %+v", res.Security.Findings)
	}

	var files int
	err = filepath.WalkDir(dataDir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		files++
		for _, k := range []string{removed, present} {
			if bytes.Contains(b, []byte(k)) {
				t.Errorf("secret in %s", p)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files < 2 {
		t.Fatalf("only %d files written", files)
	}
	scans := filepath.Join(dataDir, "scans", record.ProjectID(openRepo(t, dir).Root))
	for _, name := range []string{"latest.html", "latest.json"} {
		b, err := os.ReadFile(filepath.Join(scans, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(b, []byte("REDACTED")) {
			t.Errorf("%s lacks the redacted lines", name)
		}
	}
	for _, k := range []string{removed, present} {
		if strings.Contains(log.String(), k) {
			t.Errorf("secret in the log:\n%s", log.String())
		}
	}
}

// The SBOM goes next to the reports, with --out and in the data folder,
// never into the repository.
func TestRunSecuritySBOMNextToReports(t *testing.T) {
	i18n.Init("en")
	dir := goRepo(t)
	look := fakeTools(t, map[string]string{
		"trivy": `case "$*" in *cyclonedx*) echo '{"bomFormat":"CycloneDX"}' > "$5";; *) echo '{}';; esac`,
	})
	out := t.TempDir()
	dataDir := t.TempDir()
	for _, c := range []struct{ out, want string }{
		{out, filepath.Join(out, "sbom.cdx.json")},
		{"", filepath.Join(dataDir, "scans", record.ProjectID(openRepo(t, dir).Root), "sbom.cdx.json")},
	} {
		o := quickOptions(&bytes.Buffer{})
		o.LookPath, o.Out, o.Security = look, c.out, true
		res, _, err := Run(context.Background(), openRepo(t, dir), loadConfig(t, dir), nil, dataDir, o)
		if err != nil {
			t.Fatal(err)
		}
		if res.Security == nil || res.Security.SBOM != c.want {
			t.Fatalf("out %q: security = %+v", c.out, res.Security)
		}
		mustExist(t, c.want)
		if status := testutil.Git(t, dir, "status", "--porcelain", "--ignored"); strings.TrimSpace(status) != "" {
			t.Fatalf("the scan wrote into the repository:\n%s", status)
		}
	}
}
