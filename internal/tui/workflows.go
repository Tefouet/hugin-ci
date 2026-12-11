package tui

import (
	"path"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/workflows"
)

type wfLoadedMsg struct {
	files []workflows.File
	err   error
}

// wfModel is the Workflows tab: files, unfolded to their jobs on demand.
type wfModel struct {
	loaded   bool
	files    []workflows.File
	err      error
	cursor   int
	expanded map[string]bool
	event    map[string]int // file → index in its events
	host     bool
}

// wfRow is one line of the list: a file, or one of its jobs (job >= 0).
type wfRow struct{ file, job int }

func (m *Model) loadWorkflows() tea.Cmd {
	if m.o.Root == "" || m.wf.loaded {
		return nil
	}
	root := m.o.Root
	return func() tea.Msg {
		files, err := workflows.Describe(root)
		return wfLoadedMsg{files: files, err: err}
	}
}

func (w *wfModel) rows() []wfRow {
	var rows []wfRow
	for i, f := range w.files {
		rows = append(rows, wfRow{i, -1})
		if w.expanded[f.Name] {
			for j := range f.Jobs {
				rows = append(rows, wfRow{i, j})
			}
		}
	}
	return rows
}

func (w *wfModel) current() (wfRow, bool) {
	rows := w.rows()
	if w.cursor < 0 || w.cursor >= len(rows) {
		return wfRow{}, false
	}
	return rows[w.cursor], true
}

// events are the ones act can run for f; push when the file declares none.
func events(f workflows.File) []string {
	if ev := workflows.RunnableEvents(f); len(ev) > 0 {
		return ev
	}
	return []string{"push"}
}

func (w *wfModel) eventOf(f workflows.File) string {
	ev := events(f)
	return ev[w.event[f.Name]%len(ev)]
}

func (m *Model) wfKey(k string) (tea.Cmd, bool) {
	w := &m.wf
	if m.o.Root == "" || !w.loaded {
		return nil, false
	}
	row, ok := w.current()
	switch k {
	case "up", "k":
		w.cursor = max(0, w.cursor-1)
	case "down", "j":
		w.cursor = max(0, min(len(w.rows())-1, w.cursor+1))
	case "r":
		w.host = !w.host
	case "e":
		if ok {
			w.event[w.files[row.file].Name]++
		}
	case "esc":
		if ok {
			w.expanded[w.files[row.file].Name] = false
			w.cursor = w.indexOf(wfRow{row.file, -1})
		}
	case "x":
		if ok {
			return m.runWorkflow(row.file, -1), true
		}
	case "enter":
		if !ok {
			return nil, true
		}
		f := w.files[row.file]
		if row.job < 0 && !w.expanded[f.Name] {
			w.expanded[f.Name] = f.ParseError == ""
			return nil, true
		}
		return m.runWorkflow(row.file, row.job), true
	default:
		return nil, false
	}
	return nil, true
}

func (w *wfModel) indexOf(r wfRow) int {
	for i, x := range w.rows() {
		if x == r {
			return i
		}
	}
	return 0
}

func (m *Model) runWorkflow(file, job int) tea.Cmd {
	f := m.wf.files[file]
	if f.ParseError != "" {
		m.notice = i18n.T("ui.wf.unreadable", f.Name)
		return nil
	}
	args := []string{"act", path.Join(".github", "workflows", f.Name), "--event", m.wf.eventOf(f)}
	if m.wf.host {
		args = append(args, "--runner", "host")
	}
	label := f.Name
	if job >= 0 {
		id := f.Jobs[job].ID
		args = append(args, "--job", id)
		label += " · " + id
	}
	return m.start(label, args)
}

// needsChain lists the jobs act also runs for id: its needs, transitively,
// matched without case, in file order.
func needsChain(jobs []workflows.Job, id string) []string {
	byID := map[string]workflows.Job{}
	for _, j := range jobs {
		byID[strings.ToLower(j.ID)] = j
	}
	wanted := map[string]bool{}
	seen := map[string]bool{strings.ToLower(id): true}
	queue := []string{strings.ToLower(id)}
	for len(queue) > 0 {
		j := byID[queue[0]]
		queue = queue[1:]
		for _, need := range j.Needs {
			key := strings.ToLower(need)
			if seen[key] {
				continue
			}
			seen[key], wanted[key] = true, true
			queue = append(queue, key)
		}
	}
	var out []string
	for _, j := range jobs {
		if wanted[strings.ToLower(j.ID)] {
			out = append(out, j.ID)
		}
	}
	return out
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}

func (m *Model) wfBody() []string {
	w := &m.wf
	switch {
	case m.o.Root == "":
		return []string{i18n.T("ui.err.norepo")}
	case !w.loaded:
		return []string{i18n.T("ui.loading")}
	case w.err != nil:
		return []string{w.err.Error()}
	case len(w.files) == 0:
		return []string{i18n.T("ui.wf.none")}
	}
	runner := "docker"
	if w.host {
		runner = "host"
	}
	lines := []string{i18n.T("ui.wf.hint", runner), ""}
	cur, _ := w.current()
	rows := w.rows()
	start, end := window(len(rows), w.cursor, m.bodyRows()-len(lines)-1)
	for i := start; i < end; i++ {
		r := rows[i]
		f := w.files[r.file]
		mark := "  "
		if i == w.cursor {
			mark = "> "
		}
		switch {
		case r.job >= 0:
			j := f.Jobs[r.job]
			line := mark + "    " + j.ID
			if j.Name != "" && j.Name != j.ID {
				line += " — " + j.Name
			}
			if r == cur {
				if needs := needsChain(f.Jobs, j.ID); len(needs) > 0 {
					line += "   " + i18n.T("ui.wf.alsoruns", strings.Join(needs, ", "))
				}
			}
			lines = append(lines, line)
		case f.ParseError != "":
			lines = append(lines, mark+"✗ "+f.Name, "      "+firstLine(f.ParseError))
		default:
			fold := "▸ "
			if w.expanded[f.Name] {
				fold = "▾ "
			}
			line := mark + fold + f.Name
			if f.Title != "" {
				line += " — " + f.Title
			}
			lines = append(lines, line+"   ("+w.eventOf(f)+")")
		}
	}
	if m.notice != "" {
		lines = append(lines, "", m.notice)
	}
	if m.run.tab == TabWorkflows && m.run.gen > 0 {
		lines = append(lines, "")
		lines = append(lines, m.runLines(m.outputRows())...)
	}
	return lines
}
