package quality_test

import (
	"reflect"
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
