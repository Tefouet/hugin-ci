package flaky

import (
	"slices"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/internal/checks"
	"github.com/Tefouet/hugin-ci/internal/config"
	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/record"
	"github.com/Tefouet/hugin-ci/internal/tests"
	"github.com/Tefouet/hugin-ci/internal/testutil"
)

func mustKey(t *testing.T, root string, cfg config.Config) string {
	t.Helper()
	key, err := Key(t.Context(), gitx.Repo{Root: root}, cfg)
	if err != nil || key == "" {
		t.Fatalf("key = %q, err = %v", key, err)
	}
	return key
}

func TestKeyStable(t *testing.T) {
	root := testutil.NewRepo(t)
	testutil.Commit(t, root, map[string]string{"a.go": "package a"})
	var cfg config.Config
	key := mustKey(t, root, cfg)
	if mustKey(t, root, cfg) != key {
		t.Fatal("key changed between identical runs")
	}
	testutil.Write(t, root, map[string]string{"a.go": "package b"})
	edited := mustKey(t, root, cfg)
	if edited == key {
		t.Fatal("tracked edit did not change key")
	}
	cfg.Quality.Complexity++
	if mustKey(t, root, cfg) == edited {
		t.Fatal("complexity setting did not change key")
	}
}

func TestKeyIgnoresReports(t *testing.T) {
	root := testutil.NewRepo(t)
	testutil.Commit(t, root, map[string]string{"test-results/a.xml": "before"})
	var cfg config.Config
	key := mustKey(t, root, cfg)
	testutil.Write(t, root, map[string]string{
		"junit.xml": "new", "web/junit-x.xml": "new",
		"coverage/lcov.info": "new", "test-results/a.xml": "after",
	})
	if mustKey(t, root, cfg) != key {
		t.Fatal("default JUnit or coverage report changed key")
	}
	cfg.Tests.JUnit = []string{"reports/**/*.xml"}
	key = mustKey(t, root, cfg)
	testutil.Write(t, root, map[string]string{"reports/nested/suite.xml": "new"})
	if mustKey(t, root, cfg) != key {
		t.Fatal("configured JUnit report changed key")
	}
	testutil.Write(t, root, map[string]string{"junit.xml": "different"})
	if mustKey(t, root, cfg) == key {
		t.Fatal("default JUnit glob was still excluded with custom globs")
	}
}

func TestKeyIgnoresGeneratedReports(t *testing.T) {
	for _, path := range []string{"cover.out", "coverage.out", "reports/junit.xml"} {
		t.Run(path, func(t *testing.T) {
			root := testutil.NewRepo(t)
			testutil.Commit(t, root, map[string]string{path: "before"})
			var cfg config.Config
			cfg.Tests.JUnit = []string{`reports\junit.xml`}
			key := mustKey(t, root, cfg)
			testutil.Write(t, root, map[string]string{path: "after"})
			if mustKey(t, root, cfg) != key {
				t.Fatalf("changing %s changed the test key", path)
			}
		})
	}
}

func newStore(t *testing.T) *record.Store {
	t.Helper()
	st, err := record.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func TestRecordAndHints(t *testing.T) {
	i18n.Init("en")
	st, now := newStore(t), time.Now()
	var run Collector
	run.collect(checks.TestReport{Check: "go", OK: true, Results: []tests.Result{{ID: "p.TestA"}}})
	run.SetOutcome("go", checks.Passed)
	if err := Record(st, "project", "key", &run, now); err != nil {
		t.Fatal(err)
	}
	var next Collector
	next.collect(checks.TestReport{Check: "go", OK: true, Results: []tests.Result{
		{ID: "p.TestB"}, {ID: "p.TestA", Failed: true},
	}})
	next.SetOutcome("go", checks.Failed)
	if got := next.Failing("go"); !slices.Equal(got, []string{"p.TestA"}) {
		t.Fatalf("failing tests = %v", got)
	}
	if err := Record(st, "project", "key", &next, now); err != nil {
		t.Fatal(err)
	}
	want := []string{"  test p.TestA looks flaky: failed 1 time and passed 1 time on identical code (last 90 days)"}
	if got := Hints(st, "project", &next, now); !slices.Equal(got, want) {
		t.Fatalf("hints = %q, want %q", got, want)
	}
	if got := Hints(st, "project", &next, now.Add(90*24*time.Hour+time.Second)); len(got) != 0 {
		t.Fatalf("hints for expired history = %q", got)
	}
}

func TestHintsOnlyFailedChecks(t *testing.T) {
	i18n.Init("en")
	st, now := newStore(t), time.Now()
	outcomes := []record.TestOutcome{{Check: "go", TestID: "TestA"}, {Check: "go", TestID: "TestA", Failed: true}}
	if err := st.AddTests("project", "key", outcomes, nil, now); err != nil {
		t.Fatal(err)
	}
	var c Collector
	c.collect(checks.TestReport{Check: "go", OK: true, Results: []tests.Result{{ID: "TestA", Failed: true}}})
	c.SetOutcome("go", checks.Passed)
	if got := Hints(st, "project", &c, now); len(got) != 0 {
		t.Fatalf("hints for passed check = %q", got)
	}
}

func TestRecordFallback(t *testing.T) {
	st := newStore(t)
	now := time.Unix(10000000, 0)
	for i, status := range []checks.Status{checks.Failed, checks.Passed, checks.NotRun} {
		var c Collector
		c.collect(checks.TestReport{Check: "node", Reason: checks.ReasonNoJUnit})
		c.collect(checks.TestReport{Check: "go", OK: true}) // fully cached
		c.collect(checks.TestReport{Check: "rust", Reason: checks.ReasonCargo})
		c.SetOutcome("node", status)
		c.SetOutcome("go", status)
		c.SetOutcome("quality", status) // no report
		if i == 0 {
			c.SetOutcome("rust", checks.Failed) // later runs have no outcome
		}
		if err := Record(st, "project", "key", &c, now.Add(time.Duration(i)*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	got, err := st.FlakyChecks("project", now)
	if err != nil || len(got) != 1 || got[0].Check != "node" || got[0].Fails != 1 || got[0].Passes != 1 || !got[0].LastAt.Equal(now.Add(time.Hour)) {
		t.Fatalf("fallback checks = %+v, err = %v", got, err)
	}
	sources, err := st.MissingTestSources("project", now.Add(2*time.Hour))
	if err != nil || len(sources) != 2 || sources[0].Check != "node" || sources[0].Reason != checks.ReasonNoJUnit || sources[1].Check != "rust" {
		t.Fatalf("missing sources after NotRun = %+v, err = %v", sources, err)
	}
}

func TestRecordNilStore(t *testing.T) {
	var c Collector
	now := time.Now()
	c.collect(checks.TestReport{Check: "node", Reason: checks.ReasonNoJUnit})
	c.SetOutcome("node", checks.Failed)
	if err := Record(nil, "project", "key", &c, now); err != nil {
		t.Fatal(err)
	}
	if got := Hints(nil, "project", &c, now); got != nil {
		t.Fatalf("hints without store = %v", got)
	}
	st := newStore(t)
	if err := Record(st, "project", "", &c, now); err != nil {
		t.Fatal(err)
	}
	if sources, err := st.MissingTestSources("project", time.Time{}); err != nil || len(sources) != 0 {
		t.Fatalf("sources written without a key = %+v, err = %v", sources, err)
	}
}
