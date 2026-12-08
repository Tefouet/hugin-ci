// Package doctor diagnoses the hugin-ci installation and environment.
package doctor

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"runtime"

	"github.com/Tefouet/hugin-ci/internal/checks"
	"github.com/Tefouet/hugin-ci/internal/config"
	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/hookinstall"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/quality"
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
	}
	if repoErr == nil {
		userDir := ""
		if len(configDir) > 0 {
			userDir = configDir[0]
		}
		out = append(out, toolItems(ctx, repo, userDir)...)
	}
	return out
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
	return append(out, qualityToolItems(ctx, repo, cfg)...)
}

// qualityToolHints says what each optional quality tool enables and how to
// get it. hugin-ci never installs them.
var qualityToolHints = map[string]struct{ enables, fix string }{
	"lizard":   {"doctor.quality.lizard", "pipx install lizard"},
	"deadcode": {"doctor.quality.deadcode", "go install golang.org/x/tools/cmd/deadcode@latest"},
	"knip":     {"doctor.quality.knip", "npm install --save-dev knip"},
	"vulture":  {"doctor.quality.vulture", "pipx install vulture"},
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
		h := qualityToolHints[tool]
		out = append(out, item(Info, i18n.T("doctor.quality.missing", tool, i18n.T(h.enables)), h.fix))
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
