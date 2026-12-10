package tui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/i18n"
)

const ciYAML = `name: CI
on: [push, workflow_dispatch]
jobs:
  lint:
    runs-on: ubuntu-latest
    steps: [{run: "true"}]
  test:
    needs: lint
    runs-on: ubuntu-latest
    steps: [{run: "true"}]
  build:
    needs: [Test]
    runs-on: ubuntu-latest
    steps: [{run: "true"}]
`

func workflowRoot(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, ".github", "workflows")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, src := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// workflowsModel opens the Workflows tab and applies its loading.
func workflowsModel(t *testing.T, root string, l *fakeLauncher) *Model {
	t.Helper()
	m := testModel(t, Options{Root: root, Project: "repo", Launcher: l})
	cmd := send(m, press("3"))
	if cmd == nil {
		t.Fatal("opening Workflows loads nothing")
	}
	send(m, cmd())
	return m
}

func lastArgs(t *testing.T, l *fakeLauncher) []string {
	t.Helper()
	if len(l.starts) == 0 {
		t.Fatal("nothing started")
	}
	args := l.starts[len(l.starts)-1].args
	return args[:len(args)-2] // drop --id-file <file>
}

func TestWorkflowsList(t *testing.T) {
	m := workflowsModel(t, workflowRoot(t, map[string]string{"ci.yml": ciYAML, "deploy.yml": ciYAML}), &fakeLauncher{})
	view := content(m)
	if !strings.Contains(view, "ci.yml") || !strings.Contains(view, "deploy.yml") {
		t.Fatalf("files missing:\n%s", view)
	}
	if strings.Contains(view, "lint") {
		t.Fatal("jobs shown before unfolding")
	}
	send(m, press("enter"))
	if !strings.Contains(content(m), "lint") {
		t.Fatalf("jobs missing after Enter:\n%s", content(m))
	}
	send(m, press("esc"))
	if strings.Contains(content(m), "lint") {
		t.Fatal("jobs still shown after Esc")
	}
}

func TestRunWholeFile(t *testing.T) {
	l := &fakeLauncher{}
	m := workflowsModel(t, workflowRoot(t, map[string]string{"ci.yml": ciYAML}), l)
	send(m, press("x"))
	want := []string{"act", ".github/workflows/ci.yml", "--event", "push"}
	if got := lastArgs(t, l); !slices.Equal(got, want) {
		t.Fatalf("args %q, want %q", got, want)
	}
}

func TestRunJob(t *testing.T) {
	l := &fakeLauncher{}
	m := workflowsModel(t, workflowRoot(t, map[string]string{"ci.yml": ciYAML}), l)
	send(m, press("enter"), press("down"), press("down"), press("down"))
	if !strings.Contains(content(m), i18n.T("ui.wf.alsoruns", "lint, test")) {
		t.Fatalf("needs not shown:\n%s", content(m))
	}
	send(m, press("enter"))
	want := []string{"act", ".github/workflows/ci.yml", "--event", "push", "--job", "build"}
	if got := lastArgs(t, l); !slices.Equal(got, want) {
		t.Fatalf("args %q, want %q", got, want)
	}
}

func TestEventAndRunner(t *testing.T) {
	l := &fakeLauncher{}
	m := workflowsModel(t, workflowRoot(t, map[string]string{"ci.yml": ciYAML}), l)
	send(m, press("e"), press("r"), press("x"))
	want := []string{"act", ".github/workflows/ci.yml", "--event", "workflow_dispatch", "--runner", "host"}
	if got := lastArgs(t, l); !slices.Equal(got, want) {
		t.Fatalf("args %q, want %q", got, want)
	}
}

func TestParseErrorFile(t *testing.T) {
	l := &fakeLauncher{}
	m := workflowsModel(t, workflowRoot(t, map[string]string{"bad.yml": "jobs: [\n"}), l)
	send(m, press("x"), press("enter"))
	if len(l.starts) != 0 {
		t.Fatal("an unreadable workflow was started")
	}
	if !strings.Contains(content(m), "bad.yml") || len(m.wf.files) != 1 || m.wf.files[0].ParseError == "" {
		t.Fatalf("parse error not shown:\n%s", content(m))
	}
	if text := []rune(firstLine(m.wf.files[0].ParseError)); !strings.Contains(content(m), string(text[:min(60, len(text))])) {
		t.Fatalf("parse error text missing:\n%s", content(m))
	}
}

func TestNoWorkflows(t *testing.T) {
	m := workflowsModel(t, t.TempDir(), &fakeLauncher{})
	if !strings.Contains(content(m), i18n.T("ui.wf.none")) {
		t.Fatalf("no empty message:\n%s", content(m))
	}
}

func TestWorkflowsOutsideRepo(t *testing.T) {
	m := testModel(t, Options{})
	send(m, press("3"))
	if !strings.Contains(content(m), i18n.T("ui.err.norepo")) {
		t.Fatalf("no repository message:\n%s", content(m))
	}
}
