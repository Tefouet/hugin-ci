package checks

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/config"
	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/testutil"
)

func write(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func ids(list []Check) []string {
	out := []string{}
	for _, c := range list {
		out = append(out, c.ID)
	}
	return out
}

func newConfig() config.Config {
	return config.Config{Disabled: map[string]bool{}, Commands: map[string][]string{}}
}

const wf = "name: ci\non: push\njobs: {}\n"

func projectFiles() map[string]string {
	return map[string]string{
		".github/workflows/ci.yml": wf,
		"package.json":             `{"scripts":{"test":"x"}}`,
		"go.mod":                   "module x\n",
	}
}

func TestPrePushOrderAndDetection(t *testing.T) {
	root := t.TempDir()
	write(t, root, projectFiles())
	got := ids(PrePush(gitx.Repo{Root: root}, newConfig()))
	if want := []string{"actionlint", "node", "go"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("ids = %v, want %v", got, want)
	}
}

func TestPrePushAllLanguagesOrder(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{"requirements.txt": "", "Cargo.toml": "", "go.mod": "", "package.json": "{}"})
	got := ids(PrePush(gitx.Repo{Root: root}, newConfig()))
	if want := []string{"node", "rust", "go", "python"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("ids = %v, want %v", got, want)
	}
}

func TestDisabled(t *testing.T) {
	root := t.TempDir()
	write(t, root, projectFiles())
	c := newConfig()
	c.Disabled["node"] = true
	got := ids(PrePush(gitx.Repo{Root: root}, c))
	if want := []string{"actionlint", "go"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("ids = %v, want %v", got, want)
	}
	c.Disabled["actionlint"] = true
	if got := ids(PrePush(gitx.Repo{Root: root}, c)); !reflect.DeepEqual(got, []string{"go"}) {
		t.Fatalf("ids = %v", got)
	}
}

func TestPreCommit(t *testing.T) {
	r := gitx.Repo{Root: t.TempDir()}
	if got := ids(PreCommit(r, newConfig())); !reflect.DeepEqual(got, []string{"gitleaks"}) {
		t.Fatalf("ids = %v", got)
	}
	c := newConfig()
	c.Disabled["gitleaks"] = true
	if got := PreCommit(r, c); len(got) != 0 {
		t.Fatalf("checks = %v, want none", ids(got))
	}
}

func TestPythonDetection(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{"pyproject.toml": "[tool.ruff]\nline-length = 100\n"})
	if !hasRuff(root) || hasPytest(root) {
		t.Fatalf("ruff=%v pytest=%v, want true,false", hasRuff(root), hasPytest(root))
	}
	write(t, root, map[string]string{"tests/test_a.py": ""})
	if !hasPytest(root) {
		t.Fatal("tests/ dir should enable pytest")
	}
}

func TestPythonNoTools(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{"setup.py": ""})
	out := PrePush(gitx.Repo{Root: root}, newConfig())[0].Run(t.Context(), &syncBuf{})
	if out.Status != Passed || out.Reason == "" {
		t.Fatalf("outcome = %+v, want Passed with reason", out)
	}
}

func TestRequirements(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{
		"package.json": `{"packageManager":"pnpm@9.1.0"}`, "go.mod": "",
		"pyproject.toml": "[tool.ruff]\n", "Cargo.toml": "",
	})
	c := newConfig()
	c.Commands["rust"] = []string{"cargo test"}
	got := Requirements(gitx.Repo{Root: root}, c)
	want := []Requirement{
		{"node", []string{"pnpm"}},
		{"rust", nil},
		{"go", []string{"go"}},
		{"python", []string{"ruff"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("requirements = %+v, want %+v", got, want)
	}
	c.Disabled["go"] = true
	if got := Requirements(gitx.Repo{Root: root}, c); len(got) != 3 {
		t.Fatalf("disabled go still listed: %+v", got)
	}
}

func TestGoCoverProfileInArtifacts(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go not on PATH")
	}
	root := testutil.NewRepo(t)
	testutil.Commit(t, root, map[string]string{
		"go.mod":       "module example.com/tiny\n\ngo 1.21\n",
		"tiny.go":      "package tiny\n\nfunc One() int { return 1 }\n",
		"tiny_test.go": "package tiny\n\nimport \"testing\"\n\nfunc TestOne(t *testing.T) {\n\tif One() != 1 {\n\t\tt.Fatal(\"x\")\n\t}\n}\n",
	})
	art := t.TempDir()
	c := newConfig()
	var buf syncBuf
	list := PrePushIn(gitx.Repo{Root: root}, c, Workspace{Artifacts: art})
	if got := ids(list); !reflect.DeepEqual(got, []string{"go"}) {
		t.Fatalf("ids = %v", got)
	}
	if o := list[0].Run(t.Context(), &buf); o.Status != Passed {
		t.Fatalf("outcome = %+v\n%s", o, buf.String())
	}
	b, err := os.ReadFile(filepath.Join(art, GoCoverFile))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(b), "mode:") {
		t.Fatalf("profile = %q", b)
	}
	if st := testutil.Git(t, root, "status", "--porcelain"); strings.TrimSpace(st) != "" {
		t.Fatalf("working tree dirty: %q", st)
	}
}

func TestGoCommandOverrideGetsNoCoverFlag(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{"go.mod": "module x\n"})
	art := t.TempDir()
	c := newConfig()
	c.Commands["go"] = []string{"echo hi"}
	var buf syncBuf
	list := PrePushIn(gitx.Repo{Root: root}, c, Workspace{Artifacts: art})
	if o := list[0].Run(t.Context(), &buf); o.Status != Passed {
		t.Fatalf("outcome = %+v", o)
	}
	if fileExists(filepath.Join(art, GoCoverFile)) {
		t.Fatal("override produced a profile")
	}
}

func TestAllStepsActionlintReportsItself(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{".github/workflows/ci.yml": "on: push\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - run: echo ${{ foo.bar }}\n"})
	var got []StepResult
	ctx := WithAllSteps(t.Context(), func(r StepResult) { got = append(got, r) })
	list := PrePush(gitx.Repo{Root: root}, newConfig())
	if len(list) != 1 || list[0].ID != "actionlint" {
		t.Fatalf("checks = %v", ids(list))
	}
	var buf bytes.Buffer
	o := list[0].Run(ctx, &buf)
	if len(got) != 1 || got[0].Check != "actionlint" || got[0].Step != "actionlint" || got[0].Status != o.Status {
		t.Fatalf("outcome %+v, results %+v", o, got)
	}
	if o.Status == Failed && got[0].Tail == "" {
		t.Fatalf("failed step has no tail: %+v", got[0])
	}
}
