package services

import (
	"io"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/record"
)

func TestStepsView(t *testing.T) {
	dir := t.TempDir()
	store := openWriter(t, dir)
	h := NewHistory(dir, record.PIDAlive)

	if v, err := h.Steps("unknown"); err != nil || !v.Missing {
		t.Fatalf("unknown run: %+v, %v", v, err)
	}
	plain := begin(t, store, record.Meta{Kind: "verify"})
	finish(t, plain, 0)
	if v, err := h.Steps(plain.ID); err != nil || !v.Missing {
		t.Fatalf("run without steps: %+v, %v", v, err)
	}

	r := begin(t, store, record.Meta{Kind: "workflow"})
	io.WriteString(r.Steps(), `{"job":"a","variant":"CI/a","step":"Set up job","msg":"⭐ Run Set up job"}`+"\n")
	// While the run is active, a poll sees the steps written so far.
	v, err := h.Steps(r.ID)
	if err != nil || v.Missing || len(v.Steps.Jobs) != 1 || v.Steps.Jobs[0].Variants[0].Steps[0].Result != "" {
		t.Fatalf("running: %+v, %v", v, err)
	}
	io.WriteString(r.Steps(), `{"job":"a","variant":"CI/a","step":"Set up job","result":"success","msg":"done"}`+"\n")
	finish(t, r, 0)
	v, err = h.Steps(r.ID)
	if err != nil || v.Steps.Jobs[0].Variants[0].Steps[0].Result != "success" {
		t.Fatalf("finished: %+v, %v", v, err)
	}
}
