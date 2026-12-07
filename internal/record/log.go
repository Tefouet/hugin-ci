package record

import (
	"io"
	"os"
	"sync"
)

const (
	logLimit  = 1 << 20
	logMarker = "\n[log limit reached: 1 MiB]\n"
)

// cappedLog writes the first logLimit bytes to f, then the marker once, then
// discards. Write always reports len(p), nil so a broken log never disturbs
// the process whose output it records.
type cappedLog struct {
	mu      sync.Mutex
	f       *os.File
	written int
	done    bool
}

var _ io.Writer = (*cappedLog)(nil)

func (l *cappedLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f == nil || l.done {
		return len(p), nil
	}
	room := logLimit - l.written
	if len(p) <= room {
		l.f.Write(p)
		l.written += len(p)
		return len(p), nil
	}
	l.f.Write(p[:room])
	l.f.WriteString(logMarker)
	l.written = logLimit
	l.done = true
	return len(p), nil
}

func (l *cappedLog) close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f != nil {
		l.f.Close()
		l.f = nil
	}
}
