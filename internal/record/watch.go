package record

import (
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"modernc.org/sqlite"

	"github.com/Tefouet/hugin-ci/internal/i18n"
)

// State is passed, failed or skipped (HUGIN_CI_SKIP=1 only: a job left out
// by act --job has a skipped event but does not skip the run) for a finished
// run, and running or interrupted for an unfinished one, depending on its PID.
func (ri RunInfo) State(alive func(int) bool) string {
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

type noHistoryError struct{}

func (noHistoryError) Error() string { return i18n.T("history.empty") }

// ErrNoHistory means the history database is missing or still being initialized.
var ErrNoHistory error = noHistoryError{}

// OpenReadOnly opens an existing history database without initializing it.
func OpenReadOnly(dataDir string) (*Store, error) {
	if dataDir == "" {
		return nil, errors.New(i18n.T("record.err.nodatadir"))
	}
	path, err := filepath.Abs(filepath.Join(dataDir, "history.db"))
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrNoHistory
		}
		return nil, err
	}
	db, err := sql.Open("sqlite", sqliteDSN(filepath.ToSlash(path), true))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	// Open creates the file before it creates the tables. A hook may still
	// be initializing the schema when the first reader connects.
	var tables int
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_schema
		WHERE type='table' AND name IN ('runs','events')`).Scan(&tables); err != nil {
		db.Close()
		return nil, err
	}
	if tables != 2 {
		db.Close()
		return nil, ErrNoHistory
	}
	return &Store{db: db, dir: dataDir}, nil
}

type Event struct {
	Seq    int64 // SQLite rowid, in insertion order
	RunID  string
	At     time.Time
	Check  string
	Status Status
	Reason string
}

// SQLite's built-in lower() only handles ASCII. Use the same Unicode
// mapping for stored project names as for the user's search text.
func init() {
	sqlite.MustRegisterDeterministicScalarFunction("hugin_lower", 1,
		func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			name, _ := args[0].(string)
			return strings.ToLower(name), nil
		})
}

const projectMatches = "(:project = '' OR instr(hugin_lower(project), :project) > 0)"
const lastActivity = `max(started, coalesce((SELECT max(at) FROM events WHERE run_id=runs.id), started))`
const unfinishedAge = 24 * time.Hour

// Active returns recent unfinished runs and the requested number of finished runs.
// Completed runs are selected by end time, even if they started long ago.
func (s *Store) Active(project string, finished int, now time.Time) ([]RunInfo, error) {
	return s.queryRuns(`WITH finished_runs AS (
		SELECT rowid FROM runs WHERE code IS NOT NULL AND `+projectMatches+`
		ORDER BY ended DESC, rowid DESC LIMIT :finished
	)
	SELECT `+runColumns+`, `+lastActivity+`
	FROM runs
	WHERE (code IS NULL AND started > :cutoff AND `+projectMatches+`)
	   OR rowid IN (SELECT rowid FROM finished_runs)
	ORDER BY coalesce(ended, started) DESC, rowid DESC`,
		sql.Named("project", strings.ToLower(project)), sql.Named("finished", finished),
		sql.Named("cutoff", unix(now.Add(-unfinishedAge))))
}

const selectEvents = `SELECT e.rowid,e.run_id,e.at,e.check_id,e.status,e.reason
	FROM events e JOIN runs ON runs.id=e.run_id
	WHERE (code IS NOT NULL OR started > ?) AND `

// Events reads the given runs' events in insertion order.
func (s *Store) Events(runIDs []string) ([]Event, error) {
	if len(runIDs) == 0 {
		return nil, nil
	}
	// A single JSON parameter also works when the list exceeds SQLite's
	// limit on bound variables.
	ids, err := json.Marshal(runIDs)
	if err != nil {
		return nil, err
	}
	return s.queryEvents(selectEvents+"e.run_id IN (SELECT value FROM json_each(?)) ORDER BY e.rowid",
		unix(time.Now().Add(-unfinishedAge)), string(ids))
}

// LastEventSeqBefore returns the last event rowid preceding the watch start.
func (s *Store) LastEventSeqBefore(t time.Time) (int64, error) {
	var seq int64
	err := s.db.QueryRow("SELECT coalesce(max(rowid), 0) FROM events WHERE at < ?", unix(t)).Scan(&seq)
	return seq, err
}

// EventsAfter reads every matching transition after the last seen rowid.
func (s *Store) EventsAfter(seq int64, project string) ([]Event, error) {
	return s.queryEvents(selectEvents+"e.rowid > ? AND "+projectMatches+" ORDER BY e.rowid",
		unix(time.Now().Add(-unfinishedAge)), seq, sql.Named("project", strings.ToLower(project)))
}

func (s *Store) queryEvents(query string, args ...any) ([]Event, error) {
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var events []Event
	for rows.Next() {
		var e Event
		var at float64
		var check, status, reason sql.NullString
		if err := rows.Scan(&e.Seq, &e.RunID, &at, &check, &status, &reason); err != nil {
			return nil, err
		}
		e.At = fromUnix(at)
		e.Check, e.Status, e.Reason = check.String, Status(status.String), reason.String
		events = append(events, e)
	}
	return events, rows.Err()
}
