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

func renderGoStream(t *testing.T, chunks ...string) (string, []Result, bool) {
	t.Helper()
	var out bytes.Buffer
	r := NewGoRenderer(&out)
	for _, chunk := range chunks {
		if n, err := io.WriteString(r, chunk); err != nil || n != len(chunk) {
			t.Fatalf("Write = %d, %v for %d bytes", n, err, len(chunk))
		}
	}
	r.Close()
	results, ok := r.Results()
	return out.String(), results, ok
}

func TestGoRendererResults(t *testing.T) {
	_, got, ok := renderGoStream(t, `{"Action":"pass","Package":"ex/p","Test":"TestA"}
{"Action":"fail","Package":"ex/p","Test":"TestB/case_1"}
{"Action":"fail","Package":"ex/p","Test":"TestB"}
{"Action":"skip","Package":"ex/p","Test":"TestC"}
{"Action":"fail","Package":"ex/p"}`)
	want := []Result{{"ex/p.TestA", false}, {"ex/p.TestB/case_1", true}, {"ex/p.TestB", true}}
	if !ok || !slices.Equal(got, want) {
		t.Fatalf("Results = %v, %v; want %v, true", got, ok, want)
	}
}

func TestGoRendererShowsFailureOutputOnly(t *testing.T) {
	got, _, _ := renderGoStream(t, `{"Action":"output","Package":"ex/p","Test":"TestA","Output":"keepme-pass\n"}
{"Action":"output","Package":"ex/q","Test":"TestA","Output":"showme-fail\n"}
{"Action":"pass","Package":"ex/p","Test":"TestA"}
{"Action":"output","Package":"ex/q","Test":"TestA","Output":"--- FAIL: TestA\n"}
{"Action":"fail","Package":"ex/q","Test":"TestA"}
{"Action":"output","Package":"ex/p","Output":"PASS\n"}
{"Action":"output","Package":"ex/p","Output":"ok  \tex/p\n"}
{"Action":"output","Package":"ex/q","Output":"FAIL\tex/q\n"}`)
	want := "showme-fail\n--- FAIL: TestA\nok  \tex/p\nFAIL\tex/q\n"
	if got != want {
		t.Errorf("rendered %q, want %q", got, want)
	}
}

func TestGoRendererCachedPackageNotRecorded(t *testing.T) {
	cached := `{"Action":"pass","Package":"ex/q","Test":"TestQ"}
{"Action":"output","Package":"ex/q","Output":"ok  \tex/q\t(cached)\n"}
{"Action":"pass","Package":"ex/q"}
`
	got, results, ok := renderGoStream(t, cached)
	if got != "ok  \tex/q\t(cached)\n" || !ok || len(results) != 0 {
		t.Fatalf("cached run = %q, %v, %v", got, results, ok)
	}
	_, results, ok = renderGoStream(t, `{"Action":"pass","Package":"ex/q.sub","Test":"TestQ"}`+"\n", cached)
	if !ok || !slices.Equal(results, []Result{{ID: "ex/q.sub.TestQ"}}) {
		t.Fatalf("mixed run = %v, %v", results, ok)
	}
}

func TestGoRendererPassesThroughNonJSON(t *testing.T) {
	got, _, ok := renderGoStream(t, "$ go test -json ./...\r\n", `{"Action":"output","Package":"ex/p","Output":"?   \tex/p\t[no test files]\n"}`+"\n", "go: downloading x\n")
	want := "$ go test -json ./...\r\n?   \tex/p\t[no test files]\ngo: downloading x\n"
	if !ok || got != want {
		t.Errorf("rendered %q, %v; want %q, true", got, ok, want)
	}
}

func TestGoRendererBuildFailure(t *testing.T) {
	got, results, ok := renderGoStream(t, `{"Action":"build-output","ImportPath":"ex/p","Output":"# ex/p\n"}
{"Action":"build-output","ImportPath":"ex/p","Output":"broken.go:8: undefined: x\n"}
{"Action":"build-fail","ImportPath":"ex/p"}
{"Action":"output","Package":"ex/p","Output":"FAIL\tex/p [build failed]\n"}
{"Action":"fail","Package":"ex/p"}`)
	if got != "# ex/p\nbroken.go:8: undefined: x\nFAIL\tex/p [build failed]\n" || len(results) != 0 || !ok {
		t.Fatalf("build failure = %q, %v, %v", got, results, ok)
	}
}

func TestGoRendererMetadata(t *testing.T) {
	got, results, ok := renderGoStream(t, `{"Action":"attr","Package":"p","Test":"T","Key":"kind","Value":"unit"}
{"Action":"artifacts","Package":"p","Test":"T","Path":"out"}`)
	if got != "" || len(results) != 0 || !ok {
		t.Fatalf("metadata = %q, %v, %v", got, results, ok)
	}
}

func TestGoRendererPackageTimeout(t *testing.T) {
	out, results, _ := renderGoStream(t, `{"Action":"run","Package":"p","Test":"TestSlow"}
{"Action":"output","Package":"q","Test":"TestOther","Output":"another package\n"}
{"Action":"output","Package":"p","Test":"TestOther","Output":"still running\n"}
{"Action":"output","Package":"p","Test":"TestSlow","Output":"panic: test timed out after 1s\n"}
{"Action":"fail","Package":"p"}
{"Action":"fail","Package":"p"}
{"Action":"pass","Package":"q","Test":"TestOther"}`)
	if out != "panic: test timed out after 1s\nstill running\n" || !slices.Equal(results, []Result{{ID: "q.TestOther"}}) {
		t.Fatalf("package timeout = %q, %v", out, results)
	}
}

func TestGoRendererCacheSummary(t *testing.T) {
	for _, tc := range []struct {
		line   string
		cached bool
	}{
		{"using fixture (cached)", false},
		{"ok  \tex/p\t(cached)\tcoverage: 80.0% of statements", true},
		{"ok ex/p (cached) fixture", false},
	} {
		t.Run(tc.line, func(t *testing.T) {
			_, got, _ := renderGoStream(t, `{"Action":"pass","Package":"ex/p","Test":"TestA"}`+"\n",
				fmt.Sprintf(`{"Action":"output","Package":"ex/p","Output":%q}`, tc.line+"\n"))
			var want []Result
			if !tc.cached {
				want = []Result{{ID: "ex/p.TestA"}}
			}
			if !slices.Equal(got, want) {
				t.Fatalf("results = %v, want %v", got, want)
			}
		})
	}
}

func TestGoRendererNoJSON(t *testing.T) {
	input := "go: error\n{\"message\":\"stderr\"}\npartial diagnostic"
	got, results, ok := renderGoStream(t, input)
	if got != input || len(results) != 0 || ok {
		t.Fatalf("plain input = %q, %v, %v", got, results, ok)
	}
}

func TestGoRendererSplitWrites(t *testing.T) {
	input := "stderr\n" + `{"Action":"output","Package":"p","Test":"T","Output":"échec\n"}
{"Action":"fail","Package":"p","Test":"T"}`
	var chunks []string
	for i := 0; i < len(input); i++ {
		chunks = append(chunks, input[i:i+1])
	}
	out, results, ok := renderGoStream(t, chunks...)
	if out != "stderr\néchec\n" || !slices.Equal(results, []Result{{"p.T", true}}) || !ok {
		t.Fatalf("split writes = %q, %v, %v", out, results, ok)
	}
}

func TestGoRendererKeepsLastMiB(t *testing.T) {
	const limit = 1 << 20
	output := func(s string) string {
		return fmt.Sprintf("{\"Action\":\"output\",\"Package\":\"p\",\"Test\":\"T\",\"Output\":%q}\n", s)
	}
	got, _, _ := renderGoStream(t, output(strings.Repeat("x", limit+8)), output("tail"), `{"Action":"fail","Package":"p","Test":"T"}`)
	if got != strings.Repeat("x", limit-4)+"tail" {
		t.Fatalf("incorrect failure output tail (%d bytes)", len(got))
	}
}

func TestGoRendererConcurrentWrites(t *testing.T) {
	var out bytes.Buffer
	r := NewGoRenderer(&out)
	var wg sync.WaitGroup
	for i := range 32 {
		wg.Go(func() {
			line := fmt.Sprintf("stderr %d\n", i)
			if _, err := io.WriteString(r, line); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	r.Close()
	lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	for i := range 32 {
		if !slices.Contains(lines, fmt.Sprintf("stderr %d", i)) {
			t.Fatalf("missing line %d in %q", i, out.String())
		}
	}
}
