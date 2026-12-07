// Package gitx is the Git adapter: thin wrappers over the git executable.
// Commands inherit the process environment, as production hooks rely on it.
package gitx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// ErrNotRepo is returned by Open when dir is not inside a Git repository.
var ErrNotRepo = errors.New("not a git repository")

// Repo is a Git repository. Root is the work tree, or the git dir when bare.
type Repo struct{ Root string }

// run executes git in dir and returns stdout and stderr separately.
func run(ctx context.Context, dir string, args ...string) (stdout, stderr []byte, err error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err = cmd.Run()
	return out.Bytes(), errb.Bytes(), err
}

func wrap(args []string, stderr []byte, err error) error {
	msg := strings.TrimSpace(string(stderr))
	if msg == "" {
		return fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, msg)
}

func exitCode(err error) int {
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode()
	}
	return -1
}

// Open finds the repository containing dir.
func Open(ctx context.Context, dir string) (Repo, error) {
	out, _, err := run(ctx, dir, "rev-parse", "--show-toplevel")
	if err == nil {
		return Repo{Root: filepath.FromSlash(strings.TrimSpace(string(out)))}, nil
	}
	if exitCode(err) < 0 {
		return Repo{}, fmt.Errorf("git rev-parse: %w", err) // git missing or ctx done
	}
	// Bare repositories have no work tree: use the git dir.
	if b, _, e := run(ctx, dir, "rev-parse", "--is-bare-repository"); e == nil && strings.TrimSpace(string(b)) == "true" {
		if g, _, e := run(ctx, dir, "rev-parse", "--absolute-git-dir"); e == nil {
			return Repo{Root: filepath.FromSlash(strings.TrimSpace(string(g)))}, nil
		}
	}
	return Repo{}, ErrNotRepo
}

// Git runs git in the repository root and returns stdout. The error carries stderr.
func (r Repo) Git(ctx context.Context, args ...string) ([]byte, error) {
	out, errb, err := run(ctx, r.Root, args...)
	if err != nil {
		return out, wrap(args, errb, err)
	}
	return out, nil
}

// IsBare reports whether the repository is bare.
func (r Repo) IsBare(ctx context.Context) bool {
	out, err := r.Git(ctx, "rev-parse", "--is-bare-repository")
	return err == nil && strings.TrimSpace(string(out)) == "true"
}

// Branch returns the current branch, the short sha in detached HEAD, or "".
func (r Repo) Branch(ctx context.Context) string {
	if out, err := r.Git(ctx, "symbolic-ref", "--short", "-q", "HEAD"); err == nil {
		if b := strings.TrimSpace(string(out)); b != "" {
			return b
		}
	}
	if out, err := r.Git(ctx, "rev-parse", "--short", "HEAD"); err == nil {
		return strings.TrimSpace(string(out))
	}
	return ""
}

var versionRe = regexp.MustCompile(`git version (\d+)\.(\d+)`)

// Version returns the major and minor of the installed git.
func Version(ctx context.Context) (major, minor int, err error) {
	out, errb, err := run(ctx, "", "--version")
	if err != nil {
		return 0, 0, wrap([]string{"--version"}, errb, err)
	}
	m := versionRe.FindStringSubmatch(string(out))
	if m == nil {
		return 0, 0, fmt.Errorf("unrecognised git version output: %q", strings.TrimSpace(string(out)))
	}
	major, _ = strconv.Atoi(m[1])
	minor, _ = strconv.Atoi(m[2])
	return major, minor, nil
}

// GlobalGet reads a key from the global config. A missing key is ("", false, nil).
func GlobalGet(ctx context.Context, key string) (string, bool, error) {
	args := []string{"config", "--global", "--get", key}
	out, errb, err := run(ctx, "", args...)
	if err != nil {
		if exitCode(err) == 1 {
			return "", false, nil
		}
		return "", false, wrap(args, errb, err)
	}
	return strings.TrimRight(string(out), "\r\n"), true, nil
}

// GlobalSet writes a key in the global config.
func GlobalSet(ctx context.Context, key, value string) error {
	args := []string{"config", "--global", key, value}
	if _, errb, err := run(ctx, "", args...); err != nil {
		return wrap(args, errb, err)
	}
	return nil
}

// GlobalUnsetSection removes a whole section; it is not an error if absent.
// Presence is checked first: Git's "no such section" message is translated.
func GlobalUnsetSection(ctx context.Context, section string) error {
	present, err := GlobalSections(ctx, section)
	if err != nil {
		return err
	}
	found := false
	for _, s := range present {
		found = found || s == section
	}
	if !found {
		return nil
	}
	args := []string{"config", "--global", "--remove-section", section}
	if _, errb, err := run(ctx, "", args...); err != nil {
		return wrap(args, errb, err)
	}
	return nil
}

// GlobalSections lists the distinct global config sections whose name starts
// with prefix, e.g. "hook.outils-ci" -> ["hook.outils-ci-commit", ...].
func GlobalSections(ctx context.Context, prefix string) ([]string, error) {
	args := []string{"config", "--global", "--name-only", "--get-regexp", "^" + regexp.QuoteMeta(prefix)}
	out, errb, err := run(ctx, "", args...)
	if err != nil {
		if exitCode(err) == 1 {
			return []string{}, nil // nothing matches
		}
		return nil, wrap(args, errb, err)
	}
	seen := map[string]bool{}
	sections := []string{}
	for _, name := range strings.Split(string(out), "\n") {
		name = strings.TrimRight(name, "\r")
		i := strings.LastIndex(name, ".") // last dot separates the variable name
		if i <= 0 {
			continue
		}
		s := name[:i]
		if !seen[s] {
			seen[s] = true
			sections = append(sections, s)
		}
	}
	sort.Strings(sections)
	return sections, nil
}

// GlobalUnset removes every value of a key from the global config; it is not
// an error if the key is absent.
func GlobalUnset(ctx context.Context, key string) error {
	args := []string{"config", "--global", "--unset-all", key}
	if _, errb, err := run(ctx, "", args...); err != nil {
		if exitCode(err) == 5 { // key not set
			return nil
		}
		return wrap(args, errb, err)
	}
	return nil
}
