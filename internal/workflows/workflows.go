// Package workflows describes and lints GitHub Actions workflows.
package workflows

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/rhysd/actionlint"
)

const workflowDir = ".github/workflows"

// Issue is one problem found in a workflow file.
type Issue struct {
	File      string // path relative to the repo root, forward slashes
	Line, Col int
	Message   string
	Kind      string
}

// files lists the *.yml and *.yaml files directly in .github/workflows, sorted.
func files(root string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(root, workflowDir))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if n := e.Name(); strings.HasSuffix(n, ".yml") || strings.HasSuffix(n, ".yaml") {
			names = append(names, n)
		}
	}
	return names, nil // os.ReadDir returns entries sorted by name.
}

// Present reports whether root has at least one workflow file.
func Present(root string) bool {
	names, _ := files(root)
	return len(names) > 0
}

// Lint checks every workflow of root. It returns nil, nil when there are none.
// Shellcheck and pyflakes are left empty so external tools never run.
func Lint(root string) ([]Issue, error) {
	names, _ := files(root)
	if len(names) == 0 {
		return nil, nil
	}
	paths := make([]string, len(names))
	for i, n := range names {
		paths[i] = filepath.Join(root, workflowDir, n)
	}
	linter, err := actionlint.NewLinter(io.Discard, &actionlint.LinterOptions{WorkingDir: root})
	if err != nil {
		return nil, err
	}
	errs, err := linter.LintFiles(paths, nil)
	if err != nil {
		return nil, err
	}
	var issues []Issue
	for _, e := range errs {
		issues = append(issues, Issue{File: relative(root, e.Filepath), Line: e.Line, Col: e.Column, Message: e.Message, Kind: e.Kind})
	}
	sort.SliceStable(issues, func(i, j int) bool {
		a, b := issues[i], issues[j]
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.Col < b.Col
	})
	return issues, nil
}

func relative(root, p string) string {
	if filepath.IsAbs(p) {
		if r, err := filepath.Rel(root, p); err == nil {
			p = r
		}
	}
	return filepath.ToSlash(p)
}
