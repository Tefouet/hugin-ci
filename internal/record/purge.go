package record

import (
	"os"
	"path/filepath"
	"time"
)

// Usage is what the history and the result cache keep on disk.
type Usage struct {
	Runs     int   // finished runs
	LogBytes int64 // their logs and step files, with any running run's
	Passed   int   // remembered passing checks
}

// Usage measures the history and the result cache.
func (s *Store) Usage() (Usage, error) {
	var u Usage
	if err := s.db.QueryRow(`SELECT count(*) FROM runs WHERE code IS NOT NULL`).Scan(&u.Runs); err != nil {
		return u, err
	}
	if err := s.db.QueryRow(`SELECT count(*) FROM cache`).Scan(&u.Passed); err != nil {
		return u, err
	}
	entries, _ := os.ReadDir(filepath.Join(s.dir, "logs"))
	for _, e := range entries {
		if info, err := e.Info(); err == nil && !e.IsDir() {
			u.LogBytes += info.Size()
		}
	}
	return u, nil
}

// Running tells whether a recent unfinished run's process is still alive.
func (s *Store) Running(alive func(int) bool) bool {
	rows, err := s.db.Query(`SELECT coalesce(pid, 0) FROM runs WHERE code IS NULL AND started > ?`,
		unix(time.Now().Add(-unfinishedAge)))
	if err != nil {
		return false
	}
	defer rows.Close()
	for rows.Next() {
		var pid int
		if rows.Scan(&pid) == nil && pid > 0 && alive(pid) {
			return true
		}
	}
	return false
}

// ClearHistory removes every finished run with its log; a run still going
// keeps its record. It returns how many runs it removed.
func (s *Store) ClearHistory() (int, error) {
	ids, err := s.runIDs(`SELECT id FROM runs WHERE code IS NOT NULL`)
	if err != nil {
		return 0, err
	}
	if err := s.deleteRuns(ids); err != nil {
		return 0, err
	}
	_, _ = s.db.Exec(`VACUUM`) // give the space back; the purge stands without it
	return len(ids), nil
}

// ClearPassed forgets every remembered passing check: the next push runs
// them all again. It returns how many it forgot.
func (s *Store) ClearPassed() (int, error) {
	res, err := s.db.Exec(`DELETE FROM cache`)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}
