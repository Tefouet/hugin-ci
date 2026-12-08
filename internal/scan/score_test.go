package scan

import (
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/checks"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/quality"
	"github.com/Tefouet/hugin-ci/internal/record"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func fullMeasures() Measures {
	m := Measures{
		CodeLines: map[string]int{"go": 1000}, Measured: map[string]bool{"go": true},
		DeadRan: map[string]bool{"go": true}, DupLines: 20,
		Coverage: map[string]FileCoverage{"a.go": {80, 100}},
		Todos:    map[string]int{"a.go": 2}, Unused: []quality.Unused{{File: "a.go"}},
	}
	for i := 0; i < 10; i++ {
		c := 3
		if i == 0 {
			c = 20
		}
		m.Funcs = append(m.Funcs, quality.Func{File: "a.go", Complexity: c})
	}
	return m
}

func TestScoreAllParts(t *testing.T) {
	steps := []checks.StepResult{
		{Check: "t", Status: checks.Passed}, {Check: "t", Status: checks.Passed},
		{Check: "l", Status: checks.Passed}, {Check: "l", Status: checks.Failed},
		{Check: "x", Status: checks.NotRun},
	}
	s, parts := Score(fullMeasures(), steps, 10, true, true)
	want := []float64{80, 90, 90, 90, 75, 80}
	if len(parts) != 6 || s == nil {
		t.Fatalf("parts %+v", parts)
	}
	for i, p := range parts {
		if !near(p.Value, want[i]) {
			t.Errorf("%s = %v want %v", p.Name, p.Value, want[i])
		}
	}
	if !near(*s, 83.75) {
		t.Errorf("score %v", *s)
	}
}

func TestScoreRenormalises(t *testing.T) {
	m := fullMeasures()
	m.DeadRan = map[string]bool{}
	s, parts := Score(m, nil, 10, false, true)
	if len(parts) != 4 {
		t.Fatalf("parts %+v", parts)
	}
	if !near(*s, (30*80+20*90+15*90+10*80)/75.0) {
		t.Errorf("score %v", *s)
	}
	_, parts = Score(m, nil, 10, false, false)
	if len(parts) != 3 {
		t.Errorf("duplication not run must be left out: %+v", parts)
	}
}

func TestScoreNone(t *testing.T) {
	if s, p := Score(Measures{}, nil, 10, true, true); s != nil || len(p) != 0 {
		t.Fatalf("%v %v", s, p)
	}
}

func TestHotspotsOrderAndFilter(t *testing.T) {
	m := Measures{
		Measured: map[string]bool{"go": true},
		Funcs:    []quality.Func{{File: "a.go", Complexity: 3}, {File: "a.go", Complexity: 4}},
		Churn:    map[string]int{"a.go": 10, "b.go": 50, "c.js": 99, "d.go": 0},
	}
	h := Hotspots(m, 10)
	if len(h) != 2 || h[0].File != "a.go" || h[0].Value != 70 || h[1].File != "b.go" || h[1].Value != 50 {
		t.Fatalf("%+v", h)
	}
	if len(Hotspots(m, 1)) != 1 {
		t.Error("n not applied")
	}
}

func partsJSON(t *testing.T, p []Part) string {
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestTrendNotComparable(t *testing.T) {
	prev := record.ScanRow{Parts: partsJSON(t, []Part{{Name: "complexity", Langs: []string{"go"}}})}
	cur := []Part{{Name: "complexity", Langs: []string{"go", "js"}}}
	sc := 70.0
	tr := CompareTrend(cur, &sc, 0, prev, true)
	if tr.Comparable || !tr.HasPrevious || len(tr.Changes) != 1 || !strings.Contains(tr.Changes[0], "js") {
		t.Fatalf("%+v", tr)
	}
	bad := CompareTrend(cur, &sc, 0, record.ScanRow{Parts: "nope"}, true)
	if bad.Comparable || !bad.HasPrevious {
		t.Fatalf("%+v", bad)
	}
}

func TestTrendComparable(t *testing.T) {
	p := []Part{{Name: "complexity", Langs: []string{"go"}}}
	ps, cs := 70.0, 75.0
	prev := record.ScanRow{Parts: partsJSON(t, p), Score: &ps, TodoTotal: 3}
	tr := CompareTrend(p, &cs, 5, prev, true)
	if !tr.Comparable || !near(tr.Delta, 5) || tr.TodoDelta != 2 {
		t.Fatalf("%+v", tr)
	}
}

func TestTrendNoPrevious(t *testing.T) {
	if tr := CompareTrend(nil, nil, 0, record.ScanRow{}, false); tr.HasPrevious || tr.Comparable {
		t.Fatalf("%+v", tr)
	}
}

// quality.complexity: 0 turns the rule off: the part is left out.
func TestScoreComplexityOff(t *testing.T) {
	_, parts := Score(fullMeasures(), nil, 0, false, true)
	for _, p := range parts {
		if p.Name == "complexity" {
			t.Fatalf("parts %+v", parts)
		}
	}
	if len(parts) != 4 {
		t.Fatalf("parts %+v", parts)
	}
}

func TestComparable(t *testing.T) {
	base := record.ScanRow{Parts: `[{"name":"coverage","langs":["go","js"],"value":90}]`}
	for _, tc := range []struct {
		name, parts string
		want        bool
	}{
		{"same signature", `[{"name":"coverage","langs":["js","go"],"value":75}]`, true},
		{"added language", `[{"name":"coverage","langs":["js","go","py"]}]`, false},
		{"changed part", `[{"name":"complexity","langs":["go","js"]}]`, false},
		{"invalid JSON", "{", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row := record.ScanRow{Parts: tc.parts}
			if Comparable(base, row) != tc.want || Comparable(row, base) != tc.want {
				t.Errorf("comparison with %s: want %v in both directions", tc.parts, tc.want)
			}
		})
	}
}

func TestPartViewsLabels(t *testing.T) {
	lang := i18n.Lang()
	t.Cleanup(func() { i18n.Init(lang) })
	const parts = `[{"name":"coverage","value":82.7,"langs":["go","js"]},{"name":"checks","value":0,"langs":["lint"]}]`
	for _, tc := range []struct{ lang, coverage, checks string }{
		{"en", "Coverage", "Project checks"}, {"fr", "Couverture", "Contrôles du projet"},
	} {
		i18n.Init(tc.lang)
		got, ok := PartViews(parts)
		want := []PartView{
			{Name: "coverage", Label: tc.coverage, Value: "83", Langs: []string{"go", "js"}},
			{Name: "checks", Label: tc.checks, Value: "0", Langs: []string{"lint"}},
		}
		if !ok || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %+v, %v; want %+v", tc.lang, got, ok, want)
		}
	}
	if got, ok := PartViews("[]"); !ok || len(got) != 0 {
		t.Errorf("empty parts: %+v, %v", got, ok)
	}
	if got, ok := PartViews("{"); ok || len(got) != 0 {
		t.Errorf("invalid parts: %+v, %v", got, ok)
	}
}
