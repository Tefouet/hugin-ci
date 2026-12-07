package cli

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/Tefouet/hugin-ci/internal/hook"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/notify"
)

// newNotifier is the notifier of hook runs; tests replace it.
var newNotifier = notify.System

// stopSignals cancel a running hook so its checks kill their process groups.
// SIGTERM exists on Windows too, where it is never delivered.
var stopSignals = []os.Signal{os.Interrupt, syscall.SIGTERM}

// hookEnv builds the environment of a hook run in the current directory.
// When the data dir cannot be found it stays empty: the history is then
// unavailable (a warning) and the checks still run.
func hookEnv(cmd *cobra.Command) (hook.Env, error) {
	dir, err := os.Getwd()
	if err != nil {
		return hook.Env{}, err
	}
	dataDir, _ := DataDir()
	return hook.Env{
		Dir:       dir,
		DataDir:   dataDir,
		ConfigDir: configDirOrEmpty(),
		Stdin:     cmd.InOrStdin(),
		Stdout:    cmd.OutOrStdout(),
		Stderr:    cmd.ErrOrStderr(),
		Notifier:  newNotifier(),
		Getenv:    os.Getenv,
		Version:   version(),
	}, nil
}

// runHook runs fn with a context canceled by Ctrl-C or SIGTERM and turns its
// exit code into the command's.
func runHook(cmd *cobra.Command, fn func(context.Context, hook.Env) int) error {
	e, err := hookEnv(cmd)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(cmd.Context(), stopSignals...)
	defer stop()
	return codeErr(fn(ctx, e))
}

func newHookCmd() *cobra.Command {
	c := &cobra.Command{
		Use:    "hook",
		Short:  i18n.T("hook.short"),
		Hidden: true,
	}
	for name, fn := range map[string]func(context.Context, hook.Env) int{
		"pre-commit": hook.PreCommit,
		"pre-push":   hook.PrePush,
	} {
		c.AddCommand(&cobra.Command{
			Use:   name,
			Short: i18n.T("hook." + name + ".short"),
			Args:  cobra.ArbitraryArgs, // Git passes the remote name and URL to pre-push
			RunE: func(cmd *cobra.Command, _ []string) error {
				return runHook(cmd, fn)
			},
		})
	}
	return c
}
