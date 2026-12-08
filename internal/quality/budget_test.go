package quality

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/internal/config"
)

func writeSized(t *testing.T, root, rel string, n int) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, make([]byte, n), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFileBudgetExceeded(t *testing.T) {
	root := t.TempDir()
	writeSized(t, root, "dist/a.js", 600)
	writeSized(t, root, "dist/b.js", 600)
	b := config.Budgets{Files: []config.FileBudget{{Path: "dist/*.js", MaxBytes: 1024}}}

	v, notRun := BudgetViolations(root, b, 0)
	if len(notRun) != 0 {
		t.Fatalf("notRun = %v", notRun)
	}
	want := []Violation{{Rule: "budget", File: "dist/*.js", Symbol: "files:dist/*.js", Measured: 1200, Threshold: 1024}}
	if !reflect.DeepEqual(v, want) {
		t.Fatalf("violations = %+v, want %+v", v, want)
	}
}

func TestFileBudgetWithinLimit(t *testing.T) {
	root := t.TempDir()
	writeSized(t, root, "dist/a.js", 600)
	writeSized(t, root, "dist/b.js", 400)
	b := config.Budgets{Files: []config.FileBudget{{Path: "dist/*.js", MaxBytes: 1024}}}

	v, notRun := BudgetViolations(root, b, 0)
	if len(v) != 0 || len(notRun) != 0 {
		t.Fatalf("violations = %+v, notRun = %v", v, notRun)
	}
}

func TestFileBudgetSkipsDirectories(t *testing.T) {
	root := t.TempDir()
	writeSized(t, root, "dist/a.js", 600)
	if err := os.Mkdir(filepath.Join(root, "dist", "sub.js"), 0o755); err != nil {
		t.Fatal(err)
	}
	b := config.Budgets{Files: []config.FileBudget{{Path: "dist/*.js", MaxBytes: 1024}}}

	v, notRun := BudgetViolations(root, b, 0)
	if len(v) != 0 || len(notRun) != 0 {
		t.Fatalf("violations = %+v, notRun = %v", v, notRun)
	}
}

func TestFileBudgetNoMatch(t *testing.T) {
	root := t.TempDir()
	b := config.Budgets{Files: []config.FileBudget{{Path: "dist/*.js", MaxBytes: 1024}}}

	v, notRun := BudgetViolations(root, b, 0)
	if len(v) != 0 {
		t.Fatalf("violations = %+v", v)
	}
	if !reflect.DeepEqual(notRun, []string{"dist/*.js"}) {
		t.Fatalf("notRun = %v", notRun)
	}
}

func TestFileBudgetMalformedGlob(t *testing.T) {
	root := t.TempDir()
	b := config.Budgets{Files: []config.FileBudget{{Path: "dist/[*.js", MaxBytes: 1024}}}

	v, notRun := BudgetViolations(root, b, 0)
	if len(v) != 0 {
		t.Fatalf("violations = %+v", v)
	}
	if !reflect.DeepEqual(notRun, []string{"dist/[*.js"}) {
		t.Fatalf("notRun = %v", notRun)
	}
}

func TestTestBudget(t *testing.T) {
	b := config.Budgets{Tests: time.Minute}

	v, notRun := BudgetViolations(t.TempDir(), b, 61*time.Second)
	if len(notRun) != 0 {
		t.Fatalf("notRun = %v", notRun)
	}
	want := []Violation{{Rule: "budget", Symbol: "tests", Measured: 61, Threshold: 60}}
	if !reflect.DeepEqual(v, want) {
		t.Fatalf("violations = %+v, want %+v", v, want)
	}

	v, _ = BudgetViolations(t.TempDir(), b, time.Minute)
	if len(v) != 0 {
		t.Fatalf("testTime equal to budget must pass: %+v", v)
	}
}

func TestNoBudgets(t *testing.T) {
	v, notRun := BudgetViolations(t.TempDir(), config.Budgets{}, time.Hour)
	if len(v) != 0 || len(notRun) != 0 {
		t.Fatalf("violations = %+v, notRun = %v", v, notRun)
	}
}
