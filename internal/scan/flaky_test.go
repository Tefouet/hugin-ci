package scan

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/internal/checks"
	"github.com/Tefouet/hugin-ci/internal/hook"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/notify"
	"github.com/Tefouet/hugin-ci/internal/record"
	"github.com/Tefouet/hugin-ci/internal/testutil"
)

func quickFlakyScan(t *testing.T, dir string, store *record.Store, now time.Time) (Result, string) {
	t.Helper()
	out := t.TempDir()
	o := Options{Profile: "quick", Out: out, Now: now, LookPath: noTools}
	res, _, err := Run(t.Context(), openRepo(t, dir), loadConfig(t, dir), store, out, o)
	if err != nil {
		t.Fatal(err)
	}
	return res, out
}

func addTestHistory(t *testing.T, store *record.Store, dir string, now time.Time, outcomes []record.TestOutcome, sources []record.TestSource) {
	t.Helper()
	if err := store.AddTests(record.ProjectID(openRepo(t, dir).Root), "0123456789abcdef", outcomes, sources, now); err != nil {
		t.Fatal(err)
	}
}

func TestScanFlakySection(t *testing.T) {
	i18n.Init("en")
	dir := goRepo(t)
	store := openStoreAt(t, t.TempDir())
	now := time.Now().UTC().Truncate(time.Second)
	addTestHistory(t, store, dir, now, []record.TestOutcome{
		{Check: "go", TestID: "TestA", Failed: true}, {Check: "go", TestID: "TestA"}, {Check: "go", TestID: "TestB"},
	}, nil)
	res, out := quickFlakyScan(t, dir, store, now)
	if len(res.Flaky) != 1 || res.Flaky[0].TestID != "TestA" {
		t.Fatalf("flaky tests = %+v", res.Flaky)
	}
	raw, err := os.ReadFile(filepath.Join(out, "report.json"))
	if err != nil {
		t.Fatal(err)
	}
	var report map[string]any
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatal(err)
	}
	want := []any{map[string]any{"test": "TestA", "check": "go", "fails": 1.0, "passes": 1.0, "last_seen": now.Format(time.RFC3339)}}
	if !reflect.DeepEqual(report["flaky"], want) || !reflect.DeepEqual(report["flaky_checks"], []any{}) {
		t.Errorf("flaky = %v, flaky_checks = %v", report["flaky"], report["flaky_checks"])
	}
	html, err := os.ReadFile(filepath.Join(out, "report.html"))
	if err != nil {
		t.Fatal(err)
	}
	_, section, found := strings.Cut(string(html), `<h2 id="flaky">`)
	section, _, beforeNotRun := strings.Cut(section, `<h2 id="notrun">`)
	if !found || !beforeNotRun || !strings.Contains(section, "TestA") || strings.Contains(section, "TestB") {
		t.Errorf("unexpected flaky section: %q", section)
	}
}

func TestScanFlakyNotRunLine(t *testing.T) {
	i18n.Init("en")
	dir := goRepo(t)
	store := openStoreAt(t, t.TempDir())
	now := time.Now()
	addTestHistory(t, store, dir, now, []record.TestOutcome{{Check: "node", Failed: true}, {Check: "node"}}, []record.TestSource{{Check: "node", Reason: "nojunit"}})
	res, _ := quickFlakyScan(t, dir, store, now)
	if len(res.FlakyChecks) != 1 || res.FlakyChecks[0].Check != "node" || len(res.Flaky) != 0 {
		t.Fatalf("expected a check-level fallback, got checks %+v and tests %+v", res.FlakyChecks, res.Flaky)
	}
	want := "flaky tests: no JUnit report found for node — configure a JUnit reporter and `tests.junit`"
	if !slices.Contains(res.NotRun, want) {
		t.Errorf("missing %q in %q", want, res.NotRun)
	}
	later, _ := quickFlakyScan(t, dir, store, now.Add(91*24*time.Hour))
	if slices.Contains(later.NotRun, want) || len(later.FlakyChecks) != 0 {
		t.Error("expired source or fallback is still reported")
	}
}

func TestScanFullRecords(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake Go tool uses a shell script")
	}
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{
		"go.mod": "module ex/p\n", "p.go": "package p\n", ".hugin-ci.yml": "disable: [quality]\nlang: en\n",
	})
	bin := t.TempDir()
	const script = `#!/bin/sh
if [ "$1" = vet ]; then exit 0; fi
if [ "$1" != test ]; then exit 2; fi
printf '{"Action":"%s","Package":"ex/p","Test":"TestA"}\n' "$TEST_A_RESULT"
printf '{"Action":"%s","Package":"ex/p"}\n' "$TEST_A_RESULT"
[ "$TEST_A_RESULT" = pass ]
`
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	data := t.TempDir()
	var log bytes.Buffer
	env := hook.Env{Dir: dir, DataDir: data, ConfigDir: t.TempDir(), Stdin: strings.NewReader(""),
		Stdout: &log, Stderr: &log, Notifier: &notify.Recorder{}, Getenv: func(string) string { return "" }, Version: "test"}
	t.Setenv("TEST_A_RESULT", "pass")
	if code := hook.Verify(t.Context(), env); code != 0 {
		t.Fatalf("verify exited %d: %s", code, &log)
	}
	t.Setenv("TEST_A_RESULT", "fail")
	res, _, err := Run(t.Context(), openRepo(t, dir), loadConfig(t, dir), openStoreAt(t, data), data, Options{Profile: "full", LookPath: noTools})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Flaky) != 1 || res.Flaky[0].TestID != "ex/p.TestA" || res.Flaky[0].Fails != 1 || res.Flaky[0].Passes != 1 {
		t.Errorf("flaky after verify and full scan = %+v", res.Flaky)
	}
	if !slices.ContainsFunc(res.Steps, func(s checks.StepResult) bool { return s.Check == "go" && s.Status == checks.Failed }) {
		t.Errorf("missing failed Go step: %+v", res.Steps)
	}
}

func TestScanFlakyNoStore(t *testing.T) {
	i18n.Init("en")
	dir := goRepo(t)
	now := time.Now()
	with, _ := quickFlakyScan(t, dir, openStoreAt(t, t.TempDir()), now)
	without, _ := quickFlakyScan(t, dir, nil, now)
	if len(without.Flaky) != 0 || len(without.FlakyChecks) != 0 || !slices.Equal(without.NotRun, append(with.NotRun, i18n.T("scan.notrun.history"))) {
		t.Fatalf("unexpected no-store result: %+v", without)
	}
}

func TestScoreUnchanged(t *testing.T) {
	dir := goRepo(t)
	store := openStoreAt(t, t.TempDir())
	now := time.Now()
	before, _ := quickFlakyScan(t, dir, store, now)
	addTestHistory(t, store, dir, now, []record.TestOutcome{{Check: "go", TestID: "TestA"}, {Check: "go", TestID: "TestA", Failed: true}}, nil)
	after, _ := quickFlakyScan(t, dir, store, now)
	if len(after.Flaky) != 1 || before.Score == nil || !reflect.DeepEqual(before.Score, after.Score) || !reflect.DeepEqual(before.Parts, after.Parts) {
		t.Errorf("score or parts changed: before %+v, after %+v", before, after)
	}
}
