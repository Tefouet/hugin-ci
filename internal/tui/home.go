package tui

import (
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/raven"
	"github.com/Tefouet/hugin-ci/internal/record"
)

const homeRuns = 5 // recent runs of the project on the home screen

type homeMsg struct {
	runs []record.RunInfo
	err  error
}

// homeModel holds the project's latest runs.
type homeModel struct {
	loaded bool
	runs   []record.RunInfo
	err    error
}

func (m *Model) loadHome() tea.Cmd {
	h, project := m.o.History, m.o.Project
	return func() tea.Msg {
		runs, err := h.Runs(record.HistoryQuery{Limit: historyLimit, Search: project})
		var mine []record.RunInfo
		for _, r := range runs {
			if project == "" || r.Project == project {
				mine = append(mine, r)
			}
			if len(mine) == homeRuns {
				break
			}
		}
		return homeMsg{runs: mine, err: err}
	}
}

// homeRaven is what the raven shows for the project's latest run.
func homeRaven(runs []record.RunInfo) raven.State {
	if len(runs) == 0 {
		return raven.Idle
	}
	switch runs[0].State(record.PIDAlive) {
	case "running":
		return raven.Running
	case "passed", "skipped":
		return raven.Passed
	case "failed":
		return raven.Failed
	}
	return raven.Idle
}

func (m *Model) updateHome(msg homeMsg) tea.Cmd {
	m.home = homeModel{loaded: true, runs: msg.runs, err: msg.err}
	if m.run.running { // the run started here drives the raven
		return nil
	}
	return m.setRaven(homeRaven(msg.runs))
}

func (m *Model) homeKey(k string) (tea.Cmd, bool) {
	tabs := map[string]Tab{"v": TabVerify, "w": TabWorkflows, "h": TabHistory}
	t, ok := tabs[k]
	if !ok {
		return nil, false
	}
	m.tab, m.notice = t, ""
	return m.enterTab(), true
}

func (m *Model) homeBody() []string {
	var info []string
	title := m.o.Project
	if title == "" {
		title = i18n.T("ui.home.norepo")
	} else if m.o.Branch != "" {
		title += " · " + m.o.Branch
	}
	info = append(info, title, "")
	switch h := m.home; {
	case !h.loaded:
		info = append(info, i18n.T("ui.loading"))
	case errors.Is(h.err, record.ErrNoHistory):
		info = append(info, i18n.T("ui.history.empty"))
	case h.err != nil:
		info = append(info, h.err.Error())
	case len(h.runs) == 0:
		info = append(info, i18n.T("ui.home.noruns"))
	default:
		info = append(info, i18n.T("ui.home.recent"))
		now := m.o.Now()
		for _, r := range h.runs {
			info = append(info, "  "+runRow(r, now))
		}
	}
	info = append(info, "", i18n.T("ui.home.keys"))
	art := m.ravenAt(raven.Large)
	if art == nil {
		return info
	}
	w, _ := raven.Dims(raven.Large)
	lines := make([]string, max(len(art), len(info)))
	for i := range lines {
		left := strings.Repeat(" ", w)
		if i < len(art) {
			left = art[i]
		}
		lines[i] = " " + left + "   "
		if i < len(info) {
			lines[i] += info[i]
		}
	}
	return lines
}
