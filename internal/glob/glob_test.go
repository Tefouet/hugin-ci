package glob_test

import (
	"testing"

	"github.com/Tefouet/hugin-ci/internal/glob"
)

func TestMatch(t *testing.T) {
	for _, tc := range []struct {
		pattern, path string
		want          bool
	}{
		{"vendor/**", "vendor/x.go", true},
		{"vendor/**", "vendor/a/b/x.go", true},
		{"vendor/**", "a/vendor/x.go", false},
		{"node_modules/**", "node_modules/p/i.js", true},
		{"**/testdata/**", "a/b/testdata/x.go", true},
		{"**/testdata/**", "testdata/x.go", true},
		{"**/*.min.js", "app/main.min.js", true},
		{"**/*.min.js", "main.min.js", true},
		{"**/*.min.js", "app/main.js", false},
	} {
		if got := glob.Match(tc.pattern, tc.path); got != tc.want {
			t.Errorf("Match(%q, %q) = %v, want %v", tc.pattern, tc.path, got, tc.want)
		}
	}
}
