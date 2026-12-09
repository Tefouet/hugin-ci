package scan

import (
	"strings"
	"time"

	"github.com/Tefouet/hugin-ci/internal/config"
	"github.com/Tefouet/hugin-ci/internal/security"
)

// Event is one change in a scan's progress. Run first sends every phase it
// will go through as pending, then each phase as running and, at its end,
// done, skipped or failed.
type Event struct {
	Phase  string    `json:"phase"`
	Status string    `json:"status"`
	Detail string    `json:"detail,omitempty"` // running: what is under way; skipped: why; done: what was not measured
	Count  int       `json:"count"`            // done: what the phase found (functions above the threshold, findings...)
	At     time.Time `json:"at"`
}

// The statuses of an Event.
const (
	StatusPending = "pending"
	StatusRunning = "running"
	StatusDone    = "done"
	StatusSkipped = "skipped"
	StatusFailed  = "failed"
)

// The phases of a scan, in order. The security part has one phase per
// category: PhaseSecurity + "." + the category.
const (
	PhaseChecks      = "checks"      // the project's checks (full, release); Count: failed steps
	PhaseHistory     = "history"     // churn for the hotspots; Count: files changed in the period
	PhaseComplexity  = "complexity"  // Count: functions above the threshold
	PhaseDuplication = "duplication" // Count: duplicated blocks
	PhaseDeadCode    = "deadcode"    // Count: unused items
	PhaseCoverage    = "coverage"    // Count: coverage reports read
	PhaseTodos       = "todos"       // Count: TODO/FIXME markers
	PhaseOutdated    = "outdated"    // release; Count: outdated dependencies
	PhaseSecurity    = "security"    // prefix of the security categories; Count: findings
	PhaseReport      = "report"      // writing the reports and the history
)

// Plan lists the phases Run goes through for this profile, in order.
func Plan(profile string, withSecurity bool) []string {
	var out []string
	if profile == "full" || profile == "release" {
		out = append(out, PhaseChecks)
	}
	out = append(out, PhaseHistory, PhaseComplexity, PhaseDuplication, PhaseDeadCode, PhaseCoverage, PhaseTodos)
	if profile == "release" {
		out = append(out, PhaseOutdated)
	}
	if withSecurity || profile == "release" {
		for _, c := range security.Plan() {
			out = append(out, PhaseSecurity+"."+c)
		}
	}
	return append(out, PhaseReport)
}

// progress sends Events to a callback; a nil progress or callback is silent.
type progress struct {
	fn      func(Event)
	current string // the running phase, failed when the scan stops on an error
}

func newProgress(fn func(Event)) *progress {
	if fn == nil {
		return nil
	}
	return &progress{fn: fn}
}

func (p *progress) send(phase, status, detail string, count int) {
	if p == nil {
		return
	}
	switch status {
	case StatusRunning:
		p.current = phase
	case StatusDone, StatusSkipped, StatusFailed:
		if p.current == phase {
			p.current = ""
		}
	}
	p.fn(Event{Phase: phase, Status: status, Detail: detail, Count: count, At: time.Now()})
}

func (p *progress) plan(phases []string) {
	for _, ph := range phases {
		p.send(ph, StatusPending, "", 0)
	}
}

func (p *progress) start(phase string)           { p.send(phase, StatusRunning, "", 0) }
func (p *progress) step(phase, detail string)    { p.send(phase, StatusRunning, detail, 0) }
func (p *progress) done(phase string, count int) { p.send(phase, StatusDone, "", count) }
func (p *progress) skip(phase string, why []string) {
	p.send(phase, StatusSkipped, strings.Join(why, "; "), 0)
}

// fail marks the running phase failed with err.
func (p *progress) fail(err error) {
	if p == nil || p.current == "" {
		return
	}
	p.send(p.current, StatusFailed, err.Error(), 0)
}

// security relays the steps of the security part as security.<category>.
func (p *progress) security() func(security.Step) {
	if p == nil {
		return nil
	}
	return func(s security.Step) { p.send(PhaseSecurity+"."+s.Category, s.Status, s.Detail, s.Count) }
}

// aboveThreshold counts the measured functions above the complexity
// threshold, none when the rule is off.
func aboveThreshold(m *Measures, q config.Quality) int {
	if q.Complexity <= 0 {
		return 0
	}
	n := 0
	for _, f := range m.Funcs {
		if m.Measured[Lang(f.File)] && f.Complexity > q.Complexity {
			n++
		}
	}
	return n
}
