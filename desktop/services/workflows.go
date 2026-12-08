package services

import (
	"context"
	"errors"
	"path/filepath"
	"slices"

	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/watch"
	"github.com/Tefouet/hugin-ci/internal/workflows"
)

type Workflows struct{}

type WorkflowsView struct{ Files []FileView }

type FileView struct {
	File       workflows.File
	Columns    [][]string
	Unresolved []string
	JobIssues  map[string][]workflows.Issue
	FileIssues []workflows.Issue
}

func (Workflows) Load(root string) (WorkflowsView, error) {
	files, err := workflows.Describe(root)
	if err != nil {
		return WorkflowsView{}, errors.New(i18n.T("act.err.read", err))
	}
	issues, err := workflows.Lint(root)
	if err != nil {
		return WorkflowsView{}, errors.New(i18n.T("act.err.read", err))
	}
	byJob, byFile := workflows.Attach(files, issues)
	view := WorkflowsView{Files: make([]FileView, 0, len(files))}
	for _, file := range files {
		columns, unresolved := workflows.Layout(file.Jobs)
		view.Files = append(view.Files, FileView{
			File: file, Columns: columns, Unresolved: unresolved,
			JobIssues: byJob[file.Name], FileIssues: byFile[file.Name],
		})
	}
	return view, nil
}

func jobIDs(file workflows.File) []string {
	ids := make([]string, len(file.Jobs))
	for i, job := range file.Jobs {
		ids[i] = job.ID
	}
	slices.Sort(ids)
	return ids
}

// History records the job IDs but not the workflow filename. Only infer a
// filename when those IDs identify a single workflow in the repository.
func (Workflows) MatchRun(root, file, own string, live LiveState) string {
	if own != "" {
		return own
	}
	if len(live.Running)+len(live.Recent) == 0 {
		return ""
	}
	files, err := workflows.Describe(root)
	if err != nil {
		return ""
	}
	var ids []string
	for _, f := range files {
		if f.Name == file {
			ids = jobIDs(f)
			break
		}
	}
	if len(ids) == 0 {
		return ""
	}
	for _, f := range files {
		if f.Name != file && len(f.Jobs) == len(ids) && slices.Equal(jobIDs(f), ids) {
			return ""
		}
	}
	project := filepath.Base(root)
	branch := (gitx.Repo{Root: root}).Branch(context.Background())
	if branch == "" {
		return ""
	}
	var newest watch.RunView
	for _, runs := range [][]watch.RunView{live.Running, live.Recent} {
		for _, r := range runs {
			if r.Kind != "workflow" || r.Project != project || r.Branch != branch || len(r.Checks) != len(ids) {
				continue
			}
			checks := make([]string, len(r.Checks))
			for i, c := range r.Checks {
				checks[i] = c.ID
			}
			slices.Sort(checks)
			if slices.Equal(ids, checks) && (newest.ID == "" || r.Started.After(newest.Started)) {
				newest = r
			}
		}
	}
	return newest.ID
}
