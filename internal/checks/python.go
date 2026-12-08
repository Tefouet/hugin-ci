package checks

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Tefouet/hugin-ci/internal/i18n"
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
	var steps []func(context.Context) Outcome
	if hasRuff(root) {
		steps = append(steps, func(ctx context.Context) Outcome {
			return runCmd(ctx, root, out, 0, pythonBinary(root, "ruff"), "check", ".")
		})
	}
	if hasPytest(root) {
		steps = append(steps, func(ctx context.Context) Outcome {
			return runPytest(ctx, root, out)
		})
	}
	if len(steps) == 0 {
		return Outcome{Passed, i18n.T("checks.python.notools")}
	}
	return runSteps(ctx, steps)
}

// pytestNoTests is pytest's exit code when it collected no tests.
const pytestNoTests = 5

// runPytest runs pytest. Collecting no tests is a pass with a reason, not a
// failure: a project may configure pytest before writing its first test.
func runPytest(ctx context.Context, root string, out io.Writer) Outcome {
	bin := pythonBinary(root, "pytest")
	o, _ := executeWith(ctx, root, out, 0, bin, nil, func(o Outcome, code int) Outcome {
		if o.Status == Failed && code == pytestNoTests {
			return Outcome{Passed, i18n.T("checks.python.nocollected")}
		}
		return o
	}, bin)
	return o
}
