package act

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/Tefouet/hugin-ci/internal/workflows"
)

// StepLine is one line of a run's steps file: an act JSON line about a step,
// reduced to what the run view shows. A line with only Truncated set marks
// the point where the file reached its size cap.
type StepLine struct {
	T         string         `json:"t,omitempty"`
	Job       string         `json:"job,omitempty"`
	Caller    string         `json:"caller,omitempty"`
	Variant   string         `json:"variant,omitempty"`
	Matrix    map[string]any `json:"matrix,omitempty"`
	Stage     string         `json:"stage,omitempty"`
	Step      string         `json:"step,omitempty"`
	ID        string         `json:"id,omitempty"`
	Result    string         `json:"result,omitempty"`
	NS        int64          `json:"ns,omitempty"`
	Raw       bool           `json:"raw,omitempty"`
	Msg       string         `json:"msg,omitempty"`
	Truncated bool           `json:"truncated,omitempty"`
}

// stepLine reduces an act line about a step. Lines about the run itself, or
// about a job without a step, belong to the flat log only.
func (l Line) stepLine() (StepLine, bool) {
	if !l.JSON || l.JobID == "" || l.Step == "" {
		return StepLine{}, false
	}
	return StepLine{
		T: l.Time, Job: l.JobID, Variant: l.Job, Matrix: l.Matrix,
		Stage: l.Stage, Step: l.Step, ID: stepID(l.StepID), Result: l.StepResult,
		NS: nanoseconds(l.ExecutionTime), Raw: l.RawOutput, Msg: l.Msg,
	}, true
}

// stepID joins act's stepID array ("0", or "1", "2" for composite actions).
// It is read leniently: a type act changes must not turn the line into text.
func stepID(raw json.RawMessage) string {
	var parts []any
	if json.Unmarshal(raw, &parts) != nil {
		return ""
	}
	ids := make([]string, 0, len(parts))
	for _, p := range parts {
		ids = append(ids, fmt.Sprint(p))
	}
	return strings.Join(ids, ".")
}

func nanoseconds(raw json.RawMessage) int64 {
	var n json.Number
	if json.Unmarshal(raw, &n) != nil {
		return 0
	}
	if i, err := n.Int64(); err == nil {
		return i
	}
	if f, err := n.Float64(); err == nil {
		return int64(f)
	}
	return 0
}

// Steps is the step tree of one run, in the order act reported it.
type Steps struct {
	Jobs      []StepJob
	Truncated bool
}

// StepJob holds the variants of one workflow job: one for a plain job, one
// per matrix combination otherwise. Caller is set on a job of a called
// (reusable) workflow: the ID of the calling job in the run's own workflow.
type StepJob struct {
	ID       string
	Caller   string
	Variants []StepVariant
}

type StepVariant struct {
	// Name is act's display text, unique per variant ("CI/test-2").
	Name string
	// Label describes the matrix values ("flavor: bad"), empty without matrix.
	Label string
	Steps []Step
}

type Step struct {
	Name, Stage string
	// Result is act's stepResult: success, failure or skipped. Empty while
	// the step runs, or when act stopped before reporting it.
	Result string
	// Start is the time of the step's first line (RFC 3339), when known.
	Start string
	// DurationMS comes from act's executionTime, or else spans the step's
	// first and last lines.
	DurationMS int64
	Lines      []StepOutput
}

// StepOutput is a line of a step's log. Raw lines are the step's own output;
// the others are act's messages about the step.
type StepOutput struct {
	Text string
	Raw  bool
}

// ReadSteps builds the step tree from a steps file. Lines that do not parse
// (a line cut at the cap, a write interrupted by a crash) are skipped.
func ReadSteps(r io.Reader) Steps {
	var out Steps
	type stepRef struct{ job, variant, step int }
	jobs := map[string]int{}
	variants := map[string][2]int{}
	steps := map[string]stepRef{}

	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), lineLimit+1024)
	for sc.Scan() {
		var l StepLine
		if json.Unmarshal(bytes.TrimSpace(sc.Bytes()), &l) != nil {
			continue
		}
		if l.Truncated {
			out.Truncated = true
			continue
		}
		if l.Job == "" || l.Step == "" {
			continue
		}
		// A called workflow may reuse a job ID of the caller: the caller keeps them apart.
		jk := l.Caller + "\x00" + l.Job
		ji, ok := jobs[jk]
		if !ok {
			ji = len(out.Jobs)
			jobs[jk] = ji
			out.Jobs = append(out.Jobs, StepJob{ID: l.Job, Caller: l.Caller})
		}
		job := &out.Jobs[ji]
		vk := jk + "\x00" + l.Variant
		vi, ok := variants[vk]
		if !ok {
			vi = [2]int{ji, len(job.Variants)}
			variants[vk] = vi
			job.Variants = append(job.Variants, StepVariant{Name: l.Variant, Label: matrixLabel(l.Matrix)})
		}
		variant := &job.Variants[vi[1]]
		// "Set up job" and "Complete job" have no stepID: the name keeps them apart.
		sk := vk + "\x00" + l.Stage + "\x00" + l.ID + "\x00" + l.Step
		ref, ok := steps[sk]
		if !ok {
			ref = stepRef{ji, vi[1], len(variant.Steps)}
			steps[sk] = ref
			variant.Steps = append(variant.Steps, Step{Name: l.Step, Stage: l.Stage, Start: l.T})
		}
		step := &variant.Steps[ref.step]
		if l.Msg != "" {
			step.Lines = append(step.Lines, StepOutput{Text: strings.TrimSuffix(l.Msg, "\n"), Raw: l.Raw})
		}
		if l.Result != "" {
			step.Result = l.Result
		}
		if l.NS > 0 {
			step.DurationMS = l.NS / int64(time.Millisecond)
		} else if l.T != "" && step.Start != "" {
			if span := between(step.Start, l.T); span > step.DurationMS {
				step.DurationMS = span
			}
		}
	}
	return out
}

func between(from, to string) int64 {
	a, err1 := time.Parse(time.RFC3339Nano, from)
	b, err2 := time.Parse(time.RFC3339Nano, to)
	if err1 != nil || err2 != nil || b.Before(a) {
		return 0
	}
	return b.Sub(a).Milliseconds()
}

// matrixLabel lists the matrix values in key order: "flavor: bad, os: linux".
func matrixLabel(m map[string]any) string {
	if len(m) == 0 {
		return ""
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		v := m[k]
		if _, scalar := v.(string); !scalar {
			if b, err := json.Marshal(v); err == nil {
				v = string(b)
			}
		}
		parts = append(parts, fmt.Sprintf("%s: %v", k, v))
	}
	return strings.Join(parts, ", ")
}

// writeStep appends one step line. A failed write is ignored: the steps file
// is a view, and the run and its log must not depend on it.
func writeStep(w io.Writer, l StepLine) {
	if w == nil {
		return
	}
	b, err := json.Marshal(l)
	if err != nil {
		return
	}
	_, _ = w.Write(append(b, '\n'))
}

// stepBudget bounds the output kept in a steps file, like the flat log.
const stepBudget = lineLimit

// stepSink writes step lines until stepBudget bytes, then only the structure:
// the first line of each step and its result, without output. The tree stays
// whole on a long run; the steps past the budget point to the full log.
type stepSink struct {
	w       io.Writer
	budget  int
	written int
	cut     bool
	seen    map[string]bool
	callers callers
}

// newStepSink takes the run's jobs to tie the jobs of called workflows to
// the job that calls them.
func newStepSink(w io.Writer, jobs []workflows.Job) *stepSink {
	return &stepSink{w: w, budget: stepBudget, seen: map[string]bool{}, callers: callersOf(jobs)}
}

// callers maps the display name of each job that calls a workflow to its ID.
type callers map[string]string

func callersOf(jobs []workflows.Job) callers {
	c := callers{}
	for _, job := range jobs {
		if job.Uses == "" {
			continue
		}
		name := job.Name
		if name == "" {
			name = job.ID
		}
		c[name] = job.ID
	}
	return c
}

// of reads act's job name of a called workflow's job,
// "<workflow>/<calling job name>/<job name>", back to the calling job's ID.
// A name act rendered from an expression still matches when the run has a
// single calling job.
func (c callers) of(display string) string {
	parts := strings.Split(strings.TrimSpace(display), "/")
	if len(parts) < 3 || len(c) == 0 {
		return ""
	}
	if id, ok := c[strings.Join(parts[1:len(parts)-1], "/")]; ok {
		return id
	}
	if len(c) == 1 {
		for _, id := range c {
			return id
		}
	}
	return ""
}

func (s *stepSink) write(l StepLine) {
	if s.w == nil {
		return
	}
	l.Caller = s.callers.of(l.Variant)
	key := l.Caller + "\x00" + l.Job + "\x00" + l.Variant + "\x00" + l.Stage + "\x00" + l.ID + "\x00" + l.Step
	first := !s.seen[key]
	s.seen[key] = true
	if s.written >= s.budget {
		if !s.cut {
			s.cut = true
			writeStep(s.w, StepLine{Truncated: true})
		}
		if l.Raw || (!first && l.Result == "") {
			return
		}
		l.Msg = ""
	}
	b, err := json.Marshal(l)
	if err != nil {
		return
	}
	s.written += len(b) + 1
	_, _ = s.w.Write(append(b, '\n'))
}
