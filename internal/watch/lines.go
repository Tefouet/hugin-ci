package watch

import (
	"fmt"
	"io"
	"time"

	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/record"
)

// Lines tracks the run and check transitions already written to a stream.
type Lines struct {
	w       io.Writer
	start   time.Time
	lastSeq int64
	pending []record.Event
	states  map[string]string
	starts  map[string]map[string]time.Time
}

func NewLines(w io.Writer, start time.Time) *Lines {
	return &Lines{w: w, start: start, states: make(map[string]string), starts: make(map[string]map[string]time.Time)}
}

func (l *Lines) write(at time.Time, r record.RunInfo, message string) {
	fmt.Fprintf(l.w, "%s %s %s %s %s\n", at.Local().Format("15:04:05"), field(r.Project), field(r.Branch), field(r.Kind), message)
}

// Update takes the matching runs (without the screen's Recent limit) and
// events in EventsAfter order. It returns the cursor for the next poll.
func (l *Lines) Update(runs []record.RunInfo, events []record.Event, alive func(int) bool, now time.Time) int64 {
	byID := make(map[string]record.RunInfo, len(runs))
	for _, r := range runs {
		byID[r.ID] = r
	}
	events = l.readyEvents(events, byID)

	var ended []record.RunInfo
	const awaitingExit = "awaiting exit"
	for _, r := range runs {
		state := r.State(alive)
		prev := l.states[r.ID]
		if prev == "" && (state == "running" || r.Started.After(l.start)) {
			l.write(r.Started, r, i18n.T("history.status.running"))
			prev = "running"
		}
		if state == "interrupted" && prev == "" {
			continue // Already inactive when the watcher started.
		}
		if state == "interrupted" && prev == "running" {
			// The hook may have recorded its exit after this row was read.
			l.states[r.ID] = awaitingExit
			continue
		}
		l.states[r.ID] = state
		if state != "running" && (prev == "running" || prev == awaitingExit || (prev == "" && r.Ended.After(l.start))) {
			ended = append(ended, r)
		}
	}
	for _, e := range events {
		if e.Seq <= l.lastSeq {
			continue
		}
		l.lastSeq = e.Seq
		label := checkLabel(e.Status, 0)
		if e.Check != "" {
			starts := l.starts[e.RunID]
			switch e.Status {
			case record.StatusStarted:
				if starts == nil {
					starts = make(map[string]time.Time)
					l.starts[e.RunID] = starts
				}
				starts[e.Check] = e.At
			case record.StatusPlanned:
				delete(starts, e.Check)
			default:
				if at, ok := starts[e.Check]; ok {
					label += " " + duration(e.At.Sub(at))
					delete(starts, e.Check)
				}
			}
			label = field(e.Check) + " " + label
		}
		l.write(e.At, byID[e.RunID], label)
	}
	for _, r := range ended {
		at := r.Ended
		label := i18n.T("history.status." + l.states[r.ID])
		if at.IsZero() {
			at = now // process death was observed on this poll
		} else {
			label += " " + duration(at.Sub(r.Started))
		}
		l.write(at, r, label)
		delete(l.starts, r.ID)
	}
	for id := range l.states {
		if _, present := byID[id]; !present {
			delete(l.states, id)
			delete(l.starts, id)
		}
	}
	return l.lastSeq
}

// A run can start between the run and event queries. Keep the unprinted
// suffix for one poll, even if pruning removes it from the next query.
func (l *Lines) readyEvents(events []record.Event, runs map[string]record.RunInfo) []record.Event {
	retriedThrough := l.lastSeq
	if n := len(l.pending); n > 0 {
		retriedThrough = l.pending[n-1].Seq
		for len(events) > 0 && events[0].Seq <= retriedThrough {
			events = events[1:]
		}
		events = append(l.pending, events...)
		l.pending = nil
	}
	for i, e := range events {
		if _, ok := runs[e.RunID]; !ok && e.Seq > retriedThrough {
			l.pending = events[i:]
			return events[:i]
		}
	}
	return events
}
