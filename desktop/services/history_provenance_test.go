package services

import (
	"testing"

	"github.com/Tefouet/hugin-ci/internal/record"
)

func TestDetailHasProvenance(t *testing.T) {
	dir := t.TempDir()
	h := NewHistory(dir, record.PIDAlive)
	r := begin(t, openWriter(t, dir), record.Meta{Project: "p", Kind: "verify"})
	if err := r.SetInfo(record.Info{Commit: "abc1234def", Dirty: true}); err != nil {
		t.Fatal(err)
	}
	if err := r.AddTools([]record.ToolUse{{Check: "node", Tool: "eslint", Version: "9.1.0", Source: "project"}}); err != nil {
		t.Fatal(err)
	}
	finish(t, r, 0)
	d, err := h.Detail(r.ID)
	if err != nil || !d.Provenance.Recorded || d.Provenance.Info.Commit != "abc1234def" || len(d.Provenance.Tools) != 1 {
		t.Fatalf("%+v %v", d.Provenance, err)
	}
}
