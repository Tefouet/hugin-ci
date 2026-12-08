package checks

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/tests"
)

func detectPython(root string) bool {
	for _, f := range []string{"pyproject.toml", "requirements.txt", "setup.py"} {
		if fileExists(filepath.Join(root, f)) {
			return true
		}
	}
	return false
}

// fileContains reports whether the file exists and contains substr.
func fileContains(path, substr string) bool {
	data, err := os.ReadFile(path)
	return err == nil && strings.Contains(string(data), substr)
}

func hasRuff(root string) bool {
	return fileExists(filepath.Join(root, "ruff.toml")) ||
		fileExists(filepath.Join(root, ".ruff.toml")) ||
		fileContains(filepath.Join(root, "pyproject.toml"), "[tool.ruff")
}

func hasPytest(root string) bool {
	return fileExists(filepath.Join(root, "pytest.ini")) ||
		fileContains(filepath.Join(root, "pyproject.toml"), "[tool.pytest") ||
		fileContains(filepath.Join(root, "setup.cfg"), "[tool:pytest]") ||
		fileExists(filepath.Join(root, "conftest.py")) ||
		dirExists(filepath.Join(root, "tests"))
}

// pytestConfiguresJUnit also recognizes "-p no:junitxml", where passing a
// report flag would prevent pytest from starting.
func pytestConfiguresJUnit(root string) bool {
	if fileContains(filepath.Join(root, "pytest.ini"), "junitxml") ||
		fileContains(filepath.Join(root, "tox.ini"), "junitxml") {
		return true
	}
	for _, name := range []string{"pyproject.toml", "setup.cfg"} {
		data, _ := os.ReadFile(filepath.Join(root, name))
		inPytest := false
		for line := range strings.SplitSeq(string(data), "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "[") && strings.Contains(line, "]") {
				if name == "setup.cfg" {
					inPytest = strings.HasPrefix(line, "[tool:pytest]")
				} else {
					inPytest = strings.HasPrefix(line, "[tool.pytest]") || strings.HasPrefix(line, "[tool.pytest.")
				}
			} else if inPytest && strings.Contains(line, "junitxml") {
				return true
			}
		}
	}
	return false
}

// pythonTools lists the binaries that apply to this repository.
func pythonTools(root string) []string {
	var tools []string
	if hasRuff(root) {
		tools = append(tools, "ruff")
	}
	if hasPytest(root) {
		tools = append(tools, "pytest")
	}
	return tools
}

// pythonBinary prefers the project's virtualenv over PATH.
func pythonBinary(root, tool string) string {
	if venv, ok := VenvBinary(root, tool); ok {
		return venv
	}
	return tool
}

// VenvBinary returns the tool's path in the project's virtualenv, if present.
func VenvBinary(root, tool string) (string, bool) {
	venv := filepath.Join(root, ".venv", "bin", tool)
	if runtime.GOOS == "windows" {
		venv = filepath.Join(root, ".venv", "Scripts", tool+".exe")
	}
	return venv, fileExists(venv)
}

func runPython(ctx context.Context, root string, out io.Writer) Outcome {
	return runPythonIn(ctx, root, Workspace{}, out)
}

func runPythonIn(ctx context.Context, root string, ws Workspace, out io.Writer) Outcome {
	var steps []func(context.Context) Outcome
	if hasRuff(root) {
		steps = append(steps, func(ctx context.Context) Outcome {
			return runCmd(ctx, root, out, 0, pythonBinary(root, "ruff"), "check", ".")
		})
	}
	collect := testSink(ctx) != nil
	var junitPath string
	var projectJUnit bool
	var start time.Time
	var pytestRan bool
	if hasPytest(root) {
		steps = append(steps, func(ctx context.Context) Outcome {
			var args []string
			projectJUnit = collect && pytestConfiguresJUnit(root)
			if projectJUnit {
				start = time.Now()
			} else if collect && ws.Artifacts != "" {
				junitPath = filepath.Join(ws.Artifacts, "pytest.xml")
				args = append(args, "--junitxml="+junitPath)
			}
			o := runPytest(ctx, root, out, args...)
			pytestRan = o.Status != NotRun
			return o
		})
	}
	o := runSteps(ctx, steps)
	if len(steps) == 0 {
		o.Reason = i18n.T("checks.python.notools")
	}
	if collect && pytestRan && o.Status != NotRun {
		r := TestReport{Check: "python", Reason: ReasonNoArtifacts}
		if projectJUnit {
			r = junitReport("python", tests.FindJUnit(root, ws.JUnit, start), ReasonNoJUnit)
		} else if junitPath != "" {
			r = junitReport("python", []string{junitPath}, ReasonPytestXML)
		}
		reportTests(ctx, r)
	}
	return o
}

// pytestNoTests is pytest's exit code when it collected no tests.
const pytestNoTests = 5

// runPytest runs pytest. Collecting no tests is a pass with a reason, not a
// failure: a project may configure pytest before writing its first test.
func runPytest(ctx context.Context, root string, out io.Writer, args ...string) Outcome {
	bin := pythonBinary(root, "pytest")
	display := strings.Join(append([]string{bin}, args...), " ")
	o, _ := executeWith(ctx, root, out, 0, display, nil, func(o Outcome, code int) Outcome {
		if o.Status == Failed && code == pytestNoTests {
			return Outcome{Passed, i18n.T("checks.python.nocollected")}
		}
		return o
	}, bin, args...)
	return o
}
