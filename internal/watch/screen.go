package watch

import (
	"fmt"
	"io"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/record"
)

// Mark returns the symbol for a check transition.
func Mark(st record.Status) string {
	switch st {
	case record.StatusPassed, record.StatusCached:
		return "✓"
	case record.StatusFailed:
		return "✗"
	case record.StatusStarted:
		return "●"
	case record.StatusPlanned:
		return "○"
	default:
		return "–"
	}
}

// RunMark returns the symbol for a run state.
func RunMark(state string) string {
	if state == "running" {
		return "●"
	}
	return Mark(record.Status(state))
}

func elapsed(d time.Duration) string {
	seconds := max(int64(d/time.Second), 0)
	return fmt.Sprintf("%d:%02d", seconds/60, seconds%60)
}

func duration(d time.Duration) string {
	return d.Round(100 * time.Millisecond).String()
}

func checkLabel(st record.Status, d time.Duration) string {
	if st == record.StatusStarted {
		return i18n.T("watch.status.started", elapsed(d))
	}
	if st == record.StatusSkipped {
		return i18n.T("history.status.skipped")
	}
	return i18n.T("watch.status." + string(st))
}

// field keeps stored names on one line and prevents them from emitting terminal controls.
func field(name string) string {
	if name == "" {
		return "-"
	}
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return '�'
		}
		return r
	}, name)
}

func shorten(s string, width int) string {
	if utf8.RuneCountInString(s) <= width {
		return s
	}
	if width < 1 {
		return ""
	}
	return string([]rune(s)[:width-1]) + "…"
}

// runRow spends the remaining columns on the project and branch, letting
// either name use the space left over by a short neighbour.
func runRow(r RunView, prefix, suffix string, width int) string {
	project, branch := field(r.Project), field(r.Branch)
	p, b := utf8.RuneCountInString(project), utf8.RuneCountInString(branch)
	space := max(2, width-utf8.RuneCountInString(prefix+"    "+suffix))
	p = min(p, max((space+1)/2, space-b))
	b = min(b, space-p)
	return prefix + shorten(project, p) + "  " + shorten(branch, b) + "  " + suffix
}

// RenderScreen writes a single frame. The caller controls terminal redraws
// and passes color according to its TTY and NO_COLOR settings.
func RenderScreen(w io.Writer, s Snapshot, width int, color bool) {
	if width <= 0 {
		width = 80
	}
	line := func(indent, mark, body string) {
		row := shorten(indent+mark+body, width)
		if color && mark != "" && strings.HasPrefix(row, indent+mark) {
			var sgr string
			switch mark {
			case "✓":
				sgr = "\x1b[32m"
			case "✗":
				sgr = "\x1b[31m"
			case "●":
				sgr = "\x1b[33m"
			}
			if sgr != "" {
				row = indent + sgr + mark + "\x1b[0m" + row[len(indent+mark):]
			}
		}
		fmt.Fprintln(w, row)
	}

	line("", "", i18n.T("watch.header", len(s.Running), s.Now.Local().Format("15:04:05")))
	fmt.Fprintln(w)
	if len(s.Running) == 0 {
		line("", "", i18n.T("watch.none"))
	}
	for _, run := range s.Running {
		tail := field(run.Kind) + "  " + elapsed(run.Duration)
		line("", RunMark(run.State), runRow(run, " ", tail, width-1))
		for _, check := range run.Checks {
			label := checkLabel(check.Status, check.Elapsed)
			if check.Final && (check.Elapsed != 0 || check.Status == record.StatusPassed || check.Status == record.StatusFailed) {
				label += " " + duration(check.Elapsed)
			}
			line("    ", Mark(check.Status), fmt.Sprintf(" %-12s %s", field(check.ID), label))
		}
	}

	fmt.Fprintln(w)
	line("", "", i18n.T("watch.recent"))
	for _, run := range s.Recent {
		d := "-"
		if run.HasDuration {
			d = duration(run.Duration)
		}
		tail := strings.Join([]string{field(run.Kind), i18n.T("history.status." + run.State), d, run.End.Local().Format("15:04")}, "  ")
		line("  ", RunMark(run.State), runRow(run, " ", tail, width-3))
	}
}
