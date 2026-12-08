package scan

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/internal/config"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/testutil"
)

func noTools(string) (string, error) { return "", errors.New("not found") }

func loadConfig(t *testing.T, dir string) config.Config {
	t.Helper()
	cfg, err := config.Load(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func measure(t *testing.T, dir string, cfg config.Config, look func(string) (string, error)) Measures {
	t.Helper()
	i18n.Init("en")
	m, err := Measure(context.Background(), openRepo(t, dir), cfg, nil, time.Now(), look, os.Environ())
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestMeasureGoProject(t *testing.T) {
	dir := testutil.NewRepo(t)
	src := "package m\n\n// TODO: simplify\nfunc F(a, b int) int {\n\tif a > 0 {\n\t\treturn 1\n\t}\n\tif b > 0 {\n\t\treturn 2\n\t}\n\treturn 0\n}\n"
	testutil.Commit(t, dir, map[string]string{"go.mod": "module example.com/m\n\ngo 1.22\n", "a.go": src})
	testutil.Write(t, dir, map[string]string{"cover.out": "mode: set\nexample.com/m/a.go:4.22,4.30 1 1\nexample.com/m/a.go:5.2,7.3 1 0\n"})

	m := measure(t, dir, loadConfig(t, dir), noTools)
	if len(m.Funcs) != 1 || m.Funcs[0].Complexity != 3 || m.Funcs[0].File != "a.go" {
		t.Fatalf("Funcs = %+v", m.Funcs)
	}
	if !m.Measured["go"] || !m.CovLangs["go"] {
		t.Fatalf("Measured = %v, CovLangs = %v", m.Measured, m.CovLangs)
	}
	if c := m.Coverage["a.go"]; c != (FileCoverage{1, 4}) {
		t.Fatalf("Coverage = %+v", m.Coverage)
	}
	if !slices.Equal(m.Files, []string{"a.go"}) || m.CodeLines["go"] != 10 {
		t.Fatalf("Files = %v, CodeLines = %v", m.Files, m.CodeLines)
	}
	if m.Todos["a.go"] != 1 || m.Churn["a.go"] != 1 {
		t.Fatalf("Todos = %v, Churn = %v", m.Todos, m.Churn)
	}
	if len(m.Reports) != 1 || m.Reports[0].Path != "cover.out" {
		t.Fatalf("Reports = %+v", m.Reports)
	}
	// A Go library: deadcode does not apply and did not run; the not-run
	// lines say why the dead-code part is missing, as the gate's note does.
	if ran, set := m.DeadRan["go"]; ran || !set {
		t.Fatalf("DeadRan = %v", m.DeadRan)
	}
	if !slices.Equal(m.NotRun, []string{i18n.T("quality.na.deadcode")}) {
		t.Fatalf("NotRun = %q", m.NotRun)
	}
}

func TestMeasureJSWithoutLizard(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"a.js": "function f(a) {\n  if (a) { return 1 }\n  return 2\n}\n"})
	m := measure(t, dir, loadConfig(t, dir), noTools)
	if m.Measured["js"] {
		t.Fatalf("Measured = %v", m.Measured)
	}
	if len(m.Funcs) != 0 {
		t.Fatalf("Funcs = %+v", m.Funcs)
	}
	if want := i18n.T("scan.notrun.complexity", "js"); !slices.Contains(m.NotRun, want) || !strings.Contains(want, "lizard") {
		t.Fatalf("NotRun = %q, want %q", m.NotRun, want)
	}
	if m.CodeLines["js"] != 4 {
		t.Fatalf("CodeLines = %v", m.CodeLines)
	}
}

func TestMeasureUntestedJS(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{
		"package.json": "{}\n",
		"a.js":         "export const a = 1\n",
		"b.js":         "export function b() {\n\n  return 2\n}\n",
		"b.test.js":    "import { b } from './b'\n",
		"c.d.ts":       "export declare const c: number\n",
	})
	testutil.Write(t, dir, map[string]string{"coverage/lcov.info": "SF:a.js\nDA:1,1\nend_of_record\n"})
	m := measure(t, dir, loadConfig(t, dir), noTools)
	if got := m.Coverage["b.js"]; got != (FileCoverage{0, 3}) {
		t.Fatalf("Coverage[b.js] = %+v, want {0 3}", got)
	}
	if got := m.Coverage["a.js"]; got != (FileCoverage{1, 1}) {
		t.Fatalf("Coverage[a.js] = %+v", got)
	}
	for _, f := range []string{"b.test.js", "c.d.ts"} {
		if _, ok := m.Coverage[f]; ok {
			t.Fatalf("%s added to Coverage: %+v", f, m.Coverage)
		}
	}
	if !m.CovLangs["js"] {
		t.Fatalf("CovLangs = %v", m.CovLangs)
	}
	// knip is missing: one dead-code line; js has a report: no coverage line.
	if want := i18n.T("scan.notrun.deadcode", "js", "knip"); !slices.Contains(m.NotRun, want) {
		t.Fatalf("NotRun = %q, want %q", m.NotRun, want)
	}
	if slices.Contains(m.NotRun, i18n.T("scan.notrun.coverage", "js")) {
		t.Fatalf("NotRun = %q", m.NotRun)
	}
}

func TestMeasureNoCoverageReport(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"go.mod": "module m\n", "a.go": "package m\n", "p.py": "x = 1\n"})
	m := measure(t, dir, loadConfig(t, dir), noTools)
	for _, lang := range []string{"go", "python"} {
		if want := i18n.T("scan.notrun.coverage", lang); !slices.Contains(m.NotRun, want) {
			t.Fatalf("NotRun = %q, want %q", m.NotRun, want)
		}
	}
	if slices.Contains(m.NotRun, i18n.T("scan.notrun.coverage", "js")) {
		t.Fatalf("js named without package.json: %q", m.NotRun)
	}
}

func TestMeasureIgnore(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script tool")
	}
	dir := testutil.NewRepo(t)
	body := "package main\n\n// TODO: x\nfunc Y(a int) int {\n\tif a > 0 {\n\t\treturn 1\n\t}\n\treturn 0\n}\n" + strings.Repeat("var v = []int{1, 2, 3, 4, 5, 6, 7, 8, 9}\n", 8)
	testutil.Commit(t, dir, map[string]string{
		"go.mod":   "module example.com/m\n",
		"main.go":  "package main\n\nfunc main() {}\n",
		"gen/x.go": body,
		"gen/y.go": body,
	})
	testutil.Write(t, dir, map[string]string{"cover.out": "mode: set\nexample.com/m/gen/x.go:4.22,5.11 1 1\nexample.com/m/main.go:3.13,3.14 1 1\n"})
	script := filepath.Join(t.TempDir(), "deadcode")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho 'gen/x.go:4:6: unreachable func: Y'\necho 'main.go:3:6: unreachable func: Z'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	look := func(name string) (string, error) {
		if name == "deadcode" {
			return script, nil
		}
		return "", errors.New("not found")
	}
	cfg := loadConfig(t, dir)
	cfg.Quality.Ignore = append(cfg.Quality.Ignore, "gen/**")
	m := measure(t, dir, cfg, look)

	if !slices.Equal(m.Files, []string{"main.go"}) {
		t.Fatalf("Files = %v", m.Files)
	}
	for _, f := range m.Funcs {
		if strings.HasPrefix(f.File, "gen/") {
			t.Fatalf("Funcs = %+v", m.Funcs)
		}
	}
	if len(m.Duplicates) != 0 || m.DupLines != 0 {
		t.Fatalf("Duplicates = %+v", m.Duplicates)
	}
	if len(m.Unused) != 1 || m.Unused[0].File != "main.go" || !m.DeadRan["go"] {
		t.Fatalf("Unused = %+v, DeadRan = %v", m.Unused, m.DeadRan)
	}
	for name, keys := range map[string][]string{
		"Coverage": keysOf(m.Coverage), "Todos": keysOf(m.Todos), "Churn": keysOf(m.Churn),
	} {
		for _, k := range keys {
			if strings.HasPrefix(k, "gen/") {
				t.Fatalf("%s has %s", name, k)
			}
		}
	}
	if m.CodeLines["go"] != 2 {
		t.Fatalf("CodeLines = %v", m.CodeLines)
	}
}

func TestMeasureDuplicates(t *testing.T) {
	dir := testutil.NewRepo(t)
	body := "var v = []int{1, 2, 3, 4, 5, 6, 7, 8, 9}\nvar w = []int{9, 8, 7, 6, 5, 4, 3, 2, 1}\nvar x = []int{2, 4, 6, 8, 10, 12, 14, 16, 18}\nvar y = []int{3, 6, 9, 12, 15, 18, 21, 24, 27}\n"
	testutil.Commit(t, dir, map[string]string{"a.go": "package a\n" + body, "b.go": "package b\n" + body})
	m := measure(t, dir, loadConfig(t, dir), noTools)
	if len(m.Duplicates) != 1 || m.Duplicates[0].File != "a.go" || m.Duplicates[0].OtherFile != "b.go" {
		t.Fatalf("Duplicates = %+v", m.Duplicates)
	}
	if m.DupLines != 4 {
		t.Fatalf("DupLines = %d, want 4", m.DupLines)
	}
}

func TestMeasureBinarySource(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"a.js": "// TODO\x00\x01\x02 FIXME\n", "b.js": "// TODO real\nvar b = 1\n"})
	m := measure(t, dir, loadConfig(t, dir), noTools)
	if _, ok := m.Todos["a.js"]; ok || m.Todos["b.js"] != 1 {
		t.Fatalf("Todos = %v", m.Todos)
	}
}

func TestMeasureEmptyRepo(t *testing.T) {
	dir := testutil.NewRepo(t)
	m := measure(t, dir, loadConfig(t, dir), noTools)
	if len(m.Files) != 0 || len(m.Churn) != 0 {
		t.Fatalf("m = %+v", m)
	}
}

func keysOf[V any](m map[string]V) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}
