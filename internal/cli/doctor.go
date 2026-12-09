package cli

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/Tefouet/hugin-ci/internal/doctor"
	"github.com/Tefouet/hugin-ci/internal/i18n"
)

func newDoctorCmd() *cobra.Command {
	var verbose bool
	cmd := &cobra.Command{
		Use:   "doctor",
		Short: i18n.T("doctor.short"),
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			dir, err := os.Getwd()
			if err != nil {
				return err
			}
			dataDir, err := DataDir()
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			failed := false
			for _, d := range doctor.DiagnoseVerbose(cmd.Context(), verbose, dir, dataDir, configDirOrEmpty()) {
				fmt.Fprintf(out, "%s %s\n", doctorMark(d.Level), d.Message)
				if d.Fix != "" {
					fmt.Fprintf(out, "  → %s\n", d.Fix)
				}
				failed = failed || d.Level == doctor.Error
			}
			if failed {
				return exitCode(1)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&verbose, "verbose", false, i18n.T("doctor.verbose"))
	return cmd
}

func doctorMark(l doctor.Level) string {
	switch l {
	case doctor.OK:
		return "✓"
	case doctor.Warn:
		return "!"
	case doctor.Info:
		return "i"
	default:
		return "✗"
	}
}
