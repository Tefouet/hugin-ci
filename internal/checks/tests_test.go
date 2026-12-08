package checks

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/internal/config"
	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/tests"
)

func fakeTool(t *testing.T, name, body string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fake tool is a POSIX shell script")
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\nset -eu\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func reportedCheck(t *testing.T, root string, cfg config.Config, ws Workspace, status Status, want ...TestReport) string {
	t.Helper()
	list := PrePushIn(gitx.Repo{Root: root}, cfg, ws)
	if len(list) != 1 {
		t.Fatalf("expected one language check, got %v", ids(list))
	}
	var got []TestReport
	ctx := WithTestSink(t.Context(), func(r TestReport) { got = append(got, r) })
	var out bytes.Buffer
	o := list[0].Run(ctx, &out)
	if o.Status != status || !reflect.DeepEqual(got, want) {
		t.Fatalf("outcome %+v, reports %+v; want status %v, reports %+v\n%s", o, got, status, want, out.String())
	}
	return out.String()
}

func TestGoCheckReportsTests(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{"go.mod": ""})
	fakeTool(t, "go", `
[ "$*" = "vet ./..." ] && exit 0
[ "$*" = "test -json ./..." ]
echo '{"Action":"pass","Package":"ex/p","Test":"TestA"}'
printf '%s\n' '{"Action":"output","Package":"ex/p","Test":"TestB","Output":"failure details\n"}'
echo '{"Action":"fail","Package":"ex/p","Test":"TestB"}'
exit 1`)
	out := reportedCheck(t, root, newConfig(), Workspace{}, Failed, TestReport{
		Check: "go", OK: true, Results: []tests.Result{{ID: "ex/p.TestA"}, {ID: "ex/p.TestB", Failed: true}},
	})
	if strings.Contains(out, `"Action"`) || !strings.Contains(out, "failure details") {
		t.Fatalf("unexpected Go output: %q", out)
	}
}

func TestGoCheckNoSinkUnchanged(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{"go.mod": ""})
	fakeTool(t, "go", `echo "$*" >> calls`)
	if o := PrePush(gitx.Repo{Root: root}, newConfig())[0].Run(t.Context(), io.Discard); o.Status != Passed {
		t.Fatalf("unexpected arguments: %+v", o)
	}
	calls, err := os.ReadFile(filepath.Join(root, "calls"))
	if err != nil || string(calls) != "vet ./...\ntest ./...\n" {
		t.Fatalf("go invocations = %q, err = %v", calls, err)
	}
}

func TestGoReportKeepsFinalDiagnosticInStepTail(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{"go.mod": ""})
	fakeTool(t, "go", `[ "$1" = vet ] && exit 0
printf 'build failed' >&2
exit 1`)
	var reports []TestReport
	ctx := WithTestSink(t.Context(), func(r TestReport) { reports = append(reports, r) })
	var steps []StepResult
	ctx = WithAllSteps(ctx, func(s StepResult) { steps = append(steps, s) })
	o := PrePush(gitx.Repo{Root: root}, newConfig())[0].Run(ctx, io.Discard)
	if o.Status != Failed || len(steps) != 2 || steps[1].Tail != "build failed" {
		t.Fatalf("outcome %+v, steps %+v", o, steps)
	}
	if !reflect.DeepEqual(reports, []TestReport{{Check: "go", Reason: "gojson"}}) {
		t.Fatalf("reports = %+v", reports)
	}
}

const sampleJUnit = `<testsuite><testcase classname="suite" name="a"/></testsuite>`

func pytestProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	write(t, root, map[string]string{"pyproject.toml": "[tool.pytest.ini_options]"})
	return root
}

func TestPytestReportsTests(t *testing.T) {
	root := pytestProject(t)
	ws := Workspace{Artifacts: t.TempDir()}
	t.Setenv("REPORT", filepath.Join(ws.Artifacts, "pytest.xml"))
	fakeTool(t, "pytest", `[ "$#" = 1 ] && [ "$1" = "--junitxml=$REPORT" ] || exit 2
echo '`+sampleJUnit+`' > "${1#--junitxml=}"`)
	reportedCheck(t, root, newConfig(), ws, Passed, TestReport{
		Check: "python", OK: true, Results: []tests.Result{{ID: "suite::a"}},
	})
}

func TestPytestUnreadableReport(t *testing.T) {
	root := pytestProject(t)
	fakeTool(t, "pytest", `echo '<testsuite' > "${1#--junitxml=}"`)
	reportedCheck(t, root, newConfig(), Workspace{Artifacts: t.TempDir()}, Passed, TestReport{Check: "python", Reason: "pytestxml"})
}

func TestPytestRespectsProjectJUnit(t *testing.T) {
	for _, tc := range []struct {
		file, config, report string
		globs                []string
	}{
		{"pytest.ini", "[pytest]\naddopts = --junitxml=junit.xml", "junit.xml", nil},
		{"pyproject.toml", "[tool.pytest.ini_options]\naddopts = [\n  '--junitxml=suite.xml',\n]", "suite.xml", []string{"suite.xml"}},
		{"setup.cfg", "[tool:pytest]\naddopts = -p no:junitxml", "", nil},
		{"tox.ini", "[pytest]\naddopts = --junitxml=junit.xml", "junit.xml", nil},
	} {
		t.Run(tc.file, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, map[string]string{"requirements.txt": "", "conftest.py": "", tc.file: tc.config})
			cfg := newConfig()
			cfg.Tests.JUnit = tc.globs
			t.Setenv("REPORT", tc.report)
			fakeTool(t, "pytest", `[ "$#" = 0 ]
if [ -n "$REPORT" ]; then echo '`+sampleJUnit+`' > "$REPORT"; fi`)
			want := TestReport{Check: "python", Reason: ReasonNoJUnit}
			if tc.report != "" {
				want = TestReport{Check: "python", OK: true, Results: []tests.Result{{ID: "suite::a"}}}
			}
			reportedCheck(t, root, cfg, Workspace{Artifacts: t.TempDir()}, Passed, want)
		})
	}
}

func TestPytestIgnoresJUnitInUnrelatedSections(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{
		"pyproject.toml": "[tool.pytest]\n[tool.other]\nformat = 'junitxml'",
		"setup.cfg":      "[other]\nformat = junitxml\n[tool:pytest]\naddopts = -q",
	})
	fakeTool(t, "pytest", `[ "$#" = 1 ]
echo '`+sampleJUnit+`' > "${1#--junitxml=}"`)
	reportedCheck(t, root, newConfig(), Workspace{Artifacts: t.TempDir()}, Passed,
		TestReport{Check: "python", OK: true, Results: []tests.Result{{ID: "suite::a"}}})
}

func TestPytestWithoutArtifacts(t *testing.T) {
	root := pytestProject(t)
	fakeTool(t, "pytest", `[ "$#" = 0 ]`)
	reportedCheck(t, root, newConfig(), Workspace{}, Passed, TestReport{Check: "python", Reason: "noartifacts"})
}

func TestPythonWithoutPytestReportsNothing(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{"pyproject.toml": "[tool.ruff]"})
	fakeTool(t, "ruff", `[ "$*" = "check ." ]`)
	reportedCheck(t, root, newConfig(), Workspace{}, Passed)
}

func TestRustReportsTests(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{"Cargo.toml": ""})
	fakeTool(t, "cargo", `[ "$*" = "test --workspace" ]
echo 'running 1 test'
echo 'test example ... ok'`)
	out := reportedCheck(t, root, newConfig(), Workspace{}, Passed, TestReport{
		Check: "rust", OK: true, Results: []tests.Result{{ID: "example"}},
	})
	if !strings.Contains(out, "test example ... ok") {
		t.Fatalf("missing cargo output: %q", out)
	}
}

func TestNodeReadsFreshJUnit(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{"package.json": `{"scripts":{"test":"x"}}`})
	fakeTool(t, "npm", `[ "$*" = "run test" ]
if [ ! -f junit.xml ]; then echo '`+sampleJUnit+`' > junit.xml; fi`)
	reportedCheck(t, root, newConfig(), Workspace{}, Passed, TestReport{
		Check: "node", OK: true, Results: []tests.Result{{ID: "suite::a"}},
	})
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(root, "junit.xml"), old, old); err != nil {
		t.Fatal(err)
	}
	reportedCheck(t, root, newConfig(), Workspace{}, Passed, TestReport{Check: "node", Reason: "nojunit"})
}

func TestOverrideUsesConfiguredJUnit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("override uses POSIX shell syntax")
	}
	root := t.TempDir()
	write(t, root, map[string]string{"go.mod": "", "source.xml": sampleJUnit})
	cfg := newConfig()
	cfg.Commands["go"] = []string{`mkdir -p r && cp source.xml r/out.xml && cp source.xml junit.xml && echo '<testsuite' > r/bad.xml`}
	cfg.Tests.JUnit = []string{"r/*.xml"}
	reportedCheck(t, root, cfg, Workspace{}, Passed, TestReport{
		Check: "go", OK: true, Results: []tests.Result{{ID: "suite::a"}},
	})
}

func TestNotRunReportsNothing(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{"go.mod": ""})
	t.Setenv("PATH", t.TempDir())
	reportedCheck(t, root, newConfig(), Workspace{}, NotRun)
}

func TestVetFailureReportsNothing(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{"go.mod": ""})
	fakeTool(t, "go", `[ "$1" != vet ]`)
	reportedCheck(t, root, newConfig(), Workspace{}, Failed)
}

func TestNodeLintFailureReportsNothing(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{"package.json": `{"scripts":{"lint":"x","test":"x"}}`})
	fakeTool(t, "npm", `[ "$*" != "run lint" ]`)
	reportedCheck(t, root, newConfig(), Workspace{}, Failed)
}

func TestNodeWithoutTestScriptReportsNothing(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{"package.json": `{"scripts":{"lint":"x"}}`})
	fakeTool(t, "npm", `[ "$*" = "run lint" ]`)
	reportedCheck(t, root, newConfig(), Workspace{}, Passed)
}

func TestMissingRuffSuppressesPytestReport(t *testing.T) {
	root := pytestProject(t)
	write(t, root, map[string]string{"ruff.toml": ""})
	t.Setenv("PATH", t.TempDir())
	fakeTool(t, "pytest", "exit 0")
	reportedCheck(t, root, newConfig(), Workspace{}, NotRun)
}
