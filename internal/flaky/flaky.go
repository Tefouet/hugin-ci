// Package flaky records per-test outcomes on identical code and identifies
// failing tests that have also passed.
package flaky

import (
	"context"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Tefouet/hugin-ci/internal/checks"
	"github.com/Tefouet/hugin-ci/internal/config"
	"github.com/Tefouet/hugin-ci/internal/fingerprint"
	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/glob"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/quality"
	"github.com/Tefouet/hugin-ci/internal/record"
	"github.com/Tefouet/hugin-ci/internal/tests"
)

// Window is the retention period for test history.
const Window = 90 * 24 * time.Hour

// Key fingerprints the worktree and test configuration, excluding generated reports.
func Key(ctx context.Context, repo gitx.Repo, cfg config.Config) (string, error) {
	paths, err := repo.Git(ctx, "ls-files", "-c", "-o", "--exclude-standard", "-z")
	if err != nil {
		return "", err
	}
	patterns := tests.JUnitGlobs(cfg.Tests.JUnit)
	excludes := quality.KeyExcludes(repo.Root, cfg.Quality)
	excludes = append(excludes, quality.ScanReports...)
	for path := range strings.SplitSeq(string(paths), "\x00") {
		if path == "" {
			continue
		}
		for _, pattern := range patterns {
			if glob.Match(pattern, path) {
				excludes = append(excludes, path)
				break
			}
		}
	}
	return fingerprint.Worktree(ctx, repo, "tests|"+cfg.Hash(), excludes...)
}

// Collector gathers reports and outcomes from concurrent checks in one run.
// Its zero value is ready to use.
type Collector struct {
	mu       sync.Mutex
	reports  map[string]checks.TestReport
	outcomes map[string]checks.Status
}

// Context enables test reporting for checks run with the returned context.
func (c *Collector) Context(ctx context.Context) context.Context {
	return checks.WithTestSink(ctx, c.collect)
}

func (c *Collector) collect(r checks.TestReport) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.reports == nil {
		c.reports = make(map[string]checks.TestReport)
	}
	r.Results = slices.Clone(r.Results)
	c.reports[r.Check] = r
}

// SetOutcome records the final status of a check.
func (c *Collector) SetOutcome(check string, st checks.Status) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.outcomes == nil {
		c.outcomes = make(map[string]checks.Status)
	}
	c.outcomes[check] = st
}

// snapshot takes a consistent view of the run without holding the lock during I/O.
func (c *Collector) snapshot() (map[string]checks.TestReport, map[string]checks.Status) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return maps.Clone(c.reports), maps.Clone(c.outcomes)
}

// Failing returns the failed test IDs in the check's report.
func (c *Collector) Failing(check string) []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return failedIDs(c.reports[check])
}

func failedIDs(r checks.TestReport) []string {
	var ids []string
	if r.OK {
		for _, result := range r.Results {
			if result.Failed {
				ids = append(ids, result.ID)
			}
		}
	}
	return ids
}

// Record writes one run's reports and any eligible check-level fallbacks together.
func Record(st *record.Store, project, key string, c *Collector, now time.Time) error {
	if st == nil || key == "" {
		return nil
	}
	reports, statuses := c.snapshot()
	var outcomes []record.TestOutcome
	var sources []record.TestSource
	for check, r := range reports {
		sources = append(sources, record.TestSource{Check: check, OK: r.OK, Reason: r.Reason})
		if r.OK {
			for _, result := range r.Results {
				outcomes = append(outcomes, record.TestOutcome{Check: check, TestID: result.ID, Failed: result.Failed})
			}
		} else if status, set := statuses[check]; set && (status == checks.Passed || status == checks.Failed) {
			outcomes = append(outcomes, record.TestOutcome{Check: check, Failed: status == checks.Failed})
		}
	}
	return st.AddTests(project, key, outcomes, sources, now)
}

// Hints returns translated lines for currently failing tests with recent flaky history.
func Hints(st *record.Store, project string, c *Collector, now time.Time) []string {
	if st == nil {
		return nil
	}
	reports, statuses := c.snapshot()
	var lines []string
	for _, check := range slices.Sorted(maps.Keys(statuses)) {
		if statuses[check] != checks.Failed {
			continue
		}
		counts, err := st.FlakyCounts(project, check, failedIDs(reports[check]), now.Add(-Window))
		if err != nil {
			continue
		}
		for _, id := range slices.Sorted(maps.Keys(counts)) {
			count := counts[id]
			lines = append(lines, i18n.T("tests.flaky.hint", id, times(count.Fails), times(count.Passes)))
		}
	}
	return lines
}

func times(n int) string {
	if n == 1 {
		return i18n.T("tests.flaky.times.one")
	}
	return i18n.T("tests.flaky.times.other", n)
}
