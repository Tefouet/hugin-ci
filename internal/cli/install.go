package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Tefouet/hugin-ci/internal/hookinstall"
	"github.com/Tefouet/hugin-ci/internal/i18n"
)

// isTerminal reports whether stdin is an interactive terminal; tests replace it.
var isTerminal = func() bool {
	st, err := os.Stdin.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

func newInstallCmd() *cobra.Command {
	var repo, replace, keep, fallback, tools bool
	c := &cobra.Command{
		Use:   "install",
		Short: i18n.T("install.short"),
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if replace && keep {
				return errors.New(i18n.T("install.err.bothflags"))
			}
			if repo && fallback {
				return errors.New(i18n.T("install.err.repofallback"))
			}
			o, err := installOptions(repo)
			if err != nil {
				return err
			}
			o.ForceFallback = fallback
			switch {
			case replace:
				o.Legacy = hookinstall.LegacyReplace
			case keep:
				o.Legacy = hookinstall.LegacyKeep
			}
			st, err := hookinstall.Install(cmd.Context(), o)
			if errors.Is(err, hookinstall.ErrLegacyPresent) {
				if !isTerminal() {
					fmt.Fprintln(cmd.ErrOrStderr(), err)
					fmt.Fprintln(cmd.ErrOrStderr(), i18n.T("install.legacy.flags"))
					return exitCode(1)
				}
				fmt.Fprintln(cmd.OutOrStdout(), err)
				if askYesNo(cmd.InOrStdin(), cmd.OutOrStdout(), i18n.T("install.legacy.ask")) {
					o.Legacy = hookinstall.LegacyReplace
				} else {
					o.Legacy = hookinstall.LegacyKeep
				}
				st, err = hookinstall.Install(cmd.Context(), o)
			}
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if repo {
				fmt.Fprintln(out, i18n.T("install.done.repo", o.RepoDir))
			} else {
				fmt.Fprintln(out, i18n.T("install.done", string(st.Mode)))
			}
			fmt.Fprintln(out, i18n.T("install.exe", o.Exe))
			if tools {
				return installTools(cmd.Context(), out)
			}
			return nil
		},
	}
	f := c.Flags()
	f.BoolVar(&tools, "tools", false, i18n.T("install.flag.tools"))
	f.BoolVar(&repo, "repo", false, i18n.T("install.flag.repo"))
	f.BoolVar(&replace, "replace-legacy", false, i18n.T("install.flag.replace"))
	f.BoolVar(&keep, "keep-legacy", false, i18n.T("install.flag.keep"))
	f.BoolVar(&fallback, "fallback", false, i18n.T("install.flag.fallback"))
	return c
}

func newUninstallCmd() *cobra.Command {
	var repo bool
	c := &cobra.Command{
		Use:   "uninstall",
		Short: i18n.T("uninstall.short"),
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			o, err := installOptions(repo)
			if err != nil {
				return err
			}
			ctx, out := cmd.Context(), cmd.OutOrStdout()
			if repo {
				had := hookinstall.RepoInstalled(ctx, o.RepoDir)
				if _, err := hookinstall.Uninstall(ctx, o); err != nil {
					return err
				}
				if had {
					fmt.Fprintln(out, i18n.T("uninstall.done.repo", o.RepoDir))
				} else {
					fmt.Fprintln(out, i18n.T("uninstall.none.repo", o.RepoDir))
				}
				return nil
			}
			before, err := hookinstall.Inspect(ctx, o.DataDir)
			if err != nil {
				return err
			}
			if _, err := hookinstall.Uninstall(ctx, o); err != nil {
				return err
			}
			switch before.Mode {
			case hookinstall.ModeModern:
				fmt.Fprintln(out, i18n.T("uninstall.done.modern"))
			case hookinstall.ModeFallback:
				fmt.Fprintln(out, i18n.T("uninstall.done.fallback"))
			default:
				fmt.Fprintln(out, i18n.T("uninstall.none"))
			}
			return nil
		},
	}
	c.Flags().BoolVar(&repo, "repo", false, i18n.T("uninstall.flag.repo"))
	return c
}

// installOptions fills the executable, the data dir and, for --repo, the
// current directory.
func installOptions(repo bool) (hookinstall.Options, error) {
	exe, err := executable()
	if err != nil {
		return hookinstall.Options{}, errors.New(i18n.T("install.err.exe", err))
	}
	dataDir, err := DataDir()
	if err != nil {
		return hookinstall.Options{}, err
	}
	o := hookinstall.Options{Exe: exe, DataDir: dataDir}
	if repo {
		if o.RepoDir, err = os.Getwd(); err != nil {
			return hookinstall.Options{}, err
		}
	}
	return o, nil
}

// askYesNo prints question and reads one line; only yes (y, yes, o, oui)
// counts, anything else (including EOF) is no.
func askYesNo(in io.Reader, out io.Writer, question string) bool {
	fmt.Fprint(out, question+" ")
	line, _ := bufio.NewReader(in).ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes", "o", "oui":
		return true
	}
	return false
}
