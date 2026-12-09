package act

import (
	"bytes"
	"slices"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/record"
	"github.com/Tefouet/hugin-ci/internal/workflows"
)

func TestParseLine(t *testing.T) {
	l := ParseLine([]byte(`{"jobID":"build","job":"Build (Linux)","msg":"done","jobResult":"success","matrix":{"os":"linux"}}`))
	if !l.JSON || l.JobID != "build" || l.Job != "Build (Linux)" || l.Msg != "done" || l.JobResult != "success" || l.Matrix["os"] != "linux" {
		t.Fatalf("parsed %+v", l)
	}
	if raw := ParseLine([]byte("docker output")); raw.JSON || raw.Raw != "docker output" {
		t.Fatalf("plain output: %+v", raw)
	}
	if raw := ParseLine(bytes.Repeat([]byte{'x'}, 2<<20)); raw.JSON || len(raw.Raw) != 1<<20 {
		t.Fatalf("long line kept %d bytes", len(raw.Raw))
	}
}

func wantChanges(t *testing.T, got []Change, want ...Change) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("changes %v, want %v", got, want)
	}
}

func variant(os, result string) Line {
	return Line{JSON: true, JobID: "build", Matrix: map[string]any{"os": os}, JobResult: result}
}

func TestTrackerMatrixFailure(t *testing.T) {
	tr := NewTracker([]string{"build"})
	wantChanges(t, tr.Feed(variant("linux", "success")), Change{"build", record.StatusStarted, ""})
	wantChanges(t, tr.Feed(variant("mac", "failure")), Change{"build", record.StatusFailed, ""})
	wantChanges(t, tr.Feed(variant("win", "success")))
	wantChanges(t, tr.Finish(0))
}

func TestTrackerMatrixSuccessNeedsEveryVariantAndCleanExit(t *testing.T) {
	for _, tc := range []struct {
		result string
		code   int
		want   Change
	}{
		{"success", 0, Change{"build", record.StatusPassed, ""}},
		{"", 0, Change{"build", record.StatusNotRun, "act.reason.noresult"}},
		{"success", 1, Change{"build", record.StatusNotRun, "act.reason.noresult"}},
	} {
		tr := NewTracker([]string{"build"})
		tr.Feed(variant("mac", "success"))
		tr.Feed(variant("mac", "")) // later output does not erase a result
		tr.Feed(variant("linux", tc.result))
		wantChanges(t, tr.Finish(tc.code), tc.want)
	}
}

// The jobs of a called workflow settle the job that calls it, even one that
// reuses the caller's ID ("quality" in optistore's release.yml).
func TestTrackerCalledWorkflow(t *testing.T) {
	line := func(id, display, result string) Line {
		return ParseLine([]byte(`{"jobID":"` + id + `","job":"` + display + `","jobResult":"` + result + `","msg":"m"}`))
	}
	calls := []workflows.Job{{ID: "quality", Name: "OptiStore quality", Uses: "./.github/workflows/quality.yml"}, {ID: "publish"}}
	newTracker := func() *Tracker {
		tr := NewTracker([]string{"quality", "publish"})
		tr.callers = callersOf(calls)
		return tr
	}

	tr := newTracker()
	wantChanges(t, tr.Feed(line("quality", "Gate/OptiStore quality/quality", "")), Change{"quality", record.StatusStarted, ""})
	wantChanges(t, tr.Feed(line("quality", "Gate/OptiStore quality/quality", "success")))
	wantChanges(t, tr.Feed(line("cargo-check", "Gate/OptiStore quality/cargo-check", "")))
	wantChanges(t, tr.Feed(line("pr-traceability", "Gate/OptiStore quality/pr-traceability", "skipped")))
	wantChanges(t, tr.Feed(line("quality", "Release/OptiStore quality", "success"))) // the caller's own line
	wantChanges(t, tr.Feed(line("cargo-check", "Gate/OptiStore quality/cargo-check", "success")))
	wantChanges(t, tr.Feed(line("publish", "Release/publish", "success")),
		Change{"publish", record.StatusStarted, ""}, Change{"publish", record.StatusPassed, ""})
	wantChanges(t, tr.Finish(0), Change{"quality", record.StatusPassed, ""})

	tr = newTracker()
	tr.Feed(line("quality", "Gate/OptiStore quality/quality", "success"))
	wantChanges(t, tr.Feed(line("e2e-web", "Gate/OptiStore quality/e2e-web", "failure")), Change{"quality", record.StatusFailed, ""})

	tr = newTracker()
	tr.Feed(line("cargo-check", "Gate/OptiStore quality/cargo-check", ""))
	wantChanges(t, tr.Finish(1, "act.reason.stopped"), Change{"quality", record.StatusNotRun, "act.reason.stopped"},
		Change{"publish", record.StatusNotRun, "act.reason.stopped"})
}

func TestTrackerNoResult(t *testing.T) {
	tr := NewTracker([]string{"a", "b"})
	wantChanges(t, tr.Feed(ParseLine([]byte(`{"jobID":"a","stepResult":"success"}`))), Change{"a", record.StatusStarted, ""})
	wantChanges(t, tr.Finish(0), Change{"a", record.StatusNotRun, "act.reason.noresult"}, Change{"b", record.StatusNotRun, "act.reason.noresult"})
}

func TestTrackerSkipped(t *testing.T) {
	tr := NewTracker([]string{"a"})
	wantChanges(t, tr.Feed(Line{JSON: true, JobID: "a", JobResult: "skipped"}), Change{"a", record.StatusStarted, ""}, Change{"a", record.StatusNotApplicable, ""})
	wantChanges(t, tr.Finish(0))
}

func TestTrackerUndeclaredJobIgnored(t *testing.T) {
	tr := NewTracker([]string{"a"})
	wantChanges(t, tr.Feed(Line{JSON: true, JobID: "inner", JobResult: "failure"}))
}

func TestTrackerRepeatedMatrixValue(t *testing.T) {
	tr := NewTracker([]string{"build"})
	first := variant("linux", "success")
	first.Job = "Build-1"
	second := variant("linux", "")
	second.Job = "Build-2"
	tr.Feed(first)
	tr.Feed(second)
	wantChanges(t, tr.Finish(0), Change{"build", record.StatusNotRun, "act.reason.noresult"})
}

func TestTrackerFinishReason(t *testing.T) {
	tr := NewTracker([]string{"a"})
	wantChanges(t, tr.Finish(1, "act.reason.canceled"), Change{"a", record.StatusNotRun, "act.reason.canceled"})
}
