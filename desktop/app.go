package main

import (
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Tefouet/hugin-ci/desktop/services"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/notify"
	"github.com/Tefouet/hugin-ci/internal/record"
	"github.com/wailsapp/wails/v3/pkg/application"
)

type ProjectView struct {
	Root, Name string
	Launch     services.LaunchState
	CLIFound   bool
}

type App struct {
	native         *application.App
	window         *application.WebviewWindow
	live           *services.Live
	history        *services.History
	workflows      services.Workflows
	quality        *services.Quality
	projects       *services.Projects
	launcher       *services.Launcher
	projectChanges chan struct{}

	// Serialize new launches with removal and the decision to quit.
	mu                      sync.Mutex
	asking, quitting, ready bool

	// relabel asks the tray to rebuild its menu in a new language.
	relabel atomic.Bool
}

func newApp(dataDir string) *App {
	a := &App{
		live:           services.NewLive(dataDir, record.PIDAlive, time.Now),
		history:        services.NewHistory(dataDir, record.PIDAlive),
		quality:        services.NewQuality(dataDir),
		projects:       services.NewProjects(dataDir),
		projectChanges: make(chan struct{}, 1),
	}
	path, ok := services.LoginPATH(os.Getenv("SHELL"), 2*time.Second)
	home, _ := os.UserHomeDir()
	env := services.ChildEnv(os.Environ(), path, ok, home)
	// Use the same PATH for GUI-side git and CLI discovery as for the child.
	if runtime.GOOS != "windows" {
		for _, variable := range env {
			if value, found := strings.CutPrefix(variable, "PATH="); found {
				_ = os.Setenv("PATH", value)
				break
			}
		}
	}
	a.launcher = services.NewLauncher(a.cliPath, env, notify.System(), a.projectsChanged)
	return a
}

func (a *App) cliPath() string {
	path := services.CLIPath(a.projects.CLI(), exec.LookPath)
	if path == "" {
		return ""
	}
	// An absolute override may point at a missing or non-executable file.
	path, err := exec.LookPath(path)
	if err != nil {
		return ""
	}
	return path
}

func (a *App) Live() services.LiveState { return a.live.Current() }

func (a *App) HistoryPage(result, search string, after *record.Cursor) (services.HistoryPage, error) {
	return a.history.Page(result, search, after)
}

func (a *App) Detail(id string) (services.RunDetail, error) { return a.history.Detail(id) }

func (a *App) Log(id string, offset int64) (services.LogChunk, error) {
	return a.history.Log(id, offset)
}

// LogTail returns the last lines of a run's log, for a failure summary.
func (a *App) LogTail(id string) ([]string, error) { return a.history.LogTail(id, 14) }

func (a *App) Strings() map[string]string { return services.Strings() }

func (a *App) Projects() ([]ProjectView, error) {
	roots, err := a.projects.List()
	if err != nil {
		return nil, err
	}
	found := a.cliPath() != ""
	views := make([]ProjectView, 0, len(roots))
	for _, root := range roots {
		views = append(views, ProjectView{Root: root, Name: filepath.Base(root), Launch: a.launcher.State(root), CLIFound: found})
	}
	return views, nil
}

func (a *App) AddProject() (string, error) {
	dir, err := a.native.Dialog.OpenFile().AttachToWindow(a.window).
		SetTitle(i18n.T("app.project.add")).CanChooseFiles(false).CanChooseDirectories(true).
		PromptForSingleSelection()
	if err != nil {
		return "", errors.New(i18n.T("app.err.pickfolder", err))
	}
	if dir == "" {
		return "", nil
	}
	root, err := a.projects.Add(dir)
	if err == nil {
		a.projectsChanged()
	}
	return root, err
}

func (a *App) RemoveProject(root string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.launcher.State(root).Active {
		return errors.New(i18n.T("app.err.removeactive"))
	}
	if err := a.projects.Remove(root); err != nil {
		return err
	}
	a.projectsChanged()
	return nil
}

func (a *App) RunCheck(root string) error {
	return a.start(root, services.LaunchVerify)
}

func (a *App) RunWorkflow(root, file, event string) error {
	return a.start(root, services.LaunchAct, file, event)
}

func (a *App) RunScan(root string) error { return a.start(root, services.LaunchScan) }

func (a *App) start(root string, kind services.LaunchKind, args ...string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.quitting {
		return errors.New(i18n.T("app.quit.pending"))
	}
	roots, err := a.projects.List()
	if err != nil {
		return err
	}
	if !slices.Contains(roots, root) {
		return errors.New(i18n.T("app.err.unknownproject"))
	}
	return a.launcher.Start(root, kind, args...)
}

func (a *App) Workflows(root string) (services.WorkflowsView, error) {
	return a.workflows.Load(root)
}

func (a *App) WorkflowRun(root, file string) string {
	launch := a.launcher.State(root)
	var own string
	if launch.Kind == services.LaunchAct && launch.File == file {
		own = launch.RunID
	}
	return a.workflows.MatchRun(root, file, own, a.Live())
}

func (a *App) Quality(root string) (services.QualityView, error) { return a.quality.Load(root) }

func (a *App) OpenReport(id string) error {
	path, err := a.quality.ReportPath(id)
	if err != nil {
		return err
	}
	if err := a.native.Browser.OpenURL(fileURL(path)); err != nil {
		return errors.New(i18n.T("app.err.openreport", err))
	}
	return nil
}

func fileURL(path string) string {
	path = filepath.ToSlash(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path // Windows drive letter.
	}
	return (&url.URL{Scheme: "file", Path: path}).String()
}

// RevealProject opens a registered project's folder in the file manager.
func (a *App) RevealProject(root string) error {
	roots, err := a.projects.List()
	if err != nil {
		return err
	}
	if !slices.Contains(roots, root) {
		return errors.New(i18n.T("app.err.unknownproject"))
	}
	if err := a.native.Browser.OpenURL(fileURL(root)); err != nil {
		return errors.New(i18n.T("app.err.reveal", err))
	}
	return nil
}

func (a *App) Preferences() map[string]string { return a.projects.Prefs() }

// SetPreference saves a display choice and returns the strings of the active language.
func (a *App) SetPreference(key, value string) (map[string]string, error) {
	if err := a.projects.SetPref(key, value); err != nil {
		return nil, err
	}
	if key == "lang" {
		i18n.Init(value)
		a.relabel.Store(true)
		a.projectsChanged()
	}
	return services.Strings(), nil
}

func (a *App) LastProject() string { return a.projects.LastProject() }

func (a *App) SetLastProject(root string) error { return a.projects.SetLastProject(root) }

func (a *App) StopCheck(root string) error { return a.launcher.Stop(root) }
func (a *App) CanStop() bool               { return runtime.GOOS != "windows" }

func (a *App) projectsChanged() {
	select {
	case a.projectChanges <- struct{}{}:
	default:
	}
}

func (a *App) showWindow() {
	a.window.UnMinimise()
	a.window.Show()
	a.window.Focus()
}

// The native quit hook also covers keyboard shortcuts and the application menu.
// Defer the actual quit until the confirmation callback has stopped the children.
func (a *App) shouldQuit() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.quitting {
		return a.ready
	}
	if a.launcher.ActiveCount() == 0 {
		a.quitting, a.ready = true, true
		return true
	}
	if !a.asking {
		a.asking = true
		go a.confirmQuit()
	}
	return false
}

func (a *App) confirmQuit() {
	dialog := a.native.Dialog.Question().SetTitle(i18n.T("app.quit.title")).SetMessage(i18n.T("app.quit.message"))
	dialog.AddButton(i18n.T("app.quit.stop")).OnClick(func() {
		a.mu.Lock()
		a.quitting = true
		a.mu.Unlock()
		go func() {
			a.launcher.StopAll(6 * time.Second)
			a.mu.Lock()
			a.ready = true
			a.mu.Unlock()
			a.native.Quit()
		}()
	})
	dialog.AddButton(i18n.T("app.quit.cancel")).SetAsDefault().SetAsCancel().OnClick(func() {
		a.mu.Lock()
		a.asking = false
		a.mu.Unlock()
	})
	dialog.Show()
}
