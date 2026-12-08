package quality

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestParseDeadcode(t *testing.T) {
	root := "/repo"
	in := "cmd/x.go:12:6: unreachable func: Name\n" +
		"/repo/pkg/y.go:3:2: unreachable func: (*T).M\n" +
		"/elsewhere/z.go:1:1: unreachable func: Out\n" +
		"not a diagnostic line\n"
	got, err := ParseDeadcode(strings.NewReader(in), root)
	if err != nil {
		t.Fatal(err)
	}
	want := []Unused{
		{File: "cmd/x.go", Line: 12, Symbol: "Name", Kind: "func"},
		{File: "pkg/y.go", Line: 3, Symbol: "(*T).M", Kind: "func"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestParseVulture(t *testing.T) {
	in := "m.py:12: unused function 'foo' (60% confidence)\n" +
		"./sub/n.py:4: unused import 'os' (90% confidence)\n" +
		"garbage\n"
	got, err := ParseVulture(strings.NewReader(in), "/repo")
	if err != nil {
		t.Fatal(err)
	}
	want := []Unused{
		{File: "m.py", Line: 12, Symbol: "foo", Kind: "function"},
		{File: "sub/n.py", Line: 4, Symbol: "os", Kind: "import"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

const knipFixture = `{"issues":[{"file":"src/legacy.ts","files":[{"name":"src/legacy.ts"}]},` +
	`{"file":"src/math.ts","exports":[{"name":"factorial","line":12,"col":14,"pos":256}],` +
	`"types":[{"name":"Radians","line":20,"col":13,"pos":410}]},` +
	`{"file":"package.json","dependencies":[{"name":"lodash"}],"unlisted":[{"name":"rimraf"}]}]}`

func TestParseKnipJSON(t *testing.T) {
	pkg := "{\n  \"name\": \"x\",\n  \"dependencies\": {\n    \"a\": \"1\",\n    \"lodash\": \"4\"\n  }\n}\n"
	got, err := ParseKnipJSON(strings.NewReader(knipFixture), []byte(pkg))
	if err != nil {
		t.Fatal(err)
	}
	want := []Unused{
		{File: "src/math.ts", Line: 12, Symbol: "factorial", Kind: "exports"},
		{File: "src/math.ts", Line: 20, Symbol: "Radians", Kind: "types"},
		{File: "package.json", Line: 5, Symbol: "lodash", Kind: "dependencies"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestParseKnipJSONInvalid(t *testing.T) {
	if _, err := ParseKnipJSON(strings.NewReader("not json"), nil); err == nil {
		t.Fatal("want error")
	}
}

func TestNewUnusedOnlyChangedLines(t *testing.T) {
	items := []Unused{
		{File: "m.py", Line: 12, Symbol: "foo", Kind: "function"},
		{File: "m.py", Line: 40, Symbol: "bar", Kind: "function"},
	}
	vs := NewUnused(items, map[string][]int{"m.py": {12}})
	if len(vs) != 1 {
		t.Fatalf("violations = %+v", vs)
	}
	v := vs[0]
	if v.Key != "m.py#foo" || v.Rule != "deadcode" || v.File != "m.py" || v.Line != 12 ||
		v.Symbol != "foo" || v.Measured != 1 || v.Threshold != 0 {
		t.Fatalf("violation = %+v", v)
	}
}

func TestFindUnusedNoTools(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{"go.mod": "module x\n", "a.py": "x = 1\n"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	fail := func(string) (string, error) { return "", errors.New("not found") }
	res, err := FindUnused(context.Background(), root, fail, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 0 || len(res.Ran) != 0 {
		t.Fatalf("items=%v ran=%v", res.Items, res.Ran)
	}
	if !reflect.DeepEqual(res.Missing, []string{"deadcode", "vulture"}) {
		t.Fatalf("missing = %v", res.Missing)
	}
}

func TestFindUnusedNothingApplies(t *testing.T) {
	root := t.TempDir()
	fail := func(string) (string, error) { return "", errors.New("not found") }
	res, err := FindUnused(context.Background(), root, fail, nil)
	if err != nil || len(res.Ran) != 0 || len(res.Missing) != 0 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}

func TestFindUnusedKnipMissingAndIgnoredDirs(t *testing.T) {
	root := t.TempDir()
	must := func(p, body string) {
		t.Helper()
		full := filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	must("package.json", "{}")
	must("node_modules/pkg/x.py", "")
	res, err := FindUnused(context.Background(), root,
		func(string) (string, error) { return "", errors.New("nope") }, nil)
	if err != nil || len(res.Ran) != 0 || !reflect.DeepEqual(res.Missing, []string{"knip"}) {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}

func TestFindUnusedRunsFakeTool(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.py"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(t.TempDir(), "vulture")
	body := "#!/bin/sh\necho \"a.py:1: unused variable 'x' (60% confidence)\"\nexit 3\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	look := func(string) (string, error) { return script, nil }
	res, err := FindUnused(context.Background(), root, look, os.Environ())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(res.Ran, []string{"vulture"}) || len(res.Items) != 1 || res.Items[0].Symbol != "x" {
		t.Fatalf("res=%+v", res)
	}
	// vulture exit 1 (invalid input) and 2 are failures naming the tool
	for _, code := range []string{"1", "2"} {
		if err := os.WriteFile(script, []byte("#!/bin/sh\necho \"a.py:1: unused variable 'x' (60% confidence)\"\nexit "+code+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		if _, err := FindUnused(context.Background(), root, look, os.Environ()); err == nil ||
			!strings.Contains(err.Error(), "vulture") {
			t.Fatalf("exit %s: err = %v", code, err)
		}
	}
}

// fakeDeadcode writes a go.mod into a new root and a deadcode script that
// prints stdout and stderr, then exits with code.
func fakeDeadcode(t *testing.T, stdout, stderr, code string) (root string, look func(string) (string, error)) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell script tool")
	}
	root = t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(t.TempDir(), "deadcode")
	body := "#!/bin/sh\nprintf '%s' '" + stdout + "'\nprintf '%s' '" + stderr + "' >&2\nexit " + code + "\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return root, func(string) (string, error) { return script, nil }
}

func TestFindUnusedDeadcodeFindings(t *testing.T) {
	root, look := fakeDeadcode(t, "m.go:3:6: unreachable func: Old\n", "", "0")
	res, err := FindUnused(context.Background(), root, look, os.Environ())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(res.Ran, []string{"deadcode"}) || len(res.Items) != 1 || res.Items[0].Symbol != "Old" {
		t.Fatalf("res = %+v", res)
	}
}

func TestFindUnusedDeadcodeNoMainNotApplicable(t *testing.T) {
	// A Go library: deadcode exits 1 with "no main packages". That is not
	// zero findings (it measured nothing) and not an error (it never can
	// apply): the tool is listed as not applicable.
	root, look := fakeDeadcode(t, "", "deadcode: no main packages\n", "1")
	res, err := FindUnused(context.Background(), root, look, os.Environ())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Ran) != 0 || len(res.Items) != 0 || len(res.Missing) != 0 ||
		!reflect.DeepEqual(res.NotApplicable, []string{"deadcode"}) {
		t.Fatalf("res = %+v", res)
	}
}

func TestFindUnusedDeadcodeExitOneIsError(t *testing.T) {
	// Any other exit 1 is a deadcode error (load or type errors), even with
	// empty stdout: never read as zero findings.
	for _, stderr := range []string{"deadcode: packages contain errors\n", "deadcode: Load: boom\n", ""} {
		root, look := fakeDeadcode(t, "", stderr, "1")
		res, err := FindUnused(context.Background(), root, look, os.Environ())
		if err == nil || !strings.Contains(err.Error(), "deadcode") {
			t.Fatalf("stderr %q: err = %v, res = %+v", stderr, err, res)
		}
		if len(res.NotApplicable) != 0 || len(res.Ran) != 0 {
			t.Fatalf("stderr %q: res = %+v", stderr, res)
		}
	}
}

func TestNewUnusedBodyChange(t *testing.T) {
	items := []Unused{{File: "a.go", Line: 10, EndLine: 20, Symbol: "F"}}
	if vs := NewUnused(items, map[string][]int{"a.go": {15}}); len(vs) != 1 || vs[0].Key != "a.go#F" || vs[0].Line != 10 {
		t.Fatalf("body change: %+v", vs)
	}
	if vs := NewUnused(items, map[string][]int{"a.go": {25}}); len(vs) != 0 {
		t.Fatalf("outside: %+v", vs)
	}
	if vs := NewUnused(items, map[string][]int{"a.go": {9}}); len(vs) != 0 {
		t.Fatalf("before: %+v", vs)
	}
}

func TestNewUnusedDeclarationOnly(t *testing.T) {
	items := []Unused{{File: "a.py", Line: 10, Symbol: "f"}}
	if vs := NewUnused(items, map[string][]int{"a.py": {11}}); len(vs) != 0 {
		t.Fatalf("line 11: %+v", vs)
	}
	if vs := NewUnused(items, map[string][]int{"a.py": {10}}); len(vs) != 1 {
		t.Fatalf("line 10: %+v", vs)
	}
}

func TestGoSpans(t *testing.T) {
	src := "package p\n" + // 1
		"\n" + // 2
		"// A is dead.\n" + // 3
		"func A() {\n" + // 4
		"\tx := 1\n" + // 5
		"\t_ = x\n" + // 6
		"}\n" + // 7
		"\n" + // 8
		"func (t *T) B() int {\n" + // 9
		"\treturn 1\n" + // 10
		"}\n" + // 11
		"\n" + // 12
		"type T struct {\n" + // 13
		"\tn int\n" + // 14
		"}\n" + // 15
		"\n" + // 16
		"var (\n" + // 17
		"\tv1 = 1\n" + // 18
		"\tv2 = []int{\n" + // 19
		"\t\t2,\n" + // 20
		"\t}\n" + // 21
		")\n" + // 22
		"\n" + // 23
		"const C = 3\n" // 24
	read := func(p string) ([]byte, bool) {
		if p == "p.go" {
			return []byte(src), true
		}
		return nil, false
	}
	items := []Unused{
		{File: "p.go", Line: 4, Symbol: "A"},
		{File: "p.go", Line: 9, Symbol: "(*T).B"},
		{File: "p.go", Line: 13, Symbol: "T"},
		{File: "p.go", Line: 18, Symbol: "v1"},
		{File: "p.go", Line: 19, Symbol: "v2"},
		{File: "p.go", Line: 24, Symbol: "C"},
		{File: "p.go", Line: 100, Symbol: "gone"},
		{File: "missing.go", Line: 1, Symbol: "M"},
		{File: "x.py", Line: 4, Symbol: "f"},
	}
	got := GoSpans(items, read)
	for i, want := range []int{7, 11, 15, 18, 21, 24, 0, 0, 0} {
		if got[i].EndLine != want {
			t.Errorf("%s: EndLine = %d, want %d", got[i].Symbol, got[i].EndLine, want)
		}
	}
	if items[0].EndLine != 0 {
		t.Error("input modified")
	}
	// Unparsable file: unchanged.
	bad := GoSpans(items[:1], func(string) ([]byte, bool) { return []byte("package"), true })
	if bad[0].EndLine != 0 {
		t.Errorf("unparsable: %+v", bad)
	}
}
