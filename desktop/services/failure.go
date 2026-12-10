package services

import (
	"errors"
	"os"

	"github.com/Tefouet/hugin-ci/internal/act"
	"github.com/Tefouet/hugin-ci/internal/failsum"
	"github.com/Tefouet/hugin-ci/internal/record"
)

// Failure says why a run failed, from its log and, for a workflow, its steps
// file. root is the project's root, so absolute paths in the log resolve to
// project files; "" keeps only the relative ones. A run that did not fail, a
// missing run or a missing log gives an empty summary.
func (h *History) Failure(id, root string) (failsum.Summary, error) {
	s, err := record.OpenReadOnly(h.dataDir)
	if errors.Is(err, record.ErrNoHistory) {
		return failsum.Summary{}, nil
	}
	if err != nil {
		return failsum.Summary{}, historyError(err)
	}
	defer s.Close()
	r, err := s.Run(id)
	if errors.Is(err, record.ErrNoRun) {
		return failsum.Summary{}, nil
	}
	if err != nil {
		return failsum.Summary{}, historyError(err)
	}
	return runFailure(s, r, root), nil
}

// runFailure summarises a finished run read through s; it is empty unless
// the run failed.
func runFailure(s *record.Store, r record.RunInfo, root string) failsum.Summary {
	if r.State(record.PIDAlive) != "failed" {
		return failsum.Summary{}
	}
	path, err := s.LogPath(r.ID)
	if err != nil {
		return failsum.Summary{}
	}
	log, err := os.Open(path)
	if err != nil {
		return failsum.Summary{}
	}
	defer log.Close()
	var steps *act.Steps
	if r.Kind == "workflow" {
		if path, err := s.StepsPath(r.ID); err == nil {
			if f, err := os.Open(path); err == nil {
				defer f.Close()
				st := act.ReadSteps(f)
				steps = &st
			}
		}
	}
	sum := failsum.ForRun(r.Kind, true, log, steps, root)
	if root != "" {
		keepExistingPaths(sum, root)
	}
	return sum
}

// keepExistingPaths clears the location of every line whose path is not a
// file of the project: "registry.npmjs.org:443" reads like one, and a
// Turborepo task prints paths relative to its package, not to root.
func keepExistingPaths(sum failsum.Summary, root string) {
	for _, u := range sum.Units {
		for i := range u.Lines {
			l := &u.Lines[i]
			if l.Path == "" {
				continue
			}
			if _, err := SourcePath(root, l.Path); err != nil {
				l.Path, l.Line, l.Col = "", 0, 0
			}
		}
	}
}
