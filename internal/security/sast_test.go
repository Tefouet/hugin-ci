package security

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/testutil"
)

// short is one finding on one line, for comparisons.
func short(f Finding) string {
	return strings.Join([]string{f.Tool, f.Rule, string(f.Severity), f.File, strconv.Itoa(f.Line), f.Title}, "|")
}

func shorts(fs []Finding) string {
	var out []string
	for _, f := range fs {
		out = append(out, short(f))
	}
	return strings.Join(out, "\n")
}

func checkSAST(t *testing.T, fs []Finding) {
	t.Helper()
	for _, f := range fs {
		if f.Category != CategorySAST || f.Confidence != "reported" {
			t.Errorf("bad finding %+v", f)
		}
	}
}

func TestParseGosec(t *testing.T) {
	fs, version, err := parseGosec(readTestdata(t, "gosec/results.json"), "/work/project")
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Join([]string{
		"gosec|G204|medium|internal/run/run.go|12|Subprocess launched with a potential tainted input or cmd arguments",
		"gosec|G304|medium|cmd/tool/main.go|20|Potential file inclusion via variable", // HIGH, confidence LOW
	}, "\n")
	if got := shorts(fs); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	if version != "2.21.4" {
		t.Errorf("version = %q", version)
	}
	checkSAST(t, fs)
	if _, _, err := parseGosec([]byte("Results:\n"), "/r"); err == nil {
		t.Fatal("garbage must fail")
	}
}

func TestParseBandit(t *testing.T) {
	fs, err := parseBandit(readTestdata(t, "bandit/results.json"), "/work/project")
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Join([]string{
		"bandit|B307|medium|app/main.py|6|Use of possibly insecure function - consider using safer ast.literal_eval.",
		"bandit|B602|high|app/main.py|9|subprocess call with shell=True identified, security issue.",
		"bandit|B404|info|app/main.py|1|Consider possible security implications associated with the subprocess module.", // LOW, confidence LOW
	}, "\n")
	if got := shorts(fs); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	checkSAST(t, fs)
	if _, err := parseBandit([]byte("{"), "/r"); err == nil {
		t.Fatal("garbage must fail")
	}
}

func TestParseSemgrep(t *testing.T) {
	fs, version, err := parseSemgrep(readTestdata(t, "semgrep/results.json"), "semgrep", "/work/project")
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Join([]string{
		"semgrep|todo-print|low|app/main.py|5|Debug print left in the code",
		"semgrep|python-eval|high|app/main.py|6|Avoid eval on untrusted input",
		"semgrep|go-exec-command|medium|app/run.go|6|Command built from a variable",
	}, "\n")
	if got := shorts(fs); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	if version != "1.186.0" {
		t.Errorf("version = %q", version)
	}
	checkSAST(t, fs)
	fs, _, _ = parseSemgrep(readTestdata(t, "semgrep/results.json"), "opengrep", "/r")
	if fs[0].Tool != "opengrep" {
		t.Errorf("tool = %q", fs[0].Tool)
	}
	if _, _, err := parseSemgrep([]byte("oops"), "semgrep", "/r"); err == nil {
		t.Fatal("garbage must fail")
	}
}

func TestSASTSeverity(t *testing.T) {
	cases := []struct {
		sev, conf string
		want      Severity
	}{
		{"CRITICAL", "HIGH", Critical},
		{"HIGH", "HIGH", High},
		{"HIGH", "MEDIUM", High},
		{"HIGH", "LOW", Medium},
		{"MEDIUM", "HIGH", Medium},
		{"MEDIUM", "LOW", Low},
		{"LOW", "HIGH", Low},
		{"LOW", "LOW", Info},
		{"low", "low", Info},
		{"UNDEFINED", "HIGH", Low},
	}
	for _, c := range cases {
		if got := sastSeverity(c.sev, c.conf); got != c.want {
			t.Errorf("sastSeverity(%q, %q) = %s, want %s", c.sev, c.conf, got, c.want)
		}
	}
	for in, want := range map[string]Severity{"ERROR": High, "WARNING": Medium, "INFO": Low, "CRITICAL": Critical, "HIGH": High, "MEDIUM": Medium, "LOW": Low, "INVENTORY": Info, "EXPERIMENT": Info, "": Info} {
		if got := semgrepSeverity(in); got != want {
			t.Errorf("semgrepSeverity(%q) = %s, want %s", in, got, want)
		}
	}
}

// sastTools are fake gosec, bandit, semgrep and opengrep printing their
// testdata.
func sastTools(t *testing.T, names ...string) map[string]string {
	t.Helper()
	all := map[string]string{
		"gosec":    catTestdata(t, "gosec/results.json") + "\nexit 1",
		"bandit":   `case "$1" in --version) printf 'bandit 1.8.0\n  python version = 3.13.1\n'; exit 0;; esac` + "\n" + catTestdata(t, "bandit/results.json") + "\nexit 1",
		"semgrep":  catTestdata(t, "semgrep/results.json"),
		"opengrep": catTestdata(t, "semgrep/results.json"),
	}
	out := map[string]string{}
	for _, n := range names {
		out[n] = all[n]
	}
	return out
}

func sastRun(t *testing.T, dir string, look func(string) (string, error)) Output {
	t.Helper()
	i18n.Init("en")
	return runSAST(context.Background(), gitx.Repo{Root: dir}, Options{LookPath: look, root: dir})
}

func TestSASTAllToolsArgv(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{
		"go.mod": "module example.com/a\n\ngo 1.22\n", "a.go": "package a\n",
		"app/main.py": "print(1)\n", ".semgrep.yml": "rules: []\n",
	})
	look, log := fakeBin(t, sastTools(t, "gosec", "bandit", "semgrep", "opengrep"))
	out := sastRun(t, dir, look)
	want := []string{
		"gosec -fmt json -quiet ./...",
		"bandit -r -f json -q .",
		"bandit --version",
		"semgrep scan --json --metrics=off --config .semgrep.yml .",
	}
	if got := invocations(t, log); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("calls\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if len(out.NotRun) != 0 {
		t.Fatalf("non-zero exit with JSON is findings, not a failure: %q", out.NotRun)
	}
	if len(out.Findings) != 8 {
		t.Fatalf("findings = %d:\n%s", len(out.Findings), shorts(out.Findings))
	}
	wantTools := []ToolRun{
		{Name: "gosec", Version: "2.21.4", Category: CategorySAST, Ran: true},
		{Name: "bandit", Version: "1.8.0", Category: CategorySAST, Ran: true},
		{Name: "semgrep", Version: "1.186.0", Category: CategorySAST, Ran: true},
	}
	if len(out.Tools) != len(wantTools) {
		t.Fatalf("tools = %+v", out.Tools)
	}
	for i := range wantTools {
		if out.Tools[i] != wantTools[i] {
			t.Errorf("tool %d = %+v, want %+v", i, out.Tools[i], wantTools[i])
		}
	}
}

func TestSASTBanditConfig(t *testing.T) {
	for _, c := range []struct {
		files map[string]string
		want  string
	}{
		{map[string]string{"pyproject.toml": "[project]\nname = \"a\"\n\n[tool.bandit]\nskips = [\"B101\"]\n"}, "bandit -r -f json -q -c pyproject.toml ."},
		{map[string]string{"pyproject.toml": "[tool.bandit.assert_used]\nskips = [\"*_test.py\"]\n"}, "bandit -r -f json -q -c pyproject.toml ."},
		{map[string]string{"pyproject.toml": "[tool.ruff]\n# [tool.bandit]\n"}, "bandit -r -f json -q ."},
		// .bandit is an INI file that Bandit reads by itself with -r.
		{map[string]string{".bandit": "[bandit]\nskips = B101\n"}, "bandit -r -f json -q ."},
	} {
		dir := testutil.NewRepo(t)
		files := map[string]string{"a.py": "x = 1\n"}
		for k, v := range c.files {
			files[k] = v
		}
		testutil.Commit(t, dir, files)
		look, log := fakeBin(t, sastTools(t, "bandit"))
		sastRun(t, dir, look)
		if got := invocations(t, log); len(got) == 0 || got[0] != c.want {
			t.Errorf("%v: calls = %q, want first %q", c.files, got, c.want)
		}
	}
}

func TestSASTApplicability(t *testing.T) {
	dir := testutil.NewRepo(t)
	// An untracked Python file does not make Bandit apply; no go.mod, no rules.
	testutil.Commit(t, dir, map[string]string{"README.md": "x\n", "main.go": "package main\n"})
	if err := os.WriteFile(filepath.Join(dir, "scratch.py"), []byte("x = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	look, log := fakeBin(t, sastTools(t, "gosec", "bandit", "semgrep"))
	out := sastRun(t, dir, look)
	if calls := invocations(t, log); len(calls) != 0 {
		t.Fatalf("no tool applies, calls = %q", calls)
	}
	if len(out.Findings) != 0 || len(out.Tools) != 0 {
		t.Fatalf("out = %+v", out)
	}
	// Semgrep is installed but has no project rules: said, not silent.
	if len(out.NotRun) != 1 || !strings.Contains(out.NotRun[0], "semgrep") || !strings.Contains(out.NotRun[0], ".semgrep.yml") {
		t.Fatalf("not run = %q", out.NotRun)
	}

	// Neither Semgrep nor Opengrep: nothing to say about rules.
	look, _ = fakeBin(t, sastTools(t, "gosec"))
	if out := sastRun(t, dir, look); len(out.NotRun) != 0 {
		t.Fatalf("not run = %q", out.NotRun)
	}
}

func TestSASTUncoveredLanguages(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"web/app.tsx": "export {}\n", "src/lib.rs": "\n", "a.go": "package a\n"})
	// Neither Semgrep nor Opengrep: JS/TS and Rust are said to be unexamined.
	look, _ := fakeBin(t, sastTools(t, "gosec"))
	out := sastRun(t, dir, look)
	if len(out.NotRun) != 1 || !strings.Contains(out.NotRun[0], "JavaScript/TypeScript, Rust") {
		t.Fatalf("not run = %q", out.NotRun)
	}
	// Semgrep installed without rules: only its own line, not both.
	look, _ = fakeBin(t, sastTools(t, "semgrep"))
	if out := sastRun(t, dir, look); len(out.NotRun) != 1 || !strings.Contains(out.NotRun[0], ".semgrep.yml") || strings.Contains(out.NotRun[0], "Rust") {
		t.Fatalf("not run = %q", out.NotRun)
	}
}

func TestSASTOpengrepAndRulesDir(t *testing.T) {
	for _, c := range []struct {
		files map[string]string
		want  string
	}{
		{map[string]string{".semgrep/go.yml": "rules: []\n"}, "opengrep scan --json --metrics=off --config .semgrep ."},
		{map[string]string{".semgrep.yaml": "rules: []\n"}, "opengrep scan --json --metrics=off --config .semgrep.yaml ."},
	} {
		dir := testutil.NewRepo(t)
		testutil.Commit(t, dir, c.files)
		look, log := fakeBin(t, sastTools(t, "opengrep"))
		out := sastRun(t, dir, look)
		if got := invocations(t, log); len(got) != 1 || got[0] != c.want {
			t.Fatalf("calls = %q, want %q", got, c.want)
		}
		if len(out.Tools) != 1 || out.Tools[0].Name != "opengrep" || !out.Tools[0].Ran || len(out.Findings) != 3 || out.Findings[0].Tool != "opengrep" {
			t.Fatalf("out = %+v", out)
		}
	}
}

func TestSASTMissingAndGarbage(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{
		"go.mod": "module example.com/a\n\ngo 1.22\n", "a.py": "x = 1\n", ".semgrep.yml": "rules: []\n",
	})
	// gosec prints garbage, bandit and semgrep are missing.
	look, _ := fakeBin(t, map[string]string{"gosec": "echo 'Golang errors in file'; echo 'could not load' >&2; exit 1"})
	out := sastRun(t, dir, look)
	if len(out.NotRun) != 3 {
		t.Fatalf("not run = %q", out.NotRun)
	}
	for i, tool := range []string{"gosec", "bandit", "semgrep"} {
		if !strings.Contains(out.NotRun[i], tool) {
			t.Errorf("line %d = %q, want %s", i, out.NotRun[i], tool)
		}
	}
	if !strings.Contains(out.NotRun[0], "could not load") {
		t.Errorf("gosec line lacks stderr: %q", out.NotRun[0])
	}
	if len(out.Findings) != 0 || len(out.Tools) != 3 {
		t.Fatalf("out = %+v", out)
	}
	for _, tr := range out.Tools {
		if tr.Ran {
			t.Errorf("%s did not run: %+v", tr.Name, tr)
		}
	}

	// A garbage gosec does not stop bandit.
	look, _ = fakeBin(t, map[string]string{"gosec": "echo nope; exit 2", "bandit": sastTools(t, "bandit")["bandit"]})
	out = sastRun(t, dir, look)
	if len(out.Findings) != 3 || out.Findings[0].Tool != "bandit" {
		t.Fatalf("findings:\n%s", shorts(out.Findings))
	}
}

func TestSASTRegistered(t *testing.T) {
	for _, r := range runners {
		if r.Category == CategorySAST {
			return
		}
	}
	t.Fatal("no runner for SAST")
}
