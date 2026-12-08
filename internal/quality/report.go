package quality

import (
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/Tefouet/hugin-ci/internal/i18n"
)

// writeReport prints the degradations (header, one line each, how to fix),
// then the waived violations, the measures not run and the notes.
func writeReport(w io.Writer, base string, rep Report) {
	if n := len(rep.Violations); n > 0 {
		against := i18n.T("quality.nobase")
		if base != "" {
			against = base[:min(7, len(base))]
		}
		fmt.Fprintln(w, countText("quality.header", n, against))
		for _, v := range rep.Violations {
			fmt.Fprintln(w, violationLine(v))
		}
		fmt.Fprintln(w, i18n.T("quality.hint", AcceptedPath))
	}
	for _, v := range rep.Waived {
		what := location(v)
		if v.Symbol != "" {
			what += " " + v.Symbol
		}
		fmt.Fprintln(w, i18n.T("quality.waived", what, measured(v), num(rep.accepted.value(v))))
	}
	for _, r := range rep.NotRun {
		fmt.Fprintln(w, i18n.T("quality.notrun.line", r))
	}
	for _, n := range rep.Notes {
		fmt.Fprintln(w, n)
	}
}

// countText picks "<prefix>.one" for n == 1, else "<prefix>.many" with n as
// the first argument.
func countText(prefix string, n int, args ...any) string {
	if n == 1 {
		return i18n.T(prefix+".one", args...)
	}
	return i18n.T(prefix+".many", append([]any{n}, args...)...)
}

func violationLine(v Violation) string {
	switch v.Rule {
	case "complexity":
		return i18n.T("quality.line.complexity", location(v), v.Symbol, num(v.Measured), num(v.Threshold))
	case "duplication":
		return i18n.T("quality.line.duplication", location(v), num(v.Measured), num(v.Threshold), v.note)
	case "deadcode":
		return i18n.T("quality.line.deadcode", location(v), v.Symbol)
	case "coverage":
		return i18n.T("quality.line.coverage", measured(v), num(v.Threshold), v.note)
	case "budget":
		if v.Symbol == "tests" {
			return i18n.T("quality.line.budget.tests", measured(v), seconds(v.Threshold))
		}
		return i18n.T("quality.line.budget.files", location(v), num(v.Measured), num(v.Threshold))
	}
	return i18n.T("quality.line.other", location(v), v.Symbol, v.Rule, num(v.Measured), num(v.Threshold))
}

// location is "file:line", "file" without a line, or the rule name for
// whole-change measures such as coverage.
func location(v Violation) string {
	switch {
	case v.File == "":
		return v.Rule
	case v.Line > 0:
		return fmt.Sprintf("%s:%d", v.File, v.Line)
	}
	return v.File
}

// measured formats v.Measured for its rule: coverage rounded down to one
// decimal (so 79.96 never shows as 80), test time in seconds.
func measured(v Violation) string {
	switch {
	case v.Rule == "coverage":
		return num(math.Floor(v.Measured*10) / 10)
	case v.Rule == "budget" && v.Symbol == "tests":
		return seconds(v.Measured)
	}
	return num(v.Measured)
}

func num(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

func seconds(f float64) string { return num(math.Round(f*1000) / 1000) }

// lineRanges merges consecutive lines of the same file into "file:a-b" and
// joins at most max ranges, followed by "…" when there are more. locs must
// be sorted by file then line.
func lineRanges(locs []Loc, max int) string {
	var parts []string
	for i := 0; i < len(locs); {
		j := i
		for j+1 < len(locs) && locs[j+1].File == locs[i].File && locs[j+1].Line == locs[j].Line+1 {
			j++
		}
		if len(parts) == max {
			parts = append(parts, "…")
			break
		}
		if j == i {
			parts = append(parts, fmt.Sprintf("%s:%d", locs[i].File, locs[i].Line))
		} else {
			parts = append(parts, fmt.Sprintf("%s:%d-%d", locs[i].File, locs[i].Line, locs[j].Line))
		}
		i = j + 1
	}
	return strings.Join(parts, ", ")
}
