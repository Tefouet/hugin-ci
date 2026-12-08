package hook

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"

	"github.com/Tefouet/hugin-ci/internal/checks"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/quality"
)

// conclusion is what a mode's conclude function decides on.
type conclusion struct {
	out, errOut io.Writer
	root        string
	strict      bool
	rep         checks.Report   // every check, the gate last
	gate        *quality.Report // nil when the gate did not complete
}

// captureGate is quality.Gate filling *rep and setting *evaluated when
// Evaluate completed within its deadline. Gate fails without violations only
// on an Evaluate error, and skips only when there is no target: neither is a
// report to accept.
func captureGate(in quality.In, rep *quality.Report, evaluated *bool) checks.Check {
	g := quality.Gate(in, rep)
	run := g.Run
	g.Run = func(ctx context.Context, w io.Writer) checks.Outcome {
		o := run(ctx, w)
		switch o.Status {
		case checks.Passed, checks.NotRun:
			*evaluated = ctx.Err() == nil
		case checks.Failed:
			*evaluated = ctx.Err() == nil && len(rep.Violations) > 0
		}
		return o
	}
	return g
}

// concludeAccept writes the exceptions file when every non-gate check is
// non-blocking (same rules as Verify) and the gate completed.
func concludeAccept(c conclusion) int {
	var others checks.Report
	for _, r := range c.rep.Results {
		if r.Check.ID != gateID {
			others.Results = append(others.Results, r)
		}
	}
	if others.Blocking(c.strict) {
		fmt.Fprintln(c.errOut, i18n.T("accept.refused.checks"))
		return 1
	}
	if c.gate == nil {
		fmt.Fprintln(c.errOut, i18n.T("accept.refused.gate"))
		return 1
	}
	old, err := quality.LoadAccepted(c.root)
	if err != nil {
		fmt.Fprintln(c.errOut, err)
		return 1
	}
	next := old.With(c.gate.All, c.gate.Unmeasured)

	fmt.Fprintln(c.out)
	for _, r := range c.gate.NotRun {
		fmt.Fprintln(c.out, i18n.T("accept.notrun", r))
	}
	_, statErr := os.Stat(filepath.Join(c.root, filepath.FromSlash(quality.AcceptedPath)))
	if len(next.Entries) == 0 && errors.Is(statErr, fs.ErrNotExist) {
		fmt.Fprintln(c.out, i18n.T("accept.none"))
		return 0
	}
	if err := next.Save(c.root); err != nil {
		fmt.Fprintln(c.errOut, err)
		return 1
	}
	current := map[[2]string]bool{}
	for _, v := range c.gate.All {
		current[[2]string{v.Rule, v.Key}] = true
	}
	kept := map[[2]string]bool{}
	for _, en := range next.Entries {
		id := [2]string{en.Rule, en.Key}
		kept[id] = true
		msg := "accept.recorded"
		if !current[id] { // only With's unmeasured entries have no violation
			msg = "accept.kept"
		}
		fmt.Fprintln(c.out, i18n.T(msg, en.Rule, en.Key, formatValue(en.Value)))
	}
	for _, en := range old.Entries {
		if !kept[[2]string{en.Rule, en.Key}] {
			fmt.Fprintln(c.out, i18n.T("accept.pruned", en.Rule, en.Key, formatValue(en.Value)))
		}
	}
	fmt.Fprintln(c.out, i18n.T("accept.commit", quality.AcceptedPath))
	return 0
}

func formatValue(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }
