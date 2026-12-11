package cli

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/Tefouet/hugin-ci/internal/hook"
	"github.com/Tefouet/hugin-ci/internal/i18n"
)

func newTrustCmd() *cobra.Command {
	var list bool
	var forget string
	c := &cobra.Command{
		Use:   "trust",
		Short: i18n.T("trust.short"),
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runHook(cmd, func(ctx context.Context, e hook.Env) int {
				return hook.Trust(ctx, e, list, forget)
			})
		},
	}
	c.Flags().BoolVar(&list, "list", false, i18n.T("trust.flag.list"))
	c.Flags().StringVar(&forget, "forget", "", i18n.T("trust.flag.forget"))
	return c
}
