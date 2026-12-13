package cli

import (
	"fmt"
	"slices"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/record"
	"github.com/Tefouet/hugin-ci/internal/storage"
)

func openStorage() (*storage.Storage, error) {
	dataDir, err := DataDir()
	if err != nil {
		return nil, err
	}
	return storage.New(dataDir, record.PIDAlive), nil
}

func newStorageCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "storage",
		Short: i18n.T("storage.short"),
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			s, err := openStorage()
			if err != nil {
				return err
			}
			v, err := s.View()
			if err != nil {
				return err
			}
			writeStorage(cmd, v)
			return nil
		},
	}
	c.AddCommand(&cobra.Command{
		Use:   "purge <item>",
		Short: i18n.T("storage.purge.short"),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				fmt.Fprintln(cmd.ErrOrStderr(), i18n.T("storage.err.args"))
				return codeErr(2)
			}
			if !slices.Contains(storage.Items, args[0]) {
				fmt.Fprintln(cmd.ErrOrStderr(), i18n.T("storage.unknown", args[0]))
				return codeErr(2)
			}
			s, err := openStorage()
			if err != nil {
				return err
			}
			if err := s.Purge(cmd.Context(), args[0]); err != nil {
				fmt.Fprintln(cmd.ErrOrStderr(), err)
				return codeErr(1)
			}
			fmt.Fprintln(cmd.OutOrStdout(), i18n.T("storage.purged", i18n.T("storage."+args[0])))
			return nil
		},
	})
	return c
}

// writeStorage lists each item with its name for purge, its title and size.
func writeStorage(cmd *cobra.Command, v storage.View) {
	lang := i18n.Lang()
	sizes := map[string]string{
		storage.Workflows: i18n.T("storage.workflows.size", storage.FormatBytes(v.WorkflowBytes, lang)),
		storage.History:   i18n.T("storage.history.size", v.Runs, storage.FormatBytes(v.LogBytes, lang)),
		storage.Results:   i18n.T("storage.results.size", v.Passed),
		storage.Images:    i18n.T("storage.images.size", len(v.Images)),
	}
	out := cmd.OutOrStdout()
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	for _, item := range storage.Items {
		fmt.Fprintf(w, "%s\t%s\t%s\n", item, i18n.T("storage."+item), sizes[item])
	}
	w.Flush()
	if v.Running {
		fmt.Fprintln(out, i18n.T("storage.running"))
	}
	fmt.Fprintln(out, i18n.T("storage.hint"))
}
