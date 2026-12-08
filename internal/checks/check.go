// Package checks plans the checks run by the pre-commit and pre-push hooks.
// It decides which checks apply to a repository; the parallel runner lives
// elsewhere and only consumes the Check values built here.
package checks

import (
	"context"
	"io"

	"github.com/Tefouet/hugin-ci/internal/tests"
)

// Status is the result class of a check.
type Status int

const (
	Passed Status = iota
	Failed
	NotRun // a required tool is missing
	Cached // a previous identical run already passed

	// Started is an event-only value passed to RunAll's onEvent when a check
	// begins. It is never the Status of an Outcome.
	Started

	// Skipped marks a check that did not apply (nothing to measure). It is
	// never blocking and never cached.
	Skipped
)

// Workspace is per-run scratch space shared with the checks.
type Workspace struct {
	// Artifacts is a per-run temp directory outside the repository, "" if none.
	Artifacts string
	// JUnit contains repository-relative patterns for project reports.
	JUnit []string
}

// Outcome is what a check reports. Reason is a user-facing, already
// translated explanation (empty for a plain pass).
type Outcome struct {
	Status Status
	Reason string
}

// Check is one unit of work. Run streams its output to out.
type Check struct {
	ID    string // gitleaks, actionlint, node, rust, go, python
	Title string // translated display name
	Run   func(ctx context.Context, out io.Writer) Outcome
}

// TestReport describes the per-test data available from one language check.
// A successfully read source can contain zero completed tests.
type TestReport struct {
	Check   string
	Results []tests.Result
	OK      bool
	Reason  string // Reason code when OK is false.
}

const (
	ReasonNoJUnit     = "nojunit"
	ReasonGoJSON      = "gojson"
	ReasonPytestXML   = "pytestxml"
	ReasonCargo       = "cargo"
	ReasonNoArtifacts = "noartifacts"
)

type testSinkKey struct{}

// WithTestSink enables per-test reporting. Parallel checks may call sink concurrently.
func WithTestSink(ctx context.Context, sink func(TestReport)) context.Context {
	return context.WithValue(ctx, testSinkKey{}, sink)
}

func testSink(ctx context.Context) func(TestReport) {
	sink, _ := ctx.Value(testSinkKey{}).(func(TestReport))
	return sink
}

func reportTests(ctx context.Context, r TestReport) {
	if sink := testSink(ctx); sink != nil {
		sink(r)
	}
}

func (r *TestReport) setResults(results []tests.Result, ok bool) {
	if ok {
		r.Results = results
		r.OK = true
		r.Reason = ""
	}
}
