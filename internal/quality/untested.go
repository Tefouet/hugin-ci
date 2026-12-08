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

// langGroup maps an extension to its coverage language group.
func langGroup(p string) string {
	switch ext := strings.ToLower(path.Ext(p)); ext {
	case ".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx":
		return ".js"
	default:
		return ext
	}
}

// UntestedLines returns, for each changed source file that no loaded report
// mentions, the changed lines that carry code. Such a file was never
// measured because no test touches it: its lines count as uncovered. Only
// languages with at least one file in hits are considered (no report for a
// language means it is unmeasured, not untested), and test files and ignored
// paths are skipped. read returns a file's current content; a file that
// cannot be read is skipped.
func UntestedLines(changed map[string][]int, hits LineHits, read func(path string) ([]byte, bool), ignore []string) map[string][]int {
	measured := map[string]bool{}
	for f := range hits {
		measured[langGroup(f)] = true
	}
	out := map[string][]int{}
	for f, lines := range changed {
		if _, in := hits[f]; in || !SourceFile(f, ignore) || IsTestFile(f) || !measured[langGroup(f)] {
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
