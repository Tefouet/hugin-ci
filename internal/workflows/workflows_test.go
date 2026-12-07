package workflows

import (
	"os"
	"path/filepath"
	"testing"
)

const validWorkflow = `name: ci
on: push
jobs:
  build:
    runs-on: ubuntu-latest
    steps:
      - run: echo hello
`

func writeWorkflow(t *testing.T, root, name, content string) {
	t.Helper()
	dir := filepath.Join(root, ".github", "workflows")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestValidWorkflow(t *testing.T) {
	root := t.TempDir()
	writeWorkflow(t, root, "ci.yml", validWorkflow)
	if !Present(root) {
		t.Fatal("Present = false, want true")
	}
	issues, err := Lint(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 0 {
		t.Fatalf("issues = %+v, want none", issues)
	}
}

func TestUnknownKey(t *testing.T) {
	root := t.TempDir()
	writeWorkflow(t, root, "ci.yml", `name: ci
on: push
jobs:
  build:
    runs-on: ubuntu-latest
    timeout-minute: 5
    steps:
      - run: echo hello
`)
	issues, err := Lint(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 1 {
		t.Fatalf("issues = %+v, want exactly 1", issues)
	}
	got := issues[0]
	if got.File != ".github/workflows/ci.yml" {
		t.Errorf("File = %q", got.File)
	}
	if got.Line == 0 || got.Col == 0 || got.Message == "" || got.Kind == "" {
		t.Errorf("incomplete issue: %+v", got)
	}
}

func TestNoWorkflowsDir(t *testing.T) {
	root := t.TempDir()
	if Present(root) {
		t.Fatal("Present = true, want false")
	}
	issues, err := Lint(root)
	if err != nil || issues != nil {
		t.Fatalf("Lint = %v, %v; want nil, nil", issues, err)
	}
}

func TestOnlyTopLevelYAMLFiles(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".github", "workflows")
	if err := os.MkdirAll(filepath.Join(dir, "sub.yml"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeWorkflow(t, root, "notes.txt", "not yaml: [")
	if Present(root) {
		t.Fatal("Present = true with no yml/yaml file")
	}
	if issues, err := Lint(root); err != nil || issues != nil {
		t.Fatalf("Lint = %v, %v; want nil, nil", issues, err)
	}
	// A nested workflow is ignored; a top-level .yaml is linted.
	if err := os.WriteFile(filepath.Join(dir, "sub.yml", "bad.yml"), []byte("on: [\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeWorkflow(t, root, "b.yaml", validWorkflow)
	if !Present(root) {
		t.Fatal("Present = false with b.yaml")
	}
	issues, err := Lint(root)
	if err != nil || len(issues) != 0 {
		t.Fatalf("Lint = %v, %v; want no issues", issues, err)
	}
}

func TestIssuesSortedAcrossFiles(t *testing.T) {
	root := t.TempDir()
	bad := "on: push\njobs:\n  j:\n    runs-on: ubuntu-latest\n    timeout-minute: 5\n    steps:\n      - run: echo\n"
	writeWorkflow(t, root, "b.yml", bad)
	writeWorkflow(t, root, "a.yml", bad)
	issues, err := Lint(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 2 || issues[0].File != ".github/workflows/a.yml" || issues[1].File != ".github/workflows/b.yml" {
		t.Fatalf("issues = %+v", issues)
	}
}
