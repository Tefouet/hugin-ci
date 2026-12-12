//go:build !windows

package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/desktop/services"
	"github.com/Tefouet/hugin-ci/internal/act"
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

func TestSetPreferenceSwitchesLanguage(t *testing.T) {
	defer i18n.Init("en")
	a := &App{projects: services.NewProjects(t.TempDir()), projectChanges: make(chan struct{}, 1)}
	strings, err := a.SetPreference("lang", "fr")
	if err != nil {
		t.Fatal(err)
	}
	if strings["app.lang"] != "fr" || i18n.Lang() != "fr" {
		t.Fatalf("after fr: strings %q, i18n %q", strings["app.lang"], i18n.Lang())
	}
	if !a.relabel.Load() || len(a.projectChanges) != 1 {
		t.Fatal("the tray is not asked to relabel")
	}
	if a.Preferences()["lang"] != "fr" {
		t.Fatalf("language not saved: %v", a.Preferences())
	}
	if strings, _ = a.SetPreference("lang", "en"); strings["app.lang"] != "en" {
		t.Fatalf("after en: %q", strings["app.lang"])
	}
	if _, err := a.SetPreference("theme", "sepia"); err == nil {
		t.Fatal("unknown theme accepted")
	}
}

func TestPurgeErrorSaysTheCacheIsInUse(t *testing.T) {
	if err := purgeError(act.ErrPackageCacheInUse); err == nil || err.Error() != i18n.T("app.workflow.cache.inuse") {
		t.Fatalf("in use: %v", err)
	}
	if err := purgeError(nil); err != nil {
		t.Fatalf("nil: %v", err)
	}
	other := errors.New("docker down")
	if err := purgeError(other); err != other {
		t.Fatalf("other: %v", err)
	}
}
