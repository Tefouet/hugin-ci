package scan

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"time"

	"github.com/Tefouet/hugin-ci/internal/checks"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/quality"
	"github.com/Tefouet/hugin-ci/internal/record"
	"github.com/Tefouet/hugin-ci/internal/security"
)

//go:embed report.html.tmpl
var reportTmpl string

// FileCov is the line coverage of one file.
type FileCov struct {
	File    string  `json:"file"`
	Covered int     `json:"covered"`
	Total   int     `json:"total"`
	Percent float64 `json:"percent"`
}

// FileCount is a per-file marker count.
type FileCount struct {
	File  string `json:"file"`
	Count int    `json:"count"`
}

// ReportRef names a coverage report that fed the scan.
type ReportRef struct {
	Path  string    `json:"path"`
	Date  time.Time `json:"date"`
	Stale bool      `json:"stale"`
}

// Result aggregates everything a scan measured. Steps and the quality types
// are mapped to snake_case local types when written as JSON.
type Result struct {
	Schema      int
	Project     string
	Profile     string
	Commit      string
	At          time.Time
	Score       *float64
	Parts       []Part
	Trend       Trend
	Hotspots    []Hotspot
	Flaky       []record.FlakyTest
	FlakyChecks []record.FlakyCheck
	Complex     []quality.Func
	Dups        []quality.Block
	Unused      []quality.Unused
	Coverage    []FileCov
	CovTotal    *float64
	Reports     []ReportRef
	Todos       []FileCount
	TodoTotal   int
	Steps       []checks.StepResult
	Outdated    []Outdated
	NotRun      []string
	Gaps        []Gap
	Security    *security.Result // nil when the scan did not include it
}

type jsonPart struct {
	Name   string   `json:"name"`
	Weight float64  `json:"weight"`
	Value  float64  `json:"value"`
	Langs  []string `json:"langs"`
}

type jsonTrend struct {
	Comparable  bool     `json:"comparable"`
	Delta       float64  `json:"delta"`
	Changes     []string `json:"changes"`
	TodoDelta   int      `json:"todo_delta"`
	HasPrevious bool     `json:"has_previous"`
}

type jsonHotspot struct {
	File       string `json:"file"`
	Churn      int    `json:"churn"`
	Complexity int    `json:"complexity"`
	Value      int    `json:"value"`
}

type jsonFlakyTest struct {
	Test     string    `json:"test"`
	Check    string    `json:"check"`
	Fails    int       `json:"fails"`
	Passes   int       `json:"passes"`
	LastSeen time.Time `json:"last_seen"`
}

type jsonFlakyCheck struct {
	Check    string    `json:"check"`
	Key      string    `json:"key"`
	Fails    int       `json:"fails"`
	Passes   int       `json:"passes"`
	LastSeen time.Time `json:"last_seen"`
}

func shortKey(key string) string {
	return key[:min(12, len(key))]
}

type jsonFunc struct {
	File       string `json:"file"`
	Name       string `json:"name"`
	Line       int    `json:"line"`
	EndLine    int    `json:"end_line"`
	Complexity int    `json:"complexity"`
}

type jsonBlock struct {
	File        string `json:"file"`
	Line        int    `json:"line"`
	EndLine     int    `json:"end_line"`
	Tokens      int    `json:"tokens"`
	Fingerprint string `json:"fingerprint"`
	OtherFile   string `json:"other_file"`
	OtherLine   int    `json:"other_line"`
}

type jsonUnused struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	EndLine int    `json:"end_line"`
	Symbol  string `json:"symbol"`
	Kind    string `json:"kind"`
}

type jsonStep struct {
	Check      string `json:"check"`
	Step       string `json:"step"`
	Status     string `json:"status"`
	Reason     string `json:"reason"`
	DurationMS int64  `json:"duration_ms"`
	Tail       string `json:"tail"`
}

type jsonOutdated struct {
	Ecosystem string `json:"ecosystem"`
	Name      string `json:"name"`
	Current   string `json:"current"`
	Latest    string `json:"latest"`
}

type jsonResult struct {
	Schema      int              `json:"schema"`
	Project     string           `json:"project"`
	Profile     string           `json:"profile"`
	Commit      string           `json:"commit"`
	At          time.Time        `json:"at"`
	Score       *float64         `json:"score"`
	Parts       []jsonPart       `json:"parts"`
	Trend       jsonTrend        `json:"trend"`
	Hotspots    []jsonHotspot    `json:"hotspots"`
	Flaky       []jsonFlakyTest  `json:"flaky"`
	FlakyChecks []jsonFlakyCheck `json:"flaky_checks"`
	Complex     []jsonFunc       `json:"complexity"`
	Dups        []jsonBlock      `json:"duplication"`
	Unused      []jsonUnused     `json:"deadcode"`
	Coverage    []FileCov        `json:"coverage"`
	CovTotal    *float64         `json:"coverage_total"`
	Reports     []ReportRef      `json:"coverage_reports"`
	Todos       []FileCount      `json:"todos"`
	TodoTotal   int              `json:"todo_total"`
	Steps       []jsonStep       `json:"checks"`
	Outdated    []jsonOutdated   `json:"outdated"`
	NotRun      []string         `json:"not_run"`
	Gaps        []Gap            `json:"gaps"`
	Security    *security.Result `json:"security,omitempty"`
}

func statusString(s checks.Status) string {
	switch s {
	case checks.Passed, checks.Cached:
		return "passed"
	case checks.Failed:
		return "failed"
	}
	return "not_run"
}

func (r Result) toJSON() jsonResult {
	j := jsonResult{
		Schema: r.Schema, Project: r.Project, Profile: r.Profile, Commit: r.Commit, At: r.At,
		Score: r.Score, CovTotal: r.CovTotal, TodoTotal: r.TodoTotal,
		Trend: jsonTrend{r.Trend.Comparable, r.Trend.Delta, append([]string{}, r.Trend.Changes...), r.Trend.TodoDelta, r.Trend.HasPrevious},
		Parts: []jsonPart{}, Hotspots: []jsonHotspot{}, Complex: []jsonFunc{}, Dups: []jsonBlock{},
		Flaky: []jsonFlakyTest{}, FlakyChecks: []jsonFlakyCheck{},
		Unused: []jsonUnused{}, Steps: []jsonStep{}, Outdated: []jsonOutdated{},
		Coverage: append([]FileCov{}, r.Coverage...),
		Reports:  append([]ReportRef{}, r.Reports...),
		Todos:    append([]FileCount{}, r.Todos...),
		NotRun:   append([]string{}, r.NotRun...),
		Gaps:     append([]Gap{}, r.Gaps...),
		Security: r.Security,
	}
	for _, p := range r.Parts {
		j.Parts = append(j.Parts, jsonPart{p.Name, p.Weight, p.Value, append([]string{}, p.Langs...)})
	}
	for _, h := range r.Hotspots {
		j.Hotspots = append(j.Hotspots, jsonHotspot{h.File, h.Churn, h.Complexity, h.Value})
	}
	for _, t := range r.Flaky {
		j.Flaky = append(j.Flaky, jsonFlakyTest{t.TestID, t.Check, t.Fails, t.Passes, t.LastAt.UTC()})
	}
	for _, c := range r.FlakyChecks {
		j.FlakyChecks = append(j.FlakyChecks, jsonFlakyCheck{c.Check, shortKey(c.Key), c.Fails, c.Passes, c.LastAt.UTC()})
	}
	for _, f := range r.Complex {
		j.Complex = append(j.Complex, jsonFunc{f.File, f.Name, f.Line, f.EndLine, f.Complexity})
	}
	for _, b := range r.Dups {
		j.Dups = append(j.Dups, jsonBlock{b.File, b.Line, b.EndLine, b.Tokens, b.Fingerprint, b.OtherFile, b.OtherLine})
	}
	for _, u := range r.Unused {
		j.Unused = append(j.Unused, jsonUnused{u.File, u.Line, u.EndLine, u.Symbol, u.Kind})
	}
	for _, s := range r.Steps {
		j.Steps = append(j.Steps, jsonStep{s.Check, s.Step, statusString(s.Status), s.Reason, s.Duration.Milliseconds(), s.Tail})
	}
	for _, o := range r.Outdated {
		j.Outdated = append(j.Outdated, jsonOutdated{o.Ecosystem, o.Name, o.Current, o.Latest})
	}
	return j
}

// WriteJSON writes the scan as indented JSON (schema 2: schema 1 plus the
// optional security object; readers accept both). Slices are never null.
func WriteJSON(w io.Writer, r Result) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(r.toJSON())
}

type htmlData struct {
	Result
	Lang string
}

// WriteHTML writes the self-contained HTML report in the active language.
func WriteHTML(w io.Writer, r Result) error {
	tm, err := template.New("report").Funcs(template.FuncMap{
		"t":        func(k string, a ...any) string { return i18n.T(k, a...) },
		"f0":       wholeNumber,
		"f1":       func(v float64) string { return fmt.Sprintf("%.1f", v) },
		"sign":     func(v float64) string { return fmt.Sprintf("%+.1f", v) },
		"ms":       func(d time.Duration) string { return d.Round(100 * time.Millisecond).String() },
		"date":     func(t time.Time) string { return t.UTC().Format("2006-01-02 15:04") },
		"shortKey": shortKey,
		"status": func(s checks.Status) string {
			return i18n.T("scan.html.status." + statusString(s))
		},
		"failed":      func(s checks.Status) bool { return s == checks.Failed },
		"sevs":        func() []security.Severity { return security.Severities },
		"sev":         security.SeverityLabel,
		"rank":        func(s security.Severity) int { return s.Rank() },
		"cat":         security.CategoryLabel,
		"notExamined": notExamined,
		"part":        partLabel,
		"formula":     func(n string) string { return i18n.T("scan.html.formula." + n) },
		"langs": func(l []string) string {
			s := ""
			for i, x := range l {
				if i > 0 {
					s += ", "
				}
				s += x
			}
			return s
		},
	}).Parse(reportTmpl)
	if err != nil {
		return err
	}
	return tm.Execute(w, htmlData{Result: r, Lang: i18n.Lang()})
}

// notExamined lists, translated, the categories where no tool ran: they were
// not examined, which is not the same as clean.
func notExamined(r *security.Result) []string {
	ran := map[string]bool{}
	for _, t := range r.Tools {
		if t.Ran {
			ran[t.Category] = true
		}
	}
	var out []string
	for _, c := range security.Categories {
		if !ran[c] {
			out = append(out, security.CategoryLabel(c))
		}
	}
	return out
}
