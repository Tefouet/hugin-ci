package scan

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"sync"

	"github.com/Tefouet/hugin-ci/internal/checks"
	"github.com/Tefouet/hugin-ci/internal/config"
	"github.com/Tefouet/hugin-ci/internal/gitx"
)

// RunChecks runs the project's pre-push checks, in order and without
// stopping at the first failure, and returns one result per step. The
// quality and gitleaks checks are left out: scan measures quality itself.
// Output of the checks goes to log. extraReports lists the coverage profile
// the Go check wrote, if any; it lives in a temp directory that the caller
// removes with cleanup once Measure has read it.
func RunChecks(ctx context.Context, repo gitx.Repo, cfg config.Config, log io.Writer) (steps []checks.StepResult, extraReports []string, cleanup func()) {
	dir, err := os.MkdirTemp("", "hugin-scan-*")
	if err != nil {
		dir = ""
	}
	cleanup = func() {
		if dir != "" {
			_ = os.RemoveAll(dir)
		}
	}
	var mu sync.Mutex
	ctx = checks.WithAllSteps(ctx, func(r checks.StepResult) {
		mu.Lock()
		steps = append(steps, r)
		mu.Unlock()
	})
	for _, c := range checks.PrePushIn(repo, cfg, checks.Workspace{Artifacts: dir}) {
		if c.ID == "quality" || c.ID == "gitleaks" {
			continue
		}
		c.Run(ctx, log)
	}
	if dir != "" {
		cover := filepath.Join(dir, checks.GoCoverFile)
		if _, err := os.Stat(cover); err == nil {
			extraReports = []string{cover}
		}
	}
	return steps, extraReports, cleanup
}
