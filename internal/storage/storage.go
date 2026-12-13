// Package storage measures and purges what hugin-ci and act keep between
// runs, for the CLI's storage command and the app's Storage screen.
package storage

import (
	"context"
	"errors"

	"github.com/Tefouet/hugin-ci/internal/act"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/record"
)

// The items, in the order they are shown.
const (
	Workflows = "workflows" // package and tool volumes, act's caches
	History   = "history"   // finished runs and their logs
	Results   = "results"   // remembered passing checks
	Images    = "images"    // the pinned runner images
)

// Items lists the items in the order they are shown.
var Items = []string{Workflows, History, Results, Images}

// View is what each item keeps. Docker volumes and images have no
// cheap size: the screen names them instead.
type View struct {
	WorkflowBytes int64
	Runs          int
	LogBytes      int64
	Passed        int
	Images        []string
	Running       bool // a run is going: purges wait
}

// Storage measures and purges what hugin-ci keeps between runs.
type Storage struct {
	dataDir        string
	alive          func(int) bool
	workflowBytes  func() int64
	purgeWorkflows func(context.Context) error
	purgeImages    func(context.Context) error
}

func New(dataDir string, alive func(int) bool) *Storage {
	return &Storage{dataDir, alive, act.WorkflowCacheBytes, act.PurgeWorkflowCaches, act.PurgeRunnerImages}
}

func (s *Storage) View() (View, error) {
	v := View{WorkflowBytes: s.workflowBytes(), Images: act.RunnerImages()}
	store, err := record.Open(s.dataDir)
	if err != nil {
		return v, err
	}
	defer store.Close()
	u, err := store.Usage()
	v.Runs, v.LogBytes, v.Passed = u.Runs, u.LogBytes, u.Passed
	v.Running = store.Running(s.alive)
	return v, err
}

// Purge empties one item. Nothing is purged while a run is going: it may
// be using the caches, and its record is being written.
func (s *Storage) Purge(ctx context.Context, item string) error {
	store, err := record.Open(s.dataDir)
	if err != nil {
		return err
	}
	defer store.Close()
	if store.Running(s.alive) {
		return errors.New(i18n.T("storage.running"))
	}
	switch item {
	case History:
		_, err = store.ClearHistory()
	case Results:
		_, err = store.ClearPassed()
	case Workflows:
		err = s.purgeWorkflows(ctx)
	case Images:
		err = s.purgeImages(ctx)
	default:
		return errors.New(i18n.T("storage.unknown", item))
	}
	if errors.Is(err, act.ErrInUse) {
		return errors.New(i18n.T("storage.inuse"))
	}
	return err
}
