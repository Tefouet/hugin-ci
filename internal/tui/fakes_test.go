package tui

import (
	"context"
	"time"

	"github.com/Tefouet/hugin-ci/internal/record"
)

type fakeHistory struct {
	runs       []record.RunInfo
	events     map[string][]record.Event
	logs       map[string]string // id → log path
	steps      map[string]string // id → steps path
	err        error
	queries    []record.HistoryQuery
	liveEvents []record.Event
	provenance map[string]record.Provenance
}

func (h *fakeHistory) Provenance(id string) (record.Provenance, error) { return h.provenance[id], nil }

func (h *fakeHistory) Live(time.Time) ([]record.RunInfo, []record.Event, error) {
	if h.err != nil {
		return nil, nil, h.err
	}
	return h.runs, h.liveEvents, nil
}

func (h *fakeHistory) Runs(q record.HistoryQuery) ([]record.RunInfo, error) {
	h.queries = append(h.queries, q)
	if h.err != nil {
		return nil, h.err
	}
	return h.runs, nil
}

func (h *fakeHistory) Run(id string) (record.RunInfo, error) {
	if h.err != nil {
		return record.RunInfo{}, h.err
	}
	for _, r := range h.runs {
		if r.ID == id {
			return r, nil
		}
	}
	return record.RunInfo{}, record.ErrNoHistory
}

func (h *fakeHistory) Events(id string) ([]record.Event, error) { return h.events[id], h.err }

func (h *fakeHistory) LogPath(id string) (string, error) {
	if p, ok := h.logs[id]; ok {
		return p, nil
	}
	return "", record.ErrNoHistory
}

func (h *fakeHistory) StepsPath(id string) (string, error) {
	if p, ok := h.steps[id]; ok {
		return p, nil
	}
	return "", record.ErrNoHistory
}

type fakeLauncher struct {
	starts []fakeStart
	err    error
	procs  []*fakeProc
}

type fakeStart struct {
	dir  string
	args []string
}

func (l *fakeLauncher) Start(_ context.Context, dir string, args []string) (Proc, error) {
	l.starts = append(l.starts, fakeStart{dir, args})
	if l.err != nil {
		return nil, l.err
	}
	p := &fakeProc{lines: make(chan string, 1000), done: make(chan int, 1)}
	l.procs = append(l.procs, p)
	return p, nil
}

type fakeProc struct {
	lines       chan string
	done        chan int
	interrupted int
	killed      int
}

func (p *fakeProc) Lines() <-chan string { return p.lines }
func (p *fakeProc) Done() <-chan int     { return p.done }
func (p *fakeProc) Interrupt() error     { p.interrupted++; return nil }
func (p *fakeProc) Kill() error          { p.killed++; return nil }
