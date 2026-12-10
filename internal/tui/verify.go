package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/Tefouet/hugin-ci/internal/i18n"
)

func (m *Model) verifyKey(k string) (tea.Cmd, bool) {
	if k != "enter" {
		return nil, false
	}
	if m.o.Root == "" {
		m.notice = i18n.T("ui.err.norepo")
		return nil, true
	}
	return m.start("verify", []string{"verify"}), true
}

func (m *Model) verifyBody() []string {
	if m.o.Root == "" {
		return []string{i18n.T("ui.err.norepo")}
	}
	var lines []string
	if !m.run.running {
		lines = append(lines, i18n.T("ui.verify.hint"))
	}
	if m.notice != "" {
		lines = append(lines, m.notice)
	}
	if len(lines) > 0 {
		lines = append(lines, "")
	}
	if m.run.tab == TabVerify {
		lines = append(lines, m.runLines(m.outputRows())...)
	}
	return lines
}
