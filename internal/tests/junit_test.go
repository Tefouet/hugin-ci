package tests

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestParseJUnit(t *testing.T) {
	data := `<testsuites><testsuite name="s">
		<testcase classname="pkg.A" name="ok"/>
		<testcase classname="pkg.A" name="bad"><failure message="x"/></testcase>
		<testcase classname="pkg.A" name="err"><error/></testcase>
		<testcase classname="pkg.A" name="skip"><skipped/></testcase>
		<testcase name="bare"/>
		<testsuite name="nested"><testcase classname="pkg.B" name="deep"/></testsuite>
	</testsuite></testsuites>`
	want := []Result{{"pkg.A::ok", false}, {"pkg.A::bad", true}, {"pkg.A::err", true}, {"bare", false}, {"pkg.B::deep", false}}
	got, err := ParseJUnit([]byte(data))
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("ParseJUnit = %v, %v; want %v", got, err, want)
	}
}

func TestParseJUnitSingleSuiteRoot(t *testing.T) {
	got, err := ParseJUnit([]byte(`<testsuite><testcase name="solo"/></testsuite>`))
	if err != nil || !slices.Equal(got, []Result{{ID: "solo"}}) {
		t.Fatalf("ParseJUnit = %v, %v", got, err)
	}
	got, err = ParseJUnit([]byte(`<testsuite/>`))
	if err != nil || len(got) != 0 {
		t.Fatalf("empty suite = %v, %v", got, err)
	}
}

func TestParseJUnitWithBOM(t *testing.T) {
	got, err := ParseJUnit([]byte("\uFEFF" + `<?xml version="1.0"?><testsuite><testcase name="a"/></testsuite>`))
	if err != nil || !slices.Equal(got, []Result{{ID: "a"}}) {
		t.Fatalf("ParseJUnit = %v, %v", got, err)
	}
}

func TestParseJUnitTruncated(t *testing.T) {
	for _, data := range []string{
		`<testsuites><testsuite><testcase name="a">`,
		`<testsuite><testcase name="complete"/>`,
		"",
	} {
		if got, err := ParseJUnit([]byte(data)); err == nil || got != nil {
			t.Errorf("ParseJUnit(%q) = %v, %v; want nil results and an error", data, got, err)
		}
	}
}

func writeReport(t *testing.T, root, name string) string {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestFindJUnit(t *testing.T) {
	root := t.TempDir()
	since := time.Now()
	nested := writeReport(t, root, "test-results/a/b.xml")
	web := writeReport(t, root, "web/junit-unit.xml")
	top := writeReport(t, root, "junit.xml")
	other := writeReport(t, root, "other.xml")
	writeReport(t, root, "node_modules/x/junit.xml")
	writeReport(t, root, "web/node_modules/x/junit.xml")
	writeReport(t, root, ".git/junit.xml")
	for _, dir := range []string{"target", ".venv", "venv", "vendor", "__pycache__", ".tox"} {
		writeReport(t, root, filepath.Join("sub", dir, "junit.xml"))
	}
	want := []string{top, nested, web}
	if got := FindJUnit(root, nil, since); !slices.Equal(got, want) {
		t.Errorf("default globs = %v, want %v", got, want)
	}
	if got := FindJUnit(root, []string{"other.xml"}, since); !slices.Equal(got, []string{other}) {
		t.Errorf("custom globs = %v, want [%s]", got, other)
	}
}

func TestFindJUnitBackslashPattern(t *testing.T) {
	root := t.TempDir()
	path := writeReport(t, root, "reports/junit.xml")
	if got := FindJUnit(root, []string{`reports\junit.xml`}, time.Time{}); !slices.Equal(got, []string{path}) {
		t.Fatalf("FindJUnit = %v, want [%s]", got, path)
	}
}

func TestFindJUnitIgnoresOldFiles(t *testing.T) {
	root := t.TempDir()
	since := time.Now().Truncate(time.Second).Add(750 * time.Millisecond)
	old := writeReport(t, root, "junit-old.xml")
	fresh := writeReport(t, root, "junit-new.xml")
	for path, mtime := range map[string]time.Time{old: since.Add(-time.Hour), fresh: since.Truncate(time.Second)} {
		if err := os.Chtimes(path, mtime, mtime); err != nil {
			t.Fatal(err)
		}
	}
	if got := FindJUnit(root, nil, since); !slices.Equal(got, []string{fresh}) {
		t.Errorf("FindJUnit = %v, want [%s]", got, fresh)
	}
}
