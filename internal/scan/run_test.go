package scan

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/internal/config"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/record"
	"github.com/Tefouet/hugin-ci/internal/security"
	"github.com/Tefouet/hugin-ci/internal/testutil"
	"github.com/Tefouet/hugin-ci/internal/toolget"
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

// Two scans of the same project: the second marks what the first did not
// have as new and counts what it no longer finds as fixed; a line shift is
// neither. A third scan without the tool leaves the findings unchecked.
func TestRunSecurityNewAndFixed(t *testing.T) {
	i18n.Init("en")
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{
		"go.mod": runGoMod, "a.go": goBody,
		"Dockerfile": "FROM alpine:latest\nRUN apt-get install curl\n",
	})
	out := filepath.Join(t.TempDir(), "hadolint.json")
	look := fakeTools(t, map[string]string{
		"hadolint": `case "$1" in --version) echo "Haskell Dockerfile Linter 2.12.0";; *) cat '` + out + `'; exit 1;; esac`,
	})
	hadolint := func(js string) {
		t.Helper()
		if err := os.WriteFile(out, []byte(js), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	dataDir := t.TempDir()
	store := openStoreAt(t, dataDir)
	at := time.Now().Add(-time.Hour)
	scanOnce := func(look func(string) (string, error)) Result {
		t.Helper()
		at = at.Add(time.Minute)
		o := quickOptions(&bytes.Buffer{})
		o.LookPath, o.Security, o.Now = look, true, at
		res, _, err := Run(context.Background(), openRepo(t, dir), loadConfig(t, dir), store, dataDir, o)
		if err != nil {
			t.Fatal(err)
		}
		if res.Security == nil {
			t.Fatal("no security part")
		}
		return res
	}
	newRules := func(r Result) []string {
		var rules []string
		for _, f := range r.Security.Findings {
			if f.New {
				rules = append(rules, f.Rule)
			}
		}
		return rules
	}

	hadolint(`[{"code":"DL3007","file":"Dockerfile","level":"warning","line":1,"message":"Using latest"},
		{"code":"DL3008","file":"Dockerfile","level":"warning","line":2,"message":"Pin versions"}]`)
	first := scanOnce(look)
	if s := first.Security; s.New != 0 || s.Fixed != 0 || s.Unchecked != 0 || len(newRules(first)) != 0 {
		t.Fatalf("first scan: %+v", s)
	}

	// DL3007 moves down, DL3008 is gone, DL3009 appears.
	hadolint(`[{"code":"DL3007","file":"Dockerfile","level":"warning","line":5,"message":"Using latest"},
		{"code":"DL3009","file":"Dockerfile","level":"info","line":2,"message":"Delete the apt lists"}]`)
	second := scanOnce(look)
	if s := second.Security; s.New != 1 || s.Fixed != 1 || s.Unchecked != 0 {
		t.Fatalf("second scan: new %d fixed %d unchecked %d", s.New, s.Fixed, s.Unchecked)
	}
	if got := newRules(second); !slices.Equal(got, []string{"DL3009"}) {
		t.Fatalf("new findings = %v", got)
	}
	latest, err := os.ReadFile(filepath.Join(dataDir, "scans", record.ProjectID(openRepo(t, dir).Root), "latest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(latest), `"new": 1`) || !strings.Contains(string(latest), `"fixed": 1`) {
		t.Fatalf("json lacks the counts:\n%s", latest)
	}

	// A scan without the security part in between is skipped.
	if _, _, err := Run(context.Background(), openRepo(t, dir), loadConfig(t, dir), store, dataDir,
		Options{Profile: "quick", Now: at.Add(30 * time.Second), LookPath: noTools, Env: os.Environ(), Log: &bytes.Buffer{}}); err != nil {
		t.Fatal(err)
	}
	third := scanOnce(noTools)
	if s := third.Security; s.New != 0 || s.Fixed != 0 || s.Unchecked != 2 {
		t.Fatalf("third scan: new %d fixed %d unchecked %d", s.New, s.Fixed, s.Unchecked)
	}
}

// security.accept greys a finding: listed with its status and reason, out
// of the counts and never new.
func TestRunSecurityAccept(t *testing.T) {
	i18n.Init("en")
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"go.mod": runGoMod, "a.go": goBody, "Dockerfile": "FROM alpine:latest\n"})
	look := fakeTools(t, map[string]string{
		"hadolint": `case "$1" in --version) echo 2.12.0;; *) echo '[{"code":"DL3007","file":"Dockerfile","level":"error","line":1,"message":"Using latest"}]'; exit 1;; esac`,
	})
	fp := security.Fingerprint(security.Finding{Category: security.CategoryIaC, Tool: "hadolint", Rule: "DL3007", File: "Dockerfile", Title: "Using latest"})
	cfg := loadConfig(t, dir)
	cfg.Security.Accept = []config.Accept{{Fingerprint: fp[:12], Status: "false_positive", Reason: "pinned <elsewhere>"}}
	o := quickOptions(&bytes.Buffer{})
	o.LookPath, o.Security, o.Out = look, true, t.TempDir()
	res, _, err := Run(context.Background(), openRepo(t, dir), cfg, nil, "", o)
	if err != nil {
		t.Fatal(err)
	}
	var got *security.Finding
	for i, f := range res.Security.Findings {
		if f.Rule == "DL3007" {
			got = &res.Security.Findings[i]
		}
	}
	if got == nil || got.Status != "false_positive" || got.Reason != "pinned <elsewhere>" || got.New {
		t.Fatalf("accepted finding = %+v", got)
	}
	if res.Security.Counts[security.Medium] != 0 || res.Security.ByCategory[security.CategoryIaC] != 0 {
		t.Fatalf("counts = %v %v", res.Security.Counts, res.Security.ByCategory)
	}
	h, err := os.ReadFile(filepath.Join(o.Out, "report.html"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"false positive", "pinned &lt;elsewhere&gt;", fp[:12]} {
		if !strings.Contains(string(h), want) {
			t.Errorf("html lacks %q", want)
		}
	}
}

// fakePins makes the given tools downloadable for the test.
func fakePins(t *testing.T, tools map[string]toolget.Pin) {
	t.Helper()
	old := pinFor
	pinFor = func(tool string) (toolget.Pin, toolget.Asset, bool) {
		p, ok := tools[tool]
		return p, toolget.Asset{Size: 150_000_000}, ok
	}
	t.Cleanup(func() { pinFor = old })
}

func fetchOptions(log *bytes.Buffer, fetch func(context.Context, string, io.Writer) (string, error)) Options {
	o := quickOptions(log)
	o.Security = true
	o.Fetch = fetch
	return o
}

func TestRunFetchesNeededTools(t *testing.T) {
	i18n.Init("en")
	fakePins(t, map[string]toolget.Pin{"trivy": {Tool: "trivy", Version: "0.9"}}) // gosec is not downloadable
	dir := goRepo(t)
	var log bytes.Buffer
	var fetched []string
	o := fetchOptions(&log, func(_ context.Context, tool string, w io.Writer) (string, error) {
		fetched = append(fetched, tool)
		fmt.Fprintln(w, "progress of "+tool)
		return "/fake/" + tool, nil
	})
	o.Out = t.TempDir()
	res, _, err := Run(context.Background(), openRepo(t, dir), loadConfig(t, dir), nil, "", o)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(fetched, ",") != "trivy" {
		t.Fatalf("fetched %v", fetched)
	}
	if want := i18n.T("scan.download.plan", "trivy 0.9 (150 MB)"); !strings.Contains(log.String(), want) {
		t.Fatalf("log lacks %q:\n%s", want, log.String())
	}
	if !strings.Contains(log.String(), "progress of trivy") {
		t.Fatalf("fetch output not in the log:\n%s", log.String())
	}
	for _, n := range res.Security.NotRun {
		if strings.Contains(n, "progress") {
			t.Fatalf("unexpected not-run line %q", n)
		}
	}
}

func TestRunFetchFailureIsNotRun(t *testing.T) {
	i18n.Init("en")
	fakePins(t, map[string]toolget.Pin{
		"trivy": {Tool: "trivy", Version: "0.9"},
		"gosec": {Tool: "gosec", Version: "2.0"},
	})
	dir := goRepo(t)
	var log bytes.Buffer
	o := fetchOptions(&log, func(context.Context, string, io.Writer) (string, error) {
		return "", errors.New("proxy cut the connection")
	})
	o.Out = t.TempDir()
	res, _, err := Run(context.Background(), openRepo(t, dir), loadConfig(t, dir), nil, "", o)
	if err != nil {
		t.Fatal(err)
	}
	// One line per tool and category, each carrying the fetch error: no
	// "not installed" or "not found" line besides it.
	count := map[string]int{}
	for _, n := range res.Security.NotRun {
		low := strings.ToLower(n)
		for _, tool := range []string{"trivy", "gosec"} {
			if !strings.Contains(low, tool) {
				continue
			}
			count[tool]++
			if !strings.Contains(n, "proxy cut the connection") {
				t.Errorf("%s line lacks the fetch error: %q", tool, n)
			}
			if strings.Contains(low, "not installed") || strings.Contains(low, "not found") {
				t.Errorf("%s line says missing: %q", tool, n)
			}
		}
	}
	// gosec serves one category; trivy serves dependencies and licenses here.
	if count["gosec"] != 1 || count["trivy"] != 2 {
		t.Fatalf("lines per tool = %v, want gosec 1, trivy 2: %v", count, res.Security.NotRun)
	}
	for _, cat := range []string{security.CategoryDeps, security.CategoryLicenses} {
		want := i18n.T("security.notrun.fetch", security.CategoryLabel(cat), "trivy", "proxy cut the connection")
		if !slices.Contains(res.Security.NotRun, want) {
			t.Errorf("not-run lacks %q: %v", want, res.Security.NotRun)
		}
	}
}

// A downloaded tool that no longer matches its pin is reported as such, even
// with downloads off: the data directory was changed behind hugin-ci's back.
func TestRunReportsChecksumMismatch(t *testing.T) {
	i18n.Init("en")
	fakePins(t, map[string]toolget.Pin{
		"trivy": {Tool: "trivy", Version: "0.9"},
		"gosec": {Tool: "gosec", Version: "2.0"},
	})
	savedP, savedL := pinnedTools, locateTool
	t.Cleanup(func() { pinnedTools, locateTool = savedP, savedL })
	pinnedTools = func() []string { return []string{"gosec", "hadolint", "trivy"} }
	locateTool = func(tool string) (string, toolget.State) {
		if tool == "trivy" {
			return "", toolget.Mismatch
		}
		return "", toolget.Missing
	}
	dir := goRepo(t)
	var log bytes.Buffer
	o := fetchOptions(&log, nil)
	o.Out = t.TempDir()
	res, _, err := Run(context.Background(), openRepo(t, dir), loadConfig(t, dir), nil, "", o)
	if err != nil {
		t.Fatal(err)
	}
	want := i18n.T("security.notrun.mismatch", "trivy", "0.9")
	if !slices.Contains(res.Security.NotRun, want) {
		t.Fatalf("not-run lacks %q: %v", want, res.Security.NotRun)
	}
	if !strings.Contains(log.String(), want) {
		t.Fatalf("log lacks %q:\n%s", want, log.String())
	}
	for _, n := range res.Security.NotRun {
		if strings.Contains(n, "gosec") && strings.Contains(n, "checksum") {
			t.Fatalf("gosec was not tampered with: %q", n)
		}
	}
}

func TestRunNoFetchWhenNil(t *testing.T) {
	i18n.Init("en")
	fakePins(t, map[string]toolget.Pin{"trivy": {Tool: "trivy", Version: "0.9"}})
	dir := goRepo(t)
	var log bytes.Buffer
	o := fetchOptions(&log, nil)
	o.Out = t.TempDir()
	if _, _, err := Run(context.Background(), openRepo(t, dir), loadConfig(t, dir), nil, "", o); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(log.String(), "downloading") {
		t.Fatalf("download announced without Fetch:\n%s", log.String())
	}
}
