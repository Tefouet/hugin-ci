// Package services provides the desktop app's read-only views of recorded runs.
package services

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/record"
	"github.com/Tefouet/hugin-ci/internal/watch"
)

// LiveState is a read-only snapshot shared by the window and the tray.
type LiveState struct {
	NoHistory       bool
	Error           string
	Running, Recent []watch.RunView
}

type Live struct {
	mu          sync.Mutex
	dataDir     string
	alive       func(int) bool
	now         func() time.Time
	store       *record.Store
	file        os.FileInfo
	current     LiveState
	initialized bool
}

func NewLive(dataDir string, alive func(int) bool, now func() time.Time) *Live {
	return &Live{dataDir: dataDir, alive: alive, now: now}
}

func (l *Live) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.closeStore()
}

func (l *Live) closeStore() error {
	if l.store == nil {
		return nil
	}
	err := l.store.Close()
	l.store = nil
	l.file = nil
	return err
}

func (l *Live) Current() LiveState {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.current
}

func (l *Live) Tick() (LiveState, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	state, err := l.read()
	if err != nil {
		l.closeStore()
		if errors.Is(err, record.ErrNoHistory) {
			state.NoHistory = true
		} else {
			state.Error = i18n.T("app.err.history", err)
		}
	}
	prev := l.current
	changed := !l.initialized || prev.NoHistory != state.NoHistory || prev.Error != state.Error ||
		!slices.EqualFunc(prev.Running, state.Running, sameRun) || !slices.EqualFunc(prev.Recent, state.Recent, sameRun)
	l.current = state
	l.initialized = true
	return state, changed
}

func (l *Live) read() (LiveState, error) {
	if l.dataDir == "" {
		return LiveState{}, errors.New(i18n.T("record.err.nodatadir"))
	}
	file, err := os.Stat(filepath.Join(l.dataDir, "history.db"))
	if errors.Is(err, os.ErrNotExist) {
		return LiveState{}, record.ErrNoHistory
	}
	if err != nil {
		return LiveState{}, err
	}
	if l.store != nil && !os.SameFile(l.file, file) {
		if err := l.closeStore(); err != nil {
			return LiveState{}, err
		}
	}
	if l.store == nil {
		s, err := record.OpenReadOnly(l.dataDir)
		if err != nil {
			return LiveState{}, err
		}
		l.store = s
		l.file = file
	}
	now := l.now()
	runs, err := l.store.Active("", watch.FinishedQuery, now)
	if err != nil {
		return LiveState{}, err
	}
	ids := make([]string, len(runs))
	for i, run := range runs {
		ids[i] = run.ID
	}
	events, err := l.store.Events(ids)
	if err != nil {
		return LiveState{}, err
	}
	s := watch.Build(runs, events, now, l.alive)
	return LiveState{Running: s.Running, Recent: s.Recent}, nil
}

// Elapsed values advance on every tick. Only recorded times and states
// identify changes that need to reach the window and tray.
func sameRun(a, b watch.RunView) bool {
	return a.ID == b.ID && a.State == b.State && a.End.Equal(b.End) &&
		slices.EqualFunc(a.Checks, b.Checks, func(a, b watch.CheckView) bool {
			return a.ID == b.ID && a.Status == b.Status && a.Started.Equal(b.Started) && (!a.Final || a.Elapsed == b.Elapsed)
		})
}
