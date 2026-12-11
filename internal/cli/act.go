package cli

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Tefouet/hugin-ci/internal/hook"
	"github.com/Tefouet/hugin-ci/internal/i18n"
)

func newActCmd() *cobra.Command {
	var event, source, idFile, runner, job string
	var offline bool
	c := &cobra.Command{
		Use:   i18n.T("act.use"),
		Short: i18n.T("act.short"),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				fmt.Fprintln(cmd.ErrOrStderr(), i18n.T("act.err.args"))
				return codeErr(2)
			}
			if cmd.Flags().Changed("source") && source != "app" {
				fmt.Fprintln(cmd.ErrOrStderr(), i18n.T("verify.err.source", source))
				return codeErr(2)
			}
			if runner != "docker" && runner != "host" {
				fmt.Fprintln(cmd.ErrOrStderr(), i18n.T("act.err.runner", runner))
				return codeErr(2)
			}
			return runHook(cmd, func(ctx context.Context, e hook.Env) int {
				e.Source, e.IDFile = source, idFile
				e.ActHost = runner == "host"
				e.ActOffline = offline
				return hook.Act(ctx, e, args[0], event, job)
			})
		},
	}
	c.Flags().StringVar(&event, "event", "push", i18n.T("act.flag.event"))
	c.Flags().StringVar(&job, "job", "", i18n.T("act.flag.job"))
	c.Flags().StringVar(&runner, "runner", "docker", i18n.T("act.flag.runner"))
	c.Flags().BoolVar(&offline, "offline", false, i18n.T("act.flag.offline"))
	c.Flags().StringVar(&source, "source", "", "")
	c.Flags().StringVar(&idFile, "id-file", "", "")
	_ = c.Flags().MarkHidden("source")
	_ = c.Flags().MarkHidden("id-file")
	return c
}
