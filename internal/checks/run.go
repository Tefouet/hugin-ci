package checks

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	"github.com/Tefouet/hugin-ci/internal/i18n"
)

// Result is the outcome of one check with its measured duration.
type Result struct {
	Check    Check
	Outcome  Outcome
	Duration time.Duration
}

// Report holds the results of a run, in the order of the input checks.
type Report struct{ Results []Result }

// Blocking reports whether the run must stop the git operation: any Failed
// check, and with strict also any NotRun check. Skipped never blocks.
func (r Report) Blocking(strict bool) bool {
	for _, res := range r.Results {
		switch res.Outcome.Status {
		case Failed:
			return true
		case NotRun:
			if strict {
				return true
			}
		}
	}
	return false
}

// spillThreshold is the size above which a check's output moves from memory
// to a temporary file.
var spillThreshold = 4 << 20

// spillBuffer collects one check's output, safe for the concurrent writes of
// a subprocess's stdout and stderr copiers. It keeps up to spillThreshold
// bytes in memory, then moves everything to a temporary file in
// os.TempDir(). If the file cannot be created, it stays in memory.
type spillBuffer struct {
	mu   sync.Mutex
	buf  bytes.Buffer
	file *os.File
	last byte // last byte written, 0 when empty
	n    int64
}

func (b *spillBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(p) == 0 {
		return 0, nil
	}
	b.n += int64(len(p))
	b.last = p[len(p)-1]
	if b.file == nil && b.buf.Len()+len(p) > spillThreshold {
		if f, err := os.CreateTemp("", "hugin-ci-check-*.log"); err == nil {
			if _, err := f.Write(b.buf.Bytes()); err == nil {
				b.file = f
				b.buf = bytes.Buffer{}
			} else {
				f.Close()
				os.Remove(f.Name())
			}
		}
	}
	if b.file != nil {
		if _, err := b.file.Write(p); err != nil {
			return 0, err
		}
		return len(p), nil
	}
	return b.buf.Write(p)
}

// writeTo copies the collected output to w.
func (b *spillBuffer) writeTo(w io.Writer) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.file == nil {
		_, _ = w.Write(b.buf.Bytes())
		return
	}
	if _, err := b.file.Seek(0, io.SeekStart); err == nil {
		_, _ = io.Copy(w, b.file)
	}
}

// close removes the temporary file, if any.
func (b *spillBuffer) close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.file != nil {
		b.file.Close()
		os.Remove(b.file.Name())
		b.file = nil
	}
}

// RunAll starts every check at once. A start line is written to out as each
// check begins; each check then writes into its own buffer and, when it ends,
// its block (header, output, status line) is written whole to out, so blocks
// are contiguous and appear in completion order. onEvent, which may be nil,
// receives Started when a check begins and then its final status with its
// reason; it may be called from several goroutines at once.
// A panicking check is reported as Failed.
func RunAll(ctx context.Context, cs []Check, out io.Writer, onEvent func(id string, st Status, reason string)) Report {
	results := make([]Result, len(cs))
	var outMu sync.Mutex
	var wg sync.WaitGroup
	for i, c := range cs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			outMu.Lock()
			fmt.Fprintln(out, i18n.T("checks.started", c.Title))
			outMu.Unlock()
			if onEvent != nil {
				onEvent(c.ID, Started, "")
			}
			buf := &spillBuffer{}
			defer buf.close()
			start := time.Now()
			o := runOne(ctx, c, buf)
			d := time.Since(start)
			results[i] = Result{Check: c, Outcome: o, Duration: d}

			outMu.Lock()
			writeBlock(out, c, o, d, buf)
			outMu.Unlock()
			if onEvent != nil {
				onEvent(c.ID, o.Status, o.Reason)
			}
		}()
	}
	wg.Wait()
	return Report{Results: results}
}

func runOne(ctx context.Context, c Check, w io.Writer) (o Outcome) {
	defer func() {
		if r := recover(); r != nil {
			o = Outcome{Status: Failed, Reason: i18n.T("checks.err.panic", r)}
		}
	}()
	return c.Run(ctx, w)
}

func writeBlock(out io.Writer, c Check, o Outcome, d time.Duration, buf *spillBuffer) {
	fmt.Fprintf(out, "── %s\n", c.Title)
	buf.writeTo(out)
	buf.mu.Lock()
	needNL := buf.n > 0 && buf.last != '\n'
	buf.mu.Unlock()
	tail := statusLine(o, d) + "\n"
	if needNL {
		tail = "\n" + tail
	}
	_, _ = io.WriteString(out, tail)
}

func statusLine(o Outcome, d time.Duration) string {
	dur := d.Round(100 * time.Millisecond).String()
	switch o.Status {
	case Passed:
		if o.Reason != "" {
			return i18n.T("checks.status.passed.reason", o.Reason, dur)
		}
		return i18n.T("checks.status.passed", dur)
	case Cached:
		return i18n.T("checks.status.cached", dur)
	case Skipped:
		if o.Reason == "" {
			return i18n.T("checks.status.skipped", dur)
		}
		return i18n.T("checks.status.skipped.reason", o.Reason, dur)
	case NotRun:
		if o.Reason == "" {
			return i18n.T("checks.status.notrun", dur)
		}
		return i18n.T("checks.status.notrun.reason", o.Reason, dur)
	default:
		if o.Reason == "" {
			return i18n.T("checks.status.failed", dur)
		}
		return i18n.T("checks.status.failed.reason", o.Reason, dur)
	}
}
