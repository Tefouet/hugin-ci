package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/record"
)

func openStore() (*record.Store, error) {
	dataDir, err := DataDir()
	if err != nil {
		return nil, err
	}
	s, err := record.Open(dataDir)
	if err != nil {
		return nil, errors.New(i18n.T("history.err.open", err))
	}
	return s, nil
}

func newHistoryCmd() *cobra.Command {
	var limit int
	c := &cobra.Command{
		Use:   "history",
		Short: i18n.T("history.short"),
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if limit < 1 {
				return errors.New(i18n.T("history.err.limit"))
			}
			s, err := openStore()
			if err != nil {
				return err
			}
			defer s.Close()
			runs, err := s.List(limit)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if len(runs) == 0 {
				fmt.Fprintln(out, i18n.T("history.empty"))
				return nil
			}
			writeHistory(out, runs, time.Now())
			return nil
		},
	}
	c.Flags().IntVar(&limit, "limit", 20, i18n.T("history.flag.limit"))
	return c
}

func writeHistory(out io.Writer, runs []record.RunInfo, now time.Time) {
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, i18n.T("history.header"))
	for _, ri := range runs {
		id := ri.ID
		if len(id) > 8 {
			id = id[:8]
		}
		status := runStatus(ri, pidAlive)
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			id, ri.Started.Local().Format("2006-01-02 15:04"), dash(ri.Project), dash(ri.Branch),
			ri.Kind, i18n.T("history.status."+status), runDuration(ri, status, now))
	}
	w.Flush()
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// runStatus is passed, failed or skipped (HUGIN_CI_SKIP=1) for a finished
// run, and running or interrupted for an unfinished one, depending on its PID.
func runStatus(ri record.RunInfo, alive func(int) bool) string {
	switch {
	case ri.Code != nil && *ri.Code == 0 && ri.Skipped:
		return "skipped"
	case ri.Code != nil && *ri.Code == 0:
		return "passed"
	case ri.Code != nil:
		return "failed"
	case alive(ri.PID):
		return "running"
	default:
		return "interrupted"
	}
}

func runDuration(ri record.RunInfo, status string, now time.Time) string {
	switch {
	case !ri.Ended.IsZero():
		return ri.Ended.Sub(ri.Started).Round(100 * time.Millisecond).String()
	case status == "running":
		return now.Sub(ri.Started).Round(time.Second).String()
	default:
		return "-"
	}
}

func newLogsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "logs <id>",
		Short: i18n.T("logs.short"),
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
				return errors.New(i18n.T("logs.err.args"))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := openStore()
			if err != nil {
				return err
			}
			defer s.Close()
			runs, err := s.List(-1) // SQLite: a negative LIMIT means no limit
			if err != nil {
				return err
			}
			id, err := matchRun(runs, args[0])
			if err != nil {
				return err
			}
			path, err := s.LogPath(id)
			if err != nil {
				return err
			}
			f, err := os.Open(path)
			if err != nil {
				return errors.New(i18n.T("logs.err.read", id, err))
			}
			defer f.Close()
			_, err = io.Copy(cmd.OutOrStdout(), f)
			return err
		},
	}
}

// matchRun returns the only run whose id starts with prefix (case-insensitive).
func matchRun(runs []record.RunInfo, prefix string) (string, error) {
	p := strings.ToLower(strings.TrimSpace(prefix))
	var ids []string
	for _, ri := range runs {
		if strings.HasPrefix(ri.ID, p) {
			ids = append(ids, ri.ID)
		}
	}
	switch len(ids) {
	case 0:
		return "", errors.New(i18n.T("logs.err.unknown", prefix))
	case 1:
		return ids[0], nil
	default:
		return "", errors.New(i18n.T("logs.err.ambiguous", prefix, strings.Join(ids, "\n  ")))
	}
}
