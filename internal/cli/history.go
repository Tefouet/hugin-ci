package cli

import (
	"encoding/json"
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
	"github.com/Tefouet/hugin-ci/internal/watch"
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
	var asJSON bool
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
			if asJSON {
				return writeHistoryJSON(out, s, runs)
			}
			if len(runs) == 0 {
				fmt.Fprintln(out, i18n.T("history.empty"))
				return nil
			}
			writeHistory(out, runs, time.Now())
			return nil
		},
	}
	c.Flags().IntVar(&limit, "limit", 20, i18n.T("history.flag.limit"))
	c.Flags().BoolVar(&asJSON, "json", false, i18n.T("history.flag.json"))
	return c
}

// historyItem is one run of history --json.
type historyItem struct {
	ID         string            `json:"id"`
	Project    string            `json:"project"`
	Branch     string            `json:"branch"`
	Kind       string            `json:"kind"`
	Source     string            `json:"source"`
	Started    time.Time         `json:"started"`
	Ended      *time.Time        `json:"ended,omitempty"`
	Code       *int              `json:"code"`
	State      string            `json:"state"`
	Provenance record.Provenance `json:"provenance"`
}

// writeHistoryJSON prints runs, newest first, with what each one ran, as a
// JSON array.
func writeHistoryJSON(out io.Writer, s *record.Store, runs []record.RunInfo) error {
	items := []historyItem{}
	for _, ri := range runs {
		p, err := s.Provenance(ri.ID)
		if err != nil {
			return err
		}
		if p.Tools == nil {
			p.Tools = []record.ToolUse{}
		}
		it := historyItem{ID: ri.ID, Project: ri.Project, Branch: ri.Branch, Kind: ri.Kind, Source: ri.Source,
			Started: ri.Started, Code: ri.Code, State: ri.State(record.PIDAlive), Provenance: p}
		if !ri.Ended.IsZero() {
			ended := ri.Ended
			it.Ended = &ended
		}
		items = append(items, it)
	}
	enc := json.NewEncoder(out)
	return enc.Encode(items)
}

func writeHistory(out io.Writer, runs []record.RunInfo, now time.Time) {
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, i18n.T("history.header"))
	for _, ri := range runs {
		id := ri.ID
		if len(id) > 8 {
			id = id[:8]
		}
		status := ri.State(record.PIDAlive)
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
			id, _, err := watch.PickRun(runs, args[0], time.Time{}, record.PIDAlive)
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
