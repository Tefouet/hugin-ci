package main

import (
	"embed"
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/Tefouet/hugin-ci/desktop/services"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/watch"
	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed build/tray/*.png
var trayIcons embed.FS

func trayState(s services.LiveState) string {
	if len(s.Running) > 0 {
		return "running"
	}
	if len(s.Recent) > 0 && s.Recent[0].State == "failed" {
		return "failed"
	}
	return "idle"
}

type trayEntry struct {
	kind, project, state, label string
	disabled                    bool
}

func projectLabels(roots []string) []string {
	labels := make([]string, len(roots))
	for i, root := range roots {
		label := filepath.Base(root)
		parent := filepath.Dir(root)
		for slices.ContainsFunc(roots, func(other string) bool {
			return other != root && strings.HasSuffix(other, string(filepath.Separator)+label)
		}) {
			if parent == filepath.Dir(parent) {
				label = root
				break
			}
			label = filepath.Join(filepath.Base(parent), label)
			parent = filepath.Dir(parent)
		}
		labels[i] = label
	}
	return labels
}

// Only include fields displayed by the menu or needed by its actions.
func trayEntries(s services.LiveState, projects []string) []trayEntry {
	var entries []trayEntry
	addRuns := func(runs []watch.RunView) {
		for _, run := range runs {
			entries = append(entries, trayEntry{kind: "result", project: run.Project, state: run.State})
		}
		if len(runs) > 0 {
			entries = append(entries, trayEntry{kind: "separator"})
		}
	}
	addRuns(s.Running)
	addRuns(s.Recent[:min(len(s.Recent), watch.RecentRuns)])
	entries = append(entries, trayEntry{kind: "run", disabled: len(projects) == 0})
	labels := projectLabels(projects)
	for i, root := range projects {
		entries = append(entries, trayEntry{kind: "project", project: root, label: labels[i]})
	}
	return append(entries, trayEntry{kind: "open"}, trayEntry{kind: "quit"})
}

type tray struct {
	app      *App
	item     *application.SystemTray
	menu     *application.Menu
	entries  []trayEntry
	iconPath string
}

func (t *tray) updateIcon(state string) {
	size := 44
	if screen := t.app.native.Screen.GetPrimary(); screen != nil && screen.ScaleFactor <= 1 {
		size = 22
	}
	style := "light"
	switch {
	case runtime.GOOS == "darwin":
		style = "template"
	case runtime.GOOS == "linux" && t.app.native.Env.IsDarkMode():
		style = "dark"
	}
	path := fmt.Sprintf("build/tray/tray-%s-%s-%d.png", state, style, size)
	if path == t.iconPath {
		return
	}
	icon, err := trayIcons.ReadFile(path)
	if err != nil {
		panic(err) // A required embedded asset is missing.
	}
	t.iconPath = path
	if style == "template" {
		t.item.SetTemplateIcon(icon)
		return
	}
	t.item.SetIcon(icon)
	if runtime.GOOS == "windows" {
		dark, err := trayIcons.ReadFile(fmt.Sprintf("build/tray/tray-%s-dark-%d.png", state, size))
		if err != nil {
			panic(err)
		}
		t.item.SetDarkModeIcon(dark)
	}
}

func (t *tray) refresh(s services.LiveState, views []ProjectView) {
	t.updateIcon(trayState(s))
	roots := make([]string, len(views))
	canRun := make(map[string]bool, len(views))
	for i, view := range views {
		roots[i] = view.Root
		canRun[view.Root] = view.CLIFound && !view.Launch.Active
	}
	entries := trayEntries(s, roots)
	for i, e := range entries {
		if e.kind == "project" {
			entries[i].disabled = !canRun[e.project]
		}
	}
	if slices.Equal(entries, t.entries) {
		return
	}
	t.entries = entries
	t.menu.Clear()
	var runMenu *application.Menu
	for _, e := range entries {
		switch e.kind {
		case "result":
			label := i18n.T("app.tray.result", watch.RunMark(e.state), e.project, i18n.T("history.status."+e.state))
			t.menu.Add(label).SetEnabled(false)
		case "separator":
			t.menu.AddSeparator()
		case "run":
			label := i18n.T("app.tray.run")
			if e.disabled {
				t.menu.Add(label).SetEnabled(false)
			} else {
				runMenu = t.menu.AddSubmenu(label)
			}
		case "project":
			runMenu.Add(e.label).SetEnabled(!e.disabled).OnClick(func(*application.Context) {
				if err := t.app.RunCheck(e.project); err != nil {
					t.app.native.Dialog.Error().SetTitle(i18n.T("app.tray.run")).SetMessage(err.Error()).Show()
				}
			})
		case "open":
			t.menu.Add(i18n.T("app.tray.open")).OnClick(func(*application.Context) { t.app.showWindow() })
		case "quit":
			t.menu.Add(i18n.T("app.tray.quit")).OnClick(func(*application.Context) { t.app.native.Quit() })
		}
	}
	t.item.SetMenu(t.menu)
}
