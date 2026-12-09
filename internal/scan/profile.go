package scan

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/Tefouet/hugin-ci/internal/checks"
	"github.com/Tefouet/hugin-ci/internal/config"
	"github.com/Tefouet/hugin-ci/internal/flaky"
	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/i18n"
)

// RunChecks runs the project's pre-push checks, in order and without
// stopping at the first failure, and returns one result per step. The
// quality and gitleaks checks are left out: scan measures quality itself.
// Output of the checks goes to log. extraReports lists the coverage profile
// the Go check wrote, if any; it lives in a temp directory that the caller
// removes with cleanup once Measure has read it.
//
// No check leaves the result without a trace: a check whose Outcome is
// Failed with no failed step adds one failed step named after the check, a
// NotRun check with no not-run step and a check that passed without running
// any step (nothing to run) add a translated notRun line, and so does every
// NotRun step.
func RunChecks(ctx context.Context, repo gitx.Repo, cfg config.Config, log io.Writer, col *flaky.Collector) (steps []checks.StepResult, notRun []string, extraReports []string, cleanup func()) {
	return runChecks(ctx, repo, cfg, log, col, nil)
}

// runChecks is RunChecks calling onCheck, when not nil, with the title of
// each check before it runs.
func runChecks(ctx context.Context, repo gitx.Repo, cfg config.Config, log io.Writer, col *flaky.Collector, onCheck func(title string)) (steps []checks.StepResult, notRun []string, extraReports []string, cleanup func()) {
	dir, err := os.MkdirTemp("", "hugin-scan-*")
	if err != nil {
		dir = ""
	}
	cleanup = func() {
		if dir != "" {
			_ = os.RemoveAll(dir)
		}
	}
	if col != nil {
		ctx = col.Context(ctx)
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
		if onCheck != nil {
			onCheck(c.Title)
		}
		before, start := len(steps), time.Now()
		o := c.Run(ctx, log)
		if col != nil {
			status := o.Status
			if checks.IsInterrupted(o) {
				status = checks.NotRun
			}
			col.SetOutcome(c.ID, status)
		}
		mu.Lock()
		own := steps[before:]
		mu.Unlock()
		hasStatus := func(st checks.Status) bool {
			for _, r := range own {
				if r.Status == st {
					return true
				}
			}
			return false
		}
		for _, r := range own {
			if r.Status == checks.NotRun {
				notRun = append(notRun, i18n.T("scan.notrun.step", c.Title, r.Step, r.Reason))
			}
		}
		switch {
		case o.Status == checks.Failed && !hasStatus(checks.Failed):
			steps = append(steps, checks.StepResult{Check: c.ID, Step: c.Title, Status: checks.Failed, Reason: o.Reason, Duration: max(time.Since(start), time.Nanosecond)})
		case o.Status == checks.NotRun && !hasStatus(checks.NotRun):
			notRun = append(notRun, i18n.T("scan.notrun.check", c.Title, o.Reason))
		case o.Status == checks.Passed && len(own) == 0:
			notRun = append(notRun, i18n.T("scan.notrun.check", c.Title, o.Reason))
		}
	}
	if dir != "" {
		cover := filepath.Join(dir, checks.GoCoverFile)
		if _, err := os.Stat(cover); err == nil {
			extraReports = []string{cover}
		}
	}
	return steps, notRun, extraReports, cleanup
}
