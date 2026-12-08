package record

import (
	"strings"
	"time"

	"github.com/Tefouet/hugin-ci/internal/i18n"
)

// Cursor identifies the last run returned in (started DESC, id DESC) order.
type Cursor struct {
	Started time.Time
	ID      string
}

type HistoryQuery struct {
	Result string // empty includes every state, including running
	Search string // case-insensitive substring of the project or branch
	Limit  int
	After  *Cursor
}

const selectHistory = "SELECT " + runColumns + ", " + lastActivity + " FROM runs"

// History returns at most Limit matching runs. A cursor means at least one
// more matching run was found after the last one returned.
func (s *Store) History(q HistoryQuery, alive func(int) bool) ([]RunInfo, *Cursor, error) {
	if q.Limit <= 0 || q.Result == "running" {
		return nil, nil, nil
	}
	search := strings.ToLower(q.Search)
	batch := max(q.Limit, 2*q.Limit)
	after := q.After
	var matches []RunInfo
	for {
		rows, err := s.historyBatch(after, batch)
		if err != nil {
			return nil, nil, err
		}
		for _, row := range rows {
			if search != "" && !strings.Contains(strings.ToLower(row.Project), search) && !strings.Contains(strings.ToLower(row.Branch), search) {
				continue
			}
			if q.Result != "" && row.State(alive) != q.Result {
				continue
			}
			if len(matches) == q.Limit {
				last := matches[len(matches)-1]
				return matches, &Cursor{Started: last.Started, ID: last.ID}, nil
			}
			matches = append(matches, row)
		}
		if len(rows) < batch {
			return matches, nil, nil
		}
		last := rows[len(rows)-1]
		after = &Cursor{Started: last.Started, ID: last.ID}
	}
}

func (s *Store) historyBatch(after *Cursor, limit int) ([]RunInfo, error) {
	query := selectHistory
	var args []any
	if after != nil {
		// Rebuild the stored REAL from seconds and the fractional part.
		// Converting via float64(UnixNano()) can round the key twice.
		start := float64(after.Started.Unix()) + float64(after.Started.Nanosecond())/1e9
		query += " WHERE (started < ? OR (started = ? AND id < ?))"
		args = append(args, start, start, after.ID)
	}
	return s.queryRuns(query+" ORDER BY started DESC, id DESC LIMIT ?", append(args, limit)...)
}

type noRunError struct{}

func (noRunError) Error() string { return i18n.T("record.err.norun") }

// ErrNoRun means that no run has the requested ID.
var ErrNoRun error = noRunError{}

// Run returns the run with the exact ID.
func (s *Store) Run(id string) (RunInfo, error) {
	rows, err := s.queryRuns(selectHistory+" WHERE id = ?", id)
	if err != nil {
		return RunInfo{}, err
	}
	if len(rows) == 0 {
		return RunInfo{}, ErrNoRun
	}
	return rows[0], nil
}

// RunEvents reads the selected history row's checks, including unfinished runs
// older than the live view's cutoff.
func (s *Store) RunEvents(id string) ([]Event, error) {
	return s.queryEvents(`SELECT rowid,run_id,at,check_id,status,reason
		FROM events WHERE run_id=? ORDER BY rowid`, id)
}
