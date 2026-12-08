package tests

import (
	"bytes"
	"cmp"
	"encoding/json"
	"io"
	"regexp"
	"slices"
	"sync"
)

type goEvent struct {
	Action  string
	Package string
	Test    string
	Output  string
}

type goTestID struct {
	pkg, name string
}

type goOutcome struct {
	id     goTestID
	failed bool
}

type goLog struct {
	bytes.Buffer
	order int
}

var goCachedSummary = regexp.MustCompile(`^ok[\t ]+\S+[\t ]+\(cached\)(?:[\t ]+coverage:[^\r\n]*)?[\t ]*\r?\n?$`)

// GoRenderer turns a go test -json stream into plain output and test results.
// A single renderer can receive writes from both stdout and stderr.
type GoRenderer struct {
	mu       sync.Mutex
	out      io.Writer
	partial  []byte
	logs     map[goTestID]*goLog
	nextLog  int
	outcomes []goOutcome
	cached   map[string]bool
	sawEvent bool
}

func NewGoRenderer(w io.Writer) *GoRenderer {
	return &GoRenderer{out: w, logs: make(map[goTestID]*goLog), cached: make(map[string]bool)}
}

func (r *GoRenderer) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	n := 0
	for len(p) > 0 {
		end := bytes.IndexByte(p, '\n')
		if end < 0 {
			r.partial = append(r.partial, p...)
			return n + len(p), nil
		}
		line := p[:end+1]
		if len(r.partial) > 0 {
			line = append(r.partial, line...)
			r.partial = nil
		}
		if err := r.renderLine(line); err != nil {
			return n, err
		}
		p = p[end+1:]
		n += end + 1
	}
	return n, nil
}

// Close renders a final line even if the process omitted the trailing newline.
func (r *GoRenderer) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.partial) > 0 {
		_ = r.renderLine(r.partial)
		r.partial = nil
	}
}

// Results returns completed test outcomes, excluding packages replayed from cache.
// The boolean reports whether the stream contained any Go events.
func (r *GoRenderer) Results() ([]Result, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var results []Result
	for _, outcome := range r.outcomes {
		if !r.cached[outcome.id.pkg] {
			results = append(results, Result{ID: outcome.id.pkg + "." + outcome.id.name, Failed: outcome.failed})
		}
	}
	return results, r.sawEvent
}

func (r *GoRenderer) renderLine(line []byte) error {
	var e goEvent
	if err := json.Unmarshal(line, &e); err == nil {
		switch e.Action {
		case "start", "run", "pause", "cont", "bench", "attr", "artifacts",
			"pass", "fail", "skip", "output", "build-output", "build-fail":
			r.sawEvent = true
			return r.renderEvent(e)
		}
	}
	_, err := r.out.Write(line)
	return err
}

func (r *GoRenderer) renderEvent(e goEvent) error {
	id := goTestID{e.Package, e.Test}
	switch e.Action {
	case "run":
		r.testLog(id)
	case "output", "build-output":
		if e.Test == "" {
			if e.Action == "output" && goCachedSummary.MatchString(e.Output) {
				r.cached[e.Package] = true
			}
			if e.Output != "PASS\n" {
				_, err := io.WriteString(r.out, e.Output)
				return err
			}
		} else if e.Output != "" {
			appendGoOutput(&r.testLog(id).Buffer, e.Output)
		}
	case "pass", "fail", "skip":
		if e.Test != "" {
			log := r.logs[id]
			delete(r.logs, id)
			if e.Action != "skip" {
				r.outcomes = append(r.outcomes, goOutcome{id: id, failed: e.Action == "fail"})
			}
			if e.Action == "fail" && log != nil {
				_, err := log.WriteTo(r.out)
				return err
			}
		} else if e.Action == "fail" {
			return r.flushPackage(e.Package)
		}
	}
	return nil
}

func (r *GoRenderer) testLog(id goTestID) *goLog {
	if log := r.logs[id]; log != nil {
		return log
	}
	log := &goLog{order: r.nextLog}
	r.nextLog++
	r.logs[id] = log
	return log
}

// A timeout can end a package without a final event for its running tests.
func (r *GoRenderer) flushPackage(pkg string) error {
	var pending []*goLog
	for id, log := range r.logs {
		if id.pkg == pkg {
			pending = append(pending, log)
			delete(r.logs, id)
		}
	}
	slices.SortFunc(pending, func(a, b *goLog) int { return cmp.Compare(a.order, b.order) })
	for _, log := range pending {
		if _, err := log.WriteTo(r.out); err != nil {
			return err
		}
	}
	return nil
}

// Keep only the last MiB so a verbose test cannot retain its entire log.
func appendGoOutput(log *bytes.Buffer, output string) {
	const limit = 1 << 20
	if len(output) >= limit {
		log.Reset()
		output = output[len(output)-limit:]
	} else if excess := log.Len() + len(output) - limit; excess > 0 {
		log.Next(excess)
	}
	log.WriteString(output)
}
