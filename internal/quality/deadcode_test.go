package quality

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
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
	items, ran, missing, err := FindUnused(context.Background(), root, fail, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 0 || len(ran) != 0 {
		t.Fatalf("items=%v ran=%v", items, ran)
	}
	if !reflect.DeepEqual(missing, []string{"deadcode", "vulture"}) {
		t.Fatalf("missing = %v", missing)
	}
}

func TestFindUnusedNothingApplies(t *testing.T) {
	root := t.TempDir()
	fail := func(string) (string, error) { return "", errors.New("not found") }
	_, ran, missing, err := FindUnused(context.Background(), root, fail, nil)
	if err != nil || len(ran) != 0 || len(missing) != 0 {
		t.Fatalf("ran=%v missing=%v err=%v", ran, missing, err)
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
	_, ran, missing, err := FindUnused(context.Background(), root,
		func(string) (string, error) { return "", errors.New("nope") }, nil)
	if err != nil || len(ran) != 0 || !reflect.DeepEqual(missing, []string{"knip"}) {
		t.Fatalf("ran=%v missing=%v err=%v", ran, missing, err)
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
	items, ran, _, err := FindUnused(context.Background(), root, look, os.Environ())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ran, []string{"vulture"}) || len(items) != 1 || items[0].Symbol != "x" {
		t.Fatalf("items=%+v ran=%v", items, ran)
	}
	// vulture exit 1 (invalid input) and 2 are failures naming the tool
	for _, code := range []string{"1", "2"} {
		if err := os.WriteFile(script, []byte("#!/bin/sh\necho \"a.py:1: unused variable 'x' (60% confidence)\"\nexit "+code+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		if _, _, _, err := FindUnused(context.Background(), root, look, os.Environ()); err == nil ||
			!strings.Contains(err.Error(), "vulture") {
			t.Fatalf("exit %s: err = %v", code, err)
		}
	}
}
