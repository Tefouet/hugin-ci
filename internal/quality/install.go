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
)

// GlobalTools are the optional quality tools installed once per machine, in
// the order the gate looks for them. knip is installed per project.
var GlobalTools = []string{"lizard", "deadcode", "vulture"}

// InstallCmd is how to install one optional quality tool: a program and its
// arguments, run in Dir when Dir is not empty. It never goes through a shell.
type InstallCmd struct {
	Tool string
	Dir  string
	Args []string
}

// InstallCommand says how to install tool for the project at root. lizard and
// vulture use pipx when it is found, else uv, else pipx as the suggestion;
// deadcode uses go install; knip is added to the project with its package
// manager. It returns false for an unknown tool.
func InstallCommand(tool, root string, lookPath func(string) (string, error)) (InstallCmd, bool) {
	found := func(name string) bool { _, err := lookPath(name); return err == nil }
	switch tool {
	case "lizard", "vulture":
		if !found("pipx") && found("uv") {
			return InstallCmd{Tool: tool, Args: []string{"uv", "tool", "install", tool}}, true
		}
		return InstallCmd{Tool: tool, Args: []string{"pipx", "install", tool}}, true
	case "deadcode":
		return InstallCmd{Tool: tool, Args: []string{"go", "install", "golang.org/x/tools/cmd/deadcode@latest"}}, true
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
