package quality_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/quality"
)

func TestAcceptedRoundTrip(t *testing.T) {
	root := t.TempDir()
	a := quality.Accepted{Version: 1, Entries: []quality.Entry{
		{Rule: "duplication", Key: "ffff", Value: 60},
		{Rule: "complexity", Key: "b.go#G", Value: 14},
		{Rule: "complexity", Key: "a.go#F", Value: 15},
	}}
	if err := a.Save(root); err != nil {
		t.Fatal(err)
	}
	first, err := os.ReadFile(filepath.Join(root, quality.AcceptedPath))
	if err != nil {
		t.Fatal(err)
	}
	got, err := quality.LoadAccepted(root)
	if err != nil {
		t.Fatal(err)
	}
	want := quality.Accepted{Version: 1, Entries: []quality.Entry{
		{Rule: "complexity", Key: "a.go#F", Value: 15},
		{Rule: "complexity", Key: "b.go#G", Value: 14},
		{Rule: "duplication", Key: "ffff", Value: 60},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("loaded %+v, want %+v", got, want)
	}
	if err := got.Save(root); err != nil {
		t.Fatal(err)
	}
	second, _ := os.ReadFile(filepath.Join(root, quality.AcceptedPath))
	if string(first) != string(second) {
		t.Fatalf("unstable bytes:\n%s\n---\n%s", first, second)
	}
	if !strings.HasSuffix(string(first), "}\n") || !strings.Contains(string(first), "\n  \"entries\"") {
		t.Errorf("want 2-space indent and trailing newline, got:\n%s", first)
	}
	if a.Entries[0].Rule != "duplication" {
		t.Error("Save must not reorder the caller's slice")
	}
}

func TestAcceptedMissingIsEmpty(t *testing.T) {
	a, err := quality.LoadAccepted(t.TempDir())
	if err != nil || len(a.Entries) != 0 {
		t.Fatalf("got %+v, %v", a, err)
	}
}

func TestAcceptedMalformed(t *testing.T) {
	for name, content := range map[string]string{
		"syntax":  "{not json",
		"version": `{"version": 2, "entries": []}`,
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			p := filepath.Join(root, filepath.FromSlash(quality.AcceptedPath))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := quality.LoadAccepted(root)
			if err == nil || !strings.Contains(err.Error(), "accepted.json") {
				t.Fatalf("err = %v, want one naming accepted.json", err)
			}
		})
	}
}

func TestWaivesWorsened(t *testing.T) {
	a := quality.Accepted{Version: 1, Entries: []quality.Entry{
		{Rule: "complexity", Key: "a.go#F", Value: 15},
		{Rule: "coverage", Key: "k", Value: 70},
	}}
	cx := func(m float64) quality.Violation {
		return quality.Violation{Rule: "complexity", Key: "a.go#F", Measured: m}
	}
	cov := func(m float64) quality.Violation {
		return quality.Violation{Rule: "coverage", Key: "k", Measured: m}
	}
	if !a.Waives(cx(15)) || !a.Waives(cx(14)) {
		t.Error("complexity at or under the accepted value must be waived")
	}
	if a.Waives(cx(16)) {
		t.Error("worse complexity must not be waived")
	}
	if !a.Waives(cov(72)) || !a.Waives(cov(70)) {
		t.Error("coverage at or above the accepted value must be waived")
	}
	if a.Waives(cov(69)) {
		t.Error("worse coverage must not be waived")
	}
	if a.Waives(quality.Violation{Rule: "complexity", Key: "a.go#G", Measured: 1}) {
		t.Error("another key must not be waived")
	}
	if a.Waives(quality.Violation{Rule: "deadcode", Key: "a.go#F", Measured: 1}) {
		t.Error("another rule must not be waived")
	}
}

func TestWaivesTestTimeTolerance(t *testing.T) {
	const k = "abc:tests"
	a := quality.Accepted{Version: 1, Entries: []quality.Entry{
		{Rule: "budget", Key: k, Value: 100},
	}}
	tests := func(m float64) quality.Violation {
		return quality.Violation{Rule: "budget", Symbol: "tests", Key: k, Measured: m}
	}
	if !a.Waives(tests(100)) || !a.Waives(tests(110)) {
		t.Error("test time up to 10% over the accepted value must be waived")
	}
	if a.Waives(tests(110.5)) {
		t.Error("test time more than 10% over the accepted value must not be waived")
	}
	size := quality.Violation{Rule: "budget", Symbol: "size", Key: k, Measured: 101}
	if a.Waives(size) {
		t.Error("the 10% tolerance must not apply to a budget other than tests")
	}
	ab := quality.Accepted{Version: 1, Entries: []quality.Entry{
		{Rule: "complexity", Key: "a.go#F", Value: 12},
	}}
	if ab.Waives(quality.Violation{Rule: "complexity", Key: "a.go#F", Measured: 13}) {
		t.Error("complexity 13 over an accepted 12 must not be waived")
	}
}

func TestWithPrunes(t *testing.T) {
	a := quality.Accepted{Version: 1, Entries: []quality.Entry{
		{Rule: "complexity", Key: "a.go#Gone", Value: 20},
		{Rule: "complexity", Key: "a.go#F", Value: 20},
	}}
	got := a.With([]quality.Violation{{Rule: "complexity", Key: "a.go#F", Measured: 15}}, nil)
	want := []quality.Entry{{Rule: "complexity", Key: "a.go#F", Value: 15}}
	if got.Version != 1 || !reflect.DeepEqual(got.Entries, want) {
		t.Fatalf("got %+v, want entries %+v", got, want)
	}
}

func TestWithKeepsWorstOfSameKey(t *testing.T) {
	got := quality.Accepted{}.With([]quality.Violation{
		{Rule: "duplication", Key: "f", Measured: 60},
		{Rule: "duplication", Key: "f", Measured: 80},
		{Rule: "coverage", Key: "c", Measured: 70},
		{Rule: "coverage", Key: "c", Measured: 50},
	}, nil)
	want := []quality.Entry{
		{Rule: "coverage", Key: "c", Value: 50},
		{Rule: "duplication", Key: "f", Value: 80},
	}
	if !reflect.DeepEqual(got.Entries, want) {
		t.Fatalf("got %+v, want %+v", got.Entries, want)
	}
}

func TestWithKeepsUnmeasured(t *testing.T) {
	a := quality.Accepted{Version: 1, Entries: []quality.Entry{
		{Rule: "deadcode", Key: "x.go#Old", Value: 1},       // whole rule not measured: kept
		{Rule: "complexity", Key: "b.go#Broken", Value: 30}, // its file not measured: kept
		{Rule: "complexity", Key: "a.go#Gone", Value: 20},   // measured, gone: pruned
		{Rule: "complexity", Key: "b.go#F", Value: 20},      // re-recorded with the current value
		{Rule: "duplication", Key: "fp", Value: 60},         // measured, gone: pruned
	}}
	unmeasured := []quality.Scope{{Rule: "deadcode"}, {Rule: "complexity", File: "b.go"}}
	got := a.With([]quality.Violation{{Rule: "complexity", Key: "b.go#F", Measured: 15}}, unmeasured)
	want := []quality.Entry{
		{Rule: "complexity", Key: "b.go#Broken", Value: 30},
		{Rule: "complexity", Key: "b.go#F", Value: 15},
		{Rule: "deadcode", Key: "x.go#Old", Value: 1},
	}
	if !reflect.DeepEqual(got.Entries, want) {
		t.Fatalf("got %+v, want %+v", got.Entries, want)
	}
	if !(quality.Scope{Rule: "complexity", File: "b.go"}).Covers(quality.Entry{Rule: "complexity", Key: "b.go#G"}) ||
		(quality.Scope{Rule: "complexity", File: "b.go"}).Covers(quality.Entry{Rule: "complexity", Key: "b.gox#G"}) ||
		(quality.Scope{Rule: "deadcode"}).Covers(quality.Entry{Rule: "complexity", Key: "b.go#G"}) {
		t.Error("Scope.Covers: wrong rule or file match")
	}
}
