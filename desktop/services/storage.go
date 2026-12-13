package services

import (
	"context"
	"errors"

	"github.com/Tefouet/hugin-ci/internal/act"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/record"
)

// The items of the Storage screen.
const (
	StorageWorkflows = "workflows" // package and tool volumes, act's caches
	StorageHistory   = "history"   // finished runs and their logs
	StorageResults   = "results"   // remembered passing checks
	StorageImages    = "images"    // the pinned runner images
)

// StorageView is what each item keeps. Docker volumes and images have no
// cheap size: the screen names them instead.
type StorageView struct {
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

func NewStorage(dataDir string, alive func(int) bool) *Storage {
	return &Storage{dataDir, alive, act.WorkflowCacheBytes, act.PurgeWorkflowCaches, act.PurgeRunnerImages}
}

func (s *Storage) View() (StorageView, error) {
	v := StorageView{WorkflowBytes: s.workflowBytes(), Images: act.RunnerImages()}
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
		return errors.New(i18n.T("app.storage.running"))
	}
	switch item {
	case StorageHistory:
		_, err = store.ClearHistory()
	case StorageResults:
		_, err = store.ClearPassed()
	case StorageWorkflows:
		err = s.purgeWorkflows(ctx)
	case StorageImages:
		err = s.purgeImages(ctx)
	default:
		return errors.New(i18n.T("app.storage.unknown", item))
	}
	if errors.Is(err, act.ErrInUse) {
		return errors.New(i18n.T("app.storage.inuse"))
	}
	return err
}
