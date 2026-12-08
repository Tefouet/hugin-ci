package quality

import (
	"os"
	"path/filepath"
	"time"

	"github.com/Tefouet/hugin-ci/internal/config"
)

// BudgetViolations checks the size and test-time budgets after the checks ran.
// For each file budget it sums the regular files matching the glob under root;
// a glob that matches nothing, or is malformed, is returned in notRun as the
// raw glob. The test budget is exceeded when testTime is strictly greater than
// Budgets.Tests; a zero Tests means no test budget.
func BudgetViolations(root string, b config.Budgets, testTime time.Duration) (v []Violation, notRun []string) {
	for _, fb := range b.Files {
		matches, err := filepath.Glob(filepath.Join(root, filepath.FromSlash(fb.Path)))
		if err != nil || len(matches) == 0 {
			notRun = append(notRun, fb.Path)
			continue
		}
		var total int64
		for _, m := range matches {
			info, err := os.Stat(m)
			if err != nil || !info.Mode().IsRegular() {
				continue
			}
			total += info.Size()
		}
		if total > fb.MaxBytes {
			v = append(v, Violation{
				Rule:      "budget",
				File:      fb.Path,
				Symbol:    "files:" + fb.Path,
				Measured:  float64(total),
				Threshold: float64(fb.MaxBytes),
			})
		}
	}
	if b.Tests > 0 && testTime > b.Tests {
		v = append(v, Violation{
			Rule:      "budget",
			Symbol:    "tests",
			Measured:  testTime.Seconds(),
			Threshold: b.Tests.Seconds(),
		})
	}
	return v, notRun
}
