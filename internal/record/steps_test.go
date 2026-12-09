package record

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func TestStepsFileLazyCappedAndPruned(t *testing.T) {
	s := openStore(t)
	plain, err := s.Begin(Meta{Project: "p", Kind: "verify"})
	if err != nil {
		t.Fatal(err)
	}
	if err := plain.Finish(0); err != nil {
		t.Fatal(err)
	}
	path, err := s.StepsPath(plain.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a run without steps created a steps file: %v", err)
	}

	r, err := s.Begin(Meta{Project: "p", Kind: "workflow"})
	if err != nil {
		t.Fatal(err)
	}
	line := `{"job":"a","step":"s","msg":"` + strings.Repeat("x", 1000) + "\"}\n"
	for i := 0; i < stepsLimit/len(line)+10; i++ {
		r.Steps().Write([]byte(line))
	}
	if err := r.Finish(0); err != nil {
		t.Fatal(err)
	}
	r.Steps().Write([]byte(line)) // after Finish: ignored, no panic
	path, _ = s.StepsPath(r.ID)
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) > stepsLimit+len(stepsMarker) || !strings.HasSuffix(string(b), stepsMarker) ||
		strings.Count(string(b), stepsMarker) != 1 {
		t.Fatalf("steps file of %d bytes, tail %q", len(b), b[max(0, len(b)-60):])
	}
	// Every line before the marker is whole.
	for _, l := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		if l != strings.TrimSuffix(line, "\n") && l+"\n" != stepsMarker {
			t.Fatalf("cut line %q", l[:min(len(l), 40)])
		}
	}

	if _, err := s.StepsPath("unknown"); !errors.Is(err, ErrNoRun) {
		t.Fatalf("unknown run: %v", err)
	}

	// Pruning a run removes its steps file with its log.
	if _, err := s.db.Exec(`UPDATE runs SET started=? WHERE id=?`, unix(time.Now().Add(-2*keepRunsAge)), r.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.prune(time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("pruned run kept its steps file: %v", err)
	}
}
