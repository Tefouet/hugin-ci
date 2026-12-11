package failsum

import (
	"bufio"
	"io"
	"regexp"
	"slices"
	"strings"

	"github.com/Tefouet/hugin-ci/internal/act"
	"github.com/Tefouet/hugin-ci/internal/i18n"
)

// maxUnits bounds the units of a summary: a run that fails everywhere is
// better served by its log than by a long list.
const maxUnits = 5

// maxRawLine bounds the text kept of one log line; the rest is discarded.
const maxRawLine = 64 * 1024

// Summary says where a failed run went wrong, unit by unit.
type Summary struct {
	Units []Unit
	// Hint, when set, explains the failure as a whole: a workflow run with
	// its network cut off (act.network: none) that failed on a network error.
	Hint string
}

// Unit is one failed place: a check, a step, a job, or the run itself.
type Unit struct {
	Kind string // "check", "step", "job", "run"
	Name string
	// Job, Caller and Variant are set for workflow units only.
	Job, Caller, Variant string
	// StepIndex is the index in act.StepVariant.Steps, -1 when not a step.
	StepIndex int
	Lines     []Line
}

// Line is one line worth showing, with where it came from and, when it
// names a file inside the project, where that is.
type Line struct {
	Text string
	// LogLine is 1-based in the run's log; 0 when the line comes from the steps file.
	LogLine   int
	Path      string
	Line, Col int
}

// Title names the unit for people: "job · step" for a step, the name otherwise.
func (u Unit) Title() string {
	if u.Kind == "step" && u.Job != "" {
		return u.Job + " · " + u.Name
	}
	return u.Name
}

// ForRun summarises a finished run by its kind: "workflow" runs read the log
// and the steps file, "verify" and the git hooks read the checks log. A run
// that did not fail, or of another kind, has no summary.
func ForRun(kind string, failed bool, log io.Reader, steps *act.Steps, root string) Summary {
	if !failed {
		return Summary{}
	}
	switch kind {
	case "workflow":
		return Workflow(log, steps, root)
	case "verify", "pre-commit", "pre-push":
		return Checks(log, root)
	}
	return Summary{}
}

// First is "<unit title> — <first line>" for the first unit that has a line,
// the bare line when the unit has no title, the title of the first unit when
// no unit has a line, and "" when there is no unit.
func (s Summary) First() string {
	for _, u := range s.Units {
		if len(u.Lines) == 0 {
			continue
		}
		if u.Title() == "" {
			return u.Lines[0].Text
		}
		return u.Title() + " — " + u.Lines[0].Text
	}
	if len(s.Units) > 0 {
		return s.Units[0].Title()
	}
	return ""
}

// eachLine calls fn with the 1-based number and text of each line of r.
// A line longer than maxRawLine is cut, never an error.
func eachLine(r io.Reader, fn func(n int, line string) bool) {
	if r == nil {
		return
	}
	br := bufio.NewReaderSize(r, 64*1024)
	var buf []byte
	for n := 1; ; {
		chunk, isPrefix, err := br.ReadLine()
		if len(buf) < maxRawLine {
			buf = append(buf, chunk...)
		}
		if isPrefix {
			continue
		}
		if err != nil && len(chunk) == 0 && len(buf) == 0 {
			return
		}
		if !fn(n, string(buf)) {
			return
		}
		buf = buf[:0]
		n++
		if err != nil {
			return
		}
	}
}

// maxBuffered bounds the log text one unit keeps before it is classified.
const maxBuffered = 16 << 20

type rawLine struct {
	n    int
	text string
	// act is set on act's own messages about a step, as opposed to its output.
	act bool
}

// collector holds the lines of one unit (a section, a job, a step) and only
// classifies them when the unit turns out to have failed: most of a log is
// passing output, and classifying it would be the whole cost.
type collector struct {
	raw  []rawLine
	size int
}

func (c *collector) add(text string, n int) { c.addLine(rawLine{n: n, text: text}) }

func (c *collector) addLine(l rawLine) {
	if c.size+len(l.text) > maxBuffered {
		return
	}
	c.size += len(l.text)
	c.raw = append(c.raw, l)
}

// actChatterRe matches act's messages about a step that never say why it
// failed: its progress markers, its result line, and its bookkeeping.
var actChatterRe = regexp.MustCompile(`^(?:⭐|🐳|🚀|⚙|❓|✅|❌|☁|💬|🏁|🧪|🔧)|^(?:<nil>|exit status \d+)$|^(?:Cleaning up |Reevaluate condition|Result condition)`)

// lines classifies the collected lines in order and returns the best of them,
// with a reason the tool gave (at log line `at`, "" for none) ahead of them.
// It stops classifying once it holds a full set of strong lines.
func (c *collector) lines(reason string, at int, root string) []Line {
	var clean cleaner
	var kept lineSet
	for _, r := range c.raw {
		if len(kept.strong) >= maxStrong {
			break
		}
		if !r.act {
			text, strength := clean.line(r.text)
			kept.addAt(text, strength, r.n)
			continue
		}
		// What act says of a failed step, chatter aside, is its error
		// ("context canceled"): at least a weak line.
		msg := strings.TrimSpace(stripANSI(r.text))
		if msg == "" || actChatterRe.MatchString(msg) {
			continue
		}
		text, strength := clean.line(msg)
		if strength == strengthNone {
			text, strength = msg, strengthWeak
		}
		kept.addAt(text, strength, r.n)
	}
	return build(reason, at, &kept, root)
}

// build turns a lineSet into lines, with the reason first when there is one.
func build(reason string, at int, kept *lineSet, root string) []Line {
	var set lineSet
	generic := reason != "" && genericReasonRe.MatchString(reason)
	if reason != "" && !generic {
		set.addAt(reason, strengthStrong, at)
	}
	for i, text := range kept.strong {
		set.addAt(text, strengthStrong, kept.strongAt[i])
	}
	for i, text := range kept.weak {
		set.addAt(text, strengthWeak, kept.weakAt[i])
	}
	if generic {
		// "<cmd> failed: exit status 1" says less than what the tool printed.
		set.addAt(reason, strengthWeak, at)
	}
	texts, pos := set.lines(), set.positions()
	lines := make([]Line, 0, len(texts))
	for i, text := range texts {
		l := Line{Text: text, LogLine: pos[i]}
		l.Path, l.Line, l.Col = locate(text, root)
		lines = append(lines, l)
	}
	return lines
}

// Checks.

// genericReasonRe matches the reason of a command that merely exited
// non-zero (checks.err.failed, in any locale).
var genericReasonRe = func() *regexp.Regexp {
	var alts []string
	for _, v := range i18n.Variants("checks.err.failed") {
		q := regexp.QuoteMeta(v)
		q = strings.ReplaceAll(q, "%s", ".+")
		q = strings.ReplaceAll(q, "%v", ".+")
		alts = append(alts, q)
	}
	if len(alts) == 0 {
		return regexp.MustCompile(`\z.`) // never matches
	}
	return regexp.MustCompile("^(?:" + strings.Join(alts, "|") + ")$")
}()

var (
	sectionPrefix = "── "
	// crossLineRe is the `✗ tool · 91ms` line some tools print for themselves;
	// it is neither a status line nor a reason.
	crossLineRe = regexp.MustCompile(`^[✓✗–] .+ · [\d.]+m?s$`)
	// summaryLineRe is a line of the block that writeSummary prints after all sections.
	summaryLineRe = regexp.MustCompile(`^[✓✗–] (.+) \([^)]*\)$`)

	failedStatuses = statusPatterns("checks.status.failed", "checks.status.failed.reason")
	otherStatuses  = statusPatterns(
		"checks.status.passed", "checks.status.passed.reason", "checks.status.cached",
		"checks.status.notrun", "checks.status.notrun.reason",
		"checks.status.skipped", "checks.status.skipped.reason")
)

type statusPattern struct {
	re        *regexp.Regexp
	hasReason bool
}

// statusPatterns builds, from every locale's format of each key, a pattern
// matching the status line the checks runner wrote with it.
func statusPatterns(keys ...string) []statusPattern {
	var out []statusPattern
	for _, key := range keys {
		for _, format := range i18n.Variants(key) {
			// The last %s is the duration, in parentheses at the end of the
			// line: anchoring it keeps a reason with parentheses whole.
			quoted := regexp.QuoteMeta(format)
			pattern := quoted
			if last := strings.LastIndex(quoted, "%s"); last >= 0 {
				pattern = strings.ReplaceAll(quoted[:last], "%s", "(.+)") + "([^()]*)" + quoted[last+2:]
			}
			out = append(out, statusPattern{
				re:        regexp.MustCompile("^" + pattern + "$"),
				hasReason: strings.Count(format, "%s") == 2,
			})
		}
	}
	return out
}

// matchStatus returns the reason (empty when the line has none) of a status line.
func matchStatus(patterns []statusPattern, line string) (reason string, ok bool) {
	for _, p := range patterns {
		if m := p.re.FindStringSubmatch(line); m != nil {
			if p.hasReason {
				return m[1], true
			}
			return "", true
		}
	}
	return "", false
}

type section struct {
	name string
	collector
}

// Checks summarises the log of a checks run (verify and the git hooks): one
// unit per failed section, in log order, or a single "run" unit built from
// the whole log when no section failed cleanly. Callers only ask for a run
// that failed.
func Checks(log io.Reader, root string) Summary {
	var sum Summary
	names := map[string]bool{}
	var cur *section
	var whole collector // the fallback when no section failed cleanly
	eachLine(log, func(n int, raw string) bool {
		line := stripANSI(strings.TrimRight(raw, "\r"))
		whole.add(line, n)
		if name, ok := strings.CutPrefix(line, sectionPrefix); ok {
			name = strings.TrimSpace(name)
			names[name] = true
			cur = &section{name: name}
			return true
		}
		if cur == nil {
			return true
		}
		if !isMarked(line) {
			cur.add(line, n)
			return true
		}
		if reason, ok := matchStatus(failedStatuses, line); ok {
			u := Unit{Kind: "check", Name: cur.name, StepIndex: -1}
			u.Lines = cur.lines(reason, n, root)
			sum.Units = append(sum.Units, u)
			cur = nil
			return len(sum.Units) < maxUnits
		}
		if _, ok := matchStatus(otherStatuses, line); ok {
			cur = nil
			return true
		}
		if crossLineRe.MatchString(line) {
			return true
		}
		if m := summaryLineRe.FindStringSubmatch(line); m != nil && names[m[1]] {
			return true
		}
		cur.add(line, n)
		return true
	})
	if len(sum.Units) == 0 {
		// A failed run with no failed section (a crash before any status
		// line, or a log without sections): the unit is the whole run.
		sum.Units = append(sum.Units, Unit{Kind: "run", StepIndex: -1, Lines: whole.lines("", 0, root)})
	}
	return sum
}

// isMarked tells whether a line starts like a status, cross or summary line,
// so that the other lines skip the pattern matching.
func isMarked(line string) bool {
	return strings.HasPrefix(line, "✓") || strings.HasPrefix(line, "✗") || strings.HasPrefix(line, "–")
}

// Workflows.

var (
	jobLineRe    = regexp.MustCompile(`^\[([^\]]+)\] ?(.*)$`)
	jobFailedRe  = regexp.MustCompile(`^\s*(?:🏁|❌)\s+Job failed`)
	stepFailedRe = regexp.MustCompile(`^\s*❌\s+Failure - `)
)

type jobLog struct {
	id string
	collector
	failed bool
	// prev is the job's last line; actError is the line act wrote just
	// before the job's first failed step, unless that line is chatter.
	prev     rawLine
	actError rawLine
}

// Workflow summarises the log of an act run, with its steps file when there
// is one: a unit per failed step, then per failed job without a failed step
// (all the log knows of it), and a run unit when act stopped before any job.
func Workflow(log io.Reader, steps *act.Steps, root string) Summary {
	var sum Summary
	var jobs []*jobLog // in order of first line
	byID := map[string]*jobLog{}
	var run lineSet
	offline, netErr := false, false
	markers := i18n.Variants("act.network.none")
	eachLine(log, func(n int, raw string) bool {
		line := stripANSI(strings.TrimRight(raw, "\r"))
		if !offline && slices.Contains(markers, strings.TrimSpace(line)) {
			offline = true
		}
		if !netErr && networkErrRe.MatchString(line) {
			netErr = true
		}
		m := jobLineRe.FindStringSubmatch(line)
		if m == nil {
			if text := strings.TrimSpace(line); strings.HasPrefix(text, "✗ ") {
				run.addAt(text, strengthStrong, n)
			}
			return true
		}
		j := byID[m[1]]
		if j == nil {
			j = &jobLog{id: m[1]}
			byID[m[1]] = j
			jobs = append(jobs, j)
		}
		if jobFailedRe.MatchString(m[2]) {
			j.failed = true
			return true
		}
		if j.actError.text == "" && stepFailedRe.MatchString(m[2]) {
			if msg := strings.TrimSpace(j.prev.text); msg != "" && !actChatterRe.MatchString(msg) {
				j.actError = rawLine{n: j.prev.n, text: msg}
			}
		}
		j.prev = rawLine{n: n, text: m[2]}
		j.add(m[2], n)
		return true
	})

	failedStep := map[string]bool{}
	if steps != nil {
		for _, job := range steps.Jobs {
			for _, v := range job.Variants {
				for i, step := range v.Steps {
					if step.Result != "failure" {
						continue
					}
					failedStep[job.ID] = true
					var c collector
					for _, out := range step.Lines {
						c.addLine(rawLine{text: out.Text, act: !out.Raw})
					}
					sum.Units = append(sum.Units, Unit{
						Kind: "step", Name: step.Name, Job: job.ID, Caller: job.Caller, Variant: v.Name,
						StepIndex: i, Lines: c.lines("", 0, root),
					})
				}
			}
		}
	}
	for _, j := range jobs {
		if j.failed && !failedStep[j.id] {
			lines := j.lines("", 0, root)
			if len(lines) == 0 && j.actError.text != "" {
				// The log cannot tell output from act's messages: without a
				// better line, act's error before the failed step says why.
				var only lineSet
				only.addAt(j.actError.text, strengthWeak, j.actError.n)
				lines = build("", 0, &only, root)
			}
			sum.Units = append(sum.Units, Unit{
				Kind: "job", Name: j.id, Job: j.id, StepIndex: -1, Lines: lines,
			})
		}
	}
	if len(sum.Units) == 0 && len(run.strong) > 0 {
		sum.Units = append(sum.Units, Unit{Kind: "run", StepIndex: -1, Lines: build("", 0, &run, root)})
	}
	if len(sum.Units) > maxUnits {
		sum.Units = sum.Units[:maxUnits]
	}
	if offline && netErr {
		sum.Hint = i18n.T("failsum.hint.nonetwork")
	}
	return sum
}

// networkErrRe matches what a tool prints when it cannot reach the network.
var networkErrRe = regexp.MustCompile(`Could not resolve host|getaddrinfo|ENOTFOUND|EAI_AGAIN|Temporary failure in name resolution|dial tcp|network is unreachable`)
