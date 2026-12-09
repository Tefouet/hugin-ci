package record

import (
	"io"
	"os"
	"path/filepath"
	"sync"
)

// stepsMarker ends a steps file that reached stepsLimit. Readers skip what
// does not parse, so the marker is a JSON line of its own.
const stepsMarker = "{\"truncated\":true}\n"

// stepsLimit is a hard stop. The writer (act) already keeps only the step
// structure past 1 MiB of output, so a run reaches this only with thousands
// of steps.
const stepsLimit = 4 * logLimit

func (s *Store) stepsFile(id string) string {
	return filepath.Join(s.dir, "logs", id+".steps.jsonl")
}

// stepsLog writes whole lines to a run's steps file, created on the first
// write so that only runs that report steps (act) have one. Like the log,
// it never fails the writer: a lost steps file only hides the step view.
type stepsLog struct {
	mu      sync.Mutex
	path    string
	f       *os.File
	written int
	done    bool
}

var _ io.Writer = (*stepsLog)(nil)

// Write takes one complete line. A line that would cross stepsLimit is
// dropped, with the marker written once in its place.
func (l *stepsLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.done {
		return len(p), nil
	}
	if l.f == nil {
		f, err := os.OpenFile(l.path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o600)
		if err != nil {
			l.done = true
			return len(p), nil
		}
		l.f = f
	}
	if l.written+len(p) > stepsLimit {
		l.f.WriteString(stepsMarker)
		l.done = true
		return len(p), nil
	}
	l.f.Write(p)
	l.written += len(p)
	return len(p), nil
}

func (l *stepsLog) close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f != nil {
		l.f.Close()
		l.f = nil
	}
	l.done = true
}

// Steps returns the writer of the run's steps file (see act.StepLine).
func (r *Run) Steps() io.Writer { return r.steps }

// StepsPath returns the steps file of a known run. The file exists only for
// runs that recorded steps.
func (s *Store) StepsPath(id string) (string, error) {
	if _, err := s.LogPath(id); err != nil {
		return "", err
	}
	return s.stepsFile(id), nil
}
