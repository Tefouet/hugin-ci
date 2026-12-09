package scan

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/internal/checks"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/quality"
	"github.com/Tefouet/hugin-ci/internal/record"
	"github.com/Tefouet/hugin-ci/internal/security"
)

func TestWriteJSONShape(t *testing.T) {
	var b bytes.Buffer
	if err := WriteJSON(&b, Result{Schema: 2, Project: "p"}); err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"schema", "project", "profile", "commit", "at", "score", "parts", "trend", "hotspots",
		"complexity", "duplication", "deadcode", "coverage", "coverage_total", "coverage_reports", "todos",
		"todo_total", "checks", "outdated", "not_run", "gaps"} {
		if _, ok := m[k]; !ok {
			t.Errorf("missing key %q", k)
		}
	}
	if m["schema"].(float64) != 2 {
		t.Errorf("schema = %v", m["schema"])
	}
	if _, ok := m["security"]; ok {
		t.Error("security must be absent when the scan did not include it")
	}
	for _, k := range []string{"parts", "hotspots", "complexity", "duplication", "deadcode", "coverage",
		"coverage_reports", "todos", "checks", "outdated", "flaky", "flaky_checks", "not_run", "gaps"} {
		if a, ok := m[k].([]any); !ok || len(a) != 0 {
			t.Errorf("%s = %#v, want []", k, m[k])
		}
	}
	if m["score"] != nil {
		t.Errorf("score = %v", m["score"])
	}
}

func TestWriteJSONMapsTypes(t *testing.T) {
	r := Result{
		Schema:   2,
		Steps:    []checks.StepResult{{Check: "go", Step: "go vet", Status: checks.Failed, Duration: 1500 * time.Millisecond, Tail: "x"}, {Check: "go", Step: "t", Status: checks.NotRun, Reason: "r"}, {Check: "go", Step: "s", Status: checks.Passed}},
		Complex:  []quality.Func{{File: "a.go", Name: "F", Line: 1, EndLine: 9, Complexity: 12}},
		Dups:     []quality.Block{{File: "a.go", Line: 1, EndLine: 5, Tokens: 60, OtherFile: "b.go", OtherLine: 3}},
		Unused:   []quality.Unused{{File: "a.go", Line: 2, Symbol: "x", Kind: "func"}},
		Hotspots: []Hotspot{{File: "a.go", Churn: 2, Complexity: 3, Value: 6}},
		Outdated: []Outdated{{Ecosystem: "go", Name: "m", Current: "1", Latest: "2"}},
	}
	var b bytes.Buffer
	if err := WriteJSON(&b, r); err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	_ = json.Unmarshal(b.Bytes(), &m)
	st := m["checks"].([]any)
	s0 := st[0].(map[string]any)
	if s0["status"] != "failed" || s0["duration_ms"].(float64) != 1500 || s0["tail"] != "x" || s0["step"] != "go vet" || s0["check"] != "go" {
		t.Errorf("step 0 = %v", s0)
	}
	if st[1].(map[string]any)["status"] != "not_run" || st[2].(map[string]any)["status"] != "passed" {
		t.Errorf("statuses = %v", st)
	}
	f := m["complexity"].([]any)[0].(map[string]any)
	if f["end_line"].(float64) != 9 || f["complexity"].(float64) != 12 {
		t.Errorf("func = %v", f)
	}
	d := m["duplication"].([]any)[0].(map[string]any)
	if d["other_file"] != "b.go" || d["other_line"].(float64) != 3 {
		t.Errorf("dup = %v", d)
	}
	u := m["deadcode"].([]any)[0].(map[string]any)
	if u["symbol"] != "x" || u["kind"] != "func" {
		t.Errorf("unused = %v", u)
	}
	if _, ok := m["hotspots"].([]any)[0].(map[string]any)["churn"]; !ok {
		t.Error("hotspot churn key")
	}
	if _, ok := m["trend"].(map[string]any)["has_previous"]; !ok {
		t.Error("trend.has_previous key")
	}
	if m["outdated"].([]any)[0].(map[string]any)["latest"] != "2" {
		t.Error("outdated latest")
	}
}

func sample() Result {
	s := 72.4
	return Result{
		Schema: 2, Project: "demo", Profile: "full", Commit: "abc1234", At: time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC),
		Score:    &s,
		Parts:    []Part{{Name: "coverage", Weight: 30, Value: 80, Langs: []string{"go"}}},
		Trend:    Trend{HasPrevious: true, Comparable: true, Delta: 2.5},
		Hotspots: []Hotspot{{File: "<img onerror=x>.js", Churn: 3, Complexity: 4, Value: 12}},
		Complex:  []quality.Func{{File: "a.go", Name: "F", Line: 1, Complexity: 20}},
		NotRun:   []string{"install lizard"},
	}
}

func TestWriteHTMLSelfContained(t *testing.T) {
	i18n.Init("en")
	var b bytes.Buffer
	if err := WriteHTML(&b, sample()); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, bad := range []string{"http://", "https://", "src=", "href="} {
		if strings.Contains(out, bad) {
			t.Errorf("contains %q", bad)
		}
	}
	if !strings.Contains(out, "<style>") || !strings.Contains(out, `<html lang="en">`) {
		t.Error("missing style or lang")
	}
	order := []string{`id="score"`, `id="hotspots"`, `id="flaky"`, `id="notrun"`, `id="complexity"`, `id="duplication"`, `id="deadcode"`,
		`id="coverage"`, `id="todo"`, `id="checks"`, `id="outdated"`, `id="formula"`}
	last := -1
	for _, id := range order {
		i := strings.Index(out, "<h2 "+id)
		if i < 0 {
			t.Fatalf("no heading %s", id)
		}
		if i < last {
			t.Errorf("%s out of order", id)
		}
		last = i
	}
}

func TestWriteHTMLEscapes(t *testing.T) {
	i18n.Init("en")
	var b bytes.Buffer
	_ = WriteHTML(&b, sample())
	out := b.String()
	if strings.Contains(out, "<img onerror=x>") || !strings.Contains(out, "&lt;img onerror=x&gt;.js") {
		t.Error("path not escaped")
	}
}

func TestWriteHTMLFrench(t *testing.T) {
	i18n.Init("fr")
	t.Cleanup(func() { i18n.Init("en") })
	var b bytes.Buffer
	_ = WriteHTML(&b, sample())
	out := b.String()
	if !strings.Contains(out, `<html lang="fr">`) || !strings.Contains(out, i18n.T("scan.html.formula.title")) {
		t.Error("not french")
	}
	if i18n.T("scan.html.formula.title") == "scan.html.formula.title" || strings.Contains(out, "scan.html.") {
		t.Error("untranslated key in output")
	}
}

func TestHTMLNoScore(t *testing.T) {
	i18n.Init("en")
	var b bytes.Buffer
	r := sample()
	r.Score = nil
	_ = WriteHTML(&b, r)
	if !strings.Contains(b.String(), i18n.T("scan.html.noscore")) || i18n.T("scan.html.noscore") == "scan.html.noscore" {
		t.Error("no-score text missing")
	}
}

func TestFlakyCheckReports(t *testing.T) {
	i18n.Init("en")
	now := time.Now().UTC().Truncate(time.Second)
	r := Result{FlakyChecks: []record.FlakyCheck{{Check: "node", Key: "11111111111122222222", Fails: 2, Passes: 3, LastAt: now}}}
	var b bytes.Buffer
	if err := WriteJSON(&b, r); err != nil {
		t.Fatal(err)
	}
	var report map[string]any
	if err := json.Unmarshal(b.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	want := []any{map[string]any{"check": "node", "key": "111111111111", "fails": 2.0, "passes": 3.0, "last_seen": now.Format(time.RFC3339)}}
	if !reflect.DeepEqual(report["flaky_checks"], want) {
		t.Errorf("flaky_checks = %v", report["flaky_checks"])
	}
	b.Reset()
	if err := WriteHTML(&b, r); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "test names unknown") || !strings.Contains(b.String(), ">111111111111<") {
		t.Error("missing fallback table or shortened key")
	}
}

func securitySample() *security.Result {
	return &security.Result{
		Findings: []security.Finding{
			{Category: security.CategorySecrets, Tool: "gitleaks", Rule: "aws-access-token", Severity: security.High,
				File: "<b>x</b>.env", Line: 3, Title: "AWS key", Redacted: "KEY=REDACTED", Fingerprint: "0123456789abcdef0123",
				Confidence: "reported", New: true},
			{Category: security.CategoryDeps, Tool: "osv-scanner", Rule: "GHSA-1", Severity: security.Medium,
				File: "go.sum", Package: "example.com/m", Version: "1.0.0", Fixed: "1.0.1", Status: "accepted_risk"},
		},
		Counts:     map[security.Severity]int{security.High: 1},
		ByCategory: map[string]int{security.CategorySecrets: 1},
		Tools: []security.ToolRun{
			{Name: "gitleaks", Version: "8.30.1", Category: security.CategorySecrets, Ran: true},
			{Name: "osv-scanner", Version: "2.0.0", Category: security.CategoryDeps, Ran: true, DBDate: "2026-12-01"},
			{Name: "trivy", Category: security.CategoryLicenses},
		},
		NotRun:   []string{"licenses not run: trivy not found"},
		Licenses: []security.License{{Package: "example.com/m", Version: "1.0.0", Name: "AGPL-3.0-only", Denied: true}},
		SBOM:     "/tmp/r/sbom.cdx.json",
		New:      1,
		Fixed:    2,
	}
}

func TestWriteJSONSecurity(t *testing.T) {
	r := Result{Schema: 2, Security: securitySample()}
	var b bytes.Buffer
	if err := WriteJSON(&b, r); err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	sec, ok := m["security"].(map[string]any)
	if !ok {
		t.Fatalf("security = %#v", m["security"])
	}
	for _, k := range []string{"findings", "counts", "by_category", "tools", "not_run", "licenses", "sbom", "new", "fixed", "unchecked"} {
		if _, ok := sec[k]; !ok {
			t.Errorf("security lacks %q", k)
		}
	}
	f := sec["findings"].([]any)[0].(map[string]any)
	if f["severity"] != "high" || f["redacted"] != "KEY=REDACTED" || f["fingerprint"] != "0123456789abcdef0123" {
		t.Errorf("finding = %v", f)
	}
	if sec["counts"].(map[string]any)["high"].(float64) != 1 {
		t.Errorf("counts = %v", sec["counts"])
	}
}

func TestWriteHTMLSecurity(t *testing.T) {
	i18n.Init("en")
	r := sample()
	var b bytes.Buffer
	if err := WriteHTML(&b, r); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(b.String(), `id="security"`) {
		t.Fatal("no security section without a security part")
	}
	r.Security = securitySample()
	b.Reset()
	if err := WriteHTML(&b, r); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	sec := strings.Index(out, `<h2 id="security"`)
	if sec < 0 || sec < strings.Index(out, `<h2 id="outdated"`) || sec > strings.Index(out, `<h2 id="formula"`) {
		t.Fatal("the security section must come after the quality sections, before the formula")
	}
	for _, want := range []string{
		"&lt;b&gt;x&lt;/b&gt;.env", "KEY=REDACTED", ">0123456789ab<", "8.30.1", "2026-12-01",
		"AGPL-3.0-only", "/tmp/r/sbom.cdx.json", "licenses not run: trivy not found",
		i18n.T("security.html.notexamined"), i18n.T("security.html.mapping.title"),
		i18n.T("security.severity.high"), i18n.T("security.html.new"), i18n.T("security.status.accepted_risk"),
	} {
		if !strings.Contains(out, want) {
			t.Errorf("security section lacks %q", want)
		}
	}
	if strings.Contains(out, "<b>x</b>") {
		t.Error("file path not escaped")
	}
	for _, f := range []string{"en", "fr"} {
		i18n.Init(f)
		b.Reset()
		_ = WriteHTML(&b, r)
		for _, key := range []string{"security.html.", "security.severity.", "security.category.", "security.status."} {
			if strings.Contains(b.String(), key) {
				t.Errorf("%s: untranslated %s key in output", f, key)
			}
		}
	}
	i18n.Init("en")
}
