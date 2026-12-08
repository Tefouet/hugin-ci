package quality

import (
	"path"
	"sort"
	"strings"
)

// IsTestFile reports whether p (repo-relative, slash) is a test file: a
// _test.go, *.test.* or *.spec.* file, test_*.py or *_test.py, or any file
// under a test, tests or __tests__ directory.
func IsTestFile(p string) bool {
	segs := strings.Split(p, "/")
	for _, d := range segs[:len(segs)-1] {
		if d == "test" || d == "tests" || d == "__tests__" {
			return true
		}
	}
	base := segs[len(segs)-1]
	if strings.HasSuffix(base, "_test.go") || strings.HasSuffix(base, "_test.py") ||
		(strings.HasPrefix(base, "test_") && strings.HasSuffix(base, ".py")) {
		return true
	}
	parts := strings.Split(base, ".")
	for _, m := range parts[1:max(1, len(parts)-1)] {
		if m == "test" || m == "spec" {
			return true
		}
	}
	return false
}

// langGroup maps an extension to a language group whose coverage reports
// are loadable (lcov or Cobertura): JS/TS and Python. "" means the rule does
// not apply. Go is left out: a Go profile already lists untested packages
// at 0 %, and statement-less files are legitimately absent from it.
func langGroup(p string) string {
	if strings.HasSuffix(strings.ToLower(p), ".d.ts") {
		return ""
	}
	switch strings.ToLower(path.Ext(p)) {
	case ".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx":
		return "js"
	case ".py":
		return "py"
	}
	return ""
}

// UntestedLines returns, for each changed source file that no loaded report
// mentions, the changed lines that carry code. Such a file was never
// measured because no test touches it: its lines count as uncovered. Only
// JS/TS and Python files are considered, and only when hits holds at least
// one file of that language (no report for a language means it is
// unmeasured, not untested). Test files, .d.ts files and ignored paths are
// skipped. read returns a file's current content; a file that
// cannot be read is skipped.
func UntestedLines(changed map[string][]int, hits LineHits, read func(path string) ([]byte, bool), ignore []string) map[string][]int {
	measured := map[string]bool{}
	for f := range hits {
		if g := langGroup(f); g != "" {
			measured[g] = true
		}
	}
	out := map[string][]int{}
	for f, lines := range changed {
		if _, in := hits[f]; in || !SourceFile(f, ignore) || IsTestFile(f) || langGroup(f) == "" || !measured[langGroup(f)] {
			continue
		}
		src, ok := read(f)
		if !ok {
			continue
		}
		code := map[int]bool{}
		for _, t := range Tokenize(src) {
			code[t.Line] = true
		}
		var keep []int
		for _, l := range lines {
			if code[l] {
				keep = append(keep, l)
			}
		}
		if len(keep) > 0 {
			sort.Ints(keep)
			out[f] = keep
		}
	}
	return out
}
