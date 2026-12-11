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
	run           runModel
	wf            wfModel
	hist          histModel
	home          homeModel
	live          liveMsg
	notice        string // a one-line message for the current tab
}

// New builds the screen.
func New(o Options) *Model {
	if o.Now == nil {
		o.Now = time.Now
	}
	return &Model{o: o, anim: o.Anim, since: o.Now(), width: 80, height: 24, run: runModel{tab: -1}}
}

// Run shows the screen until the user quits.
func Run(ctx context.Context, o Options) error {
	_, err := tea.NewProgram(New(o), tea.WithContext(ctx)).Run()
	return err
}

// Refresh periods of the history: fast while a run goes or the live tab is
// open, slow otherwise.
const (
	fastRefresh = time.Second
	slowRefresh = 5 * time.Second
)

type refreshMsg struct{}

func (m *Model) Init() tea.Cmd {
	return tea.Batch(m.nextFrame(), m.loadHome(), m.scheduleRefresh())
}

func (m *Model) refreshEvery() time.Duration {
	if m.run.running || m.tab == TabLive {
		return fastRefresh
	}
	return slowRefresh
}

func (m *Model) scheduleRefresh() tea.Cmd {
	return tea.Tick(m.refreshEvery(), func(time.Time) tea.Msg { return refreshMsg{} })
}

// refresh reloads what the open tab shows from the history.
func (m *Model) refresh() tea.Cmd {
	cmds := []tea.Cmd{m.scheduleRefresh(), m.loadHome()}
	switch {
	case m.tab == TabLive:
		cmds = append(cmds, m.loadLive())
	case m.tab == TabHistory && m.hist.loaded && m.hist.detail == nil && m.hist.log == nil:
		cmds = append(cmds, m.loadHistory())
	}
	return tea.Batch(cmds...)
}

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
	if cmd, ok := m.updateRun(msg); ok {
		return m, cmd
	}
	if m.updateHistory(msg) {
		return m, nil
	}
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case refreshMsg:
		return m, m.refresh()
	case homeMsg:
		return m, m.updateHome(msg)
	case liveMsg:
		m.live = msg
	case wfLoadedMsg:
		m.wf = wfModel{loaded: true, files: msg.files, err: msg.err, expanded: map[string]bool{}, event: map[string]int{}, host: m.wf.host}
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
	if cmd, ok := m.runKey(k); ok {
		return cmd
	}
	if cmd, ok := m.tabKey(k); ok {
		return cmd
	}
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
	default:
		return nil
	}
	m.notice = ""
	return m.enterTab()
}

// enterTab loads what the new tab shows the first time it opens.
func (m *Model) enterTab() tea.Cmd {
	switch m.tab {
	case TabWorkflows:
		return m.loadWorkflows()
	case TabHistory:
		return m.loadHistory()
	case TabLive:
		return m.loadLive()
	case TabHome:
		return m.loadHome()
	}
	return nil
}

// tabKey handles the keys of the current tab; handled is false for keys
// the tab leaves to the screen.
func (m *Model) tabKey(k string) (cmd tea.Cmd, handled bool) {
	switch m.tab {
	case TabHome:
		return m.homeKey(k)
	case TabVerify:
		return m.verifyKey(k)
	case TabWorkflows:
		return m.wfKey(k)
	case TabHistory:
		return m.histKey(k)
	}
	return nil, false
}

// ravenAt is the frame to draw now, or nil when the terminal is too small.
func (m *Model) ravenAt(size raven.Size) []string {
	if m.width < ravenMinWidth || m.height < ravenMinHeight {
		return nil
	}
	t := m.o.Now().Sub(m.since)
	if !m.anim {
		t = time.Hour // the resting pose, past any hop
	}
	return raven.Frame(m.state, t, size, m.o.Color)
}

func (m *Model) View() tea.View {
	var lines []string
	lines = append(lines, m.header()...)
	lines = append(lines, strings.Repeat("─", m.width))
	body := m.body()
	if m.help {
		body = m.helpLines()
	}
	lines = append(lines, body[:min(len(body), m.bodyRows())]...)
	footer := i18n.T("ui.footer.keys")
	if st := m.status(); st != "" {
		footer += "   " + st
	}
	if m.run.confirming { // asked from any tab, so it lives in the footer
		footer = i18n.T("ui.run.confirmstop")
	}
	lines = append(lines, strings.Repeat("─", m.width), footer)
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
		if m.o.Project != title { // hugin-ci's own repo: do not say it twice
			title += " · " + m.o.Project
		}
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
	var art []string
	if m.tab != TabHome { // home draws the large raven itself
		art = m.ravenAt(raven.Small)
	}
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
	switch m.tab {
	case TabVerify:
		return m.verifyBody()
	case TabWorkflows:
		return m.wfBody()
	case TabHistory:
		return m.histBody()
	case TabLive:
		return m.liveBody()
	}
	return m.homeBody()
}

// outputRows is how many output lines fit under the header and footer.
func (m *Model) outputRows() int {
	return max(3, m.height-16)
}

// bodyRows is how many lines fit between the header and the footer.
func (m *Model) bodyRows() int {
	return max(1, m.height-len(m.header())-3)
}
