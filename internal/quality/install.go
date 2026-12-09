package quality

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Tefouet/hugin-ci/internal/toolget"
)

// GlobalTools are the optional quality tools installed once per machine, in
// the order the gate looks for them. knip is installed per project.
var GlobalTools = []string{"lizard", "deadcode", "vulture"}

// SecurityTools are the optional security scanners installed once per
// machine by `install --tools`, after the quality tools.
var SecurityTools = []string{"gosec", "osv-scanner", "bandit", "semgrep", "trivy", "hadolint", "zizmor"}

// toolSites is where to get a security tool when there is no installer.
var toolSites = map[string]string{
	"trivy":       "https://trivy.dev",
	"hadolint":    "https://github.com/hadolint/hadolint",
	"zizmor":      "https://docs.zizmor.sh",
	"osv-scanner": "https://google.github.io/osv-scanner",
	"gosec":       "https://github.com/securego/gosec",
	"bandit":      "https://bandit.readthedocs.io",
	"semgrep":     "https://semgrep.dev",
}

// ToolSite is the web site of a security tool, "" for another tool.
func ToolSite(tool string) string { return toolSites[tool] }

// goInstalls are the tools installed with go install, by module path.
var goInstalls = map[string]string{
	"deadcode":    "golang.org/x/tools/cmd/deadcode",
	"gosec":       "github.com/securego/gosec/v2/cmd/gosec",
	"osv-scanner": "github.com/google/osv-scanner/v2/cmd/osv-scanner",
}

// deadcodeVersion is the golang.org/x/tools tag deadcode is installed at.
const deadcodeVersion = "0.53.0"

// goFallbackVersions are the versions go install uses for a tool that has no
// pinned download on this platform (gosec, osv-scanner).
var goFallbackVersions = map[string]string{
	"gosec":       "2.30.0",
	"osv-scanner": "2.7.1",
}

// pipVersions are the versions pipx and uv install, so that an install is
// reproducible and never takes whatever is newest.
var pipVersions = map[string]string{
	"lizard":  "1.26.1",
	"vulture": "2.16",
	"bandit":  "1.9.4",
	"semgrep": "1.189.0",
}

// Test hooks: the embedded pins say which tools can be downloaded.
var (
	pinFor       = toolget.PinFor
	downloadable = toolget.Downloadable
)

// goModule is the module path of a go-installed tool at its pinned version.
func goModule(tool string) string {
	version := goFallbackVersions[tool]
	switch tool {
	case "deadcode":
		version = deadcodeVersion
	default:
		if pin, _, ok := pinFor(tool); ok && pin.Version != "" {
			version = strings.TrimPrefix(pin.Version, "v")
		}
	}
	return goInstalls[tool] + "@v" + version
}

// GoInstalled reports whether tool is installed with go install.
func GoInstalled(tool string) bool { _, ok := goInstalls[tool]; return ok }

// BrewInstalled reports whether tool is installed with Homebrew.
func BrewInstalled(tool string) bool {
	return tool == "trivy" || tool == "hadolint" || tool == "zizmor"
}

// InstallCmd is how to install one optional quality tool: a program and its
// arguments, run in Dir when Dir is not empty. It never goes through a shell.
type InstallCmd struct {
	Tool string
	Dir  string
	Args []string
}

// InstallCommand says how to install tool for the project at root. lizard,
// vulture, bandit and semgrep use pipx when it is found, else uv, else pipx
// as the suggestion; deadcode, gosec and osv-scanner use go install; trivy,
// hadolint and zizmor use Homebrew, only when brew is found; knip is added to
// the project with its package manager. Versions are pinned: go install
// tool@vX, pipx install tool==X. It returns false for an unknown tool
// and for a Homebrew tool without brew: ToolSite then says where to get it.
func InstallCommand(tool, root string, lookPath func(string) (string, error)) (InstallCmd, bool) {
	found := func(name string) bool { _, err := lookPath(name); return err == nil }
	switch tool {
	case "lizard", "vulture", "bandit", "semgrep":
		if !found("pipx") && found("uv") {
			return InstallCmd{Tool: tool, Args: []string{"uv", "tool", "install", tool + "==" + pipVersions[tool]}}, true
		}
		return InstallCmd{Tool: tool, Args: []string{"pipx", "install", tool + "==" + pipVersions[tool]}}, true
	case "deadcode", "gosec", "osv-scanner":
		return InstallCmd{Tool: tool, Args: []string{"go", "install", goModule(tool)}}, true
	case "trivy", "hadolint", "zizmor":
		if !found("brew") {
			return InstallCmd{Tool: tool}, false
		}
		return InstallCmd{Tool: tool, Args: []string{"brew", "install", tool}}, true
	case "knip":
		has := func(name string) bool { return exists(filepath.Join(root, name)) }
		args := []string{"npm", "install", "--save-dev", "knip"}
		switch {
		case has("pnpm-lock.yaml") && has("pnpm-workspace.yaml"):
			args = []string{"pnpm", "add", "-D", "-w", "knip"}
		case has("pnpm-lock.yaml"):
			args = []string{"pnpm", "add", "-D", "knip"}
		case has("yarn.lock"):
			args = []string{"yarn", "add", "-D", "knip"}
		case has("bun.lock") || has("bun.lockb"):
			args = []string{"bun", "add", "-d", "knip"}
		}
		return InstallCmd{Tool: tool, Dir: root, Args: args}, true
	}
	return InstallCmd{}, false
}

// InstallToolsCommand downloads and verifies the pinned tools.
const InstallToolsCommand = "hugin-ci install --tools"

// InstallHint says how to get tool: `hugin-ci install --tools` when a pinned
// download exists for this platform, else the installer command, else the
// tool's site ("" for a tool without one).
func InstallHint(tool, root string, lookPath func(string) (string, error)) string {
	if downloadable(tool) {
		return InstallToolsCommand
	}
	if cmd, ok := InstallCommand(tool, root, lookPath); ok {
		return cmd.String()
	}
	return ToolSite(tool)
}

// String is the command as a user would type it in a shell.
func (c InstallCmd) String() string {
	line := strings.Join(c.Args, " ")
	if c.Dir == "" {
		return line
	}
	return "cd " + shellQuote(c.Dir) + " && " + line
}

// ErrNoInstaller says the program that installs a tool is not found.
var ErrNoInstaller = errors.New("installer not found")

// Run installs the tool, writing the installer's output to out. env is the
// environment of the installer; nil keeps the current one. A missing
// installer is an error that wraps ErrNoInstaller.
func (c InstallCmd) Run(ctx context.Context, env []string, out io.Writer) error {
	if len(c.Args) == 0 {
		return fmt.Errorf("%s: %w", c.Tool, ErrNoInstaller)
	}
	program, err := lookIn(c.Args[0], env)
	if err != nil {
		return fmt.Errorf("%s: %w", c.Args[0], ErrNoInstaller)
	}
	cmd := exec.CommandContext(ctx, program, c.Args[1:]...)
	cmd.Dir = c.Dir
	cmd.Env = env
	cmd.Stdout, cmd.Stderr = out, out
	return cmd.Run()
}

// lookIn finds name in the PATH of env, or in the current PATH when env is
// nil or has none.
func lookIn(name string, env []string) (string, error) {
	for _, entry := range env {
		if path, ok := strings.CutPrefix(entry, "PATH="); ok {
			for _, dir := range filepath.SplitList(path) {
				candidate := filepath.Join(dir, name)
				if runtime.GOOS == "windows" {
					if p, err := exec.LookPath(candidate); err == nil {
						return p, nil
					}
					continue
				}
				if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() && info.Mode()&0o111 != 0 {
					return candidate, nil
				}
			}
			return "", exec.ErrNotFound
		}
	}
	return exec.LookPath(name)
}

func shellQuote(s string) string {
	if runtime.GOOS == "windows" {
		return `/d "` + s + `"`
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
