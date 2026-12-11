package tui

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Tefouet/hugin-ci/internal/act"
	"github.com/Tefouet/hugin-ci/internal/failsum"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/raven"
	"github.com/Tefouet/hugin-ci/internal/record"
	"github.com/Tefouet/hugin-ci/internal/watch"
)

const (
	outputMax  = 500             // output lines kept
	failureMax = 6               // summary lines shown
	killGrace  = 5 * time.Second // between the interrupt and the kill
	runRefresh = time.Second
)

type (
	runLineMsg struct {
		gen  int
		line string
	}
	runDoneMsg struct{ gen, code int }
	killMsg    struct{ gen int }
	runTickMsg struct{ gen int }
	// runDataMsg carries what the history says about the run.
	runDataMsg struct {
		gen     int
		id      string
		info    record.RunInfo
		events  []record.Event
		summary failsum.Summary
		final   bool
	}
)

// runModel is the run started from the screen; one at a time.
type runModel struct {
	gen        int
	label      string // what runs, for the status bar
	tab        Tab    // the tab that started it shows it
	proc       Proc
	running    bool
	stopping   bool
	started    time.Time
	idFile     string
	id         string
	out        []string
	info       record.RunInfo
	events     []record.Event
	summary    failsum.Summary
	done       bool // the run ended and its history was read
	code       int
	confirming bool
	quitAfter  bool
}

// start runs hugin-ci with args in the project root.
func (m *Model) start(label string, args []string) tea.Cmd {
	if m.run.running {
		m.notice = i18n.T("ui.run.busy")
		return nil
	}
	m.notice = ""
	r := &m.run
	gen := r.gen + 1
	*r = runModel{gen: gen, label: label, tab: m.tab, started: m.o.Now()}
	f, err := os.CreateTemp("", "hugin-ci-ui-*.id")
	if err == nil {
		r.idFile = f.Name()
		f.Close()
		args = append(args, "--id-file", r.idFile)
	}
	if err == nil {
		r.proc, err = m.o.Launcher.Start(context.Background(), m.o.Root, args)
	}
	if err != nil {
		r.out = []string{i18n.T("ui.run.starterr", err)}
		r.removeIDFile()
		return nil
	}
	r.running = true
	return tea.Batch(m.setRaven(raven.Running), readLine(r.proc, gen), runTick(gen))
}

func readLine(p Proc, gen int) tea.Cmd {
	return func() tea.Msg {
		if l, ok := <-p.Lines(); ok {
			return runLineMsg{gen: gen, line: l}
		}
		return runDoneMsg{gen: gen, code: <-p.Done()}
	}
}

func runTick(gen int) tea.Cmd {
	return tea.Tick(runRefresh, func(time.Time) tea.Msg { return runTickMsg{gen: gen} })
}

// updateRun handles the run's messages; ok is false for other messages.
func (m *Model) updateRun(msg tea.Msg) (cmd tea.Cmd, ok bool) {
	r := &m.run
	switch msg := msg.(type) {
	case runLineMsg:
		if msg.gen == r.gen && r.running {
			r.out = append(r.out, ansi.Strip(msg.line))
			if n := len(r.out); n > outputMax {
				r.out = append(r.out[:0:0], r.out[n-outputMax:]...)
			}
			return readLine(r.proc, r.gen), true
		}
		return nil, true
	case runDoneMsg:
		if msg.gen != r.gen {
			return nil, true
		}
		// A question still open was never answered: the run ended on its own.
		quit := r.quitAfter && !r.confirming
		r.running, r.stopping, r.confirming, r.quitAfter, r.code = false, false, false, false, msg.code
		if quit {
			r.removeIDFile()
			return tea.Quit, true
		}
		return m.loadRun(true), true
	case runTickMsg:
		if msg.gen == r.gen && r.running {
			return tea.Batch(m.loadRun(false), runTick(r.gen)), true
		}
		return nil, true
	case killMsg:
		if msg.gen == r.gen && r.running {
			_ = r.proc.Kill()
		}
		return nil, true
	case runDataMsg:
		if msg.gen != r.gen || (r.done && !msg.final) {
			return nil, true // a late progress read must not undo the final one
		}
		if msg.id != "" {
			r.id, r.info, r.events = msg.id, msg.info, msg.events
		}
		if msg.final {
			r.done, r.summary = true, msg.summary
			st := raven.Passed
			if r.code != 0 {
				st = raven.Failed
			}
			return m.setRaven(st), true
		}
		return nil, true
	}
	return nil, false
}

// runKey handles keys that concern the run first: the stop question, and q
// or Ctrl+C while a run is going. handled is false for other keys.
func (m *Model) runKey(k string) (cmd tea.Cmd, handled bool) {
	r := &m.run
	if r.confirming {
		switch k {
		case "o", "y":
			r.confirming, r.stopping = false, true
			_ = r.proc.Interrupt()
			gen := r.gen
			return tea.Tick(killGrace, func(time.Time) tea.Msg { return killMsg{gen: gen} }), true
		case "n", "esc":
			r.confirming, r.quitAfter = false, false
		}
		return nil, true
	}
	if m.typing() && k != "ctrl+c" {
		return nil, false
	}
	if r.running && !r.stopping && (k == "q" || k == "ctrl+c") {
		r.confirming, r.quitAfter = true, k == "q"
		return nil, true
	}
	if r.stopping && (k == "q" || k == "ctrl+c") {
		r.quitAfter = true
		return nil, true
	}
	return nil, false
}

// loadRun reads the run's id file and its history, off the render loop.
func (m *Model) loadRun(final bool) tea.Cmd {
	r := m.run
	h, root := m.o.History, m.o.Root
	return func() tea.Msg {
		msg := runDataMsg{gen: r.gen, final: final}
		id := r.id
		if id == "" && r.idFile != "" {
			if b, err := os.ReadFile(r.idFile); err == nil {
				id = strings.TrimSpace(string(b))
			}
		}
		if final && r.idFile != "" {
			defer os.Remove(r.idFile)
		}
		if id == "" {
			return msg
		}
		info, err := h.Run(id)
		if err != nil {
			return msg
		}
		msg.id, msg.info = id, info
		msg.events, _ = h.Events(id)
		if final {
			msg.summary = loadSummary(h, info, root)
		}
		return msg
	}
}

// loadSummary reads why a finished run failed; nothing for a passed run.
func loadSummary(h History, info record.RunInfo, root string) failsum.Summary {
	if info.Code == nil || *info.Code == 0 {
		return failsum.Summary{}
	}
	path, err := h.LogPath(info.ID)
	if err != nil {
		return failsum.Summary{}
	}
	log, err := os.Open(path)
	if err != nil {
		return failsum.Summary{}
	}
	defer log.Close()
	var steps *act.Steps
	if p, err := h.StepsPath(info.ID); err == nil {
		if f, err := os.Open(p); err == nil {
			st := act.ReadSteps(f)
			f.Close()
			steps = &st
		}
	}
	return failsum.ForRun(info.Kind, true, log, steps, root)
}

// summaryLines is the failure block: titled lines, at most max of them.
func summaryLines(s failsum.Summary, max int) []string {
	var lines []string
	add := func(title, text string) {
		if title == "" {
			lines = append(lines, "  "+text)
		} else {
			lines = append(lines, i18n.T("hook.failure.line", title, text))
		}
	}
	for _, u := range s.Units {
		if len(u.Lines) == 0 && u.Title() != "" && len(lines) < max {
			add(u.Title(), i18n.T("hook.failure.none"))
		}
		for _, l := range u.Lines {
			if len(lines) == max {
				return withHint(lines, s.Hint)
			}
			add(u.Title(), l.Text)
		}
	}
	return withHint(lines, s.Hint)
}

// withHint adds the summary's hint, when there is one, after its lines.
func withHint(lines []string, hint string) []string {
	if hint == "" {
		return lines
	}
	return append(lines, "  "+hint)
}

// ravenState is what the raven shows for a recorded run.
func ravenState(info record.RunInfo, running bool) raven.State {
	switch {
	case running || info.Code == nil:
		return raven.Running
	case *info.Code == 0:
		return raven.Passed
	default:
		return raven.Failed
	}
}

// checkLines lists each check of the run with its latest state.
func checkLines(events []record.Event) []string {
	var order []string
	last := map[string]record.Status{}
	for _, e := range events {
		if e.Check == "" {
			continue
		}
		if _, ok := last[e.Check]; !ok {
			order = append(order, e.Check)
		}
		last[e.Check] = e.Status
	}
	lines := make([]string, len(order))
	for i, c := range order {
		lines[i] = watch.Mark(last[c]) + " " + c
	}
	return lines
}

// runLines draws the run: its checks, the end of its output, then the
// outcome once it ended.
func (m *Model) runLines(outputRows int) []string {
	r := m.run
	var lines []string
	lines = append(lines, checkLines(r.events)...)
	if len(r.out) > 0 {
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, r.out[max(0, len(r.out)-outputRows):]...)
	}
	if r.done {
		lines = append(lines, "")
		if r.code == 0 {
			lines = append(lines, i18n.T("ui.verify.passed"))
		} else {
			lines = append(lines, i18n.T("ui.failure.title"))
			lines = append(lines, summaryLines(r.summary, failureMax)...)
		}
	}
	return lines
}

// status is the run's line in the status bar.
func (m *Model) status() string {
	r := m.run
	if !r.running {
		return ""
	}
	d := m.o.Now().Sub(r.started)
	return fmt.Sprintf("● %s", i18n.T("ui.run.status", r.label, int(d.Minutes()), int(d.Seconds())%60))
}

// removeIDFile deletes the run's temporary id file, once.
func (r *runModel) removeIDFile() {
	if r.idFile != "" {
		_ = os.Remove(r.idFile)
		r.idFile = ""
	}
}
