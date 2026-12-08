package quality_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/quality"
)

func readFrom(files map[string]string) func(string) ([]byte, bool) {
	return func(p string) ([]byte, bool) {
		s, ok := files[p]
		return []byte(s), ok
	}
}

func TestUntestedLinesNewJSFile(t *testing.T) {
	hits := quality.LineHits{"src/a.js": {1: true}}
	changed := map[string][]int{"src/b.js": {1, 2, 3, 4}}
	read := readFrom(map[string]string{"src/b.js": "let a = 1\n\n// note\nlet b = 2\n"})
	got := quality.UntestedLines(changed, hits, read, nil)
	want := map[string][]int{"src/b.js": {1, 4}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestUntestedLinesNoReportForLanguage(t *testing.T) {
	hits := quality.LineHits{"a.go": {1: true}}
	read := readFrom(map[string]string{"tool.py": "x = 1\n"})
	got := quality.UntestedLines(map[string][]int{"tool.py": {1}}, hits, read, nil)
	if len(got) != 0 {
		t.Fatalf("got %v, want none", got)
	}
}

func TestUntestedLinesSkipsTestsAndIgnored(t *testing.T) {
	hits := quality.LineHits{"src/a.js": {1: true}, "x.ts": {1: true}}
	src := "let a = 1\n"
	read := readFrom(map[string]string{"src/b.test.js": src, "tests/helper.js": src, "vite.config.ts": src})
	changed := map[string][]int{"src/b.test.js": {1}, "tests/helper.js": {1}, "vite.config.ts": {1}}
	got := quality.UntestedLines(changed, hits, read, []string{"vite.config.ts"})
	if len(got) != 0 {
		t.Fatalf("got %v, want none", got)
	}
}

func TestUntestedLinesUnreadableSkipped(t *testing.T) {
	hits := quality.LineHits{"src/a.js": {1: true}}
	got := quality.UntestedLines(map[string][]int{"src/b.js": {1}}, hits, readFrom(nil), nil)
	if len(got) != 0 {
		t.Fatalf("got %v, want none", got)
	}
}

func TestIsTestFile(t *testing.T) {
	for p, want := range map[string]bool{
		"a_test.go":          true,
		"src/b.test.js":      true,
		"src/b.spec.ts":      true,
		"pkg/test_x.py":      true,
		"pkg/x_test.py":      true,
		"test/x.go":          true,
		"tests/helper.js":    true,
		"src/__tests__/a.js": true,
		"contest.go":         false,
		"attest/x.go":        false,
		"src/b.js":           false,
		"pkg/testing.py":     false,
	} {
		if got := quality.IsTestFile(p); got != want {
			t.Errorf("IsTestFile(%q) = %v, want %v", p, got, want)
		}
	}
}

func TestUntestedLinesGoNeverCounts(t *testing.T) {
	hits := quality.LineHits{"a.go": {1: true}, "src/a.js": {1: true}}
	read := readFrom(map[string]string{"types.go": "package a\n\ntype T struct{}\n"})
	if got := quality.UntestedLines(map[string][]int{"types.go": {1, 3}}, hits, read, nil); len(got) != 0 {
		t.Fatalf("got %v, want none", got)
	}
}

func TestUntestedLinesDeclarationFileNeverCounts(t *testing.T) {
	hits := quality.LineHits{"src/a.ts": {1: true}}
	read := readFrom(map[string]string{"src/types.d.ts": "export type T = number\n"})
	if got := quality.UntestedLines(map[string][]int{"src/types.d.ts": {1}}, hits, read, nil); len(got) != 0 {
		t.Fatalf("got %v, want none", got)
	}
}

func TestParsersRegisterFilesWithoutLines(t *testing.T) {
	h, err := quality.ParseLCOV(strings.NewReader("SF:src/types.ts\nLF:0\nLH:0\nend_of_record\n"), "/repo")
	if err != nil {
		t.Fatal(err)
	}
	if _, known := h["src/types.ts"]; !known {
		t.Fatalf("lcov file with LF:0 not registered: %v", h)
	}
	h, err = quality.ParseCobertura(strings.NewReader(`<coverage><packages><package><classes><class filename="pkg/doc.py"><lines/></class></classes></package></packages></coverage>`), "/repo")
	if err != nil {
		t.Fatal(err)
	}
	if _, known := h["pkg/doc.py"]; !known {
		t.Fatalf("cobertura class without lines not registered: %v", h)
	}
	// Known but empty: the changed lines are not instrumented, not untested.
	if res := quality.ChangedCoverage(map[string][]int{"pkg/doc.py": {1}}, h); res.Total != 0 {
		t.Errorf("total = %d, want 0", res.Total)
	}
	read := readFrom(map[string]string{"pkg/doc.py": "x = 1\n", "pkg/other.py": "y = 2\n"})
	if got := quality.UntestedLines(map[string][]int{"pkg/doc.py": {1}}, h, read, nil); len(got) != 0 {
		t.Errorf("registered file treated as untested: %v", got)
	}
}
