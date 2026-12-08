package cli

import (
	"github.com/spf13/cobra"

	"github.com/Tefouet/hugin-ci/internal/hook"
	"github.com/Tefouet/hugin-ci/internal/i18n"
)

func newAcceptCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "accept",
		Short: i18n.T("accept.short"),
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runHook(cmd, hook.Accept)
		},
	}
}
