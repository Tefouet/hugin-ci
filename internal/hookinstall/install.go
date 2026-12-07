// Package hookinstall installs and removes the global Git hooks that run
// hugin-ci: config-based hooks (hook.<name>.*) on Git >= 2.54, a
// core.hooksPath directory of chaining scripts on older Git, or lines in one
// repository's own hooks (install --repo).
package hookinstall

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/i18n"
)

// Mode is how the global hooks are installed.
type Mode string

const (
	ModeModern   Mode = "modern"   // hook.hugin-ci-*.command (Git >= 2.54)
	ModeFallback Mode = "fallback" // global core.hooksPath = <DataDir>/hooks
	ModeNone     Mode = "none"
)

// LegacyChoice says what to do with outils-ci hooks found in the global config.
type LegacyChoice int

const (
	LegacyAsk     LegacyChoice = iota // fail with ErrLegacyPresent
	LegacyReplace                     // remove the outils-ci hooks
	LegacyKeep                        // install alongside them
)

// ErrLegacyPresent is returned by Install (LegacyAsk) when outils-ci hooks exist.
var ErrLegacyPresent = errors.New("outils-ci hooks present")

// Options configures Install and Uninstall.
type Options struct {
	Exe           string // absolute path of the hugin-ci executable
	DataDir       string // hugin-ci data dir (fallback hooks and install.json)
	Legacy        LegacyChoice
	RepoDir       string // install --repo: only touch this repository's hooks
	ForceFallback bool   // use core.hooksPath even on Git >= 2.54
}

// State describes the global installation.
type State struct {
	Mode               Mode
	Legacy             bool // outils-ci hooks are present
	GitMajor, GitMinor int
	Exe                string // executable the hooks run, "" if unknown
}

const (
	commitSection = "hook.hugin-ci-commit"
	pushSection   = "hook.hugin-ci-push"
	ownPrefix     = "hook.hugin-ci"
	legacyPrefix  = "hook.outils-ci"
)

// legacyError carries a translated message and matches ErrLegacyPresent.
type legacyError struct{ sections []string }

func (e legacyError) Error() string {
	return i18n.T("hookinstall.err.legacy", strings.Join(e.sections, ", "))
}
func (e legacyError) Unwrap() error { return ErrLegacyPresent }

func configErr(err error) error {
	return errors.New(i18n.T("hookinstall.err.config", err))
}

func modernSupported(major, minor int) bool {
	return major > 2 || (major == 2 && minor >= 54)
}

// Install installs the hooks (globally, or in o.RepoDir) and returns the
// resulting global state. Running it twice gives the same result; switching
// between modern and fallback mode undoes the other mode first.
func Install(ctx context.Context, o Options) (State, error) {
	if o.Exe == "" {
		return State{}, errors.New(i18n.T("hookinstall.err.exe"))
	}
	if o.DataDir == "" {
		return State{}, errors.New(i18n.T("hookinstall.err.datadir"))
	}
	if o.RepoDir != "" {
		if err := installRepo(ctx, o.RepoDir, o.Exe); err != nil {
			return State{}, err
		}
		return Inspect(ctx, o.DataDir)
	}
	major, minor, err := gitx.Version(ctx)
	if err != nil {
		return State{}, errors.New(i18n.T("hookinstall.err.version", err))
	}
	legacy, err := gitx.GlobalSections(ctx, legacyPrefix)
	if err != nil {
		return State{}, configErr(err)
	}
	if len(legacy) > 0 {
		switch o.Legacy {
		case LegacyAsk:
			return State{}, legacyError{legacy}
		case LegacyReplace:
			for _, s := range legacy { // only what exists: no "missing section" errors
				if err := gitx.GlobalUnsetSection(ctx, s); err != nil {
					return State{}, configErr(err)
				}
			}
		}
	}
	if modernSupported(major, minor) && !o.ForceFallback {
		if err := uninstallFallback(ctx, o.DataDir); err != nil {
			return State{}, err
		}
		err = installModern(ctx, o.Exe)
	} else {
		if err := removeModern(ctx); err != nil {
			return State{}, err
		}
		err = installFallback(ctx, o.DataDir, o.Exe)
	}
	if err != nil {
		return State{}, err
	}
	return Inspect(ctx, o.DataDir)
}

// Uninstall removes the hooks (globally, or from o.RepoDir). It is not an
// error when nothing is installed. outils-ci hooks are left alone.
func Uninstall(ctx context.Context, o Options) (State, error) {
	if o.DataDir == "" {
		return State{}, errors.New(i18n.T("hookinstall.err.datadir"))
	}
	if o.RepoDir != "" {
		if err := uninstallRepo(ctx, o.RepoDir); err != nil {
			return State{}, err
		}
		return Inspect(ctx, o.DataDir)
	}
	if err := removeModern(ctx); err != nil {
		return State{}, err
	}
	if err := uninstallFallback(ctx, o.DataDir); err != nil {
		return State{}, err
	}
	return Inspect(ctx, o.DataDir)
}

// Inspect reads the current global installation from the Git config.
func Inspect(ctx context.Context, dataDir string) (State, error) {
	st := State{Mode: ModeNone}
	var err error
	if st.GitMajor, st.GitMinor, err = gitx.Version(ctx); err != nil {
		return State{}, errors.New(i18n.T("hookinstall.err.version", err))
	}
	legacy, err := gitx.GlobalSections(ctx, legacyPrefix)
	if err != nil {
		return State{}, configErr(err)
	}
	st.Legacy = len(legacy) > 0

	cmd, ok, err := gitx.GlobalGet(ctx, commitSection+".command")
	if err != nil {
		return State{}, configErr(err)
	}
	if ok {
		st.Mode = ModeModern
		st.Exe, _ = unquote(cmd)
		return st, nil
	}
	hp, ok, err := gitx.GlobalGet(ctx, "core.hooksPath")
	if err != nil {
		return State{}, configErr(err)
	}
	if ok && dataDir != "" && samePath(hp, hooksDir(dataDir)) {
		st.Mode = ModeFallback
		st.Exe = fallbackExe(dataDir)
	}
	return st, nil
}

func installModern(ctx context.Context, exe string) error {
	for _, kv := range [][2]string{
		{commitSection + ".command", q(exe) + " hook pre-commit"},
		{commitSection + ".event", "pre-commit"},
		{pushSection + ".command", q(exe) + " hook pre-push"},
		{pushSection + ".event", "pre-push"},
	} {
		if err := gitx.GlobalSet(ctx, kv[0], kv[1]); err != nil {
			return configErr(err)
		}
	}
	return nil
}

// removeModern removes every hook.hugin-ci* section.
func removeModern(ctx context.Context) error {
	sections, err := gitx.GlobalSections(ctx, ownPrefix)
	if err != nil {
		return configErr(err)
	}
	for _, s := range sections {
		if err := gitx.GlobalUnsetSection(ctx, s); err != nil {
			return configErr(err)
		}
	}
	return nil
}

// q double-quotes an executable path for a command run by the shell
// (Git runs hook.<name>.command through sh). Forward slashes on Windows.
func q(exe string) string {
	return `"` + shEscape(filepath.ToSlash(exe)) + `"`
}

// shEscape escapes s for use inside a double-quoted sh string.
func shEscape(s string) string {
	return shReplacer.Replace(s)
}

var shReplacer = strings.NewReplacer(`\`, `\\`, `"`, `\"`, `$`, `\$`, "`", "\\`")

// unquote reads the double-quoted string that starts s (as written by q) and
// returns its content.
func unquote(s string) (string, bool) {
	if !strings.HasPrefix(s, `"`) {
		return "", false
	}
	var b strings.Builder
	for i := 1; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '"':
			return b.String(), true
		case c == '\\' && i+1 < len(s) && strings.IndexByte("\\\"$`", s[i+1]) >= 0:
			i++
			b.WriteByte(s[i])
		default:
			b.WriteByte(c)
		}
	}
	return "", false
}
