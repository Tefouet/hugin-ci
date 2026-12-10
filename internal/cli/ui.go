package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"

	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/tui"
)

func newUICmd() *cobra.Command {
	return &cobra.Command{
		Use:   "ui",
		Short: i18n.T("ui.short"),
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !onTerminal(cmd) {
				fmt.Fprintln(cmd.ErrOrStderr(), i18n.T("ui.err.notty"))
				return codeErr(2)
			}
			return startUI(cmd)
		},
	}
}

// rootRun opens the screen when hugin-ci runs alone in a terminal, outside
// CI; anywhere else it prints the help, as before the screen existed.
func rootRun(cmd *cobra.Command, _ []string) error {
	if onTerminal(cmd) && os.Getenv("CI") == "" {
		return startUI(cmd)
	}
	return cmd.Help()
}

func onTerminal(cmd *cobra.Command) bool {
	in, ok := cmd.InOrStdin().(*os.File)
	if !ok {
		return false
	}
	out, ok := cmd.OutOrStdout().(*os.File)
	if !ok {
		return false
	}
	inTTY, _ := termInfo(in)
	outTTY, _ := termInfo(out)
	return inTTY && outTTY
}

func startUI(cmd *cobra.Command) error {
	ctx := cmd.Context()
	dataDir, err := DataDir()
	if err != nil {
		return err
	}
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	return tui.Run(ctx, uiOptions(ctx, dir, dataDir))
}

// uiOptions wires the screen to the real history, launcher and repository.
func uiOptions(ctx context.Context, dir, dataDir string) tui.Options {
	o := tui.Options{
		Dir:      dir,
		Color:    os.Getenv("NO_COLOR") == "",
		Anim:     os.Getenv("HUGIN_CI_NO_ANIM") != "1",
		History:  tui.StoreHistory(dataDir),
		Launcher: tui.NewLauncher(),
		Now:      time.Now,
	}
	if repo, err := gitx.Open(ctx, dir); err == nil {
		o.Root, o.Project, o.Branch = repo.Root, filepath.Base(repo.Root), repo.Branch(ctx)
	}
	return o

}
