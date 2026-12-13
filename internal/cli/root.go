// Package cli wires the hugin-ci command tree.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime/debug"

	"github.com/spf13/cobra"

	"github.com/Tefouet/hugin-ci/internal/i18n"
)

// Version is set at build time through -ldflags.
var Version = "dev"

// version is the version to report and to salt the pass cache with: Version,
// or for a `go install` build (no -ldflags) the module version Go recorded.
func version() string { return resolveVersion(Version, debug.ReadBuildInfo) }

func resolveVersion(ldflags string, buildInfo func() (*debug.BuildInfo, bool)) string {
	if ldflags != "dev" {
		return ldflags
	}
	if bi, ok := buildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version
	}
	return ldflags
}

// Execute runs hugin-ci with args and returns the process exit code.
func Execute(args []string, stdout, stderr io.Writer) int {
	return run(args, os.Stdin, stdout, stderr)
}

// exitCode ends a command with a given exit code. Its message, if any, has
// already been printed.
type exitCode int

func (e exitCode) Error() string { return fmt.Sprintf("exit code %d", int(e)) }

// codeErr returns nil for 0 and an exitCode otherwise.
func codeErr(code int) error {
	if code == 0 {
		return nil
	}
	return exitCode(code)
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	i18n.Init("")
	root := newRootCmd()
	root.SetArgs(args)
	root.SetIn(stdin)
	root.SetOut(stdout)
	root.SetErr(stderr)
	if err := root.ExecuteContext(context.Background()); err != nil {
		var ec exitCode
		if errors.As(err, &ec) {
			return int(ec)
		}
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

// newRootCmd builds a fresh tree so descriptions follow the active language.
func newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:           "hugin-ci",
		Short:         i18n.T("root.short"),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE:          rootRun,
	}
	root.CompletionOptions.DisableDefaultCmd = true
	root.AddCommand(
		newInstallCmd(), newUninstallCmd(), newDoctorCmd(), newVerifyCmd(), newAcceptCmd(),
		newActCmd(), newScanCmd(), newHistoryCmd(), newWatchCmd(), newLogsCmd(), newHookCmd(), newVersionCmd(), newUICmd(), newTrustCmd(), newStorageCmd(),
	)
	localizeHelp(root)
	return root
}

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: i18n.T("version.short"),
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, _ []string) {
			fmt.Fprintf(cmd.OutOrStdout(), "hugin-ci %s\n", version())
		},
	}
}

// localizeHelp translates what Cobra adds by itself: the help command, the
// --help flag of every command and the usage template. Cobra's own error
// messages (unknown command, flag parsing) stay in English.
func localizeHelp(root *cobra.Command) {
	root.SetHelpCommand(&cobra.Command{
		Use:   "help [command]",
		Short: i18n.T("help.short"),
		Run: func(c *cobra.Command, args []string) {
			cmd, _, err := c.Root().Find(args)
			if cmd == nil || err != nil {
				cmd = c.Root()
			}
			cmd.InitDefaultHelpFlag()
			_ = cmd.Help()
		},
	})
	root.SetUsageTemplate(usageTemplate())
	var walk func(*cobra.Command)
	walk = func(c *cobra.Command) {
		c.InitDefaultHelpFlag()
		if f := c.Flags().Lookup("help"); f != nil {
			f.Usage = i18n.T("help.flag", c.Name())
		}
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk(root)
}

func usageTemplate() string {
	return i18n.T("help.usage") + `:{{if .Runnable}}
  {{.UseLine}}{{end}}{{if .HasAvailableSubCommands}}
  {{.CommandPath}} [command]{{end}}{{if .HasAvailableSubCommands}}

` + i18n.T("help.commands") + `:{{range .Commands}}{{if (or .IsAvailableCommand (eq .Name "help"))}}
  {{rpad .Name .NamePadding }} {{.Short}}{{end}}{{end}}{{end}}{{if .HasAvailableLocalFlags}}

` + i18n.T("help.flags") + `:
{{.LocalFlags.FlagUsages | trimTrailingWhitespaces}}{{end}}{{if .HasAvailableInheritedFlags}}

` + i18n.T("help.globalflags") + `:
{{.InheritedFlags.FlagUsages | trimTrailingWhitespaces}}{{end}}{{if .HasAvailableSubCommands}}

` + i18n.T("help.more", "{{.CommandPath}}") + `{{end}}
`
}
