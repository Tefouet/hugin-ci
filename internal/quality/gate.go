package quality

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/Tefouet/hugin-ci/internal/checks"
	"github.com/Tefouet/hugin-ci/internal/config"
	"github.com/Tefouet/hugin-ci/internal/fingerprint"
	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/i18n"
)

// In is everything Evaluate needs; the hook fills it.
type In struct {
	Repo      gitx.Repo
	Config    config.Config
	Target    Target
	Artifacts string
	Started   time.Time
	TestTime  time.Duration // sum of language check durations
	LookPath  func(string) (string, error)
	Env       []string
}

// Report is the outcome of Evaluate.
type Report struct {
	Violations []Violation // after waivers
	Waived     []Violation
	All        []Violation // before waivers (accept uses this)
	NotRun     []string    // translated reasons of the measures not run
	Notes      []string    // translated lines on tools that do not apply; never change the outcome
	Unmeasured []Scope     // the rules or files those reasons leave unmeasured

	accepted Accepted // the exceptions applied, for display
}

// evaluation accumulates the findings of one Evaluate call.
type evaluation struct {
	ctx      context.Context
	in       In
	lookPath func(string) (string, error)
	all      []Violation
	notRun   []string
	notes    []string
	unmeas   []Scope
	key      string // content key, computed on first use
}

// Evaluate measures the change from Target.Base to the working tree, rule by
// rule (coverage, complexity, duplication, dead code, budgets), then applies
// the exceptions of .hugin-ci/accepted.json. A rule whose threshold is 0 is
// not evaluated. A measure that cannot run adds a NotRun reason; an error is
// returned only for failures of git, the fingerprint or the exceptions file.
func Evaluate(ctx context.Context, in In) (Report, error) {
	e := &evaluation{ctx: ctx, in: in, lookPath: in.LookPath}
	if e.lookPath == nil {
		e.lookPath = exec.LookPath
	}
	q := in.Config.Quality
	changed, err := in.Repo.ChangedLines(ctx, in.Target.Base)
	if err != nil {
		return Report{}, err
	}
	gated, source := map[string][]int{}, map[string][]int{}
	for f, lines := range changed {
		if f == AcceptedPath || Ignored(f, q.Ignore) {
			continue
		}
		gated[f] = lines
		if SourceFile(f, q.Ignore) {
			source[f] = lines
		}
	}

	steps := []struct {
		on  bool
		run func() error
	}{
		{q.Coverage > 0, func() error { return e.coverage(gated) }},
		{q.Complexity > 0, func() error { return e.complexity(source) }},
		{q.Duplication > 0, func() error { return e.duplication(source) }},
		{q.DeadCode, func() error { return e.deadcode(gated) }},
		{true, e.budgets},
	}
	for _, s := range steps {
		if !s.on {
			continue
		}
		if err := s.run(); err != nil {
			return Report{}, err
		}
	}

	acc, err := LoadAccepted(in.Repo.Root)
	if err != nil {
		return Report{}, err
	}
	rep := Report{All: e.all, NotRun: e.notRun, Notes: e.notes, Unmeasured: e.unmeas, accepted: acc}
	for _, v := range e.all {
		if acc.Waives(v) {
			rep.Waived = append(rep.Waived, v)
		} else {
			rep.Violations = append(rep.Violations, v)
		}
	}
	return rep, nil
}

// ContentKey identifies the pushed content for coverage and budget
// exceptions: the working-tree fingerprint without .hugin-ci/accepted.json
// and without the coverage reports (the default paths and q.CoverageReports),
// which are regenerated with new bytes on every run. Evaluate and accept must
// both use it so that a recorded exception matches the next run. Untracked
// files that are not source files (junit.xml, htmlcov/...) are ignored too.
func ContentKey(ctx context.Context, r gitx.Repo, q config.Quality) (string, error) {
	return fingerprint.WorktreeKeep(ctx, r, "accept",
		func(p string) bool { return SourceFile(p, nil) }, KeyExcludes(r.Root, q)...)
}

// KeyExcludes lists, as repo-relative slash paths, the files left out of the
// content key. Report paths outside the repository are dropped.
func KeyExcludes(root string, q config.Quality) []string {
	ex := []string{AcceptedPath}
	for _, p := range append(append([]string{}, defaultReports...), q.CoverageReports...) {
		if rel, ok := relToRoot(root, p); ok && !slices.Contains(ex, rel) {
			ex = append(ex, rel)
		}
	}
	return ex
}

// contentKey is ContentKey, computed on first use.
func (e *evaluation) contentKey() (string, error) {
	if e.key == "" {
		k, err := ContentKey(e.ctx, e.in.Repo, e.in.Config.Quality)
		if err != nil {
			return "", err
		}
		e.key = k
	}
	return e.key, nil
}

// unmeasured records that rule (on file, or entirely when file is "") was
// not measured, once.
func (e *evaluation) unmeasured(rule, file string) {
	if s := (Scope{Rule: rule, File: file}); !slices.Contains(e.unmeas, s) {
		e.unmeas = append(e.unmeas, s)
	}
}

func (e *evaluation) path(rel string) string {
	return filepath.Join(e.in.Repo.Root, filepath.FromSlash(rel))
}

func (e *evaluation) coverage(changed map[string][]int) error {
	q := e.in.Config.Quality
	hits, ok, reasons := LoadCoverage(e.in.Repo.Root, e.in.Artifacts, q.CoverageReports, e.in.Started)
	for _, r := range reasons {
		e.notRun = append(e.notRun, i18n.T("quality.notrun.coverage", r))
	}
	// A report that could not be used leaves the lines it instruments
	// unmeasured, and which lines those are is unknown: the rule is
	// unmeasured as a whole (its exceptions are keyed on content, not on
	// files), so accept keeps the coverage exceptions. The reports that did
	// load are still measured: their violations are real.
	if len(reasons) > 0 {
		e.unmeasured("coverage", "")
	}
	if !ok {
		return nil
	}
	// A changed source file that no report mentions was never measured
	// because no test touches it: its code lines count as uncovered.
	// A report that could not be used leaves its files unmeasured, not
	// untested: the rule only applies when every report loaded.
	read := func(rel string) ([]byte, bool) {
		b, err := os.ReadFile(e.path(rel))
		return b, err == nil
	}
	if len(reasons) == 0 {
		for f, lines := range UntestedLines(changed, hits, read, q.Ignore) {
			for _, l := range lines {
				hits.mark(f, l, false)
			}
		}
	}
	res := ChangedCoverage(changed, hits)
	if res.Total == 0 || res.Percent >= q.Coverage {
		return nil
	}
	key, err := e.contentKey()
	if err != nil {
		return err
	}
	e.all = append(e.all, Violation{
		Rule: "coverage", Measured: res.Percent, Threshold: q.Coverage, Key: key,
		note: lineRanges(res.Uncovered, 10),
	})
	return nil
}

func (e *evaluation) complexity(changed map[string][]int) error {
	q := e.in.Config.Quality
	measure := NewMeasurer(e.lookPath, e.in.Env)
	missing := map[string]bool{}
	for _, f := range sortedKeys(changed) {
		src, err := os.ReadFile(e.path(f))
		if err != nil {
			e.notRun = append(e.notRun, i18n.T("quality.notrun.complexity.file", f, err))
			e.unmeasured("complexity", f)
			continue
		}
		cur, ok, err := measure(e.ctx, f, src)
		if !ok {
			missing[strings.ToLower(filepath.Ext(f))] = true
			e.unmeasured("complexity", f)
			continue
		}
		if err != nil {
			e.notRun = append(e.notRun, i18n.T("quality.notrun.complexity.file", f, err))
			e.unmeasured("complexity", f)
			continue
		}
		var base []Func
		if e.in.Target.Base != "" {
			old, found, err := e.in.Repo.Show(e.ctx, e.in.Target.Base, f)
			if err != nil {
				return err
			}
			if found {
				if base, _, err = measure(e.ctx, f, old); err != nil {
					e.notRun = append(e.notRun, i18n.T("quality.notrun.complexity.file", f, err))
					e.unmeasured("complexity", f)
					continue
				}
			}
		}
		e.all = append(e.all, ComplexityViolations(cur, base, changed[f], q.Complexity)...)
	}
	for _, ext := range sortedKeys(missing) {
		e.notRun = append(e.notRun, i18n.T("quality.notrun.complexity.tool", ext))
	}
	return nil
}

func (e *evaluation) duplication(changed map[string][]int) error {
	q := e.in.Config.Quality
	keep := func(p string) bool { return SourceFile(p, q.Ignore) }
	listing, err := e.in.Repo.Git(e.ctx, "ls-files", "-z")
	if err != nil {
		return err
	}
	cur := map[string][]byte{}
	for _, p := range bytes.Split(listing, []byte{0}) {
		name := string(p)
		if name == "" || !keep(name) {
			continue
		}
		st, err := os.Stat(e.path(name))
		if err != nil || !st.Mode().IsRegular() || st.Size() > maxDupFileSize {
			continue // deleted in the working tree, or too large to scan
		}
		if src, err := os.ReadFile(e.path(name)); err == nil {
			cur[name] = src
		}
	}
	base := map[string][]byte{}
	if e.in.Target.Base != "" {
		if base, err = e.in.Repo.ReadTree(e.ctx, e.in.Target.Base, keep); err != nil {
			return err
		}
	}
	for _, b := range NewDuplicates(cur, base, changed, q.Duplication) {
		e.all = append(e.all, Violation{
			Rule: "duplication", File: b.File, Line: b.Line,
			Measured: float64(b.Tokens), Threshold: float64(q.Duplication), Key: b.Fingerprint,
			note: fmt.Sprintf("%s:%d", b.OtherFile, b.OtherLine),
		})
	}
	return nil
}

func (e *evaluation) deadcode(changed map[string][]int) error {
	tracked, err := TrackedFiles(e.ctx, e.in.Repo)
	if err != nil {
		return err
	}
	res, err := FindUnused(e.ctx, e.in.Repo.Root, tracked, e.lookPath, e.in.Env)
	for _, tool := range res.Missing {
		e.notRun = append(e.notRun, i18n.T("quality.notrun.deadcode.tool", tool))
	}
	// A tool that does not apply (deadcode in a Go library) can report
	// nothing: say so, but it is neither a pass hidden as zero findings nor
	// a "not run" that would block every push of a library under strict.
	for _, tool := range res.NotApplicable {
		e.notes = append(e.notes, i18n.T("quality.na."+tool))
	}
	// Items carry no tool, so any tool missing or failing leaves the whole
	// rule unmeasured: keeping too much beats deleting a valid exception.
	if len(res.Missing) > 0 || err != nil {
		e.unmeasured("deadcode", "")
	}
	if err != nil {
		e.notRun = append(e.notRun, i18n.T("quality.notrun.deadcode.err", err))
		return nil
	}
	root := e.in.Repo.Root
	items := GoSpans(res.Items, func(path string) ([]byte, bool) {
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		return b, err == nil
	})
	e.all = append(e.all, NewUnused(items, changed)...)
	return nil
}

func (e *evaluation) budgets() error {
	vs, notRun := BudgetViolations(e.in.Repo.Root, e.in.Config.Budgets, e.in.TestTime)
	for _, glob := range notRun {
		e.notRun = append(e.notRun, i18n.T("quality.notrun.budget", glob))
	}
	if len(vs) == 0 {
		return nil
	}
	key, err := e.contentKey()
	if err != nil {
		return err
	}
	for i := range vs {
		vs[i].Key = key + ":" + vs[i].Symbol
	}
	e.all = append(e.all, vs...)
	return nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// Gate wraps Evaluate as the "quality" check. Target.Run false gives Skipped
// with the skipped refs as the reason; a first push with no base (see
// Target.FirstPush) gives Skipped too; violations give Failed; only NotRun
// reasons give NotRun; else Passed. An Evaluate error fails the check: a
// broken exceptions file must not let a push through. Refs skipped because
// they are not checked out get one line each and never change the outcome.
// out, when non-nil, receives the report (used by accept).
func Gate(in In, out *Report) checks.Check {
	return checks.Check{
		ID:    "quality",
		Title: i18n.T("quality.title"),
		Run: func(ctx context.Context, w io.Writer) checks.Outcome {
			for _, ref := range in.Target.Skipped {
				fmt.Fprintln(w, i18n.T("quality.skipped.ref", ref))
			}
			if !in.Target.Run {
				if len(in.Target.Skipped) == 0 {
					return checks.Outcome{Status: checks.Skipped, Reason: i18n.T("quality.skipped.none")}
				}
				return checks.Outcome{Status: checks.Skipped, Reason: i18n.T("quality.skipped.reason", strings.Join(in.Target.Skipped, ", "))}
			}
			if in.Target.FirstPush() {
				msg := i18n.T("quality.skipped.nobase")
				fmt.Fprintln(w, msg)
				return checks.Outcome{Status: checks.Skipped, Reason: msg}
			}
			rep, err := Evaluate(ctx, in)
			if err != nil {
				msg := i18n.T("quality.err", err)
				fmt.Fprintln(w, msg)
				return checks.Outcome{Status: checks.Failed, Reason: msg}
			}
			if out != nil {
				*out = rep
			}
			writeReport(w, in.Target.Base, rep)
			switch {
			case len(rep.Violations) > 0:
				return checks.Outcome{Status: checks.Failed, Reason: countText("quality.reason", len(rep.Violations))}
			case len(rep.NotRun) > 0:
				return checks.Outcome{Status: checks.NotRun, Reason: strings.Join(rep.NotRun, "; ")}
			}
			return checks.Outcome{Status: checks.Passed}
		},
	}
}
