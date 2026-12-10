// Package tui is the interactive terminal screen of hugin-ci: tabs to verify,
// run workflows, browse history and follow runs live, with the logo raven.
package tui

import (
	"context"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/raven"
)

// Tab is one of the screen's tabs.
type Tab int

const (
	TabHome Tab = iota
	TabVerify
	TabWorkflows
	TabHistory
	TabLive
	tabCount
)

var tabKeys = [tabCount]string{"ui.tab.home", "ui.tab.verify", "ui.tab.workflows", "ui.tab.history", "ui.tab.live"}

// Below these sizes the raven is not drawn.
const (
	ravenMinWidth  = 60
	ravenMinHeight = 15
)

// frameMsg asks for the next raven frame; gen drops frames scheduled before
// the raven's state or the animation setting changed.
type frameMsg struct{ gen int }

// Model is the root of the screen.
type Model struct {
	o             Options
	tab           Tab
	width, height int
	help          bool
	anim          bool
	state         raven.State
	since         time.Time // when the raven entered state
	frameGen      int
}

// New builds the screen.
func New(o Options) *Model {
	if o.Now == nil {
		o.Now = time.Now
	}
	return &Model{o: o, anim: o.Anim, since: o.Now(), width: 80, height: 24}
}

// Run shows the screen until the user quits.
func Run(ctx context.Context, o Options) error {
	_, err := tea.NewProgram(New(o), tea.WithContext(ctx)).Run()
	return err
}

func (m *Model) Init() tea.Cmd { return m.nextFrame() }

// setRaven changes the raven's state and restarts its animation.
func (m *Model) setRaven(s raven.State) tea.Cmd {
	if s == m.state {
		return nil
	}
	m.state, m.since = s, m.o.Now()
	m.frameGen++
	return m.nextFrame()
}

func (m *Model) nextFrame() tea.Cmd {
	if !m.anim {
		return nil
	}
	d := raven.NextChange(m.state, m.o.Now().Sub(m.since))
	if d == 0 {
		return nil
	}
	gen := m.frameGen
	return tea.Tick(d, func(time.Time) tea.Msg { return frameMsg{gen: gen} })
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case frameMsg:
		if msg.gen == m.frameGen {
			return m, m.nextFrame()
		}
	case tea.KeyPressMsg:
		return m, m.key(msg.String())
	}
	return m, nil
}

func (m *Model) key(k string) tea.Cmd {
	switch k {
	case "q", "ctrl+c":
		return tea.Quit
	case "?":
		m.help = !m.help
	case "a":
		m.anim = !m.anim
		m.frameGen++
		return m.nextFrame()
	case "right", "tab":
		m.tab = (m.tab + 1) % tabCount
	case "left", "shift+tab":
		m.tab = (m.tab + tabCount - 1) % tabCount
	case "1", "2", "3", "4", "5":
		m.tab = Tab(k[0] - '1')
	}
	return nil
}

// ravenAt is the frame to draw now, or nil when the terminal is too small.
func (m *Model) ravenAt(size raven.Size) []string {
	if m.width < ravenMinWidth || m.height < ravenMinHeight {
		return nil
	}
	t := m.o.Now().Sub(m.since)
	if !m.anim {
		t = 0
	}
	return raven.Frame(m.state, t, size, m.o.Color)
}

func (m *Model) View() tea.View {
	var lines []string
	lines = append(lines, m.header()...)
	lines = append(lines, strings.Repeat("─", m.width))
	if m.help {
		lines = append(lines, m.helpLines()...)
	} else {
		lines = append(lines, m.body()...)
	}
	lines = append(lines, strings.Repeat("─", m.width), i18n.T("ui.footer.keys"))
	for i, l := range lines {
		lines[i] = ansi.Truncate(l, m.width, "…")
	}
	v := tea.NewView(strings.Join(lines, "\n"))
	v.AltScreen = true
	return v
}

func (m *Model) header() []string {
	title := "hugin-ci"
	if m.o.Project != "" {
		title += " · " + m.o.Project
		if m.o.Branch != "" {
			title += " · " + m.o.Branch
		}
	}
	tabs := make([]string, tabCount)
	for i, key := range tabKeys {
		name := i18n.T(key)
		if Tab(i) == m.tab {
			name = "[" + name + "]"
		} else {
			name = " " + name + " "
		}
		tabs[i] = name
	}
	text := []string{title, strings.Join(tabs, " ")}
	art := m.ravenAt(raven.Small)
	if art == nil {
		return text
	}
	out := make([]string, len(art))
	for i, a := range art {
		out[i] = a + "  "
		if i < len(text) {
			out[i] += text[i]
		}
	}
	return out
}

func (m *Model) helpLines() []string {
	return append([]string{i18n.T("ui.help.title"), ""}, strings.Split(i18n.T("ui.help.body"), "\n")...)
}

func (m *Model) body() []string {
	return []string{i18n.T("ui.soon")}
}
