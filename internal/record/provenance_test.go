package record

import (
	"slices"
	"testing"
	"time"
)

func TestProvenanceRoundTrip(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	r, err := s.Begin(Meta{Project: "p", Kind: "verify", Source: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	info := Info{Commit: "abc1234def", Dirty: true, Version: "1.2.3", Network: "none"}
	tools := []ToolUse{{"node", "eslint", "9.1.0", "project"}, {"act", "ubuntu-latest", "catthehacker/ubuntu:act-latest", "pinned"}}
	if err := r.SetInfo(info); err != nil {
		t.Fatal(err)
	}
	if err := r.AddTools(tools); err != nil {
		t.Fatal(err)
	}
	r.Finish(0)
	p, err := s.Provenance(r.ID)
	if err != nil || !p.Recorded || p.Info != info || !slices.Equal(p.Tools, tools) {
		t.Fatalf("%+v %v", p, err)
	}
}

func TestProvenanceOldRun(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	r, _ := s.Begin(Meta{Project: "p"})
	r.Finish(0)
	if p, err := s.Provenance(r.ID); err != nil || p.Recorded || p.Tools != nil {
		t.Fatalf("%+v %v", p, err)
	}
}

func TestPruneDropsProvenance(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	r, _ := s.Begin(Meta{Project: "p"})
	r.SetInfo(Info{Commit: "abc"})
	r.AddTools([]ToolUse{{"go", "go", "go1.26", "path"}})
	r.Finish(0)
	if err := s.prune(time.Now().Add(keepRunsAge + time.Hour)); err != nil {
		t.Fatal(err)
	}
	var n int
	s.db.QueryRow(`SELECT (SELECT COUNT(*) FROM run_info) + (SELECT COUNT(*) FROM run_tools)`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d provenance rows left", n)
	}
}

func TestProvenanceReadOnlyOldDatabase(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	r, _ := s.Begin(Meta{Project: "p"})
	r.Finish(0)
	// A database written by a hugin-ci without the provenance tables.
	s.db.Exec(`DROP TABLE run_info; DROP TABLE run_tools`)
	s.Close()
	ro, err := OpenReadOnly(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer ro.Close()
	if p, err := ro.Provenance(r.ID); err != nil || p.Recorded {
		t.Fatalf("%+v %v", p, err)
	}
}
