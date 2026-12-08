package tests

import (
	"bytes"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"
)

func TestCargoCollector(t *testing.T) {
	input := strings.Join([]string{
		"     Running unittests src/lib.rs (target/debug/deps/mycrate-0a1b2c)",
		"running 4 tests",
		"test tests::adds ... ok",
		"test tests::breaks ... FAILED",
		"test tests::slow ... ignored",
		"test tests::network ... ignored, needs a server",
		"     Running tests/it.rs (target\\debug\\deps\\it-9f8e.exe)",
		"running 1 test",
		"test smoke ... ok",
		"   Doc-tests mycrate",
		"running 1 test",
		"test src/lib.rs - add (line 3) ... ok",
		"test unfinished ... ok",
	}, "\r\n")
	var out bytes.Buffer
	c := NewCargoCollector(&out)
	for i := 0; i < len(input); i += 7 {
		part := input[i:min(i+7, len(input))]
		if n, err := io.WriteString(c, part); n != len(part) || err != nil {
			t.Fatalf("Write = %d, %v", n, err)
		}
		if out.String() != input[:i+len(part)] {
			t.Fatalf("forwarded output differs after byte %d", i+len(part))
		}
	}
	want := []Result{
		{ID: "mycrate::tests::adds"},
		{ID: "mycrate::tests::breaks", Failed: true},
		{ID: "it::smoke"},
		{ID: "mycrate::src/lib.rs - add (line 3)"},
	}
	if got, ok := c.Results(); !ok || !slices.Equal(got, want) {
		t.Fatalf("Results = %v, %v; want %v, true", got, ok, want)
	}
}

func TestCargoCollectorNoBinary(t *testing.T) {
	c := NewCargoCollector(io.Discard)
	fmt.Fprint(c, "running 1 test\ntest a ... ok\n")
	if got, ok := c.Results(); !ok || !slices.Equal(got, []Result{{ID: "a"}}) {
		t.Fatalf("Results = %v, %v", got, ok)
	}
}

func TestCargoCollectorDropsAmbiguousIDs(t *testing.T) {
	c := NewCargoCollector(io.Discard)
	fmt.Fprintln(c, `     Running tests/integration.rs (target/debug/deps/integration-abcd)
running 2 tests
test smoke ... ok
test first ... FAILED
     Running tests/integration.rs (target/debug/deps/integration-1234)
running 2 tests
test smoke ... FAILED
test second ... ok`)
	want := []Result{{ID: "integration::first", Failed: true}, {ID: "integration::second"}}
	if got, ok := c.Results(); !ok || !slices.Equal(got, want) {
		t.Fatalf("Results = %v, %v; want %v, true", got, ok, want)
	}
}

func TestCargoCollectorCompileError(t *testing.T) {
	c := NewCargoCollector(io.Discard)
	fmt.Fprintln(c, "error[E0425]: cannot find value in this scope")
	if got, ok := c.Results(); ok || len(got) != 0 {
		t.Fatalf("Results = %v, %v", got, ok)
	}
}

func TestCargoCollectorEmptyRun(t *testing.T) {
	c := NewCargoCollector(io.Discard)
	fmt.Fprintln(c, "running 0 tests")
	if got, ok := c.Results(); !ok || len(got) != 0 {
		t.Fatalf("Results = %v, %v", got, ok)
	}
}

func TestCargoCollectorConcurrentWrites(t *testing.T) {
	var out bytes.Buffer
	c := NewCargoCollector(&out)
	fmt.Fprintln(c, "running 16 tests")
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Go(func() { fmt.Fprintf(c, "test case%d ... ok\n", i) })
	}
	wg.Wait()
	got, ok := c.Results()
	if !ok || len(got) != 16 {
		t.Fatalf("Results = %v, %v", got, ok)
	}
	var wantOutput strings.Builder
	fmt.Fprintln(&wantOutput, "running 16 tests")
	for _, r := range got {
		fmt.Fprintf(&wantOutput, "test %s ... ok\n", r.ID)
	}
	if out.String() != wantOutput.String() {
		t.Fatalf("output order differs from results: %q, %v", out.String(), got)
	}
}
