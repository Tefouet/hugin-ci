package services

import (
	"bytes"
	"encoding/json"
	"os"
	"time"

	"github.com/Tefouet/hugin-ci/internal/scan"
)

// ProgressFileName is the file, in the launch directory, where a scan
// writes its progress, one JSON event per line.
const ProgressFileName = "progress.jsonl"

// PhaseView is one phase of a scan: pending, running, done, skipped, failed
// or, when the scan stopped during it, interrupted. Started and Ended are
// Unix milliseconds, 0 when the phase has not started or ended.
type PhaseView struct {
	Phase, Status, Detail string
	Count                 int
	Started, Ended        int64
}

// ScanProgressView is the progress of the last scan launched for a project:
// every phase of its plan, in order. Done counts the phases that ended.
type ScanProgressView struct {
	Active         bool
	Phases         []PhaseView
	Done, Total    int
	Started, Ended int64
}

// ScanProgress returns the progress of the project's scan: read from its
// progress file while it runs, the last reading once it has exited, until
// the next launch for the project. A project whose last launch is not a
// scan has an empty view.
func (l *Launcher) ScanProgress(root string) ScanProgressView {
	l.mu.Lock()
	r := l.runs[root]
	if r == nil || r.state.Kind != LaunchScan {
		l.mu.Unlock()
		return ScanProgressView{}
	}
	if !r.state.Active || r.progressFile == "" {
		view := r.progress.clone()
		l.mu.Unlock()
		return view
	}
	path := r.progressFile
	l.mu.Unlock()

	view := readProgress(path)
	view.Active = true
	l.mu.Lock()
	// The scan may have ended meanwhile: its final reading wins. A file
	// already removed, or not yet written, keeps the previous reading.
	if view.Total == 0 {
		view = r.progress
		view.Active = true
	}
	if r.state.Active {
		r.progress = view
	} else {
		view = r.progress
	}
	view = view.clone()
	l.mu.Unlock()
	return view
}

func (v ScanProgressView) clone() ScanProgressView {
	v.Phases = append([]PhaseView(nil), v.Phases...)
	return v
}

// readProgress parses a progress file. A missing file is an empty view, an
// unfinished last line or a line that is not an event is left out.
func readProgress(path string) ScanProgressView {
	b, err := os.ReadFile(path)
	if err != nil {
		return ScanProgressView{}
	}
	if i := bytes.LastIndexByte(b, '\n'); i >= 0 {
		b = b[:i]
	} else {
		b = nil
	}
	var events []scan.Event
	for line := range bytes.SplitSeq(b, []byte{'\n'}) {
		var e scan.Event
		if len(bytes.TrimSpace(line)) == 0 || json.Unmarshal(line, &e) != nil || e.Phase == "" {
			continue
		}
		events = append(events, e)
	}
	return buildProgress(events)
}

func unixMS(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

// buildProgress folds the events into one view: the phases in the order
// they first appear (the plan), each with its last status.
func buildProgress(events []scan.Event) ScanProgressView {
	var v ScanProgressView
	index := map[string]int{}
	for _, e := range events {
		at := unixMS(e.At)
		if v.Started == 0 {
			v.Started = at
		}
		i, ok := index[e.Phase]
		if !ok {
			i = len(v.Phases)
			index[e.Phase] = i
			v.Phases = append(v.Phases, PhaseView{Phase: e.Phase, Status: scan.StatusPending})
		}
		p := &v.Phases[i]
		switch e.Status {
		case scan.StatusPending:
			continue
		case scan.StatusRunning:
			if p.Started == 0 {
				p.Started = at
			}
		case scan.StatusDone, scan.StatusSkipped, scan.StatusFailed:
			p.Ended = at
			p.Count = e.Count
		default:
			continue
		}
		p.Status, p.Detail = e.Status, e.Detail
	}
	v.Total = len(v.Phases)
	for _, p := range v.Phases {
		if ended(p.Status) {
			v.Done++
			v.Ended = max(v.Ended, p.Ended)
		}
	}
	if v.Done < v.Total {
		v.Ended = 0
	}
	return v
}

func ended(status string) bool {
	return status == scan.StatusDone || status == scan.StatusSkipped || status == scan.StatusFailed
}

// finish is the view of a scan whose process has exited at the given time:
// a phase still running was interrupted, and the scan ended then if it had
// not finished its plan.
func (v ScanProgressView) finish(at time.Time) ScanProgressView {
	v = v.clone()
	v.Active = false
	for i := range v.Phases {
		if v.Phases[i].Status == scan.StatusRunning {
			v.Phases[i].Status = "interrupted"
			v.Phases[i].Ended = at.UnixMilli()
		}
	}
	if v.Ended == 0 && v.Total > 0 {
		v.Ended = at.UnixMilli()
	}
	return v
}
