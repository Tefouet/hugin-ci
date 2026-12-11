// Package doctor diagnoses the hugin-ci installation and environment.
package doctor

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Tefouet/hugin-ci/internal/act"
	"github.com/Tefouet/hugin-ci/internal/checks"
	"github.com/Tefouet/hugin-ci/internal/config"
	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/hookinstall"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/quality"
	"github.com/Tefouet/hugin-ci/internal/security"
	"github.com/Tefouet/hugin-ci/internal/toolget"
)

// Test hooks for the pinned downloads; the embedded pins decide in production.
var (
	pinnedTools = toolget.Pins
	pinFor      = toolget.PinFor
	locateTool  = toolget.Locate
	// lookTool finds a tool on PATH, then among the verified downloads.
	lookTool = toolget.LookPath(exec.LookPath)
)

// Level is the severity of a Diagnosis.
type Level string

const (
	OK    Level = "ok"
	Warn  Level = "warn"
	Info  Level = "info" // an optional suggestion, never a problem
	Error Level = "error"
)

// Diagnosis is one line of the doctor report. Fix is empty when OK.
type Diagnosis struct {
	Level   Level
	Message string
	Fix     string
}

func item(l Level, msg, fix string) Diagnosis { return Diagnosis{l, msg, fix} }

// Diagnose checks Git, the hook installation, the data dir and, when dir is
// inside a repository, the tools its detected languages need. The optional
// configDir is the OS user config dir (as for config.Load): with it, the
// user's config.yml is merged under the repository's .hugin-ci.yml; without
// it, only the repository file is read.
func Diagnose(ctx context.Context, dir, dataDir string, configDir ...string) []Diagnosis {
	return DiagnoseVerbose(ctx, false, dir, dataDir, configDir...)
}

// DiagnoseVerbose is Diagnose; with verbose, the lines of the downloaded
// tools add their license, SHA-256 and source.
func DiagnoseVerbose(ctx context.Context, verbose bool, dir, dataDir string, configDir ...string) []Diagnosis {
	var out []Diagnosis
	st, err := hookinstall.Inspect(ctx, dataDir)
	if err != nil {
		out = append(out, item(Error, i18n.T("doctor.git.err", err), i18n.T("doctor.git.err.fix")))
	} else {
		out = append(out, installItems(st)...)
	}
	repo, repoErr := gitx.Open(ctx, dir)
	if err == nil && st.Mode == hookinstall.ModeFallback && repoErr == nil {
		if v, e := repo.Git(ctx, "config", "--local", "--get", "core.hooksPath"); e == nil && len(v) > 0 {
			if hookinstall.RepoInstalled(ctx, dir) {
				out = append(out, item(OK, i18n.T("doctor.repohooks.ok", string(trimNL(v))), ""))
			} else {
				out = append(out, item(Warn, i18n.T("doctor.hookspath", string(trimNL(v))), i18n.T("doctor.hookspath.fix")))
			}
		}
	}
	out = append(out, dataDirItem(dataDir))
	if _, err := exec.LookPath("act"); err != nil {
		fix := "https://nektosact.com/installation/index.html"
		if runtime.GOOS == "darwin" {
			fix = "brew install act"
		}
		out = append(out, item(Info, i18n.T("doctor.act.missing"), fix))
	} else {
		root := dir
		if repoErr == nil {
			root = repo.Root
		}
		out = append(out, actImagesItem(root))
	}
	out = append(out, downloadedToolItems(verbose)...)
	userDir := ""
	if len(configDir) > 0 {
		userDir = configDir[0]
	}
	if d, ok := trustItem(userDir); ok {
		out = append(out, d)
	}
	if repoErr == nil {
		out = append(out, toolItems(ctx, repo, userDir)...)
	}
	return out
}

// actImagesItem says which images act runs jobs in: the ones hugin-ci pins
// by digest, or those of the user's actrc, which hugin-ci leaves alone.
func actImagesItem(root string) Diagnosis {
	home, _ := os.UserHomeDir()
	configDir, _ := os.UserConfigDir()
	if _, fromActrc := act.Platforms(root, home, configDir, os.Getenv("XDG_CONFIG_HOME"), fileExists); fromActrc {
		return item(Info, i18n.T("doctor.act.images.actrc"), "")
	}
	return item(OK, i18n.T("doctor.act.images.pinned"), "")
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// trustItem reports the repository commands approval mode of the user
// config. "warn" gets a suggestion: "ask" blocks a push from a repository the
// user never approved, which matters to anyone cloning other people's code.
func trustItem(userDir string) (Diagnosis, bool) {
	cfg, err := config.Load("", userDir)
	if err != nil {
		return Diagnosis{}, false // the config error is reported with the tools
	}
	switch cfg.Hooks.Trust {
	case "ask":
		return item(OK, i18n.T("doctor.trust.ok"), ""), true
	case "warn":
		return item(Info, i18n.T("doctor.trust.ask"), "hooks: { trust: ask }"), true
	}
	return Diagnosis{}, false
}

// downloadedToolItems reports the pinned tools downloaded for this platform:
// verified ones, and those whose file no longer matched its pin (Locate
// removes them). A tool that was never downloaded says nothing here.
func downloadedToolItems(verbose bool) []Diagnosis {
	var out []Diagnosis
	for _, p := range pinnedTools() {
		pin, asset, ok := pinFor(p.Tool)
		if !ok {
			continue
		}
		switch _, st := locateTool(p.Tool); st {
		case toolget.OK:
			if verbose {
				out = append(out, item(OK, i18n.T("doctor.download.ok.verbose", pin.Tool, pin.Version, pin.License, asset.BinarySHA256, asset.URL), ""))
			} else {
				out = append(out, item(OK, i18n.T("doctor.download.ok", pin.Tool, pin.Version), ""))
			}
		case toolget.Mismatch:
			out = append(out, item(Warn, i18n.T("doctor.download.mismatch", pin.Tool, pin.Version), i18n.T("doctor.download.mismatch.fix")))
		}
	}
	return out
}

// pinned reports whether tool has a pin for this platform.
func pinned(tool string) bool {
	_, _, ok := pinFor(tool)
	return ok
}

func trimNL(b []byte) []byte {
	for len(b) > 0 && (b[len(b)-1] == '\n' || b[len(b)-1] == '\r') {
		b = b[:len(b)-1]
	}
	return b
}

func installItems(st hookinstall.State) []Diagnosis {
	var out []Diagnosis
	if st.GitMajor < 2 || (st.GitMajor == 2 && st.GitMinor < 54) {
		out = append(out, item(Warn, i18n.T("doctor.git.old", st.GitMajor, st.GitMinor), i18n.T("doctor.git.old.fix")))
	} else {
		out = append(out, item(OK, i18n.T("doctor.git.ok", st.GitMajor, st.GitMinor), ""))
	}
	switch st.Mode {
	case hookinstall.ModeModern:
		out = append(out, item(OK, i18n.T("doctor.mode.modern"), ""))
	case hookinstall.ModeFallback:
		out = append(out, item(OK, i18n.T("doctor.mode.fallback"), ""))
	default:
		out = append(out, item(Error, i18n.T("doctor.mode.none"), i18n.T("doctor.mode.none.fix")))
	}
	if st.Mode != hookinstall.ModeNone && st.Exe != "" {
		if _, err := os.Stat(st.Exe); errors.Is(err, fs.ErrNotExist) {
			out = append(out, item(Error, i18n.T("doctor.exe.missing", st.Exe), i18n.T("doctor.exe.missing.fix")))
		}
	}
	if st.Legacy && st.Mode != hookinstall.ModeNone {
		out = append(out, item(Warn, i18n.T("doctor.legacy"), i18n.T("doctor.legacy.fix")))
	}
	return out
}

// dataDirItem creates the data dir if needed and test-writes a file in it.
func dataDirItem(dataDir string) Diagnosis {
	fail := func(err error) Diagnosis {
		return item(Error, i18n.T("doctor.data.err", dataDir, err), i18n.T("doctor.data.err.fix", dataDir))
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return fail(err)
	}
	f, err := os.CreateTemp(dataDir, ".doctor-*")
	if err != nil {
		return fail(err)
	}
	name := f.Name()
	werr := func() error {
		defer os.Remove(name)
		if _, err := f.WriteString("ok"); err != nil {
			f.Close()
			return err
		}
		return f.Close()
	}()
	if werr != nil {
		return fail(werr)
	}
	return item(OK, i18n.T("doctor.data.ok", dataDir), "")
}

func toolItems(ctx context.Context, repo gitx.Repo, configDir string) []Diagnosis {
	cfg, err := config.Load(repo.Root, configDir)
	if err != nil {
		return []Diagnosis{item(Warn, i18n.T("doctor.config.err", err), i18n.T("doctor.config.err.fix"))}
	}
	var out []Diagnosis
	for _, req := range checks.Requirements(repo, cfg) {
		for _, tool := range req.Tools {
			if req.CheckID == "node" && !checks.ManagerSupported(tool) {
				out = append(out, item(Warn, i18n.T("doctor.node.unsupported", tool), i18n.T("doctor.node.unsupported.fix")))
			} else if findTool(repo.Root, tool) {
				out = append(out, item(OK, i18n.T("doctor.tool.ok", req.CheckID, tool), ""))
			} else {
				out = append(out, item(Warn, i18n.T("doctor.tool.missing", req.CheckID, tool), i18n.T("doctor.tool.missing.fix", tool)))
			}
		}
	}
	out = append(out, qualityToolItems(ctx, repo, cfg)...)
	return append(out, securityToolItems(ctx, repo)...)
}

// qualityToolHints says what each optional quality tool enables. doctor only
// suggests the install command; `hugin-ci install --tools` runs it.
var qualityToolHints = map[string]string{
	"lizard":   "doctor.quality.lizard",
	"deadcode": "doctor.quality.deadcode",
	"knip":     "doctor.quality.knip",
	"vulture":  "doctor.quality.vulture",
}

// qualityToolItems suggests the optional quality tools that apply to the
// repository and are missing. Nothing is suggested when the gate is disabled.
func qualityToolItems(ctx context.Context, repo gitx.Repo, cfg config.Config) []Diagnosis {
	if cfg.Disabled["quality"] {
		return nil
	}
	tracked, _ := quality.TrackedFiles(ctx, repo)
	var out []Diagnosis
	for _, tool := range quality.MissingTools(repo.Root, tracked, cfg.Quality, exec.LookPath) {
		fix := quality.InstallHint(tool, repo.Root, exec.LookPath)
		out = append(out, item(Info, i18n.T("doctor.quality.missing", tool, i18n.T(qualityToolHints[tool])), fix))
	}
	return out
}

// lockfiles are the dependency lockfiles and manifests the vulnerability
// and license scanners read; requirements*.txt are matched apart.
var lockfiles = map[string]bool{
	"package-lock.json": true, "pnpm-lock.yaml": true, "yarn.lock": true,
	"go.sum": true, "Cargo.lock": true, "poetry.lock": true,
	"uv.lock": true, "Pipfile.lock": true,
}

func isLockfile(p string) bool {
	base := path.Base(p)
	return lockfiles[base] || (strings.HasPrefix(base, "requirements") && strings.HasSuffix(base, ".txt"))
}

// securityToolsFor lists the security tools that apply to the repository:
// hadolint for a tracked Dockerfile, zizmor for GitHub Actions workflows,
// gosec for a Go module, bandit for tracked Python files, osv-scanner (or
// Trivy) for a lockfile, Trivy for Dockerfiles, IaC and licenses.
func securityToolsFor(root string, tracked []string) map[string]bool {
	applies := map[string]bool{}
	lockfile := false
	for _, f := range tracked {
		switch {
		case security.IsDockerfile(f):
			applies["hadolint"] = true
		case strings.EqualFold(path.Ext(f), ".py"):
			applies["bandit"] = true
		case isLockfile(f):
			lockfile = true
		}
	}
	if st, err := os.Stat(filepath.Join(root, ".github", "workflows")); err == nil && st.IsDir() {
		applies["zizmor"] = true
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err == nil {
		applies["gosec"] = true
	}
	if lockfile || security.HasIaC(root, tracked) {
		applies["trivy"] = true
	}
	if lockfile {
		applies["osv-scanner"] = true
	}
	return applies
}

// securityToolItems suggests the security tools that apply to the
// repository and are missing, whatever the quality gate's setting, and
// where the ones found in PATH are.
// osv-scanner is not suggested when Trivy, which also finds vulnerable
// dependencies, is installed.
func securityToolItems(ctx context.Context, repo gitx.Repo) []Diagnosis {
	tracked, _ := quality.TrackedFiles(ctx, repo)
	applies := securityToolsFor(repo.Root, tracked)
	var out []Diagnosis
	for _, tool := range quality.SecurityTools {
		if !applies[tool] {
			continue
		}
		if path, err := exec.LookPath(tool); err == nil {
			// A verified download has its own line already.
			if _, st := locateTool(tool); st != toolget.OK || !pinned(tool) {
				out = append(out, item(OK, i18n.T("doctor.tool.path", tool, path), ""))
			}
			continue
		}
		if _, err := lookTool(tool); err == nil {
			continue // a verified download, listed by downloadedToolItems
		}
		if tool == "osv-scanner" {
			if _, err := lookTool("trivy"); err == nil {
				continue
			}
		}
		fix := quality.InstallHint(tool, repo.Root, exec.LookPath)
		out = append(out, item(Info, i18n.T("doctor.security.missing", tool, i18n.T("doctor.security."+tool)), fix))
	}
	return out
}

// findTool looks for the tool as the checks run it: ruff and pytest in the
// project's virtualenv first, then PATH.
func findTool(root, tool string) bool {
	if tool == "ruff" || tool == "pytest" {
		if _, ok := checks.VenvBinary(root, tool); ok {
			return true
		}
	}
	_, err := exec.LookPath(tool)
	return err == nil
}
