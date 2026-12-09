package security

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/i18n"
)

// fakeBin writes shell executables named after the keys of scripts in a temp
// dir. Each one first appends its name and arguments, one invocation per
// line, to the returned log file. The LookPath finds only them.
func fakeBin(t *testing.T, scripts map[string]string) (func(string) (string, error), string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell script tools")
	}
	dir := t.TempDir()
	log := filepath.Join(dir, "args.log")
	for name, script := range scripts {
		body := "#!/bin/sh\necho \"" + name + " $*\" >> '" + log + "'\n" + script + "\n"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return func(n string) (string, error) {
		if _, ok := scripts[n]; ok {
			return filepath.Join(dir, n), nil
		}
		return "", os.ErrNotExist
	}, log
}

// invocations reads the log of fakeBin, one line per call.
func invocations(t *testing.T, log string) []string {
	t.Helper()
	b, err := os.ReadFile(log)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimRight(string(b), "\n"), "\n")
}

// catTestdata is a script line printing a testdata file.
func catTestdata(t *testing.T, rel string) string {
	t.Helper()
	p, err := filepath.Abs(filepath.Join("testdata", filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return "cat '" + p + "'"
}

func readTestdata(t *testing.T, rel string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestParseOSV(t *testing.T) {
	fs, err := parseOSV(readTestdata(t, "osv-scanner/results.json"), "/work/project")
	if err != nil {
		t.Fatal(err)
	}
	if len(fs) != 4 {
		t.Fatalf("findings = %+v", fs)
	}
	want := []Finding{
		{Category: CategoryDeps, Tool: "osv-scanner", Rule: "CVE-2021-23337", Severity: High, File: "web/package-lock.json",
			Title: "Command Injection in lodash", Package: "lodash", Version: "4.17.20", Fixed: "4.17.21", Confidence: "reported"},
		{Category: CategoryDeps, Tool: "osv-scanner", Rule: "CVE-2023-45288", Severity: Medium, File: "go.mod",
			Title: "net/http, x/net/http2: close connections when receiving too many headers", Package: "golang.org/x/net", Version: "0.17.0", Fixed: "0.23.0", Confidence: "reported"},
		{Category: CategoryDeps, Tool: "osv-scanner", Rule: "GO-2023-9999", Severity: Critical, File: "go.mod",
			Title: "Unchecked input in the legacy parser", Package: "example.com/legacy", Version: "1.0.0", Confidence: "reported"},
		{Category: CategoryDeps, Tool: "osv-scanner", Rule: "GO-2023-9998", Severity: Medium, File: "go.mod",
			Title: "Unrated issue", Package: "example.com/unrated", Version: "0.1.0", Confidence: "reported"},
	}
	for i := range want {
		if fs[i] != want[i] {
			t.Errorf("finding %d:\n got %+v\nwant %+v", i, fs[i], want[i])
		}
	}
}

func TestOSVSeverity(t *testing.T) {
	cases := []struct {
		db, score string
		want      Severity
	}{
		{"CRITICAL", "", Critical},
		{"HIGH", "2.0", High}, // the database wins over the score
		{"MODERATE", "", Medium},
		{"medium", "", Medium},
		{"LOW", "", Low},
		{"", "9.0", Critical},
		{"", "8.9", High},
		{"", "7.0", High},
		{"", "6.9", Medium},
		{"", "4.0", Medium},
		{"", "3.9", Low},
		{"", "0.1", Low},
		{"", "0.0", Medium},
		{"", "", Medium},
		{"", "n/a", Medium},
		{"weird", "", Medium},
	}
	for _, c := range cases {
		if got := osvSeverity([]string{c.db}, c.score); got != c.want {
			t.Errorf("osvSeverity(%q, %q) = %s, want %s", c.db, c.score, got, c.want)
		}
	}
	if got := osvSeverity([]string{"LOW", "CRITICAL", ""}, ""); got != Critical {
		t.Errorf("the worst database severity of a group must win, got %s", got)
	}
}

func TestParseOSVEmptyAndGarbage(t *testing.T) {
	fs, err := parseOSV([]byte(`{"results":[]}`), "/r")
	if err != nil || len(fs) != 0 {
		t.Fatalf("empty = %v %v", fs, err)
	}
	if _, err := parseOSV([]byte(`not json`), "/r"); err == nil {
		t.Fatal("garbage must fail")
	}
}

func TestParseTrivyVuln(t *testing.T) {
	fs, err := parseTrivyVuln(readTestdata(t, "trivy/vuln.json"))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range fs {
		got = append(got, strings.Join([]string{f.Rule, string(f.Severity), f.File, f.Package, f.Version, f.Fixed, f.Title}, "|"))
		if f.Category != CategoryDeps || f.Tool != "trivy" || f.Confidence != "reported" {
			t.Errorf("bad finding %+v", f)
		}
	}
	want := []string{
		"CVE-2021-23337|high|web/package-lock.json|lodash|4.17.20|4.17.21|nodejs-lodash: command injection via template",
		"GHSA-xxxx-yyyy-zzzz|medium|web/package-lock.json|left-pad|1.0.0||GHSA-xxxx-yyyy-zzzz",
		"CVE-2023-45288|medium|go.mod|golang.org/x/net|v0.17.0|0.23.0|golang: net/http, x/net/http2: unlimited number of CONTINUATION frames causes DoS",
		"CVE-2024-0001|critical|go.mod|example.com/critical|v1.2.3|1.2.4, 1.3.1|CVE-2024-0001",
		"CVE-2024-0002|low|go.mod|example.com/minor|v0.0.1||CVE-2024-0002",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if _, err := parseTrivyVuln([]byte(`[`)); err == nil {
		t.Fatal("garbage must fail")
	}
}

func TestTrivySeverity(t *testing.T) {
	for in, want := range map[string]Severity{"CRITICAL": Critical, "HIGH": High, "MEDIUM": Medium, "LOW": Low, "UNKNOWN": Medium, "": Medium} {
		if got := trivySeverity(in); got != want {
			t.Errorf("trivySeverity(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestTrivyVersionParse(t *testing.T) {
	v, db := parseTrivyVersion(readTestdata(t, "trivy/version.json"))
	if v != "0.58.1" || db != "2026-12-08" {
		t.Fatalf("version = %q, db = %q", v, db)
	}
	v, db = parseTrivyVersion(readTestdata(t, "trivy/version-nodb.json"))
	if v != "0.77.0" || db != "" {
		t.Fatalf("no db: version = %q, db = %q", v, db)
	}
	if v, db = parseTrivyVersion([]byte("Version: 0.1")); v != "" || db != "" {
		t.Fatalf("garbage: %q %q", v, db)
	}
}

func TestOSVVersionParse(t *testing.T) {
	if got := parseOSVVersion([]byte("osv-scanner version: 2.2.4\ncommit: n/a\nbuilt at: n/a\n")); got != "2.2.4" {
		t.Fatalf("version = %q", got)
	}
	if got := parseOSVVersion([]byte("garbage")); got != "" {
		t.Fatalf("garbage version = %q", got)
	}
}

const osvVersionScript = `case "$1" in --version) echo 'osv-scanner version: 2.2.4'; exit 0;; esac`

func depsRun(t *testing.T, look func(string) (string, error), offline bool) (Output, string) {
	t.Helper()
	i18n.Init("en")
	root := t.TempDir()
	return runDeps(context.Background(), gitx.Repo{Root: root}, Options{LookPath: look, Offline: offline, root: root}), root
}

func TestDepsOSVArgv(t *testing.T) {
	for _, c := range []struct {
		offline bool
		want    string
	}{
		{false, "osv-scanner scan source -r --format json --offline-vulnerabilities --download-offline-databases --no-resolve ."},
		{true, "osv-scanner scan source -r --format json --offline ."},
	} {
		look, log := fakeBin(t, map[string]string{
			"osv-scanner": osvVersionScript + "\n" + catTestdata(t, "osv-scanner/results.json") + "\nexit 1",
			"trivy":       "exit 3",
		})
		out, _ := depsRun(t, look, c.offline)
		calls := invocations(t, log)
		if len(calls) == 0 || calls[0] != c.want {
			t.Fatalf("offline=%v: calls = %q, want first %q", c.offline, calls, c.want)
		}
		for _, call := range calls {
			if strings.HasPrefix(call, "trivy") {
				t.Errorf("trivy must not run when osv-scanner is present: %q", calls)
			}
		}
		if len(out.NotRun) != 0 {
			t.Fatalf("exit 1 with JSON is findings, not a failure: %q", out.NotRun)
		}
		if len(out.Findings) != 4 {
			t.Fatalf("findings = %d", len(out.Findings))
		}
		if len(out.Tools) != 1 || out.Tools[0] != (ToolRun{Name: "osv-scanner", Version: "2.2.4", Category: CategoryDeps, Ran: true}) {
			t.Fatalf("tools = %+v", out.Tools)
		}
	}
}

func TestDepsTrivyWhenNoOSV(t *testing.T) {
	for _, c := range []struct {
		offline bool
		want    string
	}{
		{false, "trivy fs --scanners vuln --format json --quiet --offline-scan ."},
		{true, "trivy fs --scanners vuln --format json --quiet --offline-scan --skip-db-update --skip-java-db-update ."},
	} {
		look, log := fakeBin(t, map[string]string{
			"trivy": `case "$1" in --version) ` + catTestdata(t, "trivy/version.json") + `; exit 0;; esac` + "\n" + catTestdata(t, "trivy/vuln.json"),
		})
		out, _ := depsRun(t, look, c.offline)
		calls := invocations(t, log)
		if len(calls) != 2 || calls[0] != c.want || calls[1] != "trivy --version --format json" {
			t.Fatalf("offline=%v: calls = %q, want %q then the version", c.offline, calls, c.want)
		}
		if len(out.NotRun) != 0 || len(out.Findings) != 5 {
			t.Fatalf("not run %q, findings %d", out.NotRun, len(out.Findings))
		}
		if len(out.Tools) != 1 || out.Tools[0] != (ToolRun{Name: "trivy", Version: "0.58.1", Category: CategoryDeps, Ran: true, DBDate: "2026-12-08"}) {
			t.Fatalf("tools = %+v", out.Tools)
		}
	}
}

func TestDepsNoToolNotRun(t *testing.T) {
	look, _ := fakeBin(t, map[string]string{})
	out, _ := depsRun(t, look, false)
	if len(out.Findings) != 0 || len(out.NotRun) != 1 {
		t.Fatalf("out = %+v", out)
	}
	if !strings.Contains(out.NotRun[0], "osv-scanner") || !strings.Contains(out.NotRun[0], "Trivy") {
		t.Fatalf("not-run line must name the tools to install: %q", out.NotRun[0])
	}
}

func TestDepsGarbageNotRun(t *testing.T) {
	look, _ := fakeBin(t, map[string]string{
		"osv-scanner": osvVersionScript + "\necho 'Scanning dir .'; echo 'database missing' >&2; exit 127",
	})
	out, _ := depsRun(t, look, true)
	if len(out.NotRun) != 1 || !strings.Contains(out.NotRun[0], "osv-scanner") || !strings.Contains(out.NotRun[0], "database missing") {
		t.Fatalf("not run = %q", out.NotRun)
	}
	if len(out.Findings) != 0 || len(out.Tools) != 1 || out.Tools[0].Ran {
		t.Fatalf("out = %+v", out)
	}
}

func TestDepsRegistered(t *testing.T) {
	for _, r := range runners {
		if r.Category == CategoryDeps {
			return
		}
	}
	t.Fatal("no runner for deps")
}
