package cli

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Tefouet/hugin-ci/internal/hook"
	"github.com/Tefouet/hugin-ci/internal/i18n"
)

func newActCmd() *cobra.Command {
	var event, source, idFile string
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
			return runHook(cmd, func(ctx context.Context, e hook.Env) int {
				e.Source, e.IDFile = source, idFile
				return hook.Act(ctx, e, args[0], event)
			})
		},
	}
	c.Flags().StringVar(&event, "event", "push", i18n.T("act.flag.event"))
	c.Flags().StringVar(&source, "source", "", "")
	c.Flags().StringVar(&idFile, "id-file", "", "")
	_ = c.Flags().MarkHidden("source")
	_ = c.Flags().MarkHidden("id-file")
	return c
}
