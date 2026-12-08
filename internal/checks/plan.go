package checks

import (
	"context"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/Tefouet/hugin-ci/internal/config"
	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/secrets"
	"github.com/Tefouet/hugin-ci/internal/tests"
	"github.com/Tefouet/hugin-ci/internal/workflows"
)

// Requirement lists the external binaries a detected language check needs.
type Requirement struct {
	CheckID string
	Tools   []string
}

// language describes one auto-detected language check. PrePush and
// Requirements both walk this table, so they cannot drift apart.
type language struct {
	id     string
	detect func(root string) bool
	tools  func(root string) []string
	// native runs a check that provides its own test data. Node uses JUnit.
	native func(ctx context.Context, root string, ws Workspace, out io.Writer) Outcome
}

// languages is in pre-push execution order.
var languages = []language{
	{"node", detectNode, nodeTools, nil},
	{"rust", detectRust, rustTools, plain(runRust)},
	{"go", detectGo, goTools, runGo},
	{"python", detectPython, pythonTools, runPythonIn},
}

// plain adapts a language runner that does not use the workspace.
func plain(f func(context.Context, string, io.Writer) Outcome) func(context.Context, string, Workspace, io.Writer) Outcome {
	return func(ctx context.Context, root string, _ Workspace, out io.Writer) Outcome {
		return f(ctx, root, out)
	}
}

// PreCommit returns the checks of the pre-commit hook: a Gitleaks scan of the
// staged content, unless disabled.
func PreCommit(r gitx.Repo, c config.Config) []Check {
	if c.Disabled["gitleaks"] {
		return nil
	}
	return []Check{{
		ID:    "gitleaks",
		Title: i18n.T("checks.gitleaks.title"),
		Run: func(ctx context.Context, out io.Writer) Outcome {
			findings, err := secrets.ScanStaged(ctx, r)
			if err != nil {
				return failWith(out, err.Error())
			}
			for _, f := range findings {
				fmt.Fprintf(out, "%s:%d  %s  %s\n", f.File, f.Line, f.RuleID, f.Redacted)
			}
			if len(findings) > 0 {
				return Outcome{Failed, i18n.T("checks.gitleaks.found", len(findings))}
			}
			return Outcome{Status: Passed}
		},
	}}
}

// PrePush returns the checks of the pre-push hook: Actionlint when the repo
// has workflows, then node, rust, go and python when detected. Disabled
// checks are left out.
func PrePush(r gitx.Repo, c config.Config) []Check { return PrePushIn(r, c, Workspace{}) }

// PrePushIn is PrePush with a run workspace. With an Artifacts directory the
// Go check also writes its coverage profile there.
func PrePushIn(r gitx.Repo, c config.Config, ws Workspace) []Check {
	var list []Check
	if !c.Disabled["actionlint"] && workflows.Present(r.Root) {
		list = append(list, Check{
			ID:    "actionlint",
			Title: i18n.T("checks.actionlint.title"),
			Run: func(ctx context.Context, out io.Writer) Outcome {
				report := stepReporter(ctx)
				if report == nil {
					return lintWorkflows(r.Root, out)
				}
				tail := &tailWriter{w: out, n: tailLines}
				start := time.Now()
				o := lintWorkflows(r.Root, tail)
				res := StepResult{Check: "actionlint", Step: "actionlint", Status: o.Status, Reason: o.Reason, Duration: max(time.Since(start), time.Nanosecond)}
				if o.Status == Failed {
					res.Tail = tail.String()
				}
				report(res)
				return o
			},
		})
	}
	for _, l := range detected(r, c) {
		list = append(list, languageCheck(r, c, ws, l))
	}
	return list
}

// Requirements lists, for each language check PrePush would run, the binaries
// it needs. A Commands override is free-form shell, so its Tools are nil.
func Requirements(r gitx.Repo, c config.Config) []Requirement {
	var reqs []Requirement
	for _, l := range detected(r, c) {
		req := Requirement{CheckID: l.id}
		if len(c.Commands[l.id]) == 0 {
			req.Tools = l.tools(r.Root)
		}
		reqs = append(reqs, req)
	}
	return reqs
}

// detected returns the enabled languages present in the repository.
func detected(r gitx.Repo, c config.Config) []language {
	var found []language
	for _, l := range languages {
		if !c.Disabled[l.id] && l.detect(r.Root) {
			found = append(found, l)
		}
	}
	return found
}

func languageCheck(r gitx.Repo, c config.Config, ws Workspace, l language) Check {
	ws.JUnit = c.Tests.JUnit
	return Check{
		ID:    l.id,
		Title: i18n.T("checks." + l.id + ".title"),
		Run: func(ctx context.Context, out io.Writer) Outcome {
			start := time.Now()
			// One deadline for the whole check, shared by all its steps.
			ctx, cancel := withCheckTimeout(withCheckID(ctx, l.id), c.Timeout)
			defer cancel()
			cmds := c.Commands[l.id]
			if len(cmds) == 0 && l.native != nil {
				return l.native(ctx, r.Root, ws, out)
			}

			var o Outcome
			if len(cmds) > 0 {
				var steps []func(context.Context) Outcome
				for _, entry := range cmds {
					steps = append(steps, func(ctx context.Context) Outcome {
						return runShell(ctx, r.Root, out, 0, entry)
					})
				}
				o = runSteps(ctx, steps)
			} else {
				var testAttempted bool
				o, testAttempted = runNode(ctx, r.Root, out)
				if !testAttempted {
					return o
				}
			}
			if o.Status != NotRun && testSink(ctx) != nil {
				paths := tests.FindJUnit(r.Root, ws.JUnit, start)
				reportTests(ctx, junitReport(l.id, paths, ReasonNoJUnit))
			}
			return o
		},
	}
}

func junitReport(check string, paths []string, missing string) TestReport {
	r := TestReport{Check: check, Reason: missing}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		results, err := tests.ParseJUnit(data)
		if err == nil {
			r.OK = true
			r.Reason = ""
			r.Results = append(r.Results, results...)
		}
	}
	return r
}

func lintWorkflows(root string, out io.Writer) Outcome {
	issues, err := workflows.Lint(root)
	if err != nil {
		return failWith(out, err.Error())
	}
	for _, is := range issues {
		fmt.Fprintf(out, "%s:%d:%d: %s [%s]\n", is.File, is.Line, is.Col, is.Message, is.Kind)
	}
	if len(issues) > 0 {
		return Outcome{Failed, i18n.T("checks.actionlint.found", len(issues))}
	}
	return Outcome{Status: Passed}
}

// failWith writes msg to out and returns it as the Failed reason.
func failWith(out io.Writer, msg string) Outcome {
	fmt.Fprintln(out, msg)
	return Outcome{Failed, msg}
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}
