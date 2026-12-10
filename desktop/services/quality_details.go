package services

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Tefouet/hugin-ci/internal/config"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/paths"
	"github.com/Tefouet/hugin-ci/internal/quality"
	"github.com/Tefouet/hugin-ci/internal/scan"
	"github.com/Tefouet/hugin-ci/internal/toolget"
)

// findingLimit caps each section sent to the window; Total keeps the count.
const findingLimit = 200

// Details is what a scan found, read from its JSON report.
type Details struct {
	Criteria []Criterion
	Measured float64 // share of the score's weight that was measured, 0-100
	Trend    TrendView
	Sections []Section
	NotRun   []string
	// GapsKnown is false for a report written before the scan recorded why
	// each part is missing: the window then lists NotRun instead.
	GapsKnown bool
}

// Criterion is one part of the score: measured, with its value, or not,
// with why.
type Criterion struct {
	Name     string
	Weight   float64
	Measured bool
	Value    float64
	Langs    []string
	Gaps     []GapView
}

// GapView is why a part, or one language of it, was not measured, or which
// security tool is missing, with the command that installs the missing tool
// when one applies.
type GapView struct {
	Lang, Kind, Tool string
	Install          string
	// Site is where to get a security tool that has no install command.
	Site string
}

type TrendView struct {
	HasPrevious, Comparable bool
	Delta                   float64
	TodoDelta               int
	Changes                 []string
}

// Section lists the findings of one kind, worst first, at most findingLimit.
type Section struct {
	Name  string // duplication, complexity, deadcode, coverage, todo, hotspots, checks, flaky, outdated
	Total int
	Rows  []Finding
}

// Finding is one row of a section; each section uses the fields it needs:
// duplication File..EndLine, Value (tokens), Other, OtherLine; complexity
// Name, File, Line, Value; deadcode Name, Kind, File, Line; coverage File,
// Value (percent), A (covered), B (total); todo File, Value; hotspots File,
// Value, A (commits), B (complexity); checks Name, Kind (status), Reason,
// A (milliseconds), Tail; flaky Name, Other (check), A (fails), B (passes);
// outdated Name, Kind (ecosystem), From, To.
type Finding struct {
	File          string
	Line, EndLine int
	Name, Kind    string
	Value         float64
	A, B          int
	Other         string
	OtherLine     int
	From, To      string
	Reason, Tail  string
}

type reportJSON struct {
	Parts []scan.Part `json:"parts"`
	Trend struct {
		Comparable  bool     `json:"comparable"`
		Delta       float64  `json:"delta"`
		Changes     []string `json:"changes"`
		TodoDelta   int      `json:"todo_delta"`
		HasPrevious bool     `json:"has_previous"`
	} `json:"trend"`
	Hotspots []struct {
		File       string `json:"file"`
		Churn      int    `json:"churn"`
		Complexity int    `json:"complexity"`
		Value      int    `json:"value"`
	} `json:"hotspots"`
	Flaky []struct {
		Test   string `json:"test"`
		Check  string `json:"check"`
		Fails  int    `json:"fails"`
		Passes int    `json:"passes"`
	} `json:"flaky"`
	Complex []struct {
		File       string `json:"file"`
		Name       string `json:"name"`
		Line       int    `json:"line"`
		EndLine    int    `json:"end_line"`
		Complexity int    `json:"complexity"`
	} `json:"complexity"`
	Dups []struct {
		File      string `json:"file"`
		Line      int    `json:"line"`
		EndLine   int    `json:"end_line"`
		Tokens    int    `json:"tokens"`
		OtherFile string `json:"other_file"`
		OtherLine int    `json:"other_line"`
	} `json:"duplication"`
	Unused []struct {
		File    string `json:"file"`
		Line    int    `json:"line"`
		EndLine int    `json:"end_line"`
		Symbol  string `json:"symbol"`
		Kind    string `json:"kind"`
	} `json:"deadcode"`
	Coverage []scan.FileCov   `json:"coverage"`
	Todos    []scan.FileCount `json:"todos"`
	Steps    []struct {
		Check      string `json:"check"`
		Step       string `json:"step"`
		Status     string `json:"status"`
		Reason     string `json:"reason"`
		DurationMS int64  `json:"duration_ms"`
		Tail       string `json:"tail"`
	} `json:"checks"`
	Outdated []struct {
		Ecosystem string `json:"ecosystem"`
		Name      string `json:"name"`
		Current   string `json:"current"`
		Latest    string `json:"latest"`
	} `json:"outdated"`
	NotRun []string    `json:"not_run"`
	Gaps   *[]scan.Gap `json:"gaps"`
}

// readDetails reads the JSON report at path; ok is false when it is missing
// or unreadable. root is the project, for the commands that install a tool
// into it.
func readDetails(path, root string) (*Details, bool) {
	if path == "" {
		return nil, false
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	var r reportJSON
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, false
	}
	d := &Details{
		Trend: TrendView{
			HasPrevious: r.Trend.HasPrevious, Comparable: r.Trend.Comparable, Delta: r.Trend.Delta,
			TodoDelta: r.Trend.TodoDelta, Changes: nonNil(r.Trend.Changes),
		},
		NotRun:    nonNil(r.NotRun),
		GapsKnown: r.Gaps != nil,
		Sections:  []Section{},
	}
	var gaps []scan.Gap
	if r.Gaps != nil {
		gaps = *r.Gaps
	}
	for _, c := range scan.Criteria {
		cr := Criterion{Name: c.Name, Weight: c.Weight, Langs: []string{}, Gaps: []GapView{}}
		for _, p := range r.Parts {
			if p.Name == c.Name {
				cr.Measured, cr.Value, cr.Langs = true, p.Value, nonNil(p.Langs)
				d.Measured += c.Weight
			}
		}
		for _, g := range gaps {
			if g.Part == c.Name {
				view := GapView{Lang: g.Lang, Kind: g.Kind, Tool: g.Tool}
				if g.Kind == "tool" {
					view.Install = installCommand(g.Tool, root)
				}
				cr.Gaps = append(cr.Gaps, view)
			}
		}
		d.Criteria = append(d.Criteria, cr)
	}

	add := func(name string, rows []Finding) {
		if len(rows) == 0 {
			return
		}
		d.Sections = append(d.Sections, Section{Name: name, Total: len(rows), Rows: rows[:min(len(rows), findingLimit)]})
	}
	var rows []Finding
	for _, x := range r.Dups {
		rows = append(rows, Finding{File: x.File, Line: x.Line, EndLine: x.EndLine, Value: float64(x.Tokens), Other: x.OtherFile, OtherLine: x.OtherLine})
	}
	slices.SortStableFunc(rows, func(a, b Finding) int { return cmp.Compare(b.Value, a.Value) })
	add("duplication", rows)

	rows = nil
	for _, x := range r.Complex {
		rows = append(rows, Finding{File: x.File, Line: x.Line, EndLine: x.EndLine, Name: x.Name, Value: float64(x.Complexity)})
	}
	slices.SortStableFunc(rows, func(a, b Finding) int { return cmp.Compare(b.Value, a.Value) })
	add("complexity", rows)

	rows = nil
	for _, x := range r.Unused {
		rows = append(rows, Finding{File: x.File, Line: x.Line, EndLine: x.EndLine, Name: x.Symbol, Kind: x.Kind})
	}
	add("deadcode", rows)

	rows = nil
	for _, x := range r.Coverage {
		rows = append(rows, Finding{File: x.File, Value: x.Percent, A: x.Covered, B: x.Total})
	}
	// The least covered first; among equals, the biggest file.
	slices.SortStableFunc(rows, func(a, b Finding) int { return cmp.Or(cmp.Compare(a.Value, b.Value), cmp.Compare(b.B, a.B)) })
	add("coverage", rows)

	rows = nil
	for _, x := range r.Todos {
		rows = append(rows, Finding{File: x.File, Value: float64(x.Count)})
	}
	slices.SortStableFunc(rows, func(a, b Finding) int { return cmp.Compare(b.Value, a.Value) })
	add("todo", rows)

	rows = nil
	for _, x := range r.Hotspots {
		rows = append(rows, Finding{File: x.File, Value: float64(x.Value), A: x.Churn, B: x.Complexity})
	}
	add("hotspots", rows)

	rows = nil
	for _, x := range r.Steps {
		rows = append(rows, Finding{Name: x.Check + " / " + x.Step, Kind: x.Status, Reason: x.Reason, A: int(x.DurationMS), Tail: x.Tail})
	}
	// Failures first, then what did not run, then what passed.
	rank := func(status string) int {
		switch status {
		case "failed":
			return 0
		case "not_run":
			return 1
		}
		return 2
	}
	slices.SortStableFunc(rows, func(a, b Finding) int { return cmp.Compare(rank(a.Kind), rank(b.Kind)) })
	add("checks", rows)

	rows = nil
	for _, x := range r.Flaky {
		rows = append(rows, Finding{Name: x.Test, Other: x.Check, A: x.Fails, B: x.Passes})
	}
	add("flaky", rows)

	rows = nil
	for _, x := range r.Outdated {
		rows = append(rows, Finding{Name: x.Name, Kind: x.Ecosystem, From: x.Current, To: x.Latest})
	}
	add("outdated", rows)
	return d, true
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// installCommand is the shell command that installs tool for root, as
// `hugin-ci install --tools` runs it; knip is a development dependency of the
// project, added with its package manager. "" for an unknown tool.
func installCommand(tool, root string) string {
	cmd, ok := quality.InstallCommand(tool, root, exec.LookPath)
	if !ok {
		return ""
	}
	return cmd.String()
}

// Test hooks for the pinned downloads; the embedded pins decide in production.
var (
	toolDownloadable = toolget.Downloadable
	toolFetch        = toolget.Fetch
	toolLocate       = toolget.Locate
	userConfigDir    = paths.ConfigDir // the user config, which may turn downloads off
)

// installOutputLimit keeps the end of a failed installer's output.
const installOutputLimit = 4000

// downloadAllowed reports whether tool is fetched rather than installed: it
// has a pinned download for this platform and tools.download is not false in
// the user config. A user config that cannot be read allows no download.
func downloadAllowed(tool string) bool {
	if !toolDownloadable(tool) {
		return false
	}
	dir, err := userConfigDir()
	if err != nil {
		dir = ""
	}
	cfg, err := config.Load("", dir)
	return err == nil && cfg.Tools.Download
}

// InstallTool installs one optional quality tool for the project at root,
// with env as the installer's environment, and returns the end of the
// installer's output when it fails. A tool with a pinned download for this
// platform is fetched and verified instead, unless downloads are off.
func InstallTool(ctx context.Context, tool, root string, env []string) error {
	if downloadAllowed(tool) {
		var out bytes.Buffer
		if _, err := toolFetch(ctx, tool, &out); err != nil {
			return fmt.Errorf("%s\n%w", i18n.T("app.quality.installfailed", tool), err)
		}
		return nil
	}
	cmd, ok := quality.InstallCommand(tool, root, exec.LookPath)
	if !ok {
		if site := quality.ToolSite(tool); site != "" {
			return errors.New(i18n.T("app.err.nobrew", tool, site))
		}
		return errors.New(i18n.T("app.err.tool", tool))
	}
	var out bytes.Buffer
	err := cmd.Run(ctx, env, &out)
	if errors.Is(err, quality.ErrNoInstaller) {
		return errors.New(i18n.T("app.err.installer", cmd.Args[0], cmd.Args[0]))
	}
	if err != nil {
		text := strings.TrimSpace(out.String())
		if len(text) > installOutputLimit {
			text = "…" + text[len(text)-installOutputLimit:]
		}
		return fmt.Errorf("%s\n%s\n%w", i18n.T("app.quality.installfailed", tool), text, err)
	}
	return nil
}

// SourcePath returns the absolute path of file, a project-relative path a
// scan reported, with links resolved: it is the path that was checked, so a
// link changed afterwards cannot redirect it. It refuses a path that leaves root or is not a regular file.
func SourcePath(root, file string) (string, error) {
	local := filepath.FromSlash(file)
	if file == "" || !filepath.IsLocal(local) {
		return "", errors.New(i18n.T("app.err.source", file))
	}
	// A link inside the project must not lead out of it.
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", errors.New(i18n.T("app.err.source", file))
	}
	real, err := filepath.EvalSymlinks(filepath.Join(root, local))
	if err != nil {
		return "", errors.New(i18n.T("app.err.source", file))
	}
	if rel, err := filepath.Rel(realRoot, real); err != nil || !filepath.IsLocal(rel) {
		return "", errors.New(i18n.T("app.err.source", file))
	}
	info, err := os.Stat(real)
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.New(i18n.T("app.err.source", file))
	}
	return real, nil
}
