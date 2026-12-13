package workflows

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/rhysd/actionlint"
)

// File describes a workflow file by its base name.
type File struct {
	Name, Title string
	Events      []string
	Jobs        []Job
	ParseError  string
}

// Job describes a declared job and its inclusive, one-based source range.
type Job struct {
	ID, Name      string
	RunsOn, Needs []string
	Uses          string
	HostPorts     []string // host ports its services and container publish ("5432")
	// OwnNetwork is true when the job sets its own network: services (act
	// creates a network for them) or container options that may name one.
	OwnNetwork bool
	// Container is true when the job runs in a container of its own.
	Container bool
	// Env lists the variables the workflow and the job set, sorted.
	Env           []string
	Matrix        bool
	MatrixKeys    []string
	Steps         []Step
	Line, EndLine int
}

// Step holds the optional name and action reference of a workflow step.
type Step struct {
	Name, Uses string
}

// Describe reads workflows in filename order. Syntax errors belong to the
// individual file, so other workflows remain available.
func Describe(root string) ([]File, error) {
	names, err := files(root)
	if err != nil {
		return nil, err
	}
	var result []File
	for _, name := range names {
		src, err := os.ReadFile(filepath.Join(root, workflowDir, name))
		if err != nil {
			return nil, err
		}
		result = append(result, describeFile(name, src))
	}
	return result, nil
}

func describeFile(name string, src []byte) File {
	f := File{Name: name}
	w, errs := actionlint.Parse(src)
	// Parse also reports semantic problems on a usable workflow. Lint shows
	// those; only a workflow that could not be built is a parse error.
	if w == nil {
		var messages []string
		for _, e := range errs {
			e.Filepath = name
			messages = append(messages, e.Error())
		}
		f.ParseError = strings.Join(messages, "\n")
		return f
	}
	if w.Name != nil {
		f.Title = w.Name.Value
	}
	for _, event := range w.On {
		f.Events = append(f.Events, event.EventName())
	}
	var jobs []*actionlint.Job
	for _, job := range w.Jobs {
		jobs = append(jobs, job)
	}
	sort.Slice(jobs, func(i, j int) bool { return jobs[i].Pos.IsBefore(jobs[j].Pos) })
	for i, job := range jobs {
		if i > 0 {
			f.Jobs[i-1].EndLine = job.Pos.Line - 1
		}
		described := describeJob(job)
		described.Env = envNames(w.Env, job.Env)
		f.Jobs = append(f.Jobs, described)
	}
	if len(jobs) > 0 {
		// YAML accepts LF, CR and CRLF. A CRLF pair ends just one line.
		lines := bytes.Count(src, []byte("\n")) + bytes.Count(src, []byte("\r")) - bytes.Count(src, []byte("\r\n"))
		if last := src[len(src)-1]; last != '\n' && last != '\r' {
			lines++
		}
		f.Jobs[len(jobs)-1].EndLine = lines
	}
	return f
}

func describeJob(node *actionlint.Job) Job {
	job := Job{ID: node.ID.Value, Line: node.Pos.Line}
	if node.Name != nil {
		job.Name = node.Name.Value
	}
	job.RunsOn = runnerLabels(node)
	for _, need := range node.Needs {
		job.Needs = append(job.Needs, need.Value)
	}
	if node.WorkflowCall != nil {
		job.Uses = node.WorkflowCall.Uses.Value
	}
	job.Container = node.Container != nil
	containers := []*actionlint.Container{node.Container}
	if node.Services != nil && len(node.Services.Value) > 0 {
		job.OwnNetwork = true
	}
	if c := node.Container; c != nil && c.Options != nil {
		// An expression may expand to a network option: count it.
		if o := c.Options.Value; strings.Contains(o, "--net") || strings.Contains(o, "${{") {
			job.OwnNetwork = true
		}
	}
	if node.Services != nil {
		ids := make([]string, 0, len(node.Services.Value))
		for id := range node.Services.Value {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			containers = append(containers, node.Services.Value[id].Container)
		}
	}
	for _, c := range containers {
		if c == nil {
			continue
		}
		for _, p := range c.Ports {
			if p != nil {
				if port := HostPort(p.Value); port != "" {
					job.HostPorts = append(job.HostPorts, port)
				}
			}
		}
	}
	if node.Strategy != nil && node.Strategy.Matrix != nil {
		job.Matrix = true
		job.MatrixKeys = matrixKeys(node.Strategy.Matrix)
	}
	for _, s := range node.Steps {
		var step Step
		if s.Name != nil {
			step.Name = s.Name.Value
		}
		if action, ok := s.Exec.(*actionlint.ExecAction); ok {
			step.Uses = action.Uses.Value
		}
		job.Steps = append(job.Steps, step)
	}
	return job
}

var matrixRef = regexp.MustCompile(`^\$\{\{\s*matrix\.([A-Za-z_][\w-]*)\s*\}\}$`)

// runnerLabels lists the job's runs-on labels, matrix values expanded.
func runnerLabels(node *actionlint.Job) []string {
	runner := node.RunsOn
	if runner == nil {
		return nil
	}
	var labels []string
	for _, label := range runner.Labels {
		labels = append(labels, matrixValues(node.Strategy, label.Value)...)
	}
	if runner.LabelsExpr != nil {
		labels = append(labels, matrixValues(node.Strategy, runner.LabelsExpr.Value)...)
	}
	return labels
}

// matrixKeys lists the matrix's keys, sorted. A row given as an expression
// has no name node: its map key stands in.
func matrixKeys(m *actionlint.Matrix) []string {
	var keys []string
	for key, row := range m.Rows {
		if row.Name != nil {
			key = row.Name.Value
		}
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// matrixValues expands a runs-on label that is a matrix value ("${{
// matrix.os }}") to the values the matrix gives it, includes too, in order
// and without duplicates. A label the matrix does not settle stays as is.
func matrixValues(strategy *actionlint.Strategy, label string) []string {
	m := matrixRef.FindStringSubmatch(label)
	if m == nil || strategy == nil || strategy.Matrix == nil {
		return []string{label}
	}
	key := strings.ToLower(m[1])
	row, rowOK := rowValues(strategy.Matrix.Rows[key])
	inc, incOK := includeValues(strategy.Matrix.Include, key)
	values := append(row, inc...)
	if !rowOK || !incOK || len(values) == 0 {
		return []string{label}
	}
	return uniq(values)
}

// rowValues are a row's literal values; false when one is not literal.
func rowValues(row *actionlint.MatrixRow) ([]string, bool) {
	if row == nil {
		return nil, true
	}
	if row.Expression != nil {
		return nil, false
	}
	var values []string
	for _, v := range row.Values {
		s, ok := literal(v)
		if !ok {
			return nil, false
		}
		values = append(values, s)
	}
	return values, true
}

// includeValues are the literal values the include entries give the key.
func includeValues(inc *actionlint.MatrixCombinations, key string) ([]string, bool) {
	if inc == nil {
		return nil, true
	}
	if inc.Expression != nil {
		return nil, false
	}
	var values []string
	for _, c := range inc.Combinations {
		if c.Expression != nil {
			return nil, false
		}
		if a := c.Assigns[key]; a != nil {
			s, ok := literal(a.Value)
			if !ok {
				return nil, false
			}
			values = append(values, s)
		}
	}
	return values, true
}

func literal(v actionlint.RawYAMLValue) (string, bool) {
	s, ok := v.(*actionlint.RawYAMLString)
	if !ok || strings.Contains(s.Value, "${{") {
		return "", false
	}
	return s.Value, true
}

// uniq keeps the first of each value, in order.
func uniq(values []string) []string {
	var out []string
	for _, v := range values {
		if !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

// envNames lists the variable names the env blocks set, sorted and without
// duplicates. A block given as an expression sets names unknown in advance.
func envNames(blocks ...*actionlint.Env) []string {
	var names []string
	for _, b := range blocks {
		if b == nil {
			continue
		}
		for _, v := range b.Vars {
			names = append(names, v.Name.Value)
		}
	}
	sort.Strings(names)
	return slices.Compact(names)
}

// HostPort returns the host side of a published port mapping: "5432" for
// "5432:5432", "127.0.0.1:8080:80/tcp" or "5432:5432/udp". A container port
// alone ("5432") gets a random host port, and an expression is unknown:
// both return "".
func HostPort(mapping string) string {
	mapping = strings.TrimSpace(mapping)
	if mapping == "" || strings.Contains(mapping, "${{") {
		return ""
	}
	mapping, _, _ = strings.Cut(mapping, "/")
	parts := strings.Split(mapping, ":")
	if len(parts) < 2 {
		return ""
	}
	return strings.TrimSpace(parts[len(parts)-2])
}

// Layout groups jobs by dependency depth, preserving source order in each
// column. A job can enter a column only when every declared need was placed.
func Layout(jobs []Job) (columns [][]string, unresolved []string) {
	remaining := make([]int, len(jobs))
	dependants := make(map[string][]int)
	var ready []int
	for i, job := range jobs {
		remaining[i] = len(job.Needs)
		if remaining[i] == 0 {
			ready = append(ready, i)
		}
		for _, need := range job.Needs {
			key := strings.ToLower(need)
			dependants[key] = append(dependants[key], i)
		}
	}
	for len(ready) > 0 {
		var column []string
		var next []int
		for _, i := range ready {
			id := jobs[i].ID
			column = append(column, id)
			for _, child := range dependants[strings.ToLower(id)] {
				remaining[child]--
				if remaining[child] == 0 {
					next = append(next, child)
				}
			}
		}
		columns = append(columns, column)
		sort.Ints(next)
		ready = next
	}
	for i, count := range remaining {
		if count != 0 {
			unresolved = append(unresolved, jobs[i].ID)
		}
	}
	return columns, unresolved
}

// Attach groups lint issues for the described files by job or, outside a
// job's range, by file. Issue paths are relative to the repository root.
func Attach(files []File, issues []Issue) (byJob map[string]map[string][]Issue, byFile map[string][]Issue) {
	byJob = make(map[string]map[string][]Issue)
	byFile = make(map[string][]Issue)
	paths := make(map[string]File, len(files))
	for _, file := range files {
		paths[workflowDir+"/"+file.Name] = file
	}
	for _, issue := range issues {
		f, ok := paths[issue.File]
		if !ok {
			continue
		}
		i := sort.Search(len(f.Jobs), func(i int) bool { return f.Jobs[i].EndLine >= issue.Line })
		if f.ParseError != "" || i == len(f.Jobs) || issue.Line < f.Jobs[i].Line {
			byFile[f.Name] = append(byFile[f.Name], issue)
			continue
		}
		if byJob[f.Name] == nil {
			byJob[f.Name] = make(map[string][]Issue)
		}
		id := f.Jobs[i].ID
		byJob[f.Name][id] = append(byJob[f.Name][id], issue)
	}
	return byJob, byFile
}
