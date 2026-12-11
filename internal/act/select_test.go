package act

import (
	"slices"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/workflows"
)

func chain() workflows.File {
	return workflows.File{Name: "ci.yml", Jobs: []workflows.Job{
		{ID: "build"},
		{ID: "test", Needs: []string{"Build"}},
		{ID: "deploy", Needs: []string{"test"}},
		{ID: "lint"},
	}}
}

// act 0.2.99 plans "-j X" as X plus its transitive needs (checked 2026-12-10).
func TestSelectionTransitive(t *testing.T) {
	for job, want := range map[string][]string{
		"deploy": {"build", "test", "deploy"},
		"lint":   {"lint"},
		"":       {"build", "test", "deploy", "lint"},
	} {
		if got := (Workflow{File: chain(), Job: job}).Selection(); !slices.Equal(got, want) {
			t.Errorf("Job %q: %v, want %v", job, got, want)
		}
	}
}
