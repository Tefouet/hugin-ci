package security

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/testutil"
)

func TestParseTrivyLicenses(t *testing.T) {
	hits, err := parseTrivyLicenses(readTestdata(t, "trivy/license.json"))
	if err != nil {
		t.Fatal(err)
	}
	want := []licenseHit{
		{License: License{Package: "ghostscript-js", Version: "1.0.0", Name: "AGPL-3.0-only"}, File: "package-lock.json", Line: 9},
		{License: License{Package: "left-pad", Version: "1.3.0", Name: "WTFPL"}, File: "package-lock.json", Line: 8},
	}
	if len(hits) != len(want) {
		t.Fatalf("hits = %+v", hits)
	}
	for i := range want {
		if hits[i] != want[i] {
			t.Errorf("hit %d = %+v, want %+v", i, hits[i], want[i])
		}
	}

	// A license file without a package is listed under its path; duplicates
	// are dropped; an empty report lists nothing.
	hits, err = parseTrivyLicenses([]byte(`{"Results":[{"Target":"LICENSE","Class":"license-file","Licenses":[
		{"FilePath":"LICENSE","Name":"MIT"},{"FilePath":"LICENSE","Name":"MIT"},{"FilePath":"LICENSE","Name":""}]}]}`))
	if err != nil || len(hits) != 1 || hits[0] != (licenseHit{License: License{Package: "LICENSE", Name: "MIT"}, File: "LICENSE"}) {
		t.Fatalf("license file: %+v %v", hits, err)
	}
	if hits, err := parseTrivyLicenses([]byte(`{"SchemaVersion":2}`)); err != nil || len(hits) != 0 {
		t.Fatalf("empty: %+v %v", hits, err)
	}
	if _, err := parseTrivyLicenses([]byte(`nope`)); err == nil {
		t.Fatal("garbage must fail")
	}
}

func TestDenyLicenses(t *testing.T) {
	i18n.Init("en")
	hits, err := parseTrivyLicenses(readTestdata(t, "trivy/license.json"))
	if err != nil {
		t.Fatal(err)
	}
	// Exact SPDX id, case ignored: AGPL-3.0 does not deny AGPL-3.0-only.
	for _, c := range []struct {
		deny   []string
		denied []bool
	}{
		{nil, []bool{false, false}},
		{[]string{"agpl-3.0-only"}, []bool{true, false}},
		{[]string{"AGPL-3.0", "WTF", " "}, []bool{false, false}},
		{[]string{" WTFPL ", "AGPL-3.0-ONLY"}, []bool{true, true}},
	} {
		lics, fs := denyLicenses(hits, c.deny)
		if len(lics) != 2 {
			t.Fatalf("licenses = %+v", lics)
		}
		var n int
		for i, l := range lics {
			if l.Denied != c.denied[i] {
				t.Errorf("deny %q: %s denied = %v", c.deny, l.Name, l.Denied)
			}
			if l.Denied {
				n++
			}
		}
		if len(fs) != n {
			t.Fatalf("deny %q: findings = %+v", c.deny, fs)
		}
	}
	_, fs := denyLicenses(hits, []string{"agpl-3.0-only"})
	want := Finding{
		Category: CategoryLicenses, Tool: "trivy", Rule: "AGPL-3.0-only", Severity: Medium, File: "package-lock.json", Line: 9,
		Title: "License AGPL-3.0-only is denied by security.licenses.deny", Package: "ghostscript-js", Version: "1.0.0", Confidence: "reported",
	}
	if fs[0] != want {
		t.Fatalf("finding\n got %+v\nwant %+v", fs[0], want)
	}
}

// fakeTrivyLicense prints the license testdata, writes a small SBOM where
// --output says, and gives its version.
func fakeTrivyLicense(t *testing.T) string {
	t.Helper()
	return `case "$1" in --version) ` + catTestdata(t, "trivy/version-nodb.json") + `; exit 0;; esac
case "$*" in
*cyclonedx*) echo '{"bomFormat":"CycloneDX"}' > "$5" || exit 1;;
*) ` + catTestdata(t, "trivy/license.json") + `;;
esac`
}

func licensesRun(t *testing.T, root string, look func(string) (string, error), o Options) Output {
	t.Helper()
	i18n.Init("en")
	o.LookPath, o.root = look, root
	return runLicenses(context.Background(), gitx.Repo{Root: root}, o)
}

func TestLicensesArgvAndSBOM(t *testing.T) {
	for _, offline := range []bool{false, true} {
		root := t.TempDir()
		reports := filepath.Join(t.TempDir(), "scans", "p")
		look, log := fakeBin(t, map[string]string{"trivy": fakeTrivyLicense(t)})
		out := licensesRun(t, root, look, Options{Offline: offline, ReportDir: reports, DenyLicenses: []string{"WTFPL"}})
		sbom := filepath.Join(reports, "sbom.cdx.json")
		skip := "--offline-scan "
		if offline {
			skip = "--offline-scan --skip-db-update --skip-java-db-update "
		}
		want := []string{
			"trivy fs --scanners license --format json --quiet " + skip + ".",
			"trivy --version --format json",
			"trivy fs --format cyclonedx --output " + sbom + " " + skip + ".",
		}
		if got := invocations(t, log); strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Fatalf("offline=%v: calls\n%s\nwant\n%s", offline, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		if len(out.NotRun) != 0 {
			t.Fatalf("not run = %q", out.NotRun)
		}
		if out.SBOM != sbom {
			t.Fatalf("SBOM = %q, want %q", out.SBOM, sbom)
		}
		st, err := os.Stat(sbom)
		if err != nil {
			t.Fatal(err)
		}
		if runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
			t.Errorf("SBOM mode = %v", st.Mode().Perm())
		}
		if len(out.Licenses) != 2 || out.Licenses[1].Name != "WTFPL" || !out.Licenses[1].Denied || out.Licenses[0].Denied {
			t.Fatalf("licenses = %+v", out.Licenses)
		}
		if len(out.Findings) != 1 || out.Findings[0].Rule != "WTFPL" || out.Findings[0].Severity != Medium {
			t.Fatalf("findings = %+v", out.Findings)
		}
		if len(out.Tools) != 1 || out.Tools[0] != (ToolRun{Name: "trivy", Version: "0.77.0", Category: CategoryLicenses, Ran: true}) {
			t.Fatalf("tools = %+v", out.Tools)
		}
		if entries, _ := os.ReadDir(root); len(entries) != 0 {
			t.Fatalf("the repository was written to: %v", entries)
		}
	}
}

func TestSBOMRelativeReportDir(t *testing.T) {
	root := t.TempDir()
	t.Chdir(t.TempDir())
	look, _ := fakeBin(t, map[string]string{"trivy": fakeTrivyLicense(t)})
	out := licensesRun(t, root, look, Options{ReportDir: "out"})
	// Trivy runs in the repository root: a relative --output would land there.
	abs, err := filepath.Abs(filepath.Join("out", "sbom.cdx.json"))
	if err != nil {
		t.Fatal(err)
	}
	if out.SBOM != abs || !filepath.IsAbs(out.SBOM) {
		t.Fatalf("SBOM = %q, want %q", out.SBOM, abs)
	}
	if _, err := os.Stat(abs); err != nil {
		t.Fatal(err)
	}
}

func TestSBOMNeverInsideTheRepository(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "reports"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "reports"), filepath.Join(outside, "link")); err != nil && runtime.GOOS != "windows" {
		t.Fatal(err)
	}
	for _, dir := range []string{root, filepath.Join(root, "reports", "x"), filepath.Join(outside, "link")} {
		look, log := fakeBin(t, map[string]string{"trivy": fakeTrivyLicense(t)})
		out := licensesRun(t, root, look, Options{ReportDir: dir})
		for _, call := range invocations(t, log) {
			if strings.Contains(call, "cyclonedx") {
				t.Errorf("%s: SBOM written: %q", dir, call)
			}
		}
		if out.SBOM != "" || len(out.NotRun) != 1 || !strings.Contains(out.NotRun[0], "inside the repository") {
			t.Fatalf("%s: SBOM %q, not run %q", dir, out.SBOM, out.NotRun)
		}
		if len(out.Licenses) != 2 {
			t.Fatalf("the licenses are still listed: %+v", out.Licenses)
		}
	}
	var files []string
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files = append(files, p)
		}
		return nil
	})
	if len(files) != 0 {
		t.Fatalf("files written in the repository: %q", files)
	}
}

func TestLicensesNoReportDir(t *testing.T) {
	look, log := fakeBin(t, map[string]string{"trivy": fakeTrivyLicense(t)})
	out := licensesRun(t, t.TempDir(), look, Options{})
	for _, call := range invocations(t, log) {
		if strings.Contains(call, "cyclonedx") {
			t.Fatalf("no report folder, no SBOM: %q", call)
		}
	}
	if out.SBOM != "" || len(out.NotRun) != 0 || len(out.Licenses) != 2 {
		t.Fatalf("out = %+v", out)
	}
}

func TestLicensesWithoutTrivy(t *testing.T) {
	look, _ := fakeBin(t, map[string]string{})
	out := licensesRun(t, t.TempDir(), look, Options{ReportDir: t.TempDir()})
	if len(out.NotRun) != 1 || !strings.Contains(out.NotRun[0], "Trivy") || !strings.Contains(out.NotRun[0], "SBOM") {
		t.Fatalf("not run = %q", out.NotRun)
	}
	if out.SBOM != "" || len(out.Licenses)+len(out.Findings)+len(out.Tools) != 0 {
		t.Fatalf("out = %+v", out)
	}
}

func TestLicensesGarbage(t *testing.T) {
	// The license scan prints garbage, the SBOM is still written; then the
	// SBOM fails too.
	reports := t.TempDir()
	look, _ := fakeBin(t, map[string]string{"trivy": `case "$*" in *cyclonedx*) echo '{}' > "$5";; *) echo 'FATAL db' >&2; exit 1;; esac`})
	out := licensesRun(t, t.TempDir(), look, Options{ReportDir: reports})
	if len(out.NotRun) != 1 || !strings.Contains(out.NotRun[0], "FATAL db") {
		t.Fatalf("not run = %q", out.NotRun)
	}
	if out.SBOM == "" || len(out.Tools) != 1 || out.Tools[0].Ran {
		t.Fatalf("out = %+v", out)
	}
	look, _ = fakeBin(t, map[string]string{"trivy": `echo 'no space' >&2; exit 1`})
	out = licensesRun(t, t.TempDir(), look, Options{ReportDir: t.TempDir()})
	if len(out.NotRun) != 2 || !strings.Contains(out.NotRun[1], "SBOM not written") || out.SBOM != "" {
		t.Fatalf("out = %+v", out)
	}
}

// Through Run: the licenses, the denied finding and the SBOM reach the
// result, and the JSON keeps them.
func TestRunLicensesAndSBOM(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"package-lock.json": "{}\n"})
	look, _ := fakeBin(t, map[string]string{"trivy": fakeTrivyLicense(t)})
	reports := t.TempDir()
	i18n.Init("en")
	res := Run(context.Background(), gitx.Repo{Root: dir}, Options{LookPath: look, ReportDir: reports, DenyLicenses: []string{"AGPL-3.0-only"}})
	if res.SBOM != filepath.Join(reports, "sbom.cdx.json") {
		t.Fatalf("SBOM = %q", res.SBOM)
	}
	if len(res.Licenses) != 2 || res.ByCategory[CategoryLicenses] != 1 {
		t.Fatalf("licenses %+v, by category %v", res.Licenses, res.ByCategory)
	}
	b, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"denied":true`) || !strings.Contains(string(b), "sbom.cdx.json") {
		t.Fatalf("json = %s", b)
	}
	if out := testutil.Git(t, dir, "status", "--porcelain"); strings.TrimSpace(out) != "" {
		t.Fatalf("the repository changed:\n%s", out)
	}
}

func TestLicensesRegistered(t *testing.T) {
	for _, r := range runners {
		if r.Category == CategoryLicenses {
			return
		}
	}
	t.Fatal("no runner for licenses")
}
