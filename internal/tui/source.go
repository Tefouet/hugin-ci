package tui

import (
	"context"
	"time"

	"github.com/Tefouet/hugin-ci/internal/record"
	"github.com/Tefouet/hugin-ci/internal/watch"
)

// History reads the recorded runs. Every method may return
// record.ErrNoHistory when nothing was recorded yet.
type History interface {
	Runs(q record.HistoryQuery) ([]record.RunInfo, error)
	Run(id string) (record.RunInfo, error)
	Events(id string) ([]record.Event, error)
	Provenance(id string) (record.Provenance, error)
	LogPath(id string) (string, error)
	StepsPath(id string) (string, error)
	// Live returns what hugin-ci watch shows: running and recent runs with
	// their events.
	Live(now time.Time) ([]record.RunInfo, []record.Event, error)
}

// Launcher starts hugin-ci itself with args, in dir.
type Launcher interface {
	Start(ctx context.Context, dir string, args []string) (Proc, error)
}

// Proc is a started run. Lines carries its output, line by line, and is
// closed before Done delivers the exit code.
type Proc interface {
	Lines() <-chan string
	Done() <-chan int
	Interrupt() error
	Kill() error
}

// Options configure the screen.
type Options struct {
	Dir      string // where hugin-ci was started
	Root     string // git root of Dir; empty outside a repository
	Project  string
	Branch   string
	Color    bool
	Anim     bool
	History  History
	Launcher Launcher
	Now      func() time.Time
}

// StoreHistory reads the history kept in dataDir.
func StoreHistory(dataDir string) History { return storeHistory{dir: dataDir} }

// storeHistory opens the history read-only for each call, so runs recorded
// by other processes show up and a missing database is not an error.
type storeHistory struct{ dir string }

func (h storeHistory) with(f func(*record.Store) error) error {
	s, err := record.OpenReadOnly(h.dir)
	if err != nil {
		return err
	}
	defer s.Close()
	return f(s)
}

func (h storeHistory) Runs(q record.HistoryQuery) (runs []record.RunInfo, err error) {
	err = h.with(func(s *record.Store) error {
		runs, _, err = s.History(q, record.PIDAlive)
		return err
	})
	return runs, err
}

func (h storeHistory) Run(id string) (r record.RunInfo, err error) {
	err = h.with(func(s *record.Store) error { r, err = s.Run(id); return err })
	return r, err
}

func (h storeHistory) Events(id string) (ev []record.Event, err error) {
	err = h.with(func(s *record.Store) error { ev, err = s.RunEvents(id); return err })
	return ev, err
}

func (h storeHistory) Provenance(id string) (p record.Provenance, err error) {
	err = h.with(func(s *record.Store) error { p, err = s.Provenance(id); return err })
	return p, err
}

func (h storeHistory) LogPath(id string) (p string, err error) {
	err = h.with(func(s *record.Store) error { p, err = s.LogPath(id); return err })
	return p, err
}

func (h storeHistory) StepsPath(id string) (p string, err error) {
	err = h.with(func(s *record.Store) error { p, err = s.StepsPath(id); return err })
	return p, err
}

func (h storeHistory) Live(now time.Time) (runs []record.RunInfo, events []record.Event, err error) {
	err = h.with(func(s *record.Store) error {
		if runs, err = s.Active("", watch.FinishedQuery, now); err != nil {
			return err
		}
		ids := make([]string, len(runs))
		for i, r := range runs {
			ids[i] = r.ID
		}
		events, err = s.Events(ids)
		return err
	})
	return runs, events, err
}
