//go:build !windows

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/desktop/services"
	"github.com/Tefouet/hugin-ci/internal/i18n"
)

func TestRemoveProjectWithActiveCheck(t *testing.T) {
	dir, root := t.TempDir(), t.TempDir()
	settings, err := json.Marshal(services.Settings{Projects: []string{root}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "desktop.json"), settings, 0600); err != nil {
		t.Fatal(err)
	}
	cli := filepath.Join(dir, "cli")
	if err := os.WriteFile(cli, []byte("#!/bin/sh\nexec sleep 30\n"), 0700); err != nil {
		t.Fatal(err)
	}
	a := &App{projects: services.NewProjects(dir), launcher: services.NewLauncher(func() string { return cli }, os.Environ(), nil, nil)}
	if err := a.RunCheck(root); err != nil {
		t.Fatal(err)
	}
	defer a.launcher.StopAll(6 * time.Second)
	if err := a.RemoveProject(root); err == nil || err.Error() != i18n.T("app.err.removeactive") {
		t.Fatalf("removal while active: %v", err)
	}
	if roots, err := a.projects.List(); err != nil || len(roots) != 1 || roots[0] != root {
		t.Fatalf("projects after refused removal: %v, %v", roots, err)
	}
	a.launcher.StopAll(6 * time.Second)
	if err := a.RemoveProject(root); err != nil {
		t.Fatal(err)
	}
	if err := a.RunCheck(root); err == nil {
		t.Fatal("started a check after removal")
	}
}
