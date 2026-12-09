package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/quality"
)

// toolLookPath finds the quality tools and their installers; tests replace it.
var toolLookPath = exec.LookPath

// installTools installs the optional quality tools missing from PATH
// (lizard, deadcode and vulture), then the security tools (gosec,
// osv-scanner, bandit, semgrep, trivy, hadolint and zizmor). Go-installed
// tools are skipped without Go, Homebrew tools without brew. It prints each
// command before running it, keeps going after a failure and reports one at
// the end. knip belongs to each project: it is only suggested, for the
// current one.
func installTools(ctx context.Context, out io.Writer) error {
	failed := false
	ran := 0
	tools := append(append([]string{}, quality.GlobalTools...), quality.SecurityTools...)
	for _, tool := range tools {
		if _, err := toolLookPath(tool); err == nil {
			continue
		}
		cmd, ok := quality.InstallCommand(tool, "", toolLookPath)
		if !ok {
			fmt.Fprintln(out, i18n.T("install.tools.nobrew", tool, quality.ToolSite(tool)))
			continue
		}
		if _, err := toolLookPath(cmd.Args[0]); err != nil {
			if quality.GoInstalled(tool) {
				fmt.Fprintln(out, i18n.T("install.tools.nogo", tool))
				continue
			}
			fmt.Fprintln(out, i18n.T("install.tools.noinstaller", tool))
			failed = true
			continue
		}
		ran++
		fmt.Fprintln(out, i18n.T("install.tools.run", tool, cmd.String()))
		if err := cmd.Run(ctx, nil, out); err != nil {
			fmt.Fprintln(out, i18n.T("install.tools.fail", tool, err))
			failed = true
			continue
		}
		if _, err := toolLookPath(tool); err != nil {
			fmt.Fprintln(out, i18n.T("install.tools.path", tool, toolDir(tool)))
		} else {
			fmt.Fprintln(out, i18n.T("install.tools.ok", tool))
		}
	}
	if ran == 0 && !failed {
		fmt.Fprintln(out, i18n.T("install.tools.none"))
	}
	suggestKnip(ctx, out)
	if failed {
		return exitCode(1)
	}
	return nil
}

// suggestKnip prints how to add knip to the current repository when it is a
// JavaScript project without it.
func suggestKnip(ctx context.Context, out io.Writer) {
	dir, err := os.Getwd()
	if err != nil {
		return
	}
	repo, err := gitx.Open(ctx, dir)
	if err != nil {
		return
	}
	if _, err := os.Stat(filepath.Join(repo.Root, "package.json")); err != nil {
		return
	}
	if _, err := os.Stat(filepath.Join(repo.Root, "node_modules", ".bin", "knip")); err == nil {
		return
	}
	cmd, _ := quality.InstallCommand("knip", repo.Root, toolLookPath)
	fmt.Fprintln(out, i18n.T("install.tools.knip", cmd.String()))
}

// toolDir names the directory a tool is installed into: go install's for
// deadcode, gosec and osv-scanner (GOBIN, else ~/go/bin), brew's own for the
// Homebrew tools, pipx's and uv's for the others.
func toolDir(tool string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "~"
	}
	if quality.BrewInstalled(tool) {
		if brew, err := toolLookPath("brew"); err == nil {
			return filepath.Dir(brew)
		}
	}
	if quality.GoInstalled(tool) {
		if gobin := os.Getenv("GOBIN"); gobin != "" {
			return gobin
		}
		return filepath.Join(home, "go", "bin")
	}
	return filepath.Join(home, ".local", "bin")
}
