package scan

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/checks"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/testutil"
)

func TestRunChecksContinues(t *testing.T) {
	i18n.Init("en")
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"go.mod": "module x\n"})
	cfg := loadConfig(t, dir)
	cfg.Commands["go"] = []string{"false", "true"}
	var log strings.Builder
	steps, _, extra, cleanup := RunChecks(t.Context(), openRepo(t, dir), cfg, &log, nil)
	defer cleanup()
	if len(steps) != 2 || steps[0].Status != checks.Failed || steps[1].Status != checks.Passed {
		t.Fatalf("steps = %+v", steps)
	}
	if len(extra) != 0 {
		t.Fatalf("extra = %v", extra)
	}
}

func TestRunChecksGoProfile(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go not on PATH")
	}
	i18n.Init("en")
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{
		"go.mod":       "module tiny\n\ngo 1.21\n",
		"tiny.go":      "package tiny\n\nfunc One() int { return 1 }\n",
		"tiny_test.go": "package tiny\n\nimport \"testing\"\n\nfunc TestOne(t *testing.T) {\n\tif One() != 1 {\n\t\tt.Fatal(\"x\")\n\t}\n}\n",
	})
	var log strings.Builder
	steps, _, extra, cleanup := RunChecks(t.Context(), openRepo(t, dir), loadConfig(t, dir), &log, nil)
	if len(extra) != 1 || !strings.HasSuffix(extra[0], checks.GoCoverFile) {
		t.Fatalf("extra = %v steps = %+v\n%s", extra, steps, log.String())
	}
	if _, err := os.Stat(extra[0]); err != nil {
		t.Fatal(err)
	}
	cleanup()
	if _, err := os.Stat(extra[0]); err == nil {
		t.Fatal("artifacts not removed")
	}
}

// A check that fails before running any step (invalid package.json) is
// counted as one failed step named after the check, and the checks part
// cannot read 100 %.
func TestRunChecksFailedCheckWithoutStep(t *testing.T) {
	i18n.Init("en")
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"go.mod": "module x\n", "package.json": "{\n"})
	cfg := loadConfig(t, dir)
	cfg.Commands["go"] = []string{"true"}
	var log strings.Builder
	steps, notRun, _, cleanup := RunChecks(t.Context(), openRepo(t, dir), cfg, &log, nil)
	defer cleanup()
	var node *checks.StepResult
	for i := range steps {
		if steps[i].Check == "node" {
			node = &steps[i]
		}
	}
	if node == nil || node.Status != checks.Failed || node.Step != i18n.T("checks.node.title") ||
		!strings.Contains(node.Reason, "invalid package.json") {
		t.Fatalf("steps = %+v", steps)
	}
	if len(notRun) != 0 {
		t.Fatalf("notRun = %q", notRun)
	}
	_, parts := Score(Measures{}, steps, 10, true, false)
	if len(parts) != 1 || parts[0].Name != "checks" || parts[0].Value >= 100 {
		t.Fatalf("parts = %+v", parts)
	}
}

// A check with nothing to run (no scripts) and a step whose tool is missing
// both appear in the not-run lines with their reason.
func TestRunChecksNothingRunAndMissingTool(t *testing.T) {
	i18n.Init("en")
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"go.mod": "module x\n", "package.json": "{}\n"})
	cfg := loadConfig(t, dir)
	cfg.Commands = map[string][]string{}
	repo := openRepo(t, dir)
	// No go binary on PATH: the go check's step is NotRun.
	t.Setenv("PATH", t.TempDir())
	var log strings.Builder
	steps, notRun, _, cleanup := RunChecks(t.Context(), repo, cfg, &log, nil)
	defer cleanup()
	wantNode := i18n.T("scan.notrun.check", i18n.T("checks.node.title"), i18n.T("checks.node.noscripts"))
	if !slices.Contains(notRun, wantNode) {
		t.Fatalf("notRun = %q, want %q", notRun, wantNode)
	}
	var goStep *checks.StepResult
	for i := range steps {
		if steps[i].Check == "go" && steps[i].Status == checks.NotRun {
			goStep = &steps[i]
		}
	}
	if goStep == nil {
		t.Fatalf("steps = %+v", steps)
	}
	wantGo := i18n.T("scan.notrun.step", i18n.T("checks.go.title"), goStep.Step, goStep.Reason)
	if !slices.Contains(notRun, wantGo) {
		t.Fatalf("notRun = %q, want %q", notRun, wantGo)
	}
}
