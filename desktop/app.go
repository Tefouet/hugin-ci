package main

import (
	"context"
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
	"github.com/Tefouet/hugin-ci/internal/act"
	"github.com/Tefouet/hugin-ci/internal/failsum"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/notify"
	"github.com/Tefouet/hugin-ci/internal/paths"
	"github.com/Tefouet/hugin-ci/internal/record"
	"github.com/Tefouet/hugin-ci/internal/storage"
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
	security       *services.Security
	trust          *services.Trust
	projects       *services.Projects
	storage        *storage.Storage
	launcher       *services.Launcher
	env            []string // the children's environment, with the login PATH
	installing     sync.Map // tool names being installed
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
		storage:        storage.New(dataDir, record.PIDAlive),
		quality:        services.NewQuality(dataDir),
		security:       services.NewSecurity(dataDir),
		trust:          services.NewTrust(dataDir, userConfigDir()),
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
	a.env = env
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

// userConfigDir is the OS user config dir the CLI reads config.yml from, ""
// when unknown.
func userConfigDir() string {
	dir, err := paths.ConfigDir()
	if err != nil {
		return ""
	}
	return dir
}

// TrustPending lists the repository commands a blocked push waits for.
func (a *App) TrustPending(root string) (services.TrustView, error) { return a.trust.Pending(root) }

// ApproveCommands approves the repository commands of root that TrustPending
// showed (their fingerprint), as hugin-ci trust does; it refuses when they
// changed since.
func (a *App) ApproveCommands(root, fingerprint string) error {
	return a.trust.Approve(root, fingerprint)
}

func (a *App) HistoryPage(result, search string, after *record.Cursor) (services.HistoryPage, error) {
	return a.history.Page(result, search, after)
}

func (a *App) Detail(id string) (services.RunDetail, error) { return a.history.Detail(id) }

func (a *App) Log(id string, offset int64) (services.LogChunk, error) {
	return a.history.Log(id, offset)
}

// LogTail returns the last lines of a run's log, for a failure summary.
func (a *App) LogTail(id string) ([]string, error) { return a.history.LogTail(id, 14) }

// Steps returns the step tree of a workflow run, for the step-by-step view.
func (a *App) Steps(id string) (services.StepsView, error) { return a.history.Steps(id) }

// ExportLog asks where to save a run's full log and writes it there. It
// returns the saved path, or "" when the user cancelled.
func (a *App) ExportLog(id string) (string, error) {
	detail, err := a.history.Detail(id)
	if err != nil {
		return "", err
	}
	dest, err := a.native.Dialog.SaveFile().AttachToWindow(a.window).
		SetMessage(i18n.T("app.log.export")).SetButtonText(i18n.T("app.log.exportbutton")).
		SetFilename(services.LogExportName(detail.Row)).CanCreateDirectories(true).
		PromptForSingleSelection()
	if err != nil {
		return "", errors.New(i18n.T("app.err.export", err))
	}
	if dest == "" {
		return "", nil
	}
	return dest, a.history.ExportLog(id, dest)
}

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
	return a.start(root, services.LaunchAct, file, event, a.projects.Runner(root), "", a.offlineArg(root))
}

// RunWorkflowJob runs one job of a workflow, with the jobs it needs.
func (a *App) RunWorkflowJob(root, file, event, job string) error {
	return a.start(root, services.LaunchAct, file, event, a.projects.Runner(root), job, a.offlineArg(root))
}

func (a *App) offlineArg(root string) string {
	if a.projects.ActOffline(root) {
		return services.OfflineArg
	}
	return ""
}

// ActOffline tells whether the project's workflow runs cut the jobs' network.
func (a *App) ActOffline(root string) bool { return a.projects.ActOffline(root) }

// SetActOffline turns the network cut-off of the project's workflow runs on
// or off.
func (a *App) SetActOffline(root string, on bool) error { return a.projects.SetActOffline(root, on) }

// PurgePackageCache removes the dependencies kept between workflow runs
// (the Docker volume hugin-ci-packages); the next run downloads them again.
func (a *App) PurgePackageCache() error {
	return purgeError(act.PurgePackageCache(a.native.Context()))
}

// StorageView measures what hugin-ci and act keep between runs.
func (a *App) StorageView() (storage.View, error) { return a.storage.View() }

// PurgeStorage empties one item of the Storage screen.
func (a *App) PurgeStorage(item string) error { return a.storage.Purge(a.native.Context(), item) }

// purgeError says in the app's words that a running job holds the cache.
func purgeError(err error) error {
	if errors.Is(err, act.ErrInUse) {
		return errors.New(i18n.T("app.workflow.cache.inuse"))
	}
	return err
}

// BusyPorts lists the host ports a workflow publishes that something on this
// machine already holds, with who holds them and how to free them. On the
// host runner no container publishes a port: the list is empty.
func (a *App) BusyPorts(root, file string) ([]act.PortUse, error) {
	if a.projects.Runner(root) == services.RunnerHost {
		return []act.PortUse{}, nil
	}
	w, err := act.LoadWorkflow(root, file)
	if err != nil {
		return nil, err
	}
	uses := act.BusyPorts(a.native.Context(), w.HostPorts())
	if uses == nil {
		uses = []act.PortUse{}
	}
	return uses, nil
}

// CopyText puts text on the clipboard; false when the system refused it.
func (a *App) CopyText(text string) bool { return a.native.Clipboard.SetText(text) }

// ActRunner tells where a project's workflows run: "docker" or "host".
func (a *App) ActRunner(root string) string { return a.projects.Runner(root) }

// SetActRunner chooses where a project's workflows run: "docker" or "host".
func (a *App) SetActRunner(root, runner string) error { return a.projects.SetRunner(root, runner) }

// RunScan scans a project with the profile chosen for it, if any, and with
// the security part when its switch is on.
func (a *App) RunScan(root string) error {
	args := []string{a.projects.ScanProfile(root)}
	if a.projects.ScanSecurity(root) {
		args = append(args, services.SecurityArg)
	}
	return a.start(root, services.LaunchScan, args...)
}

// ScanProgress is the phase-by-phase progress of the project's scan, kept
// after it ends until the next launch.
func (a *App) ScanProgress(root string) services.ScanProgressView {
	return a.launcher.ScanProgress(root)
}

// ScanSecurity tells whether the window's scans of a project include the
// security part.
func (a *App) ScanSecurity(root string) bool { return a.projects.ScanSecurity(root) }

// SetScanSecurity turns the security part of a project's scans on or off.
func (a *App) SetScanSecurity(root string, on bool) error {
	return a.projects.SetScanSecurity(root, on)
}

// Security returns the last scan of a project that has a security part.
func (a *App) Security(root string) (services.SecurityView, error) { return a.security.Load(root) }

// ScanProfile tells the scan profile chosen for a project: "" keeps its
// scan.profile, otherwise "quick", "full" or "release".
func (a *App) ScanProfile(root string) string { return a.projects.ScanProfile(root) }

// SetScanProfile chooses the scan profile of a project; "" forgets it.
func (a *App) SetScanProfile(root, profile string) error {
	return a.projects.SetScanProfile(root, profile)
}

// InstallTool installs an optional tool a scan said was missing, for a known
// project: lizard, deadcode, vulture and the security scanners for the user,
// knip in the project. It returns when the installer ends; the next scan measures it.
func (a *App) InstallTool(root, tool string) error {
	roots, err := a.projects.List()
	if err != nil {
		return err
	}
	if !slices.Contains(roots, root) {
		return errors.New(i18n.T("app.err.unknownproject"))
	}
	if _, busy := a.installing.LoadOrStore(tool, true); busy {
		return nil
	}
	defer a.installing.Delete(tool)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	return services.InstallTool(ctx, tool, root, a.env)
}

// OpenSource opens a file a scan reported, relative to a known project, with
// the system's default application for it.
func (a *App) OpenSource(root, file string) error {
	roots, err := a.projects.List()
	if err != nil {
		return err
	}
	if !slices.Contains(roots, root) {
		return errors.New(i18n.T("app.err.unknownproject"))
	}
	path, err := services.SourcePath(root, file)
	if err != nil {
		return err
	}
	if err := a.native.Browser.OpenURL(fileURL(path)); err != nil {
		return errors.New(i18n.T("app.err.opensource", err))
	}
	return nil
}

// Failure says why a run failed. Rows hold the project's base name, so the
// root that resolves absolute log paths is found among the known projects and
// left empty when none or several share that name.
func (a *App) Failure(id string) (failsum.Summary, error) {
	root := ""
	if run, err := a.history.Detail(id); err == nil {
		roots, err := a.projects.List()
		if err != nil {
			return failsum.Summary{}, err
		}
		var match []string
		for _, r := range roots {
			if filepath.Base(r) == run.Row.Project {
				match = append(match, r)
			}
		}
		if len(match) == 1 {
			root = match[0]
		}
	}
	return a.history.Failure(id, root)
}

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

// RevealFile shows, in the file manager, the folder of the SBOM of a
// project's last security scan. It refuses any other path.
func (a *App) RevealFile(root, path string) error {
	roots, err := a.projects.List()
	if err != nil {
		return err
	}
	if !slices.Contains(roots, root) {
		return errors.New(i18n.T("app.err.unknownproject"))
	}
	view, err := a.security.Load(root)
	if err != nil {
		return err
	}
	if path == "" || path != view.SBOM || !view.SBOMExists {
		return errors.New(i18n.T("app.err.revealfile"))
	}
	if err := a.native.Browser.OpenURL(fileURL(filepath.Dir(path))); err != nil {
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
