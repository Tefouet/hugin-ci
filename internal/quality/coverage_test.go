package quality

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/internal/checks"
	"github.com/Tefouet/hugin-ci/internal/i18n"
)

func fixture(t *testing.T, name string) *os.File {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", "coverage", name))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

func TestParseGoProfile(t *testing.T) {
	hits, err := ParseGoProfile(fixture(t, "go.cover"), "github.com/acme/proj")
	if err != nil {
		t.Fatal(err)
	}
	a := hits["internal/a/a.go"]
	if v, ok := a[3]; !ok || !v {
		t.Errorf("line 3 = %v,%v want true", v, ok)
	}
	if v, ok := a[7]; !ok || v {
		t.Errorf("line 7 = %v,%v want false (instrumented)", v, ok)
	}
	if len(hits) != 1 {
		t.Errorf("foreign module files must be dropped: %v", hits)
	}
}

func TestParseGoProfileOverlapCovered(t *testing.T) {
	in := "mode: count\nm/a.go:1.1,3.2 1 0\nm/a.go:2.1,2.9 1 4\n"
	hits, err := ParseGoProfile(strings.NewReader(in), "m")
	if err != nil {
		t.Fatal(err)
	}
	if hits["a.go"][1] || !hits["a.go"][2] || hits["a.go"][3] {
		t.Errorf("got %v", hits["a.go"])
	}
}

func TestParseGoProfileMalformed(t *testing.T) {
	if _, err := ParseGoProfile(strings.NewReader("mode: set\nm/a.go:bad 1 1\n"), "m"); err == nil {
		t.Error("expected error")
	}
}

func TestParseLCOVAbsolutePath(t *testing.T) {
	hits, err := ParseLCOV(fixture(t, "lcov.info"), "/abs/root")
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := hits["src/x.ts"][1]; !ok || !v {
		t.Errorf("src/x.ts:1 = %v,%v", v, ok)
	}
	if v, ok := hits["src/x.ts"][2]; !ok || v {
		t.Errorf("src/x.ts:2 = %v,%v", v, ok)
	}
	if !hits["src/y.ts"][5] {
		t.Errorf("relative SF not kept: %v", hits)
	}
	if _, ok := hits["/elsewhere/z.ts"]; ok || len(hits) != 2 {
		t.Errorf("outside-root path must be dropped: %v", hits)
	}
}

func TestParseCobertura(t *testing.T) {
	hits, err := ParseCobertura(fixture(t, "cobertura.xml"), "/abs/root")
	if err != nil {
		t.Fatal(err)
	}
	if !hits["pkg/m.py"][1] {
		t.Errorf("got %v", hits)
	}
	if v, ok := hits["pkg/m.py"][2]; !ok || v {
		t.Errorf("line 2 = %v,%v", v, ok)
	}
}

func TestParseCoberturaInvalid(t *testing.T) {
	if _, err := ParseCobertura(strings.NewReader("<coverage"), "/r"); err == nil {
		t.Error("expected error")
	}
}

func TestChangedCoverage(t *testing.T) {
	res := ChangedCoverage(
		map[string][]int{"a.go": {1, 2, 3}},
		LineHits{"a.go": {1: true, 2: false}},
	)
	want := CoverageResult{Covered: 1, Total: 2, Percent: 50, Uncovered: []Loc{{File: "a.go", Line: 2}}}
	if !reflect.DeepEqual(res, want) {
		t.Errorf("got %+v want %+v", res, want)
	}
}

func TestChangedCoverageNothingInstrumented(t *testing.T) {
	res := ChangedCoverage(map[string][]int{"a.go": {1}}, LineHits{})
	if res.Total != 0 || res.Percent != 100 {
		t.Errorf("got %+v", res)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadCoverageStaleReport(t *testing.T) {
	i18n.Init("en")
	root, art := t.TempDir(), t.TempDir()
	p := filepath.Join(root, "lcov.info")
	writeFile(t, p, "SF:a.ts\nDA:1,1\nend_of_record\n")
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(p, old, old); err != nil {
		t.Fatal(err)
	}
	_, ok, reasons := LoadCoverage(root, art, nil, time.Now())
	if ok || len(reasons) != 1 || !strings.Contains(reasons[0], "lcov.info") {
		t.Errorf("ok=%v reasons=%q", ok, reasons)
	}
}

func TestLoadCoverageMissingGoProfile(t *testing.T) {
	_, ok, reasons := LoadCoverage(t.TempDir(), t.TempDir(), nil, time.Now())
	if ok || len(reasons) != 1 {
		t.Errorf("ok=%v reasons=%q", ok, reasons)
	}
}

func TestLoadCoverageFreshLCOVDefaultLocation(t *testing.T) {
	root, art := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(root, "coverage", "lcov.info"), "SF:a.ts\nDA:1,1\nend_of_record\n")
	hits, ok, _ := LoadCoverage(root, art, nil, time.Now().Add(-time.Minute))
	if !ok || !hits["a.ts"][1] {
		t.Errorf("ok=%v hits=%v", ok, hits)
	}
}

func TestLoadCoverageConfiguredReports(t *testing.T) {
	root, art := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(root, "out", "c.xml"),
		`<coverage><packages><package><classes><class filename="m.py"><lines><line number="1" hits="1"/></lines></class></classes></package></packages></coverage>`)
	hits, ok, _ := LoadCoverage(root, art, []string{"out/c.xml"}, time.Now().Add(-time.Minute))
	if !ok || !hits["m.py"][1] {
		t.Errorf("ok=%v hits=%v", ok, hits)
	}
}

func TestLoadCoverageMergesGoAndOther(t *testing.T) {
	root, art := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(root, "go.mod"), "module example.com/m // c\n\ngo 1.22\n")
	writeFile(t, filepath.Join(art, checks.GoCoverFile),
		"mode: set\nexample.com/m/a.go:1.1,1.9 1 0\nexample.com/m/a.go:2.1,2.9 1 1\n")
	writeFile(t, filepath.Join(root, "lcov.info"), "SF:a.go\nDA:1,5\nDA:9,0\nend_of_record\n")
	hits, ok, _ := LoadCoverage(root, art, nil, time.Now().Add(-time.Minute))
	if !ok {
		t.Fatal("not ok")
	}
	a := hits["a.go"]
	if !a[1] || !a[2] {
		t.Errorf("covered in either must count: %v", a)
	}
	if v, ok := a[9]; !ok || v {
		t.Errorf("line 9: %v,%v", v, ok)
	}
}

func TestLoadCoverageGoOnlyIgnoresSince(t *testing.T) {
	root, art := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(root, "go.mod"), "module example.com/m\n")
	writeFile(t, filepath.Join(art, checks.GoCoverFile), "mode: set\nexample.com/m/a.go:1.1,1.9 1 1\n")
	hits, ok, _ := LoadCoverage(root, art, nil, time.Now().Add(time.Hour))
	if !ok || !hits["a.go"][1] {
		t.Errorf("ok=%v hits=%v", ok, hits)
	}
}

func TestLoadCoverageGoProfileWithoutModuleSkipped(t *testing.T) {
	root, art := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(art, checks.GoCoverFile), "mode: set\nexample.com/m/a.go:1.1,1.9 1 1\n")
	writeFile(t, filepath.Join(root, "lcov.info"), "SF:a.ts\nDA:1,1\nend_of_record\n")
	hits, ok, _ := LoadCoverage(root, art, nil, time.Now().Add(-time.Minute))
	if !ok || len(hits) != 1 || !hits["a.ts"][1] {
		t.Errorf("ok=%v hits=%v", ok, hits)
	}
}

// goProfileRoot is a Go module whose profile in art covers a.go:1.
func goProfileRoot(t *testing.T) (root, art string) {
	t.Helper()
	root, art = t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(root, "go.mod"), "module example.com/m\n")
	writeFile(t, filepath.Join(art, checks.GoCoverFile), "mode: set\nexample.com/m/a.go:1.1,1.9 1 1\n")
	return root, art
}

func TestLoadCoverageStaleSecondReportReported(t *testing.T) {
	i18n.Init("en")
	root, art := goProfileRoot(t)
	p := filepath.Join(root, "coverage", "lcov.info")
	writeFile(t, p, "SF:a.ts\nDA:1,0\nend_of_record\n")
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(p, old, old); err != nil {
		t.Fatal(err)
	}
	hits, ok, reasons := LoadCoverage(root, art, nil, time.Now().Add(-time.Minute))
	if !ok || !hits["a.go"][1] || hits["a.ts"] != nil {
		t.Fatalf("ok=%v hits=%v", ok, hits)
	}
	if len(reasons) != 1 || !strings.Contains(reasons[0], "coverage/lcov.info") {
		t.Errorf("reasons = %q, want the stale report named", reasons)
	}
}

func TestLoadCoverageUnparsableReports(t *testing.T) {
	i18n.Init("en")
	for name, tc := range map[string]struct{ file, body string }{
		"lcov without record": {"js/lcov.info", "<html>not a report</html>\n"},
		"broken cobertura":    {"py/cov.xml", "<coverage><packages>"},
		"other xml":           {"py/cov.xml", "<testsuites/>"},
		"empty lcov":          {"js/lcov.info", ""},
	} {
		t.Run(name, func(t *testing.T) {
			root, art := goProfileRoot(t)
			writeFile(t, filepath.Join(root, tc.file), tc.body)
			hits, ok, reasons := LoadCoverage(root, art, []string{tc.file}, time.Now().Add(-time.Minute))
			if !ok || !hits["a.go"][1] {
				t.Fatalf("ok=%v hits=%v", ok, hits)
			}
			if len(reasons) != 1 || !strings.Contains(reasons[0], tc.file) {
				t.Errorf("reasons = %q, want the unparsable report named", reasons)
			}
		})
	}
}

func TestLoadCoverageMissingConfiguredReport(t *testing.T) {
	i18n.Init("en")
	root, art := goProfileRoot(t)
	_, ok, reasons := LoadCoverage(root, art, []string{"js/lcov.info"}, time.Now().Add(-time.Minute))
	if !ok || len(reasons) != 1 || !strings.Contains(reasons[0], "js/lcov.info") {
		t.Errorf("ok=%v reasons=%q", ok, reasons)
	}
}

func TestLoadCoverageUnparsableOnlyReportNamed(t *testing.T) {
	i18n.Init("en")
	root, art := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(root, "cov.xml"), "not xml")
	_, ok, reasons := LoadCoverage(root, art, []string{"cov.xml"}, time.Now().Add(-time.Minute))
	if ok || len(reasons) != 1 || !strings.Contains(reasons[0], "cov.xml") {
		t.Errorf("ok=%v reasons=%q (must name the file, not \"no report\")", ok, reasons)
	}
}

const goProfileA = "mode: set\nexample.com/m/a.go:1.1,1.9 1 1\n"

func TestParseReportGoProfile(t *testing.T) {
	root, art := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(root, "go.mod"), "module example.com/m\n")
	writeFile(t, filepath.Join(root, "cover.out"), goProfileA)
	hits, ok, _ := LoadCoverage(root, art, []string{"cover.out"}, time.Now().Add(-time.Minute))
	if !ok || !hits["a.go"][1] {
		t.Errorf("LoadCoverage ok=%v hits=%v", ok, hits)
	}
	hits, used, reasons := ScanCoverage(root, []string{"cover.out"}, nil)
	if !hits["a.go"][1] || len(used) != 1 || len(reasons) != 0 {
		t.Errorf("ScanCoverage hits=%v used=%v reasons=%q", hits, used, reasons)
	}
}

func TestScanCoverageNoAgeLimit(t *testing.T) {
	root := t.TempDir()
	p := filepath.Join(root, "lcov.info")
	writeFile(t, p, "SF:a.ts\nDA:1,1\nend_of_record\n")
	old := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(p, old, old); err != nil {
		t.Fatal(err)
	}
	hits, used, _ := ScanCoverage(root, nil, nil)
	if !hits["a.ts"][1] || len(used) != 1 || !used[0].ModTime.Equal(old) {
		t.Errorf("hits=%v used=%v", hits, used)
	}
}

func TestScanCoverageAllDefaults(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "go.mod"), "module example.com/m\n")
	writeFile(t, filepath.Join(root, "coverage", "lcov.info"), "SF:a.ts\nDA:1,1\nend_of_record\n")
	writeFile(t, filepath.Join(root, "coverage.out"), goProfileA)
	hits, used, _ := ScanCoverage(root, nil, nil)
	if !hits["a.ts"][1] || !hits["a.go"][1] || len(used) != 2 {
		t.Errorf("hits=%v used=%v", hits, used)
	}
}

func TestScanCoverageExtra(t *testing.T) {
	root, out := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(root, "go.mod"), "module example.com/m\n")
	p := filepath.Join(out, "go.cover")
	writeFile(t, p, goProfileA)
	hits, used, _ := ScanCoverage(root, nil, []string{p})
	if !hits["a.go"][1] || len(used) != 1 || used[0].Path != p {
		t.Errorf("hits=%v used=%v", hits, used)
	}
}

func TestScanCoverageReasons(t *testing.T) {
	i18n.Init("en")
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "bad.info"), "<html>nope</html>")
	_, _, reasons := ScanCoverage(root, []string{"gone.info", "bad.info"}, nil)
	if len(reasons) != 2 ||
		reasons[0] != i18n.T("quality.coverage.missing", "gone.info") ||
		!strings.Contains(reasons[1], "bad.info") || !strings.Contains(reasons[1], "cannot be read") {
		t.Errorf("reasons=%q", reasons)
	}
}

func TestGoProfileNoModule(t *testing.T) {
	i18n.Init("en")
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "cover.out"), goProfileA)
	hits, used, reasons := ScanCoverage(root, []string{"cover.out"}, nil)
	if len(hits) != 0 || len(used) != 0 || len(reasons) != 1 || !strings.Contains(reasons[0], "cover.out") {
		t.Errorf("hits=%v used=%v reasons=%q", hits, used, reasons)
	}
}

func TestLoadCoverageIgnoresGoProfileDefaults(t *testing.T) {
	i18n.Init("en")
	root, art := goProfileRoot(t)
	for _, n := range []string{"cover.out", "coverage.out"} {
		p := filepath.Join(root, n)
		writeFile(t, p, goProfileA)
		old := time.Now().Add(-time.Hour)
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	hits, ok, reasons := LoadCoverage(root, art, nil, time.Now().Add(-time.Minute))
	if !ok || !hits["a.go"][1] || len(reasons) != 0 {
		t.Errorf("ok=%v hits=%v reasons=%q", ok, hits, reasons)
	}
}

func TestGoProfileNoModuleTranslated(t *testing.T) {
	i18n.Init("fr")
	t.Cleanup(func() { i18n.Init("en") })
	want := i18n.T("quality.err.goprofile.nomodule")
	if want == "quality.err.goprofile.nomodule" {
		t.Fatal("missing key")
	}
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "cover.out"), goProfileA)
	_, _, reasons := ScanCoverage(root, []string{"cover.out"}, nil)
	if len(reasons) != 1 || !strings.Contains(reasons[0], want) {
		t.Errorf("reasons=%q, want %q", reasons, want)
	}
}
