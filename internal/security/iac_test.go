package security

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/testutil"
)

func TestParseHadolint(t *testing.T) {
	fs, err := parseHadolint(readTestdata(t, "hadolint/results.json"), "/work/project")
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Join([]string{
		"hadolint|DL3007|low|Dockerfile|1|Using latest is prone to errors if the image will ever update. Pin the version explicitly to a release tag",
		"hadolint|DL3015|info|Dockerfile|2|Avoid additional packages by specifying `--no-install-recommends`",
		"hadolint|DL3008|low|Dockerfile|2|Pin versions in apt get install. Instead of `apt-get install <package>` use `apt-get install <package>=<version>`",
		"hadolint|DL3009|info|Dockerfile|2|Delete the apt lists (/var/lib/apt/lists) after installing something",
		"hadolint|DL3003|low|Dockerfile|3|Use WORKDIR to switch to a directory",
	}, "\n")
	got := shorts(fs)
	if len(fs) != 6 || !strings.HasPrefix(got, want) {
		t.Fatalf("got\n%s\nwant first\n%s", got, want)
	}
	for _, f := range fs {
		if f.Category != CategoryIaC || f.Confidence != "reported" {
			t.Errorf("bad finding %+v", f)
		}
	}
	if fs, err := parseHadolint([]byte(`[]`), "/r"); err != nil || len(fs) != 0 {
		t.Fatalf("empty = %v %v", fs, err)
	}
	if _, err := parseHadolint([]byte(`Dockerfile:1 DL3007`), "/r"); err == nil {
		t.Fatal("garbage must fail")
	}
}

func TestHadolintSeverity(t *testing.T) {
	for in, want := range map[string]Severity{"error": Medium, "warning": Low, "info": Info, "style": Info, "ignore": Info, "": Info} {
		if got := hadolintSeverity(in); got != want {
			t.Errorf("hadolintSeverity(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestParseTrivyConfig(t *testing.T) {
	fs, err := parseTrivyConfig(readTestdata(t, "trivy/config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(fs) != 23 {
		t.Fatalf("findings = %d:\n%s", len(fs), shorts(fs))
	}
	want := strings.Join([]string{
		"trivy|DS-0001|medium|Dockerfile|1|':latest' tag used",
		"trivy|DS-0002|high|Dockerfile|0|Image user should not be 'root'",
	}, "\n")
	if got := shorts(fs[:2]); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	var priv bool
	for _, f := range fs {
		if f.Category != CategoryIaC || f.Tool != "trivy" || f.Confidence != "reported" {
			t.Errorf("bad finding %+v", f)
		}
		if short(f) == "trivy|KSV-0017|high|deploy/pod.yaml|7|Privileged" {
			priv = true
		}
	}
	if !priv {
		t.Errorf("Kubernetes finding missing:\n%s", shorts(fs))
	}
	// Passed checks (with --include-non-failures) are not findings.
	fs, err = parseTrivyConfig([]byte(`{"Results":[{"Target":"main.tf","Misconfigurations":[
		{"ID":"AVD-1","Title":"ok","Severity":"HIGH","Status":"PASS"},
		{"ID":"AVD-2","Message":"bad bucket","Severity":"CRITICAL","Status":"FAIL","CauseMetadata":{"StartLine":4}}]}]}`))
	if err != nil || shorts(fs) != "trivy|AVD-2|critical|main.tf|4|bad bucket" {
		t.Fatalf("got %s, %v", shorts(fs), err)
	}
	if _, err := parseTrivyConfig([]byte(`{`)); err == nil {
		t.Fatal("garbage must fail")
	}
}

func TestParseZizmor(t *testing.T) {
	fs, err := parseZizmor(readTestdata(t, "zizmor/results.json"), "/work/project")
	if err != nil {
		t.Fatal(err)
	}
	// zizmor's rows count from 0; the workflow's lines from 1.
	want := strings.Join([]string{
		"zizmor|artipacked|medium|.github/workflows/ci.yml|7|credential persistence through GitHub Actions artifacts",
		"zizmor|excessive-permissions|medium|.github/workflows/ci.yml|4|overly broad permissions",
		"zizmor|dangerous-triggers|high|.github/workflows/ci.yml|2|use of fundamentally insecure workflow trigger",
		"zizmor|template-injection|high|.github/workflows/ci.yml|10|code injection via template expansion",
		"zizmor|unpinned-uses|high|.github/workflows/ci.yml|7|unpinned action reference",
	}, "\n")
	if got := shorts(fs); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	for _, f := range fs {
		if f.Category != CategoryWorkflows || f.Confidence != "reported" {
			t.Errorf("bad finding %+v", f)
		}
	}
	// Ignored findings are left out; without a primary location the first
	// one is used.
	fs, err = parseZizmor([]byte(`[
		{"ident":"a","desc":"ignored","determinations":{"severity":"High"},"ignored":true,"locations":[]},
		{"ident":"b","desc":"no primary","determinations":{"severity":"Informational"},"locations":[
			{"symbolic":{"key":{"Local":{"verbatim_path":"./.github/workflows/x.yml"}},"kind":"Related"},
			 "concrete":{"location":{"start_point":{"row":0,"column":0}}}}]}]`), "/r")
	if err != nil || shorts(fs) != "zizmor|b|info|.github/workflows/x.yml|1|no primary" {
		t.Fatalf("got %s, %v", shorts(fs), err)
	}
	if _, err := parseZizmor([]byte(`INFO zizmor`), "/r"); err == nil {
		t.Fatal("garbage must fail")
	}
}

func TestZizmorSeverity(t *testing.T) {
	for in, want := range map[string]Severity{"High": High, "Medium": Medium, "Low": Low, "Informational": Info, "Unknown": Info, "": Info} {
		if got := zizmorSeverity(in); got != want {
			t.Errorf("zizmorSeverity(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestDockerfileAndIaCDetection(t *testing.T) {
	for p, want := range map[string]bool{
		"Dockerfile": true, "build/Dockerfile": true, "Dockerfile.dev": true, "web/app.Dockerfile": true,
		"dockerfile": false, "Dockerfile-old": false, "docs/Dockerfile.md.txt": true, "MyDockerfile": false,
	} {
		if got := IsDockerfile(p); got != want {
			t.Errorf("IsDockerfile(%q) = %v", p, got)
		}
	}
	root := t.TempDir()
	write := func(rel, body string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("k8s/deploy.yaml", "apiVersion: apps/v1\nkind: Deployment\n")
	write("conf/app.yml", "name: app\nkind: worker\n")
	for _, c := range []struct {
		files []string
		want  bool
	}{
		{[]string{"README.md", "main.go"}, false},
		{[]string{"conf/app.yml"}, false}, // kind: but no apiVersion:
		{[]string{"k8s/deploy.yaml"}, true},
		{[]string{"infra/main.tf"}, true},
		{[]string{"charts/web/Chart.yaml"}, true},
		{[]string{"Dockerfile"}, true},
		{[]string{"missing.yaml"}, false},
	} {
		if got := HasIaC(root, c.files); got != c.want {
			t.Errorf("HasIaC(%q) = %v, want %v", c.files, got, c.want)
		}
	}
}

// iacTools are fake hadolint, trivy and zizmor printing their testdata.
func iacTools(t *testing.T, names ...string) map[string]string {
	t.Helper()
	all := map[string]string{
		"hadolint": `case "$1" in --version) echo 'Haskell Dockerfile Linter 2.15.1'; exit 0;; esac` + "\n" + catTestdata(t, "hadolint/results.json") + "\nexit 1",
		"trivy":    `case "$1" in --version) ` + catTestdata(t, "trivy/version-nodb.json") + `; exit 0;; esac` + "\n" + catTestdata(t, "trivy/config.json"),
		"zizmor":   `case "$1" in --version) echo 'zizmor 1.33.1'; exit 0;; esac` + "\necho ' INFO zizmor: v1.33.1' >&2\n" + catTestdata(t, "zizmor/results.json") + "\nexit 14",
	}
	out := map[string]string{}
	for _, n := range names {
		out[n] = all[n]
	}
	return out
}

func iacRun(t *testing.T, dir string, look func(string) (string, error), offline bool) Output {
	t.Helper()
	i18n.Init("en")
	repo := gitx.Repo{Root: dir}
	o := Options{LookPath: look, Offline: offline, root: dir}
	out := runIaC(context.Background(), repo, o)
	w := runWorkflows(context.Background(), repo, o)
	out.Findings = append(out.Findings, w.Findings...)
	out.Tools = append(out.Tools, w.Tools...)
	out.NotRun = append(out.NotRun, w.NotRun...)
	return out
}

func iacRepo(t *testing.T) string {
	t.Helper()
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{
		"Dockerfile":               "FROM alpine\n",
		"web/app.Dockerfile":       "FROM alpine\n",
		"Dockerfile.dev":           "FROM alpine\n",
		".github/workflows/ci.yml": "on: push\n",
		"main.go":                  "package main\n",
	})
	return dir
}

func TestIaCArgv(t *testing.T) {
	for _, c := range []struct {
		offline bool
		trivy   string
	}{
		{false, "trivy config --format json --quiet ."},
		{true, "trivy config --format json --quiet --skip-check-update ."},
	} {
		dir := iacRepo(t)
		look, log := fakeBin(t, iacTools(t, "hadolint", "trivy", "zizmor"))
		out := iacRun(t, dir, look, c.offline)
		want := []string{
			"hadolint -f json Dockerfile Dockerfile.dev web/app.Dockerfile",
			"hadolint --version",
			c.trivy,
			"trivy --version --format json",
			"zizmor --offline --format json .",
			"zizmor --version",
		}
		if got := invocations(t, log); strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Fatalf("offline=%v: calls\n%s\nwant\n%s", c.offline, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		if len(out.NotRun) != 0 {
			t.Fatalf("non-zero exit with JSON is findings, not a failure: %q", out.NotRun)
		}
		if len(out.Findings) != 6+23+5 {
			t.Fatalf("findings = %d", len(out.Findings))
		}
		wantTools := []ToolRun{
			{Name: "hadolint", Version: "2.15.1", Category: CategoryIaC, Ran: true},
			{Name: "trivy", Version: "0.77.0", Category: CategoryIaC, Ran: true},
			{Name: "zizmor", Version: "1.33.1", Category: CategoryWorkflows, Ran: true},
		}
		if len(out.Tools) != len(wantTools) {
			t.Fatalf("tools = %+v", out.Tools)
		}
		for i := range wantTools {
			if out.Tools[i] != wantTools[i] {
				t.Errorf("tool %d = %+v, want %+v", i, out.Tools[i], wantTools[i])
			}
		}
	}
}

func TestIaCNotApplicable(t *testing.T) {
	dir := testutil.NewRepo(t)
	// An untracked Dockerfile does not count; no workflows folder.
	testutil.Commit(t, dir, map[string]string{"main.go": "package main\n", "conf.yml": "a: 1\n"})
	if err := os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte("FROM alpine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	look, log := fakeBin(t, iacTools(t, "hadolint", "trivy", "zizmor"))
	out := iacRun(t, dir, look, false)
	if calls := invocations(t, log); len(calls) != 0 {
		t.Fatalf("nothing applies, calls = %q", calls)
	}
	if len(out.Findings)+len(out.Tools)+len(out.NotRun) != 0 {
		t.Fatalf("out = %+v", out)
	}
	// Without the tools either: nothing to say.
	look, _ = fakeBin(t, map[string]string{})
	if out := iacRun(t, dir, look, false); len(out.NotRun) != 0 {
		t.Fatalf("not run = %q", out.NotRun)
	}
}

func TestIaCTrivyOnlyForKubernetes(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"k8s/pod.yaml": "apiVersion: v1\nkind: Pod\n"})
	look, log := fakeBin(t, iacTools(t, "hadolint", "trivy"))
	out := iacRun(t, dir, look, false)
	calls := invocations(t, log)
	if len(calls) != 2 || calls[0] != "trivy config --format json --quiet ." {
		t.Fatalf("calls = %q", calls)
	}
	if len(out.Tools) != 1 || out.Tools[0].Name != "trivy" || !out.Tools[0].Ran {
		t.Fatalf("tools = %+v", out.Tools)
	}
}

func TestIaCMissingTools(t *testing.T) {
	saved := installLookPath
	t.Cleanup(func() { installLookPath = saved })
	installLookPath = func(string) (string, error) { return "", exec.ErrNotFound } // no brew: the site is the hint
	dir := iacRepo(t)
	look, _ := fakeBin(t, map[string]string{})
	out := iacRun(t, dir, look, false)
	if len(out.NotRun) != 3 {
		t.Fatalf("not run = %q", out.NotRun)
	}
	for i, c := range []struct{ tool, site string }{
		{"hadolint", "https://github.com/hadolint/hadolint"},
		{"trivy", "https://trivy.dev"},
		{"zizmor", "https://docs.zizmor.sh"},
	} {
		if !strings.Contains(out.NotRun[i], c.tool) || !strings.Contains(out.NotRun[i], c.site) {
			t.Errorf("line %d = %q, want %s and %s", i, out.NotRun[i], c.tool, c.site)
		}
	}
	if len(out.Findings) != 0 || len(out.Tools) != 0 {
		t.Fatalf("out = %+v", out)
	}
}

// A tool whose download failed is reported once, with the download error
// instead of how to install it.
func TestIaCFetchFailed(t *testing.T) {
	i18n.Init("en")
	dir := iacRepo(t)
	look, _ := fakeBin(t, map[string]string{})
	repo := gitx.Repo{Root: dir}
	cut := errors.New("proxy cut the connection")
	o := Options{LookPath: look, root: dir, FetchErrors: map[string]error{"hadolint": cut, "zizmor": cut}}
	out := runIaC(context.Background(), repo, o)
	w := runWorkflows(context.Background(), repo, o)
	got := append(out.NotRun, w.NotRun...)
	want := []string{
		i18n.T("security.notrun.fetch", CategoryLabel(CategoryIaC), "hadolint", cut),
		missingTool(Options{}, CategoryIaC, "trivy"),
		i18n.T("security.notrun.fetch", CategoryLabel(CategoryWorkflows), "zizmor", cut),
	}
	if !slices.Equal(got, want) {
		t.Fatalf("not run = %q\nwant %q", got, want)
	}
}

func TestIaCGarbage(t *testing.T) {
	dir := iacRepo(t)
	look, _ := fakeBin(t, map[string]string{
		"hadolint": "echo 'hadolint: parse error' >&2; exit 1",
		"zizmor":   iacTools(t, "zizmor")["zizmor"],
	})
	out := iacRun(t, dir, look, false)
	// hadolint failed, trivy is missing, zizmor still ran.
	if len(out.NotRun) != 2 || !strings.Contains(out.NotRun[0], "parse error") || !strings.Contains(out.NotRun[1], "trivy") {
		t.Fatalf("not run = %q", out.NotRun)
	}
	if len(out.Findings) != 5 || out.Findings[0].Tool != "zizmor" {
		t.Fatalf("findings:\n%s", shorts(out.Findings))
	}
	if len(out.Tools) != 2 || out.Tools[0].Ran || !out.Tools[1].Ran {
		t.Fatalf("tools = %+v", out.Tools)
	}
}

func TestIaCRegistered(t *testing.T) {
	var iac, wf bool
	for _, r := range runners {
		iac = iac || r.Category == CategoryIaC
		wf = wf || r.Category == CategoryWorkflows
	}
	if !iac || !wf {
		t.Fatal("no runner for IaC or workflows")
	}
}

func TestLastField(t *testing.T) {
	for in, want := range map[string]string{
		"Haskell Dockerfile Linter 2.15.1\n": "2.15.1",
		"zizmor 1.33.1":                      "1.33.1",
		"hadolint v2.12.0":                   "2.12.0",
		"":                                   "",
		"garbage":                            "",
	} {
		if got := lastField([]byte(in)); got != want {
			t.Errorf("lastField(%q) = %q, want %q", in, got, want)
		}
	}
}
