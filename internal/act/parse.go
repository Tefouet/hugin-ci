// Package act runs a local workflow and tracks the job results reported by act.
package act

import (
	"bytes"
	"encoding/json"

	"github.com/Tefouet/hugin-ci/internal/record"
)

const lineLimit = 1 << 20

// Line holds the fields of an act JSON log entry, or its original text.
type Line struct {
	JobID     string         `json:"jobID"`
	Job       string         `json:"job"`
	Msg       string         `json:"msg"`
	JobResult string         `json:"jobResult"`
	Level     string         `json:"level"`
	Matrix    map[string]any `json:"matrix"`
	// Step fields, on the lines act writes while a step runs.
	Time       string `json:"time"`
	Stage      string `json:"stage"`
	Step       string `json:"step"`
	StepResult string `json:"stepResult"`
	RawOutput  bool   `json:"raw_output"`
	// Read leniently (see stepID and nanoseconds): a type change in act must
	// not make the whole line fail to decode and lose its job result.
	StepID        json.RawMessage `json:"stepID"`
	ExecutionTime json.RawMessage `json:"executionTime"`
	JSON          bool            `json:"-"`
	Raw           string          `json:"-"`
}

func ParseLine(b []byte) Line {
	b = b[:min(len(b), lineLimit)]
	var l Line
	if trimmed := bytes.TrimSpace(b); len(trimmed) > 0 && trimmed[0] == '{' && json.Valid(trimmed) {
		dec := json.NewDecoder(bytes.NewReader(trimmed))
		dec.UseNumber() // keep distinct numeric matrix values distinct
		if dec.Decode(&l) == nil {
			l.JSON = true
			return l
		}
	}
	return Line{Raw: string(b)}
}

// Change is a history transition. Reason, when present, is a translation key.
type Change struct {
	JobID  string
	Status record.Status
	Reason string
}

// act appends an index to the display name when a matrix expands. Include it
// so duplicate (or masked) matrix values still have independent results.
type variantID struct {
	display, matrix string
}

type jobState struct {
	status   record.Status
	matrix   bool
	called   bool // calls a workflow: its variants are the called jobs
	variants map[variantID]string
}

type Tracker struct {
	ids     []string
	jobs    map[string]*jobState
	callers callers
}

func NewTracker(jobIDs []string) *Tracker {
	t := &Tracker{ids: jobIDs, jobs: make(map[string]*jobState, len(jobIDs))}
	for _, id := range jobIDs {
		t.jobs[id] = &jobState{}
	}
	return t
}

func (t *Tracker) Feed(l Line) []Change {
	// A line of a called workflow's job belongs to the job that calls it,
	// whatever its own ID: a called job may even reuse the caller's ID.
	id := l.JobID
	caller := t.callers.of(l.Job)
	if caller != "" {
		id = caller
	}
	job := t.jobs[id]
	if !l.JSON || job == nil || job.status == record.StatusFailed {
		return nil
	}
	var changes []Change
	set := func(status record.Status) {
		if job.status != status {
			job.status = status
			changes = append(changes, Change{JobID: id, Status: status})
		}
	}
	if job.status == "" {
		set(record.StatusStarted)
	}
	if caller != "" {
		job.called = true
	}
	if l.JobResult == "failure" {
		set(record.StatusFailed)
	} else if job.called && caller == "" {
		// The calling job's own lines say nothing its called jobs do not.
	} else if job.called || job.matrix || len(l.Matrix) > 0 {
		job.matrix = true
		job.observeVariant(l)
	} else {
		switch l.JobResult {
		case "success":
			set(record.StatusPassed)
		case "skipped":
			set(record.StatusNotApplicable)
		}
	}
	return changes
}

func (j *jobState) observeVariant(l Line) {
	if j.variants == nil {
		j.variants = make(map[variantID]string)
	}
	// encoding/json sorts keys, including keys in nested matrix values.
	matrix, _ := json.Marshal(l.Matrix)
	id := variantID{display: l.Job, matrix: string(matrix)}
	if _, seen := j.variants[id]; !seen || l.JobResult != "" {
		j.variants[id] = l.JobResult
	}
}

// Finish settles the jobs still unfinished. reason explains a not-run job;
// empty means act gave no result for it.
func (t *Tracker) Finish(exitCode int, reason ...string) []Change {
	why := "act.reason.noresult"
	if len(reason) > 0 && reason[0] != "" {
		why = reason[0]
	}
	var changes []Change
	for _, id := range t.ids {
		job := t.jobs[id]
		if job.status != "" && job.status != record.StatusStarted {
			continue
		}
		status := job.matrixResult(exitCode)
		c := Change{JobID: id, Status: status}
		if status == record.StatusNotRun {
			c.Reason = why
		}
		job.status = status
		changes = append(changes, c)
	}
	return changes
}

func (j *jobState) matrixResult(code int) record.Status {
	if len(j.variants) == 0 {
		return record.StatusNotRun
	}
	status := record.StatusPassed
	ran := false
	for _, result := range j.variants {
		switch result {
		case "success":
			ran = true
		case "skipped":
			status = record.StatusNotApplicable
		default:
			return record.StatusNotRun
		}
	}
	// A called workflow often skips a job (one for pull requests only): it
	// passed when the jobs that ran passed.
	if j.called && ran {
		status = record.StatusPassed
	}
	if status == record.StatusPassed && code != 0 {
		return record.StatusNotRun
	}
	return status
}
