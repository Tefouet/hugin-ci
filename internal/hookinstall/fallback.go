package hookinstall

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/i18n"
)

// hookNames are every client-side hook: the fallback hooks dir replaces the
// repositories' own hooks dir, so each one must chain to the repo hook.
var hookNames = []string{
	"applypatch-msg", "pre-applypatch", "post-applypatch", "pre-commit",
	"pre-merge-commit", "prepare-commit-msg", "commit-msg", "post-commit",
	"pre-rebase", "post-checkout", "post-merge", "pre-push", "post-rewrite",
	"post-index-change", "push-to-checkout", "reference-transaction",
	"fsmonitor-watchman", "sendemail-validate",
}

// stdinHooks receive data on stdin from Git.
var stdinHooks = map[string]bool{"pre-push": true, "post-rewrite": true, "reference-transaction": true}

// savedState is <DataDir>/install.json: the global core.hooksPath before install.
type savedState struct {
	HooksPath    string `json:"hooksPath"`
	HadHooksPath bool   `json:"hadHooksPath"`
}

func hooksDir(dataDir string) string  { return filepath.Join(dataDir, "hooks") }
func statePath(dataDir string) string { return filepath.Join(dataDir, "install.json") }

func samePath(configValue, dir string) bool {
	return filepath.Clean(filepath.FromSlash(configValue)) == filepath.Clean(dir)
}

// fallbackScript is the script for one hook. It runs hugin-ci (pre-commit,
// pre-push), then chains to the hook that would have run without hugin-ci:
// chainDir/<name> when the user had a global core.hooksPath (see chainDir),
// else the repository's own hook. For hooks Git feeds on stdin, the input is
// saved and fed again, line-terminated as Git sent it, to both; other hooks
// pass their stdin straight on.
func fallbackScript(name, exe, chainDir string) string {
	stdin := stdinHooks[name]
	var b strings.Builder
	b.WriteString("#!/bin/sh\n# hugin-ci fallback hook\nname=$(basename \"$0\")\n")
	if stdin {
		b.WriteString("input=$(cat)\n" +
			"feed() { [ -z \"$input\" ] || printf '%s\\n' \"$input\"; }\n")
	}
	switch name {
	case "pre-commit":
		b.WriteString(q(exe) + " hook \"$name\" \"$@\" || exit $?\n")
	case "pre-push":
		b.WriteString("feed | " + q(exe) + " hook \"$name\" \"$@\" || exit $?\n")
	}
	switch {
	case chainDir == "":
		b.WriteString("next_hook=\"$(git rev-parse --git-common-dir)/hooks/$name\"\n")
	case filepath.IsAbs(chainDir):
		b.WriteString("next_hook=" + q(chainDir) + "\"/$name\"\n")
	default:
		// Git resolves a relative core.hooksPath from where hooks run: the
		// work tree root, or the git dir in a bare repository.
		b.WriteString("next_hook=\"$(git rev-parse --show-toplevel 2>/dev/null || pwd)\"/" +
			q(chainDir) + "\"/$name\"\n")
	}
	b.WriteString("if [ -x \"$next_hook\" ]; then\n")
	if stdin {
		b.WriteString("  feed | \"$next_hook\" \"$@\"; exit $?\n")
	} else {
		b.WriteString("  exec \"$next_hook\" \"$@\"\n")
	}
	b.WriteString("fi\nexit 0\n")
	return b.String()
}

// chainDir is the hooks dir the fallback scripts chain to: the user's
// previous global core.hooksPath ("~/" expanded as Git does), or "" for the
// repository's own hooks.
func chainDir(saved savedState) string {
	p := saved.HooksPath
	if !saved.HadHooksPath || p == "" {
		return ""
	}
	if p == "~" || strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			p = filepath.Join(home, p[1:])
		}
	}
	return p
}

// fallbackExe reads the executable back from the installed pre-commit script.
func fallbackExe(dataDir string) string {
	b, err := os.ReadFile(filepath.Join(hooksDir(dataDir), "pre-commit"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasSuffix(line, ` hook "$name" "$@" || exit $?`) {
			exe, _ := unquote(line)
			return exe
		}
	}
	return ""
}

func writeErr(path string, err error) error {
	return errors.New(i18n.T("hookinstall.err.write", path, err))
}

func installFallback(ctx context.Context, dataDir, exe string) error {
	dir := hooksDir(dataDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return writeErr(dir, err)
	}
	cur, had, err := gitx.GlobalGet(ctx, "core.hooksPath")
	if err != nil {
		return configErr(err)
	}
	sp := statePath(dataDir)
	saved := savedState{HooksPath: cur, HadHooksPath: had}
	if had && samePath(cur, dir) {
		// Already ours: keep the value saved by the first install.
		prev, err := readState(sp)
		if err != nil {
			return err
		}
		saved = savedState{}
		if prev != nil {
			saved = *prev
		}
	}
	if err := writeState(sp, saved); err != nil {
		return err
	}
	next := chainDir(saved)
	for _, name := range hookNames {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(fallbackScript(name, exe, next)), 0o755); err != nil {
			return writeErr(p, err)
		}
		if err := os.Chmod(p, 0o755); err != nil { // WriteFile keeps an existing file's mode
			return writeErr(p, err)
		}
	}
	if err := gitx.GlobalSet(ctx, "core.hooksPath", filepath.ToSlash(dir)); err != nil {
		return configErr(err)
	}
	return nil
}

// readState reads install.json; a missing file is (nil, nil).
func readState(path string) (*savedState, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, errors.New(i18n.T("hookinstall.err.state", path, err))
	}
	s := &savedState{}
	if err := json.Unmarshal(b, s); err != nil {
		return nil, errors.New(i18n.T("hookinstall.err.state", path, err))
	}
	return s, nil
}

func writeState(path string, s savedState) error {
	b, err := json.Marshal(s)
	if err != nil {
		return writeErr(path, err)
	}
	if err := os.WriteFile(path, append(b, '\n'), 0o600); err != nil {
		return writeErr(path, err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return writeErr(path, err)
	}
	return nil
}

// uninstallFallback restores the saved core.hooksPath (only if it still points
// to our hooks dir) and deletes the hooks dir and install.json. Nothing
// installed is not an error.
func uninstallFallback(ctx context.Context, dataDir string) error {
	dir, sp := hooksDir(dataDir), statePath(dataDir)
	saved, err := readState(sp)
	if err != nil {
		return err
	}
	cur, had, err := gitx.GlobalGet(ctx, "core.hooksPath")
	if err != nil {
		return configErr(err)
	}
	if had && samePath(cur, dir) {
		if saved != nil && saved.HadHooksPath {
			err = gitx.GlobalSet(ctx, "core.hooksPath", saved.HooksPath)
		} else {
			err = gitx.GlobalUnset(ctx, "core.hooksPath")
		}
		if err != nil {
			return configErr(err)
		}
	}
	if err := os.RemoveAll(dir); err != nil {
		return writeErr(dir, err)
	}
	if err := os.Remove(sp); err != nil && !errors.Is(err, os.ErrNotExist) {
		return writeErr(sp, err)
	}
	return nil
}
