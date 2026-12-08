package scan

import (
	"os"
	"os/exec"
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
	steps, extra, cleanup := RunChecks(t.Context(), openRepo(t, dir), cfg, &log)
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
	steps, extra, cleanup := RunChecks(t.Context(), openRepo(t, dir), loadConfig(t, dir), &log)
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
