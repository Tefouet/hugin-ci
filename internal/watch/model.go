// Package watch builds the live view of recorded hook runs.
package watch

import (
	"slices"
	"time"

	"github.com/Tefouet/hugin-ci/internal/record"
)

const (
	RecentRuns    = 5
	FinishedQuery = 20
)

type CheckView struct {
	ID      string
	Status  record.Status
	Started time.Time
	Elapsed time.Duration
	Final   bool
}

type RunView struct {
	ID, Project, Branch, Kind, State string
	Started, End                     time.Time
	Duration                         time.Duration
	HasDuration                      bool
	Checks                           []CheckView
}

type Snapshot struct {
	Now     time.Time
	Running []RunView
	Recent  []RunView
}

// Build takes events in the insertion order returned by record.Store.Events.
func Build(runs []record.RunInfo, events []record.Event, now time.Time, alive func(int) bool) Snapshot {
	byRun := make(map[string][]record.Event)
	for _, event := range events {
		if event.Check != "" {
			byRun[event.RunID] = append(byRun[event.RunID], event)
		}
	}

	snapshot := Snapshot{Now: now}
	for _, run := range runs {
		view := RunView{
			ID: run.ID, Project: run.Project, Branch: run.Branch, Kind: run.Kind,
			State: run.State(alive), Started: run.Started, End: run.Ended,
			Checks: buildChecks(byRun[run.ID], now),
		}
		switch view.State {
		case "running":
			view.Duration = now.Sub(run.Started)
			view.HasDuration = true
			snapshot.Running = append(snapshot.Running, view)
			continue
		case "interrupted":
			view.End = run.LastActivity
		default:
			view.Duration = run.Ended.Sub(run.Started)
			view.HasDuration = true
		}
		snapshot.Recent = append(snapshot.Recent, view)
	}
	slices.SortStableFunc(snapshot.Running, func(a, b RunView) int { return b.Started.Compare(a.Started) })
	slices.SortStableFunc(snapshot.Recent, func(a, b RunView) int { return b.End.Compare(a.End) })
	snapshot.Recent = snapshot.Recent[:min(len(snapshot.Recent), RecentRuns)]
	return snapshot
}

func buildChecks(events []record.Event, now time.Time) []CheckView {
	var checks []CheckView
	index := make(map[string]int)
	starts := make(map[string]time.Time)
	for _, event := range events {
		i, seen := index[event.Check]
		if !seen {
			i = len(checks)
			index[event.Check] = i
			checks = append(checks, CheckView{})
		}
		check := CheckView{ID: event.Check, Status: event.Status}
		switch event.Status {
		case record.StatusStarted:
			starts[event.Check] = event.At
			check.Started = event.At
			check.Elapsed = now.Sub(event.At)
		case record.StatusPassed, record.StatusFailed, record.StatusNotRun, record.StatusCached, record.StatusNotApplicable:
			check.Final = true
			if start, ok := starts[event.Check]; ok {
				check.Started = start
				check.Elapsed = event.At.Sub(start)
			}
		}
		checks[i] = check
	}
	return checks
}
