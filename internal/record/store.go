// Package record is the local SQLite record of hook runs: history, capped
// logs, progress events and the pass cache.
package record

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"io"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/Tefouet/hugin-ci/internal/i18n"
)

type Status string

const (
	StatusPlanned Status = "planned"
	StatusStarted Status = "started"
	StatusPassed  Status = "passed"
	StatusFailed  Status = "failed"
	StatusNotRun  Status = "not_run"
	StatusCached  Status = "cached"
	StatusSkipped Status = "skipped"
	// StatusNotApplicable marks a check that did not apply (checks.Skipped).
	// It is distinct from StatusSkipped, which marks a HUGIN_CI_SKIP bypass
	// (an event with no check ID) or a job left out by act --job (an event
	// with the job's ID); only the bypass makes the run itself skipped.
	StatusNotApplicable Status = "not_applicable"
)

const (
	keepRuns     = 300
	keepRunsAge  = 90 * 24 * time.Hour
	keepCacheAge = 30 * 24 * time.Hour
)

// Meta describes a run. Kind: pre-commit|pre-push|verify|accept; Source: git|manual|app.
type Meta struct{ Project, Branch, Kind, Source string }

type Store struct {
	db  *sql.DB
	dir string
}

type RunInfo struct {
	ID, Project, Branch, Kind, Source string
	Started, Ended, LastActivity      time.Time
	Code                              *int
	PID                               int
	Skipped                           bool // the run-level HUGIN_CI_SKIP=1 bypass event (no check ID) was recorded; skipped job events of act --job do not count
}

const schema = `
CREATE TABLE IF NOT EXISTS runs(id TEXT PRIMARY KEY, project TEXT, branch TEXT, kind TEXT, source TEXT,
  started REAL, ended REAL, code INTEGER, pid INTEGER);
CREATE INDEX IF NOT EXISTS runs_started ON runs(started);
CREATE TABLE IF NOT EXISTS events(run_id TEXT, at REAL, check_id TEXT, status TEXT, reason TEXT);
CREATE INDEX IF NOT EXISTS events_run ON events(run_id);
CREATE TABLE IF NOT EXISTS cache(key TEXT PRIMARY KEY, at REAL);
CREATE TABLE IF NOT EXISTS scans(id TEXT PRIMARY KEY, project TEXT, profile TEXT, at REAL, commit_sha TEXT,
  score REAL, parts TEXT, todo_total INTEGER, html TEXT, json TEXT);
CREATE INDEX IF NOT EXISTS scans_project_profile_at ON scans(project, profile, at);
CREATE TABLE IF NOT EXISTS test_stats(project TEXT, check_id TEXT, key TEXT, test_id TEXT,
  passes INTEGER, fails INTEGER, first_at REAL, last_at REAL, PRIMARY KEY(project, check_id, key, test_id));
CREATE INDEX IF NOT EXISTS test_stats_last_at ON test_stats(last_at);
CREATE TABLE IF NOT EXISTS test_sources(project TEXT, check_id TEXT, last_at REAL, ok INTEGER, reason TEXT,
  PRIMARY KEY(project, check_id));
CREATE INDEX IF NOT EXISTS test_sources_last_at ON test_sources(last_at);`

func unix(t time.Time) float64 { return float64(t.UnixNano()) / 1e9 }

func fromUnix(f float64) time.Time {
	sec := int64(f)
	return time.Unix(sec, int64(math.Round((f-float64(sec))*1e9)))
}

// Open creates dataDir (0700) with its logs/ directory and opens history.db.
// An empty dataDir is an error: it would mean the current directory.
func Open(dataDir string) (*Store, error) {
	if dataDir == "" {
		return nil, errors.New(i18n.T("record.err.nodatadir"))
	}
	if err := os.MkdirAll(filepath.Join(dataDir, "logs"), 0o700); err != nil {
		return nil, err
	}
	dbPath := filepath.Join(dataDir, "history.db")
	f, err := os.OpenFile(dbPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	f.Close()
	db, err := sql.Open("sqlite", sqliteDSN(filepath.ToSlash(dbPath), false))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema + provenanceSchema); err != nil {
		db.Close()
		return nil, err
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if err := os.Chmod(dbPath+suffix, 0o600); err != nil && !errors.Is(err, os.ErrNotExist) {
			db.Close()
			return nil, err
		}
	}
	return &Store{db: db, dir: dataDir}, nil
}

// sqliteDSN builds the file: URI for a slash-separated path. A path that does
// not start with "/" (Windows drive path "C:/...") gets one, so the drive is
// not parsed as a URI authority: file:///C:/...
func sqliteDSN(slashPath string, readOnly bool) string {
	if !strings.HasPrefix(slashPath, "/") {
		slashPath = "/" + slashPath
	}
	q := url.Values{}
	q.Add("_pragma", "busy_timeout(2000)")
	if readOnly {
		q.Set("mode", "ro")
	} else {
		q.Add("_pragma", "journal_mode(WAL)")
	}
	u := url.URL{Scheme: "file", Path: slashPath, RawQuery: q.Encode()}
	return u.String()
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) logFile(id string) string { return filepath.Join(s.dir, "logs", id+".log") }

type Run struct {
	ID    string
	s     *Store
	log   *cappedLog
	steps *stepsLog
}

func newID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// Begin records a new run (PID and start time) and creates its log file.
func (s *Store) Begin(m Meta) (*Run, error) {
	id, err := newID()
	if err != nil {
		return nil, err
	}
	f, err := os.OpenFile(s.logFile(id), os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o600)
	if err != nil {
		return nil, err
	}
	_, err = s.db.Exec(`INSERT INTO runs(id,project,branch,kind,source,started,pid) VALUES(?,?,?,?,?,?,?)`,
		id, m.Project, m.Branch, m.Kind, m.Source, unix(time.Now()), os.Getpid())
	if err != nil {
		f.Close()
		os.Remove(s.logFile(id))
		return nil, err
	}
	return &Run{ID: id, s: s, log: &cappedLog{f: f}, steps: &stepsLog{path: s.stepsFile(id)}}, nil
}

// Output returns the run's log writer: capped at 1 MiB, never failing.
func (r *Run) Output() io.Writer { return r.log }

// Event appends a progress event. Errors are ignored.
func (r *Run) Event(check string, st Status, reason string) {
	r.s.db.Exec(`INSERT INTO events(run_id,at,check_id,status,reason) VALUES(?,?,?,?,?)`,
		r.ID, unix(time.Now()), check, string(st), reason)
}

// Finish closes the log, records the end and exit code, then prunes. A prune
// failure is not reported: only the write of the result is.
func (r *Run) Finish(code int) error {
	r.log.close()
	r.steps.close()
	_, err := r.s.db.Exec(`UPDATE runs SET ended=?, code=? WHERE id=?`, unix(time.Now()), code, r.ID)
	if err != nil {
		return err
	}
	_ = r.s.prune(time.Now())
	return nil
}

func (s *Store) prune(now time.Time) error {
	ids, err := s.runIDs(`SELECT id FROM runs WHERE ended IS NOT NULL AND (started < ? OR id NOT IN
		(SELECT id FROM runs WHERE ended IS NOT NULL ORDER BY started DESC, rowid DESC LIMIT ?))`,
		unix(now.Add(-keepRunsAge)), keepRuns)
	if err != nil {
		return err
	}
	if err := s.deleteRuns(ids); err != nil {
		return err
	}
	_, err = s.db.Exec(`DELETE FROM cache WHERE at < ?`, unix(now.Add(-keepCacheAge)))
	return err
}

func (s *Store) runIDs(query string, args ...any) ([]string, error) {
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// deleteRuns removes runs with their events, provenance, log and steps.
func (s *Store) deleteRuns(ids []string) error {
	for _, id := range ids {
		for _, table := range []string{"events", "run_info", "run_tools"} {
			if _, err := s.db.Exec(`DELETE FROM `+table+` WHERE run_id=?`, id); err != nil {
				return err
			}
		}
		if _, err := s.db.Exec(`DELETE FROM runs WHERE id=?`, id); err != nil {
			return err
		}
		os.Remove(s.logFile(id))
		os.Remove(s.stepsFile(id))
	}
	return nil
}

const runColumns = `id,project,branch,kind,source,started,ended,code,pid,
        EXISTS(SELECT 1 FROM events WHERE run_id=runs.id AND status='skipped' AND check_id='')`

// List returns the most recent runs, newest first.
func (s *Store) List(limit int) ([]RunInfo, error) {
	return s.queryRuns(`SELECT `+runColumns+`, NULL FROM runs
        ORDER BY started DESC, rowid DESC LIMIT ?`, limit)
}

func (s *Store) queryRuns(query string, args ...any) ([]RunInfo, error) {
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RunInfo
	for rows.Next() {
		var ri RunInfo
		var started float64
		var ended, activity sql.NullFloat64
		var code, pid sql.NullInt64
		var project, branch, kind, source sql.NullString
		if err := rows.Scan(&ri.ID, &project, &branch, &kind, &source, &started, &ended, &code, &pid, &ri.Skipped, &activity); err != nil {
			return nil, err
		}
		ri.Project, ri.Branch, ri.Kind, ri.Source = project.String, branch.String, kind.String, source.String
		ri.Started = fromUnix(started)
		if activity.Valid {
			ri.LastActivity = fromUnix(activity.Float64)
		}
		if ended.Valid {
			ri.Ended = fromUnix(ended.Float64)
		}
		if code.Valid {
			c := int(code.Int64)
			ri.Code = &c
		}
		ri.PID = int(pid.Int64)
		out = append(out, ri)
	}
	return out, rows.Err()
}

// LogPath returns the log file of a known run.
func (s *Store) LogPath(id string) (string, error) {
	var n int
	if err := s.db.QueryRow(`SELECT count(*) FROM runs WHERE id=?`, id).Scan(&n); err != nil {
		return "", err
	}
	if n == 0 {
		return "", ErrNoRun
	}
	return s.logFile(id), nil
}

// Passed reports whether key was marked passed within the last 30 days.
func (s *Store) Passed(key string) bool {
	var n int
	err := s.db.QueryRow(`SELECT count(*) FROM cache WHERE key=? AND at >= ?`,
		key, unix(time.Now().Add(-keepCacheAge))).Scan(&n)
	return err == nil && n > 0
}

func (s *Store) MarkPassed(key string) error {
	_, err := s.db.Exec(`INSERT INTO cache(key,at) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET at=excluded.at`,
		key, unix(time.Now()))
	return err
}
