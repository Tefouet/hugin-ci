package tui

import (
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/record"
	"github.com/Tefouet/hugin-ci/internal/watch"
)

type liveMsg struct {
	snap watch.Snapshot
	err  error
	ok   bool
}

func (m *Model) loadLive() tea.Cmd {
	h, now := m.o.History, m.o.Now()
	return func() tea.Msg {
		runs, events, err := h.Live(now)
		if err != nil {
			return liveMsg{err: err, ok: true}
		}
		return liveMsg{snap: watch.Build(runs, events, now, record.PIDAlive), ok: true}
	}
}

// liveBody is the screen of hugin-ci watch.
func (m *Model) liveBody() []string {
	switch l := m.live; {
	case !l.ok:
		return []string{i18n.T("ui.loading")}
	case errors.Is(l.err, record.ErrNoHistory):
		return []string{i18n.T("ui.history.empty")}
	case l.err != nil:
		return []string{l.err.Error()}
	}
	var b strings.Builder
	watch.RenderScreen(&b, m.live.snap, m.width, m.o.Color)
	return strings.Split(strings.TrimRight(b.String(), "\n"), "\n")
}
