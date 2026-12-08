package record

import (
	"maps"
	"slices"
	"testing"
	"time"
)

// outcomes builds a history with the given number of passes and failures.
func outcomes(check, id string, passes, fails int) []TestOutcome {
	var out []TestOutcome
	for range passes {
		out = append(out, TestOutcome{Check: check, TestID: id})
	}
	for range fails {
		out = append(out, TestOutcome{Check: check, TestID: id, Failed: true})
	}
	return out
}

func addTests(t *testing.T, s *Store, project, key string, at time.Time, results []TestOutcome, sources ...TestSource) {
	t.Helper()
	if err := s.AddTests(project, key, results, sources, at); err != nil {
		t.Fatal(err)
	}
}

func TestAddTestsCounts(t *testing.T) {
	s := openStore(t)
	first := time.Unix(1700000000, 0)
	last := first.Add(time.Hour)
	addTests(t, s, "p", "k", first, outcomes("go", "TestA", 1, 0))
	addTests(t, s, "p", "k", last, outcomes("go", "TestA", 0, 1))
	addTests(t, s, "p", "other", last, outcomes("go", "TestA", 5, 0))
	addTests(t, s, "p", "k", last, outcomes("rust", "TestA", 2, 2))
	addTests(t, s, "p", "k", last, outcomes("go", "TestB", 3, 1))

	got, err := s.FlakyCounts("p", "go", []string{"TestA", "absent"}, last)
	want := map[string]TestCounts{"TestA": {Passes: 1, Fails: 1, LastAt: last}}
	if err != nil || !maps.Equal(got, want) {
		t.Fatalf("counts = %v, %v; want %v", got, err, want)
	}
	got, err = s.FlakyCounts("p", "go", []string{"TestA"}, last.Add(time.Second))
	if err != nil || len(got) != 0 {
		t.Fatalf("counts after last observation = %v, %v", got, err)
	}
	var firstAt float64
	err = s.db.QueryRow(`SELECT first_at FROM test_stats WHERE project='p' AND check_id='go' AND key='k' AND test_id='TestA'`).Scan(&firstAt)
	if err != nil || firstAt != float64(first.Unix()) {
		t.Fatalf("first_at = %v, %v; want %v", firstAt, err, first)
	}
}

func TestFlakyNeedsSameKey(t *testing.T) {
	s := openStore(t)
	now := time.Now()
	addTests(t, s, "p", "k1", now, outcomes("go", "TestA", 0, 1))
	addTests(t, s, "p", "k2", now, outcomes("go", "TestA", 1, 0))
	counts, err := s.FlakyCounts("p", "go", []string{"TestA"}, time.Time{})
	if err != nil || len(counts) != 0 {
		t.Fatalf("counts = %v, %v", counts, err)
	}
	tests, err := s.FlakyTests("p", time.Time{})
	if err != nil || len(tests) != 0 {
		t.Fatalf("tests = %v, %v", tests, err)
	}
}

func TestFlakyTestsSorted(t *testing.T) {
	s := openStore(t)
	first := time.Unix(1700000000, 0)
	last := first.Add(time.Hour)
	addTests(t, s, "p", "k1", first, outcomes("go", "TestA", 1, 3))
	addTests(t, s, "p", "k1", first, outcomes("go", "TestB", 5, 1))
	addTests(t, s, "p", "k1", first, outcomes("go", "TestC", 2, 2))
	addTests(t, s, "p", "k2", last, outcomes("go", "TestC", 2, 2))
	addTests(t, s, "p", "k3", last, outcomes("go", "TestA", 0, 5))
	addTests(t, s, "p", "k1", first, outcomes("rust", "TestA", 1, 1))
	addTests(t, s, "p", "k1", first, outcomes("go", "TestD", 1, 1))

	got, err := s.FlakyTests("p", first)
	want := []FlakyTest{
		{"go", "TestC", 4, 4, last},
		{"go", "TestA", 1, 3, first},
		{"go", "TestB", 5, 1, first},
		{"go", "TestD", 1, 1, first},
		{"rust", "TestA", 1, 1, first},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("tests = %v, %v; want %v", got, err, want)
	}
	got, err = s.FlakyTests("p", last)
	if err != nil || !slices.Equal(got, []FlakyTest{{"go", "TestC", 2, 2, last}}) {
		t.Fatalf("recent tests = %v, %v", got, err)
	}
	counts, err := s.FlakyCounts("p", "go", []string{"TestC", "TestA", "TestC"}, first)
	wantCounts := map[string]TestCounts{"TestC": {4, 4, last}, "TestA": {1, 3, first}}
	if err != nil || !maps.Equal(counts, wantCounts) {
		t.Fatalf("counts = %v, %v; want %v", counts, err, wantCounts)
	}
}

func TestFlakyChecksFallback(t *testing.T) {
	s := openStore(t)
	first := time.Unix(1700000000, 0)
	last := first.Add(time.Hour)
	addTests(t, s, "p", "k1", first, outcomes("go", "", 0, 1))
	addTests(t, s, "p", "k1", last, outcomes("go", "", 1, 0))
	addTests(t, s, "p", "k2", first, outcomes("go", "", 1, 1))
	addTests(t, s, "p", "k3", first, outcomes("node", "", 1, 2))
	addTests(t, s, "p", "k4", first, outcomes("go", "", 0, 3))
	got, err := s.FlakyChecks("p", first)
	want := []FlakyCheck{{"node", "k3", 1, 2, first}, {"go", "k1", 1, 1, last}, {"go", "k2", 1, 1, first}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("checks = %v, %v; want %v", got, err, want)
	}
	got, err = s.FlakyChecks("p", last)
	if err != nil || !slices.Equal(got, want[1:2]) {
		t.Fatalf("recent checks = %v, %v", got, err)
	}
	tests, err := s.FlakyTests("p", first)
	if err != nil || len(tests) != 0 {
		t.Fatalf("fallback returned as named tests: %v, %v", tests, err)
	}
}

func TestTestsPruned(t *testing.T) {
	s := openStore(t)
	now := time.Unix(1700000000, 0)
	cutoff := now.Add(-90 * 24 * time.Hour)
	addTests(t, s, "p", "old", cutoff.Add(-24*time.Hour), outcomes("go", "old", 1, 1), TestSource{Check: "node"})
	addTests(t, s, "p", "boundary", cutoff, outcomes("go", "boundary", 1, 1), TestSource{Check: "rust", Reason: "cargo"})
	addTests(t, s, "q", "new", now, outcomes("go", "new", 1, 0))
	tests, err := s.FlakyTests("p", time.Time{})
	if err != nil || !slices.Equal(tests, []FlakyTest{{"go", "boundary", 1, 1, cutoff}}) {
		t.Fatalf("retained tests = %v, %v", tests, err)
	}
	sources, err := s.MissingTestSources("p", time.Time{})
	if err != nil || !slices.Equal(sources, []TestSource{{"rust", false, "cargo", cutoff}}) {
		t.Fatalf("retained sources = %v, %v", sources, err)
	}
}

func TestMissingTestSources(t *testing.T) {
	s := openStore(t)
	now := time.Unix(1700000000, 0)
	addTests(t, s, "p", "k", now, nil, TestSource{Check: "rust", Reason: "cargo"}, TestSource{Check: "node", Reason: "nojunit"}, TestSource{Check: "go", OK: true})
	got, err := s.MissingTestSources("p", now)
	want := []TestSource{{"node", false, "nojunit", now}, {"rust", false, "cargo", now}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("missing sources = %v, %v; want %v", got, err, want)
	}
	addTests(t, s, "p", "other", now.Add(time.Hour), nil, TestSource{Check: "node", OK: true})
	got, err = s.MissingTestSources("p", now)
	if err != nil || !slices.Equal(got, want[1:]) {
		t.Fatalf("missing sources after recovery = %v, %v", got, err)
	}
	got, err = s.MissingTestSources("p", now.Add(time.Second))
	if err != nil || len(got) != 0 {
		t.Fatalf("recent missing sources = %v, %v", got, err)
	}
}

func TestFlakyOtherProject(t *testing.T) {
	s := openStore(t)
	now := time.Unix(1700000000, 0)
	addTests(t, s, "q", "k", now, outcomes("go", "TestA", 1, 1))
	addTests(t, s, "q", "k", now, outcomes("node", "", 1, 1), TestSource{Check: "node", Reason: "nojunit"})
	counts, err := s.FlakyCounts("p", "go", []string{"TestA"}, now)
	if err != nil || len(counts) != 0 {
		t.Fatalf("counts = %v, %v", counts, err)
	}
	tests, err := s.FlakyTests("p", now)
	if err != nil || len(tests) != 0 {
		t.Fatalf("tests = %v, %v", tests, err)
	}
	checks, err := s.FlakyChecks("p", now)
	if err != nil || len(checks) != 0 {
		t.Fatalf("checks = %v, %v", checks, err)
	}
	sources, err := s.MissingTestSources("p", now)
	if err != nil || len(sources) != 0 {
		t.Fatalf("sources = %v, %v", sources, err)
	}
}

func TestAddTestsRollsBack(t *testing.T) {
	s := openStore(t)
	now := time.Unix(1700000000, 0)
	addTests(t, s, "p", "k", now, outcomes("go", "TestA", 1, 0))
	if _, err := s.db.Exec(`CREATE TRIGGER reject_source BEFORE INSERT ON test_sources
		BEGIN SELECT RAISE(ABORT, 'rejected'); END`); err != nil {
		t.Fatal(err)
	}
	if err := s.AddTests("p", "k", outcomes("go", "TestA", 0, 1), []TestSource{{Check: "go", OK: true}}, now); err == nil {
		t.Fatal("expected source write to fail")
	}
	got, err := s.FlakyTests("p", now)
	if err != nil || len(got) != 0 {
		t.Fatalf("failed transaction left a flaky test: %v, %v", got, err)
	}
}

func TestFlakyCountsEmpty(t *testing.T) {
	got, err := (&Store{}).FlakyCounts("p", "go", nil, time.Time{})
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("empty lookup = %v, %v", got, err)
	}
}

func TestFlakyCountsLargeList(t *testing.T) {
	s := openStore(t)
	now := time.Unix(1700000000, 0)
	addTests(t, s, "p", "k", now, outcomes("go", "TestA", 2, 1))
	ids := slices.Repeat([]string{"absent"}, 33000)
	ids[0], ids[len(ids)-1] = "TestA", "TestA"
	got, err := s.FlakyCounts("p", "go", ids, now)
	if err != nil || !maps.Equal(got, map[string]TestCounts{"TestA": {2, 1, now}}) {
		t.Fatalf("large lookup = %v, %v", got, err)
	}
}
