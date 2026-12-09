package services

import (
	"errors"
	"os"

	"github.com/Tefouet/hugin-ci/internal/act"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/record"
)

// StepsView is the step tree of a workflow run. Missing means the run has no
// steps file: it predates the step view, recorded no step, or was pruned.
// The view then falls back to the flat log.
type StepsView struct {
	Missing bool
	Steps   act.Steps
}

// Steps reads a run's steps file whole. The file is capped like the log, so
// a full read on each poll stays cheap and needs no offset bookkeeping.
func (h *History) Steps(id string) (StepsView, error) {
	s, err := record.OpenReadOnly(h.dataDir)
	if err != nil {
		return StepsView{}, historyError(err)
	}
	defer s.Close()
	path, err := s.StepsPath(id)
	if errors.Is(err, record.ErrNoRun) {
		return StepsView{Missing: true}, nil
	}
	if err != nil {
		return StepsView{}, historyError(err)
	}
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return StepsView{Missing: true}, nil
	}
	if err != nil {
		return StepsView{}, errors.New(i18n.T("app.err.log", err))
	}
	defer f.Close()
	return StepsView{Steps: act.ReadSteps(f)}, nil
}
