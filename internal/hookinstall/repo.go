package hookinstall

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/i18n"
)

// repoMarker ends every line that install --repo adds to a repository hook.
const repoMarker = "# hugin-ci"

// createdHook is the content of a hook file created by install --repo.
const createdHook = "#!/bin/sh\n"

var repoHooks = []string{"pre-commit", "pre-push"}

// repoHooksDir returns the repository's hooks dir: its local core.hooksPath,
// else <git-common-dir>/hooks. A global core.hooksPath is ignored.
func repoHooksDir(ctx context.Context, dir string) (string, error) {
	repo, err := gitx.Open(ctx, dir)
	if errors.Is(err, gitx.ErrNotRepo) {
		return "", errors.New(i18n.T("hookinstall.err.notrepo", dir))
	}
	if err != nil {
		return "", errors.New(i18n.T("hookinstall.err.hooksdir", dir, err))
	}
	if _, err := repo.Git(ctx, "config", "--local", "--get", "core.hooksPath"); err == nil {
		// Local wins over global, and git resolves it as hooks see it.
		out, err := repo.Git(ctx, "rev-parse", "--path-format=absolute", "--git-path", "hooks")
		if err != nil {
			return "", errors.New(i18n.T("hookinstall.err.hooksdir", dir, err))
		}
		return filepath.FromSlash(strings.TrimRight(string(out), "\r\n")), nil
	}
	out, err := repo.Git(ctx, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return "", errors.New(i18n.T("hookinstall.err.hooksdir", dir, err))
	}
	return filepath.Join(filepath.FromSlash(strings.TrimRight(string(out), "\r\n")), "hooks"), nil
}

// repoLines are the lines inserted after the shebang of a repository hook.
// pre-push saves Git's stdin, feeds it to hugin-ci, then runs the hook again
// (skipping these lines) with the same stdin for the user's own content.
func repoLines(name, exe string) []string {
	run := q(exe) + " hook " + name + ` "$@" || exit $?`
	if name != "pre-push" {
		return []string{run}
	}
	return []string{
		`if [ -z "$HUGIN_CI_CHAINED" ]; then`,
		`  hugin_ci_input=$(cat)`,
		`  hugin_ci_feed() { [ -z "$hugin_ci_input" ] || printf '%s\n' "$hugin_ci_input"; }`,
		`  hugin_ci_feed | ` + run,
		`  hugin_ci_feed | HUGIN_CI_CHAINED=1 "$0" "$@"; exit $?`,
		`fi`,
		`unset HUGIN_CI_CHAINED`,
	}
}

// stripMarked removes the lines ending in the marker, keeping the others as is.
func stripMarked(content string) string {
	var b strings.Builder
	for _, line := range strings.SplitAfter(content, "\n") {
		if !strings.HasSuffix(strings.TrimRight(line, " \t\r\n"), repoMarker) {
			b.WriteString(line)
		}
	}
	return b.String()
}

var shells = map[string]bool{"sh": true, "bash": true, "dash": true, "zsh": true, "ksh": true, "ash": true, "mksh": true}

// isShellShebang reports whether a "#!" line runs a POSIX-like shell.
func isShellShebang(line string) bool {
	f := strings.Fields(strings.TrimPrefix(line, "#!"))
	if len(f) == 0 {
		return false
	}
	interp := path.Base(filepath.ToSlash(f[0]))
	if interp == "env" && len(f) > 1 {
		interp = path.Base(f[1])
	}
	return shells[interp]
}

func installRepo(ctx context.Context, dir, exe string) error {
	hooks, err := repoHooksDir(ctx, dir)
	if err != nil {
		return err
	}
	// Prepare every file first so a refusal leaves all hooks untouched.
	type file struct {
		path    string
		content string
		mode    fs.FileMode
	}
	var files []file
	for _, name := range repoHooks {
		p := filepath.Join(hooks, name)
		content, mode := createdHook, fs.FileMode(0o755)
		if b, err := os.ReadFile(p); err == nil {
			content = stripMarked(string(b))
			if fi, err := os.Stat(p); err == nil {
				mode = fi.Mode().Perm() | 0o100 // git only runs executable hooks
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return writeErr(p, err)
		}
		insert := strings.Join(repoLines(name, exe), "  "+repoMarker+"\n") + "  " + repoMarker + "\n"
		if strings.HasPrefix(content, "#!") {
			first, rest, _ := strings.Cut(content, "\n")
			if !isShellShebang(first) {
				return errors.New(i18n.T("hookinstall.err.notshell", p, strings.TrimSpace(first)))
			}
			content = first + "\n" + insert + rest
		} else {
			content = insert + content
		}
		files = append(files, file{p, content, mode})
	}
	if err := os.MkdirAll(hooks, 0o755); err != nil {
		return writeErr(hooks, err)
	}
	for _, f := range files {
		if err := os.WriteFile(f.path, []byte(f.content), f.mode); err != nil {
			return writeErr(f.path, err)
		}
		if err := os.Chmod(f.path, f.mode); err != nil {
			return writeErr(f.path, err)
		}
	}
	return nil
}

func uninstallRepo(ctx context.Context, dir string) error {
	hooks, err := repoHooksDir(ctx, dir)
	if err != nil {
		return err
	}
	for _, name := range repoHooks {
		p := filepath.Join(hooks, name)
		b, err := os.ReadFile(p)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return writeErr(p, err)
		}
		content := stripMarked(string(b))
		if content == string(b) {
			continue
		}
		if strings.TrimSpace(content) == strings.TrimSpace(createdHook) {
			// Only the stub install created is left.
			if err := os.Remove(p); err != nil {
				return writeErr(p, err)
			}
			continue
		}
		if err := os.WriteFile(p, []byte(content), 0o755); err != nil {
			return writeErr(p, err)
		}
	}
	return nil
}

// RepoInstalled reports whether install --repo has put the hugin-ci lines in
// both the pre-commit and pre-push hooks of the repository containing dir.
func RepoInstalled(ctx context.Context, dir string) bool {
	hooks, err := repoHooksDir(ctx, dir)
	if err != nil {
		return false
	}
	for _, name := range repoHooks {
		b, err := os.ReadFile(filepath.Join(hooks, name))
		if err != nil || stripMarked(string(b)) == string(b) {
			return false
		}
	}
	return true
}
