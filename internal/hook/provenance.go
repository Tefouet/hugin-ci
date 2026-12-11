package hook

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Tefouet/hugin-ci/internal/act"
	"github.com/Tefouet/hugin-ci/internal/checks"
	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/record"
	"github.com/Tefouet/hugin-ci/internal/toolget"
)

// Test hooks for the verified downloads.
var (
	locateDownloaded = toolget.Locate
	pinnedVersion    = func(tool string) string {
		p, _, _ := toolget.PinFor(tool)
		return p.Version
	}
)

const (
	toolVersionTimeout = 3 * time.Second
	toolVersionMax     = 80 // runes
)

// versionArgs are the arguments that print a tool's version, when not
// --version.
var versionArgs = map[string][]string{"go": {"version"}}

// toolUses lists, for each requirement, the tool found with its version and
// source, in order. A tool that is not found is left out. The versions are
// read in parallel, each within 3 seconds; a downloaded tool takes its pinned
// version and is not run.
func toolUses(ctx context.Context, root string, reqs []checks.Requirement) []record.ToolUse {
	var uses []record.ToolUse
	var paths []string
	seen := map[string]bool{}
	for _, req := range reqs {
		for _, tool := range req.Tools {
			if seen[req.CheckID+"\x00"+tool] {
				continue
			}
			seen[req.CheckID+"\x00"+tool] = true
			path, source := locateTool(root, tool)
			if source == "" {
				continue
			}
			u := record.ToolUse{Check: req.CheckID, Tool: tool, Source: source}
			if source == "downloaded" {
				u.Version = pinnedVersion(tool)
				path = ""
			}
			uses = append(uses, u)
			paths = append(paths, path)
		}
	}
	var wg sync.WaitGroup
	for i, path := range paths {
		if path == "" {
			continue
		}
		wg.Go(func() { uses[i].Version = toolVersion(ctx, root, path, uses[i].Tool) })
	}
	wg.Wait()
	return uses
}

// locateTool finds tool as the checks do: the project (a virtualenv,
// node_modules/.bin), the PATH, then a verified download.
func locateTool(root, tool string) (path, source string) {
	if p, ok := checks.VenvBinary(root, tool); ok {
		return p, "project"
	}
	if p, err := exec.LookPath(filepath.Join(root, "node_modules", ".bin", tool)); err == nil {
		return p, "project"
	}
	if p, err := exec.LookPath(tool); err == nil {
		if rel, err := filepath.Rel(root, p); err == nil && !strings.HasPrefix(rel, "..") {
			return p, "project"
		}
		return p, "path"
	}
	if p, st := locateDownloaded(tool); st == toolget.OK {
		return p, "downloaded"
	}
	return "", ""
}

// toolVersion is the first non-empty line the tool prints for its version,
// cut to 80 runes; "" on error or after 3 seconds.
func toolVersion(ctx context.Context, root, path, tool string) string {
	ctx, cancel := context.WithTimeout(ctx, toolVersionTimeout)
	defer cancel()
	args, ok := versionArgs[tool]
	if !ok {
		args = []string{"--version"}
	}
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Dir = root
	cmd.Env = checks.CleanEnv(os.Environ())
	cmd.WaitDelay = time.Second
	out, err := cmd.CombinedOutput()
	if err != nil || ctx.Err() != nil {
		return ""
	}
	for _, line := range strings.Split(string(bytes.TrimSpace(out)), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			if r := []rune(line); len(r) > toolVersionMax {
				line = string(r[:toolVersionMax])
			}
			return line
		}
	}
	return ""
}

// runInfo is what a run of repo checks: HEAD, whether the working tree has
// changes (untracked files included: the checks read them), this version.
func runInfo(ctx context.Context, repo gitx.Repo, version string) record.Info {
	head, _ := repo.Git(ctx, "rev-parse", "HEAD")
	status, err := repo.Git(ctx, "--no-optional-locks", "status", "--porcelain")
	return record.Info{
		Commit:  strings.TrimSpace(string(head)),
		Dirty:   err == nil && len(bytes.TrimSpace(status)) > 0,
		Version: version,
	}
}

// actTools are the images and the act binary of a workflow run.
func actTools(ctx context.Context, root string, host bool) []record.ToolUse {
	var uses []record.ToolUse
	if !host {
		home, _ := os.UserHomeDir()
		configDir, _ := os.UserConfigDir()
		ps, fromActrc := act.Platforms(root, home, configDir, os.Getenv("XDG_CONFIG_HOME"), fileExists)
		if fromActrc {
			uses = append(uses, record.ToolUse{Check: "act", Tool: "actrc", Source: "actrc"})
		}
		for _, p := range ps {
			uses = append(uses, record.ToolUse{Check: "act", Tool: p.Label, Version: p.Image, Source: "pinned"})
		}
	}
	return append(uses, toolUses(ctx, root, []checks.Requirement{{CheckID: "act", Tools: []string{"act"}}})...)
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
