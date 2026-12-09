package scan

import (
	"encoding/json"
	"fmt"
	"maps"
	"sort"

	"github.com/Tefouet/hugin-ci/internal/checks"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/record"
)

// Part is one counted sub-score of the score.
type Part struct {
	Name   string   `json:"name"`
	Weight float64  `json:"weight"`
	Value  float64  `json:"value"`
	Langs  []string `json:"langs"`
}

// Criterion is one part the score can count, with its weight; the weights
// sum to 100.
type Criterion struct {
	Name   string
	Weight float64
}

// Criteria lists every part of the score, in the report's order.
var Criteria = []Criterion{
	{"coverage", 30}, {"complexity", 20}, {"duplication", 15},
	{"deadcode", 10}, {"checks", 15}, {"todo", 10},
}

func weightOf(name string) float64 {
	for _, c := range Criteria {
		if c.Name == name {
			return c.Weight
		}
	}
	return 0
}

// Gap says why a part of the score, or one language of it, was not measured.
// Kind is "tool" (Tool is not installed), "na" (Tool does not apply here),
// "noreport" (no coverage report), "off" (turned off in the config) or
// "profile" (the scan profile does not run the project checks).
type Gap struct {
	Part string `json:"part"`
	Lang string `json:"lang"`
	Kind string `json:"kind"`
	Tool string `json:"tool"`
}

// Score computes the 0-100 score and the parts that counted. A part with no
// denominator is left out; the score is the weighted mean of the kept parts,
// nil when none is kept. ranChecks says the project checks ran; dupRan says
// duplication was measured (quality.duplication > 0), since Measures cannot
// tell "0 blocks" from "skipped". A threshold of 0 turns the complexity rule
// off, as in the gate: that part is left out.
func Score(m Measures, steps []checks.StepResult, threshold int, ranChecks, dupRan bool) (*float64, []Part) {
	var parts []Part
	add := func(name string, v float64, langs []string) {
		sort.Strings(langs)
		parts = append(parts, Part{Name: name, Weight: weightOf(name), Value: v, Langs: langs})
	}
	codeLines := 0
	var codeLangs []string
	for l, n := range m.CodeLines {
		if n > 0 {
			codeLines += n
			codeLangs = append(codeLangs, l)
		}
	}
	perK := func(n, lines int) float64 { return 100 - 10*float64(n)/(float64(lines)/1000) }

	// coverage
	cov, tot, covLangs := 0, 0, map[string]bool{}
	for f, c := range m.Coverage {
		if c.Total > 0 {
			cov += c.Covered
			tot += c.Total
			covLangs[Lang(f)] = true
		}
	}
	if tot > 0 {
		add("coverage", 100*float64(cov)/float64(tot), keys(covLangs))
	}

	// complexity
	ok, n := 0, 0
	for _, f := range m.Funcs {
		if threshold <= 0 || !m.Measured[Lang(f.File)] {
			continue
		}
		n++
		if f.Complexity <= threshold {
			ok++
		}
	}
	if n > 0 {
		add("complexity", 100*float64(ok)/float64(n), keys(m.measuredLangs()))
	}

	// duplication
	if dupRan && codeLines > 0 {
		add("duplication", max(0, 100-5*100*float64(m.DupLines)/float64(codeLines)), append([]string(nil), codeLangs...))
	}

	// dead code
	deadLines, deadLangs := 0, map[string]bool{}
	for l, ran := range m.DeadRan {
		if ran && m.CodeLines[l] > 0 {
			deadLines += m.CodeLines[l]
			deadLangs[l] = true
		}
	}
	if deadLines > 0 {
		unused := 0
		for _, u := range m.Unused {
			if deadLangs[Lang(u.File)] {
				unused++
			}
		}
		add("deadcode", max(0, perK(unused, deadLines)), keys(deadLangs))
	}

	// checks
	if ranChecks {
		passed, failed := 0, 0
		ids := map[string]bool{}
		for _, s := range steps {
			switch s.Status {
			case checks.Passed:
				passed++
			case checks.Failed:
				failed++
			default:
				continue
			}
			ids[s.Check] = true
		}
		if passed+failed > 0 {
			add("checks", 100*float64(passed)/float64(passed+failed), keys(ids))
		}
	}

	// todo
	if codeLines > 0 {
		t := 0
		for _, c := range m.Todos {
			t += c
		}
		add("todo", max(0, perK(t, codeLines)), append([]string(nil), codeLangs...))
	}

	if len(parts) == 0 {
		return nil, nil
	}
	var sum, w float64
	for _, p := range parts {
		sum += p.Weight * p.Value
		w += p.Weight
	}
	s := sum / w
	return &s, parts
}

func (m Measures) measuredLangs() map[string]bool {
	out := map[string]bool{}
	for l, ok := range m.Measured {
		if ok {
			out[l] = true
		}
	}
	return out
}

func keys(s map[string]bool) []string {
	out := make([]string, 0, len(s))
	for k := range s {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Hotspot is a file that is both changed often and complex.
type Hotspot struct {
	File       string
	Churn      int
	Complexity int
	Value      int
}

// Hotspots lists the n files with the highest churn x complexity. Only files
// with churn whose language was measured count; a file with no function
// has complexity 1.
func Hotspots(m Measures, n int) []Hotspot {
	cx := map[string]int{}
	for _, f := range m.Funcs {
		cx[f.File] += f.Complexity
	}
	var out []Hotspot
	for f, ch := range m.Churn {
		if ch <= 0 || !m.Measured[Lang(f)] {
			continue
		}
		c := cx[f]
		if c == 0 {
			c = 1
		}
		out = append(out, Hotspot{File: f, Churn: ch, Complexity: c, Value: ch * c})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Value != out[j].Value {
			return out[i].Value > out[j].Value
		}
		return out[i].File < out[j].File
	})
	if n >= 0 && len(out) > n {
		out = out[:n]
	}
	return out
}

// Trend compares a scan with the previous one.
type Trend struct {
	Comparable  bool
	Delta       float64
	Changes     []string
	TodoDelta   int
	HasPrevious bool
}

func signature(parts []Part) map[string]bool {
	out := map[string]bool{}
	for _, p := range parts {
		for _, l := range p.Langs {
			out[p.Name+":"+l] = true
		}
	}
	return out
}

func parseParts(raw string) ([]Part, bool) {
	var parts []Part
	err := json.Unmarshal([]byte(raw), &parts)
	return parts, err == nil && parts != nil
}

// Comparable reports whether both scans measured the same (part, language) pairs.
func Comparable(a, b record.ScanRow) bool {
	left, ok := parseParts(a.Parts)
	if !ok {
		return false
	}
	right, ok := parseParts(b.Parts)
	return ok && maps.Equal(signature(left), signature(right))
}

// PartView is a counted score part formatted for display.
type PartView struct {
	Name, Label, Value string
	Langs              []string
}

func partLabel(name string) string { return i18n.T("scan.html.part." + name) }
func wholeNumber(v float64) string { return fmt.Sprintf("%.0f", v) }

// PartViews formats stored parts using the report's active language and precision.
func PartViews(raw string) ([]PartView, bool) {
	parts, ok := parseParts(raw)
	if !ok {
		return nil, false
	}
	views := make([]PartView, 0, len(parts))
	for _, part := range parts {
		views = append(views, PartView{
			Name: part.Name, Label: partLabel(part.Name), Value: wholeNumber(part.Value), Langs: part.Langs,
		})
	}
	return views, true
}

// CompareTrend compares the current parts with the previous scan's. The
// delta is shown only when the same (part, language) pairs counted; an
// unparsable previous Parts is not comparable.
func CompareTrend(cur []Part, curScore *float64, todos int, prev record.ScanRow, ok bool) Trend {
	if !ok {
		return Trend{}
	}
	t := Trend{HasPrevious: true, TodoDelta: todos - prev.TodoTotal}
	pp, parsed := parseParts(prev.Parts)
	if !parsed {
		return t
	}
	a, b := signature(pp), signature(cur)
	if !maps.Equal(a, b) {
		for _, k := range sortedSet(b) {
			if !a[k] {
				t.Changes = append(t.Changes, fmt.Sprint(i18n.T("scan.trend.added", splitSig(k)...)))
			}
		}
		for _, k := range sortedSet(a) {
			if !b[k] {
				t.Changes = append(t.Changes, fmt.Sprint(i18n.T("scan.trend.removed", splitSig(k)...)))
			}
		}
		return t
	}
	if curScore != nil && prev.Score != nil {
		t.Comparable = true
		t.Delta = *curScore - *prev.Score
	}
	return t
}

func sortedSet(s map[string]bool) []string { return keys(s) }

func splitSig(k string) []any {
	for i := 0; i < len(k); i++ {
		if k[i] == ':' {
			return []any{k[:i], k[i+1:]}
		}
	}
	return []any{k, ""}
}
