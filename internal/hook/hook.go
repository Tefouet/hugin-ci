// Package hook orchestrates a hook run: open the repository, load the
// configuration, run the planned checks, record the run, print the summary
// and notify. The history is best effort: its failure only prints a warning,
// and the exit code always reflects the checks.
package hook

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Tefouet/hugin-ci/internal/act"
	"github.com/Tefouet/hugin-ci/internal/checks"
	"github.com/Tefouet/hugin-ci/internal/config"
	"github.com/Tefouet/hugin-ci/internal/failsum"
	"github.com/Tefouet/hugin-ci/internal/fingerprint"
	"github.com/Tefouet/hugin-ci/internal/flaky"
	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/notify"
	"github.com/Tefouet/hugin-ci/internal/quality"
	"github.com/Tefouet/hugin-ci/internal/record"
	"github.com/Tefouet/hugin-ci/internal/secrets"
	"github.com/Tefouet/hugin-ci/internal/toolget"
	"github.com/Tefouet/hugin-ci/internal/workflows"
)

// Env is everything a hook run reads from or writes to the outside world.
type Env struct {
	Dir, DataDir, ConfigDir string
	Source                  string // overrides the mode’s default source when set
	IDFile                  string // receives the run ID immediately after Begin
	ActHost                 bool   // act runs the jobs on this machine, without Docker
	ActOffline              bool   // act runs the jobs without network (--offline)
	Stdin                   io.Reader
	Stdout, Stderr          io.Writer
	Notifier                notify.Notifier
	Getenv                  func(string) string
	Version                 string
}

// mode describes one kind of run.
type mode struct {
	kind, source string
	plan         func(gitx.Repo, config.Config, checks.Workspace) []checks.Check
	worktree     bool // warn about uncommitted changes, mark the tree passed on success
	readCache    bool
	tests        bool // record per-test outcomes and show flaky hints
	// conclude, when set, decides the exit code instead of the usual rule
	// and replaces marking the tree passed. It gets the run's report and the
	// gate's report, nil when the gate did not complete an evaluation.
	conclude func(c conclusion) int
	// notification returns the body to notify, if any, for a run that
	// failed or not.
	notification func(cfg config.Config, failed bool) (string, bool)
}

var (
	preCommitMode = mode{
		kind: "pre-commit", source: "git", plan: preCommitPlan,
		notification: func(cfg config.Config, failed bool) (string, bool) {
			return i18n.T("notify.commit.failed"), failed && cfg.Notify != "never"
		},
	}
	prePushMode = mode{
		kind: "pre-push", source: "git", plan: checks.PrePushIn,
		worktree: true, readCache: true, tests: true, notification: pushNotification,
	}
	// verifyMode does not notify: the user is at the terminal, and the fixed
	// notification copy speaks of a push that is not happening.
	verifyMode = mode{
		kind: "verify", source: "manual", plan: checks.PrePushIn,
		worktree: true, tests: true,
		notification: func(config.Config, bool) (string, bool) { return "", false },
	}
	// acceptMode runs the verify checks, never reads or writes the pass
	// cache, and records the gate's degradations as exceptions.
	acceptMode = mode{
		kind: "accept", source: "manual", plan: checks.PrePushIn,
		worktree: true, conclude: concludeAccept,
		notification: func(config.Config, bool) (string, bool) { return "", false },
	}
)

// preCommitPlan has no use for the run workspace.
func preCommitPlan(r gitx.Repo, c config.Config, _ checks.Workspace) []checks.Check {
	return checks.PreCommit(r, c)
}

func pushNotification(cfg config.Config, failed bool) (string, bool) {
	if failed {
		return i18n.T("notify.push.failed"), cfg.Notify != "never"
	}
	return i18n.T("notify.push.passed"), cfg.Notify == "always"
}

// PreCommit runs the pre-commit checks on the staged content.
func PreCommit(ctx context.Context, e Env) int {
	repo, cfg, code, ok := setup(ctx, e, true)
	if !ok {
		return code
	}
	return execute(ctx, e, repo, cfg, preCommitMode, nil)
}

// Verify runs the pre-push checks on the working tree, without reading the
// push from stdin and without reading the pass cache. A pass still marks the
// tree, so pushing it afterwards is cached.
func Verify(ctx context.Context, e Env) int {
	repo, cfg, code, ok := setup(ctx, e, false)
	if !ok {
		return code
	}
	return execute(ctx, e, repo, cfg, verifyMode, nil)
}

// Act runs one workflow (or, with job, that job and the jobs it needs) and records the declared jobs as act reports them.
func Act(ctx context.Context, e Env, file, event, job string) int {
	repo, cfg, code, ok := setup(ctx, e, false)
	if !ok {
		return code
	}
	if !slices.Contains(workflows.ActEvents, event) {
		fmt.Fprintln(e.Stderr, i18n.T("act.err.event", event))
		return 2
	}
	w, err := act.LoadWorkflow(repo.Root, file)
	if err != nil {
		fmt.Fprintln(e.Stderr, err)
		return 2
	}
	if w.ParseError != "" || len(w.Jobs) == 0 {
		fmt.Fprintln(e.Stderr, i18n.T("act.err.nojobs", file))
		return 2
	}
	// act exits with "Could not find any stages to run" for an event the
	// workflow does not declare; refuse it here, before anything is recorded.
	if runnable := workflows.RunnableEvents(w.File); !slices.Contains(runnable, event) {
		if len(runnable) == 0 {
			fmt.Fprintln(e.Stderr, i18n.T("act.err.notrigger", file, strings.Join(w.Events, ", ")))
		} else {
			fmt.Fprintln(e.Stderr, i18n.T("act.err.trigger", file, event, strings.Join(runnable, ", ")))
		}
		return 2
	}
	w.Job = job
	if job != "" && !slices.ContainsFunc(w.Jobs, func(j workflows.Job) bool { return j.ID == job }) {
		var ids []string
		for _, j := range w.Jobs {
			ids = append(ids, j.ID)
		}
		fmt.Fprintln(e.Stderr, i18n.T("act.err.job", job, file, strings.Join(ids, ", ")))
		return 2
	}
	selection := w.Selection()
	source := e.Source
	if source == "" {
		source = "manual"
	}
	h := openHistory(e, record.Meta{Project: filepath.Base(repo.Root), Branch: repo.Branch(ctx), Kind: "workflow", Source: source})
	// Network "none" when --offline or act.network asks for it.
	offline := e.ActOffline || cfg.Act.Network == "none"
	info := runInfo(ctx, repo, e.Version)
	info.Network = "host"
	if offline {
		info.Network = "none"
	}
	h.setInfo(info)
	out := io.MultiWriter(e.Stdout, h.output())
	if offline && !e.ActHost {
		// First line of the log: the failure summary looks for it.
		fmt.Fprintln(out, i18n.T("act.network.none"))
	}
	getenv := e.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	if getenv("HUGIN_CI_NO_REDACT") == "1" {
		fmt.Fprintln(out, i18n.T("hook.redact.off"))
	} else {
		// act lines are already cut: only Line is used.
		w.Redact = secrets.NewRedactor(io.Discard, repo.Root, secrets.EnvTargets(checks.CleanEnv(os.Environ()))).Line
	}
	if job != "" {
		if others := slices.DeleteFunc(slices.Clone(selection), func(id string) bool { return id == job }); len(others) > 0 {
			fmt.Fprintln(out, i18n.T("act.job.selection", job, strings.Join(others, ", ")))
		} else {
			fmt.Fprintln(out, i18n.T("act.job.alone", job))
		}
	}
	for _, id := range selection {
		h.event(id, record.StatusPlanned, "")
	}
	for _, j := range w.Jobs {
		if !slices.Contains(selection, j.ID) {
			h.event(j.ID, record.StatusSkipped, i18n.T("act.reason.notselected", job))
		}
	}

	// Host mode runs the whole run on this machine: there is no container
	// whose network could be cut, so the run is refused.
	if offline && e.ActHost {
		msg := i18n.T("act.reason.nonetworkhost")
		fmt.Fprintln(out, msg)
		for _, id := range selection {
			h.event(id, record.StatusNotRun, msg)
		}
		h.finish(2)
		return 2
	}
	// A job with its own network (services, container options) would keep
	// it under --network none: refuse rather than run it with network.
	if offline {
		var own []string
		for _, j := range w.Jobs {
			if j.OwnNetwork && slices.Contains(selection, j.ID) {
				own = append(own, j.ID)
			}
		}
		if len(own) > 0 {
			msg := i18n.T("act.reason.ownnetwork", strings.Join(own, ", "))
			fmt.Fprintln(out, msg)
			for _, id := range selection {
				h.event(id, record.StatusNotRun, msg)
			}
			h.finish(2)
			return 2
		}
	}
	reason, ok := act.Preflight(ctx, exec.LookPath, func(ctx context.Context) error {
		if e.ActHost {
			return nil // no container to start
		}
		cmd := exec.CommandContext(ctx, "docker", "info")
		cmd.Dir = repo.Root
		return cmd.Run()
	})
	if !ok {
		code = 2
		if ctx.Err() != nil {
			code = 1
			reason = "act.reason.canceled"
		}
		msg := i18n.T(reason)
		fmt.Fprintln(out, msg)
		for _, id := range selection {
			h.event(id, record.StatusNotRun, msg)
		}
		h.finish(code)
		return code
	}
	// A host port something already holds makes the job that publishes it
	// fail in "Set up job": say who holds it and how to free it, instead.
	if !e.ActHost {
		if uses := act.BusyPorts(ctx, w.HostPorts()); len(uses) > 0 {
			var ports []string
			for _, u := range uses {
				ports = append(ports, u.Port)
				fmt.Fprintln(out, i18n.T("act.port.busy", u.Port, u.Owner()))
				if u.Stop != "" {
					fmt.Fprintln(out, i18n.T("act.port.stop", u.Stop))
				}
				fmt.Fprintln(out, i18n.T("act.port.inspect", u.Inspect))
			}
			msg := i18n.T("act.reason.port", strings.Join(ports, ", "))
			for _, id := range selection {
				h.event(id, record.StatusNotRun, msg)
			}
			h.finish(2)
			return 2
		}
	}
	w.Steps = h.steps()
	w.Host = e.ActHost
	w.PackageCache = cfg.Act.PackageCache
	if offline {
		w.Network = "none"
	}
	h.collectTools(func() []record.ToolUse { return actTools(ctx, repo.Root, e.ActHost) })
	if w.Host {
		fmt.Fprintln(out, i18n.T("act.host"))
	}
	code, err = w.Run(ctx, event, out, func(c act.Change) {
		reason := c.Reason
		if reason != "" {
			reason = i18n.T(reason)
		}
		h.event(c.JobID, c.Status, reason)
	})
	switch {
	case ctx.Err() != nil:
		fmt.Fprintln(out, i18n.T("act.reason.canceled"))
	case err != nil:
		fmt.Fprintln(io.MultiWriter(e.Stderr, h.output()), i18n.T("act.err.run", err))
	}
	if code != 0 || err != nil {
		code = 1
	}
	if code != 0 {
		writeFailure(e.Stdout, h.failure("workflow", repo.Root))
	}
	h.finish(code)
	return code
}

// Accept runs the same checks as Verify (no cache read). If a non-gate
// check failed it prints why and returns 1 without writing. Otherwise it
// writes LoadAccepted(root).With(report.All, report.Unmeasured) to
// .hugin-ci/accepted.json (entries of rules or files not measured on this
// machine are kept, not pruned), prints each recorded, kept and pruned
// entry, reminds the user to commit the file, and returns 0. It never runs
// git add/commit.
//
// It also refuses, writing nothing, when the gate is disabled or did not
// complete (error, timeout, unresolvable HEAD). Measures not run (a missing
// tool) do not block it: they are listed as not accepted.
func Accept(ctx context.Context, e Env) int {
	repo, cfg, code, ok := setup(ctx, e, false)
	if !ok {
		return code
	}
	if cfg.Disabled["quality"] {
		fmt.Fprintln(e.Stderr, i18n.T("accept.disabled"))
		return 1
	}
	return execute(ctx, e, repo, cfg, acceptMode, nil)
}

// setup opens the repository and loads the configuration. Outside a
// repository a hook (quietNotRepo) exits 0 silently; any other failure prints
// the error and gives exit code 2. The language is initialised from the
// configuration; messages printed before that use the caller's i18n.Init.
func setup(ctx context.Context, e Env, quietNotRepo bool) (gitx.Repo, config.Config, int, bool) {
	repo, err := gitx.Open(ctx, e.Dir)
	if errors.Is(err, gitx.ErrNotRepo) {
		if quietNotRepo {
			return repo, config.Config{}, 0, false
		}
		fmt.Fprintln(e.Stderr, i18n.T("hook.err.notrepo", e.Dir))
		return repo, config.Config{}, 2, false
	}
	if err != nil {
		fmt.Fprintln(e.Stderr, err)
		return repo, config.Config{}, 2, false
	}
	cfg, err := config.Load(repo.Root, e.ConfigDir)
	if err != nil {
		fmt.Fprintln(e.Stderr, err)
		return repo, config.Config{}, 2, false
	}
	i18n.Init(cfg.Lang)
	return repo, cfg, 0, true
}

// execute runs steps 3 to 10 of the flow for an opened repository. refs are
// the pushed refs (nil for verify): in a worktree mode, unless quality is
// disabled, the quality gate runs after the language checks on the ref that
// matches HEAD.
func execute(ctx context.Context, e Env, repo gitx.Repo, cfg config.Config, m mode, refs []quality.PushRef) int {
	meta := record.Meta{Project: filepath.Base(repo.Root), Branch: repo.Branch(ctx), Kind: m.kind, Source: m.source}
	if e.Source != "" {
		meta.Source = e.Source
	}
	getenv := e.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	if getenv("HUGIN_CI_SKIP") == "1" {
		h := openHistory(e, meta)
		h.event("", record.StatusSkipped, "HUGIN_CI_SKIP=1")
		fmt.Fprintln(io.MultiWriter(e.Stdout, h.output()), i18n.T("hook.skipped"))
		h.finish(0)
		return 0
	}

	h := openHistory(e, meta)
	h.setInfo(runInfo(ctx, repo, e.Version))
	out := h.redacted(io.MultiWriter(e.Stdout, h.output()), repo.Root, getenv)
	if m.worktree && hasUncommittedChanges(ctx, repo) {
		msg := i18n.T("hook.warn.dirty")
		fmt.Fprintln(e.Stderr, msg)
		fmt.Fprintln(h.output(), msg)
	}

	// Per-run scratch dir for check artifacts (the Go coverage profile). It
	// is created after the HUGIN_CI_SKIP return and removed by the defer on
	// every later path, cache hit included. The gate reads it too, so it
	// runs before this cleanup.
	artifacts, err := os.MkdirTemp("", "hugin-ci-run-")
	if err != nil {
		artifacts = "" // no workspace: checks run without artifacts
	} else {
		defer os.RemoveAll(artifacts)
	}
	cs := m.plan(repo, cfg, checks.Workspace{Artifacts: artifacts})
	gate := m.worktree && !cfg.Disabled["quality"]
	if len(cs) == 0 && !gate {
		// Nothing to check is not a success worth notifying or caching.
		fmt.Fprintln(out, i18n.T("hook.noplan"))
		h.finish(0)
		return 0
	}
	if reason := trustGate(e, repo, cfg, m, out); reason != "" {
		h.event(trustID, record.StatusFailed, reason)
		sendNotification(e, cfg, m, true, reason)
		h.finish(1)
		return 1
	}
	var target quality.Target
	var targetErr error
	salt := cfg.Hash() + "|" + e.Version
	if gate {
		target, targetErr = quality.ResolveTarget(ctx, repo, refs)
		// A pass is valid only for the same base and gate decision.
		salt += fmt.Sprintf("|base=%s|run=%t", target.Base, target.Run)
	}
	var key string
	keyOK := false
	if m.worktree && m.conclude == nil && targetErr == nil {
		// A fingerprint error is a cache miss: run the checks, mark nothing.
		k, err := fingerprint.Worktree(ctx, repo, salt)
		key, keyOK = k, err == nil
	}
	// The gate is not part of a cache hit: the key covers the content, the
	// config and the base, so a hit means the gate passed too.
	if m.readCache && keyOK && h.passed(key) {
		for _, c := range cs {
			h.event(c.ID, record.StatusCached, "")
		}
		fmt.Fprintln(out, i18n.T("hook.cached"))
		sendNotification(e, cfg, m, false, "")
		h.finish(0)
		return 0
	}

	var col flaky.Collector
	var testKey, project string
	checkCtx := ctx
	collectTests := m.tests && h.store != nil
	if collectTests {
		k, err := flaky.Key(ctx, repo, cfg)
		if err == nil {
			testKey = k
		}
		project = record.ProjectID(repo.Root)
		checkCtx = col.Context(ctx)
	}
	for _, c := range cs {
		h.event(c.ID, record.StatusPlanned, "")
	}
	if gate {
		h.event(gateID, record.StatusPlanned, "")
	}
	onEvent := func(id string, st checks.Status, reason string) {
		h.event(id, recordStatus(st), reason)
	}
	// After the cache check: a cache hit runs no tool.
	h.collectTools(func() []record.ToolUse { return toolUses(ctx, repo.Root, checks.Requirements(repo, cfg)) })
	started := time.Now()
	rep := checks.RunAll(checkCtx, cs, out, onEvent)
	var gateRep *quality.Report
	if gate {
		in := quality.In{
			Repo: repo, Config: cfg, Target: target, Artifacts: artifacts,
			Started: started, TestTime: testTime(rep),
			LookPath: toolget.LookPath(exec.LookPath), Env: checks.CleanEnv(os.Environ()),
		}
		var g checks.Check
		var captured quality.Report
		evaluated := false
		if m.conclude != nil {
			g = captureGate(in, &captured, &evaluated)
		} else {
			g = quality.Gate(in, nil)
		}
		g = boundedCheck(g, cfg.Timeout)
		if targetErr != nil {
			g = notRunCheck(g, i18n.T("hook.quality.target", targetErr))
		}
		rep.Results = append(rep.Results, checks.RunAll(ctx, []checks.Check{g}, out, onEvent).Results...)
		if evaluated {
			gateRep = &captured
		}
	}
	if collectTests {
		for _, r := range rep.Results {
			if languageIDs[r.Check.ID] {
				st := r.Outcome.Status
				if checks.IsInterrupted(r.Outcome) {
					st = checks.NotRun
				}
				col.SetOutcome(r.Check.ID, st)
			}
		}
		h.withStore(func(s *record.Store) {
			_ = flaky.Record(s, project, testKey, &col, time.Now())
		})
	}
	writeSummary(out, rep)
	if collectTests {
		h.withStore(func(s *record.Store) {
			for _, line := range flaky.Hints(s, project, &col, time.Now()) {
				fmt.Fprintln(out, line)
			}
		})
	}

	code := 0
	if m.conclude != nil {
		code = m.conclude(conclusion{
			out: out, errOut: io.MultiWriter(e.Stderr, h.output()),
			root: repo.Root, strict: cfg.Strict, rep: rep, gate: gateRep,
		})
	} else {
		if rep.Blocking(cfg.Strict) {
			code = 1
		}
		if allPassed(rep) && m.worktree && keyOK {
			h.markPassed(key)
		}
	}
	var why failsum.Summary
	if code != 0 {
		why = h.failure(m.kind, repo.Root)
		writeFailure(e.Stdout, why)
	}
	sendNotification(e, cfg, m, code != 0, why.First())
	h.finish(code)
	return code
}

// gateID is the check ID of the quality gate.
const gateID = "quality"

// languageIDs are the checks whose durations make up the test time budget.
var languageIDs = map[string]bool{"node": true, "rust": true, "go": true, "python": true}

// testTime sums the durations of the language checks of rep.
func testTime(rep checks.Report) time.Duration {
	var d time.Duration
	for _, r := range rep.Results {
		if languageIDs[r.Check.ID] {
			d += r.Duration
		}
	}
	return d
}

// boundedCheck runs c under a deadline of d, like every language check. A
// timeout fails the check, whatever c reported: a gate cut short must not let
// a push through.
func boundedCheck(c checks.Check, d time.Duration) checks.Check {
	run := c.Run
	c.Run = func(ctx context.Context, w io.Writer) checks.Outcome {
		ctx, cancel := context.WithTimeout(ctx, d)
		defer cancel()
		o := run(ctx, w)
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			reason := i18n.T("hook.quality.timeout", d)
			fmt.Fprintln(w, reason)
			return checks.Outcome{Status: checks.Failed, Reason: reason}
		}
		return o
	}
	return c
}

// notRunCheck replaces c's work with a NotRun outcome giving reason.
func notRunCheck(c checks.Check, reason string) checks.Check {
	c.Run = func(_ context.Context, w io.Writer) checks.Outcome {
		fmt.Fprintln(w, reason)
		return checks.Outcome{Status: checks.NotRun, Reason: reason}
	}
	return c
}

// allPassed reports whether the run is a real success worth caching: a
// non-empty plan where every check passed. A not-run check (missing tool) is
// not a pass even when it is not blocking, so installing the tool later takes
// effect on the next push.
func allPassed(rep checks.Report) bool {
	if len(rep.Results) == 0 {
		return false
	}
	for _, r := range rep.Results {
		if r.Outcome.Status != checks.Passed { // Skipped is not a pass either
			return false
		}
	}
	return true
}

// hasUncommittedChanges reports changes to tracked files. An error counts as
// no change: the warning is informative only.
func hasUncommittedChanges(ctx context.Context, repo gitx.Repo) bool {
	out, err := repo.Git(ctx, "--no-optional-locks", "status", "--porcelain", "--untracked-files=no")
	return err == nil && len(out) > 0
}

// notifyBodyMax is the longest notification body, in characters.
const notifyBodyMax = 120

// sendNotification notifies per the mode and cfg.Notify. A failed run's body
// ends with first, the first line of why it failed, when there is one.
// Errors are ignored.
func sendNotification(e Env, cfg config.Config, m mode, failed bool, first string) {
	if e.Notifier == nil {
		return
	}
	if body, ok := m.notification(cfg, failed); ok {
		if failed && first != "" {
			body += i18n.T("notify.failure.suffix", first)
		}
		if r := []rune(body); len(r) > notifyBodyMax {
			body = string(r[:notifyBodyMax])
		}
		_ = e.Notifier.Notify(i18n.T("notify.title"), body)
	}
}

// failureLines is how many lines the failure block shows, all units together.
const failureLines = 6

// writeFailure prints why a run failed: the header, then the first lines of
// the failed units in order; a unit without a line says so after its title.
// It prints nothing for an empty summary. Callers write it to the terminal
// only: the run's log is what the summary is read from.
func writeFailure(out io.Writer, s failsum.Summary) {
	var lines []string
	add := func(title, text string) {
		if title == "" {
			lines = append(lines, "  "+text)
		} else {
			lines = append(lines, i18n.T("hook.failure.line", title, text))
		}
	}
collect:
	for _, u := range s.Units {
		if len(u.Lines) == 0 && u.Title() != "" && len(lines) < failureLines {
			add(u.Title(), i18n.T("hook.failure.none"))
		}
		for _, l := range u.Lines {
			if len(lines) == failureLines {
				break collect
			}
			add(u.Title(), l.Text)
		}
	}
	if len(lines) == 0 && s.Hint == "" {
		return
	}
	fmt.Fprintln(out)
	fmt.Fprintln(out, i18n.T("hook.failure.head"))
	for _, l := range lines {
		fmt.Fprintln(out, l)
	}
	if s.Hint != "" {
		fmt.Fprintln(out, "  "+s.Hint)
	}
}

func recordStatus(st checks.Status) record.Status {
	switch st {
	case checks.Passed:
		return record.StatusPassed
	case checks.Failed:
		return record.StatusFailed
	case checks.NotRun:
		return record.StatusNotRun
	case checks.Cached:
		return record.StatusCached
	case checks.Started:
		return record.StatusStarted
	case checks.Skipped:
		return record.StatusNotApplicable
	default:
		return record.StatusFailed
	}
}

// summaryMark is the leading mark of a summary line. A cached check passed.
func summaryMark(st checks.Status) string {
	switch st {
	case checks.Passed, checks.Cached:
		return "✓"
	case checks.NotRun, checks.Skipped:
		return "–"
	default:
		return "✗"
	}
}

// writeSummary prints one line per check, in plan order.
func writeSummary(out io.Writer, rep checks.Report) {
	if len(rep.Results) == 0 {
		return
	}
	fmt.Fprintln(out)
	for _, r := range rep.Results {
		dur := r.Duration.Round(100 * time.Millisecond).String()
		fmt.Fprintln(out, i18n.T("hook.summary.line", summaryMark(r.Outcome.Status), r.Check.Title, dur))
	}
}

// history wraps the record store. When the store cannot be opened or the run
// cannot begin, it degrades to a no-op after one warning on stderr. Its
// methods are safe for concurrent use.
type history struct {
	mu     sync.Mutex
	stderr io.Writer
	store  *record.Store // nil when unavailable
	run    *record.Run   // nil when unavailable
	// red, when set, carries the run's output; finish flushes it first.
	red *secrets.Redactor
	// tools, when set, delivers the tools the run used; finish records them.
	tools <-chan []record.ToolUse
}

// setInfo records what the run checks; a failure only warns.
func (h *history) setInfo(i record.Info) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.run == nil {
		return
	}
	if err := h.run.SetInfo(i); err != nil {
		h.warn(err)
	}
}

// collectTools looks up the tools in the background, so the checks never
// wait for it; finish waits and records them.
func (h *history) collectTools(f func() []record.ToolUse) {
	if h.run == nil {
		return
	}
	ch := make(chan []record.ToolUse, 1)
	go func() { ch <- f() }()
	h.tools = ch
}

// redacted returns w behind a secrets redactor that finish flushes, or w
// itself, after a notice, when HUGIN_CI_NO_REDACT=1.
func (h *history) redacted(w io.Writer, root string, getenv func(string) string) io.Writer {
	if getenv("HUGIN_CI_NO_REDACT") == "1" {
		fmt.Fprintln(w, i18n.T("hook.redact.off"))
		return w
	}
	h.red = secrets.NewRedactor(w, root, secrets.EnvTargets(checks.CleanEnv(os.Environ())))
	return h.red
}

func openHistory(e Env, m record.Meta) *history {
	h := &history{stderr: e.Stderr}
	s, err := record.Open(e.DataDir)
	if err != nil {
		h.warn(err)
		return h
	}
	r, err := s.Begin(m)
	if err != nil {
		h.warn(err)
		s.Close()
		return h
	}
	if e.IDFile != "" {
		if err := record.WriteIDFile(e.IDFile, r.ID); err != nil {
			fmt.Fprintln(e.Stderr, i18n.T("verify.warn.idfile", err))
		}
	}
	h.store, h.run = s, r
	return h
}

func (h *history) warn(err error) {
	fmt.Fprintln(h.stderr, i18n.T("hook.warn.history", err))
}

func (h *history) output() io.Writer {
	if h.run == nil {
		return io.Discard
	}
	return h.run.Output()
}

// steps returns the run's steps file writer, or nil without a history.
func (h *history) steps() io.Writer {
	if h.run == nil {
		return nil
	}
	return h.run.Steps()
}

func (h *history) withStore(f func(*record.Store)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.store != nil {
		f(h.store)
	}
}

func (h *history) event(check string, st record.Status, reason string) {
	if h.run == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.run.Event(check, st, reason)
}

func (h *history) passed(key string) bool {
	if h.store == nil {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.store.Passed(key)
}

func (h *history) markPassed(key string) {
	if h.store == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	_ = h.store.MarkPassed(key) // a lost cache entry only costs a rerun
}

// failure summarises why the run failed, from its log and, for a workflow,
// its steps file. The log is written unbuffered, so it is complete as of now.
// Call it before finish; without a history the summary is empty.
func (h *history) failure(kind, root string) failsum.Summary {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.store == nil || h.run == nil {
		return failsum.Summary{}
	}
	var log io.Reader
	if path, err := h.store.LogPath(h.run.ID); err == nil {
		if f, err := os.Open(path); err == nil {
			defer f.Close()
			log = f
		}
	}
	var steps *act.Steps
	if kind == "workflow" {
		if path, err := h.store.StepsPath(h.run.ID); err == nil {
			if f, err := os.Open(path); err == nil {
				defer f.Close()
				st := act.ReadSteps(f)
				steps = &st
			}
		}
	}
	return failsum.ForRun(kind, true, log, steps, root)
}

// finish records the exit code and closes the store.
func (h *history) finish(code int) {
	if h.red != nil {
		h.red.Close()
		h.red = nil
	}
	if h.run == nil {
		return
	}
	var tools []record.ToolUse
	if h.tools != nil {
		tools = <-h.tools
		h.tools = nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := h.run.AddTools(tools); err != nil {
		h.warn(err)
	}
	if err := h.run.Finish(code); err != nil {
		h.warn(err)
	}
	h.store.Close()
	h.run, h.store = nil, nil
}
