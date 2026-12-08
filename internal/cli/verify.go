package cli

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Tefouet/hugin-ci/internal/hook"
	"github.com/Tefouet/hugin-ci/internal/i18n"
)

func newVerifyCmd() *cobra.Command {
	var source, idFile string
	c := &cobra.Command{
		Use:   "verify",
		Short: i18n.T("verify.short"),
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if cmd.Flags().Changed("source") && source != "app" {
				fmt.Fprintln(cmd.ErrOrStderr(), i18n.T("verify.err.source", source))
				return codeErr(2)
			}
			return runHook(cmd, func(ctx context.Context, env hook.Env) int {
				env.Source, env.IDFile = source, idFile
				return hook.Verify(ctx, env)
			})
		},
	}
	c.Flags().StringVar(&source, "source", "", "")
	c.Flags().StringVar(&idFile, "id-file", "", "")
	_ = c.Flags().MarkHidden("source")
	_ = c.Flags().MarkHidden("id-file")
	return c
}
