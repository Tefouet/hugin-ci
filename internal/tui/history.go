package tui

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Tefouet/hugin-ci/internal/failsum"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/record"
	"github.com/Tefouet/hugin-ci/internal/watch"
)

const historyLimit = 50

var resultCycle = []string{"", "failed", "passed"}

type (
	histLoadedMsg struct {
		runs []record.RunInfo
		err  error
	}
	histDetailMsg struct {
		info       record.RunInfo
		events     []record.Event
		summary    failsum.Summary
		provenance record.Provenance
	}
	histLogMsg struct {
		lines []string
		err   error
	}
)

// histModel is the History tab: a list, a run's detail, and its log.
type histModel struct {
	loaded  bool
	runs    []record.RunInfo
	err     error
	cursor  int
	search  string
	result  int // index in resultCycle
	editing bool
	input   string
	detail  *histDetailMsg
	log     *logView
}

func (m *Model) loadHistory() tea.Cmd {
	h := m.o.History
	q := record.HistoryQuery{Limit: historyLimit, Search: m.hist.search, Result: resultCycle[m.hist.result]}
	return func() tea.Msg {
		runs, err := h.Runs(q)
		return histLoadedMsg{runs: runs, err: err}
	}
}

func (m *Model) loadDetail(info record.RunInfo) tea.Cmd {
	h, root := m.o.History, m.o.Root
	return func() tea.Msg {
		events, _ := h.Events(info.ID)
		prov, _ := h.Provenance(info.ID)
		return histDetailMsg{info: info, events: events, summary: loadSummary(h, info, root), provenance: prov}
	}
}

func (m *Model) loadLog(id string) tea.Cmd {
	h := m.o.History
	return func() tea.Msg {
		path, err := h.LogPath(id)
		if err != nil {
			return histLogMsg{err: err}
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return histLogMsg{err: err}
		}
		text := strings.TrimRight(ansi.Strip(string(b)), "\n")
		return histLogMsg{lines: strings.Split(text, "\n")}
	}
}

func (m *Model) updateHistory(msg tea.Msg) bool {
	h := &m.hist
	switch msg := msg.(type) {
	case histLoadedMsg:
		h.loaded, h.runs, h.err = true, msg.runs, msg.err
		h.cursor = min(h.cursor, max(0, len(h.runs)-1))
	case histDetailMsg:
		h.detail = &msg
	case histLogMsg:
		if msg.err != nil {
			m.notice = i18n.T("ui.history.nolog", msg.err)
			return true
		}
		h.log = &logView{lines: msg.lines}
	default:
		return false
	}
	return true
}

func (m *Model) histKey(k string) (tea.Cmd, bool) {
	h := &m.hist
	switch {
	case h.editing:
		switch k {
		case "enter":
			h.editing, h.search = false, h.input
			return m.loadHistory(), true
		case "esc":
			h.editing = false
		case "backspace":
			if r := []rune(h.input); len(r) > 0 {
				h.input = string(r[:len(r)-1])
			}
		case "ctrl+c":
			return nil, false
		default:
			if r := []rune(k); len(r) == 1 {
				h.input += k
			} else if k == "space" {
				h.input += " "
			}
		}
		return nil, true
	case h.log != nil:
		if k == "esc" {
			h.log = nil
			return nil, true
		}
		return nil, h.log.key(k, m.logRows())
	case h.detail != nil:
		switch k {
		case "esc":
			h.detail = nil
		case "l":
			return m.loadLog(h.detail.info.ID), true
		default:
			return nil, false
		}
		return nil, true
	}
	switch k {
	case "up", "k":
		h.cursor = max(0, h.cursor-1)
	case "down", "j":
		h.cursor = max(0, min(len(h.runs)-1, h.cursor+1))
	case "/":
		h.editing, h.input = true, h.search
	case "f":
		h.result = (h.result + 1) % len(resultCycle)
		return m.loadHistory(), true
	case "enter":
		if h.cursor >= 0 && h.cursor < len(h.runs) {
			return m.loadDetail(h.runs[h.cursor]), true
		}
	default:
		return nil, false
	}
	return nil, true
}

func (m *Model) logRows() int { return max(3, m.height-10) }

// runRow is one run in a list: mark, project, branch, kind, duration, age.
func runRow(r record.RunInfo, now time.Time) string {
	state := r.State(record.PIDAlive)
	return strings.Join([]string{watch.RunMark(state), fit(dashed(r.Project), 14), fit(dashed(r.Branch), 18), fit(r.Kind, 10), fit(runDuration(r, state, now), 8), age(r.Started, now)}, " ")
}

// fit cuts s to w display cells, marking a cut with "…", and pads it to w.
func fit(s string, w int) string {
	s = ansi.Truncate(s, w, "…")
	return s + strings.Repeat(" ", w-ansi.StringWidth(s))
}

func dashed(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func runDuration(r record.RunInfo, state string, now time.Time) string {
	switch {
	case !r.Ended.IsZero():
		return r.Ended.Sub(r.Started).Round(100 * time.Millisecond).String()
	case state == "running":
		return now.Sub(r.Started).Round(time.Second).String()
	}
	return "-"
}

func age(t, now time.Time) string {
	switch d := now.Sub(t); {
	case d < time.Minute:
		return i18n.T("ui.age.now")
	case d < time.Hour:
		return i18n.T("ui.age.min", int(d.Minutes()))
	case d < 24*time.Hour:
		return i18n.T("ui.age.hour", int(d.Hours()))
	}
	return t.Local().Format("2006-01-02")
}

func (m *Model) histBody() []string {
	h := &m.hist
	switch {
	case h.log != nil:
		return h.log.lines[h.log.top:min(len(h.log.lines), h.log.top+m.logRows())]
	case h.detail != nil:
		return m.detailLines(h.detail)
	case !h.loaded:
		return []string{i18n.T("ui.loading")}
	case errors.Is(h.err, record.ErrNoHistory):
		return []string{i18n.T("ui.history.empty")}
	case h.err != nil:
		return []string{h.err.Error()}
	}
	name := resultCycle[h.result]
	if name == "" {
		name = "all"
	}
	lines := []string{i18n.T("ui.history.hint"), i18n.T("ui.history.filter."+name, h.search)}
	if h.editing {
		lines = append(lines, "/ "+h.input+"▏")
	}
	lines = append(lines, "")
	if len(h.runs) == 0 {
		return append(lines, i18n.T("ui.history.nomatch"))
	}
	now := m.o.Now()
	start, end := window(len(h.runs), h.cursor, m.bodyRows()-len(lines))
	for i := start; i < end; i++ {
		r := h.runs[i]
		mark := "  "
		if i == h.cursor {
			mark = "> "
		}
		lines = append(lines, mark+runRow(r, now))
	}
	if m.notice != "" {
		lines = append(lines, "", m.notice)
	}
	return lines
}

func (m *Model) detailLines(d *histDetailMsg) []string {
	r := d.info
	lines := []string{
		fmt.Sprintf("%s · %s · %s · %s · %s", r.ID, dashed(r.Project), dashed(r.Branch), r.Kind, i18n.T("history.status."+r.State(record.PIDAlive))),
		provenanceLine(d.provenance),
		i18n.T("ui.history.detailhint"), "",
	}
	lines = append(lines, checkLines(d.events)...)
	if len(d.summary.Units) > 0 || d.summary.Hint != "" {
		lines = append(lines, "", i18n.T("ui.failure.title"))
		lines = append(lines, summaryLines(d.summary, failureMax)...)
	}
	if m.notice != "" {
		lines = append(lines, "", m.notice)
	}
	return lines
}

// typing is true while the History filter takes letters.
func (m *Model) typing() bool { return m.tab == TabHistory && m.hist.editing }

// window is the slice [start, end) of n rows that fits rows lines and keeps
// cursor visible.
func window(n, cursor, rows int) (start, end int) {
	if rows <= 0 || n <= rows {
		return 0, n
	}
	start = min(max(0, cursor-rows/2), n-rows)
	return start, start + rows
}
