package record

import (
	"slices"
	"strings"
	"time"
)

const keepTestsAge = 90 * 24 * time.Hour

// TestOutcome uses an empty TestID for a check-level result without test names.
type TestOutcome struct {
	Check, TestID string
	Failed        bool
}

// TestSource records whether a check's latest per-test report could be read.
type TestSource struct {
	Check  string
	OK     bool
	Reason string // reason code when OK is false
	LastAt time.Time
}

type TestCounts struct {
	Passes, Fails int
	LastAt        time.Time
}

type FlakyTest struct {
	Check, TestID string
	Passes, Fails int
	LastAt        time.Time
}

type FlakyCheck struct {
	Check, Key    string
	Passes, Fails int
	LastAt        time.Time
}

// AddTests records one run and prunes expired test history in the same transaction.
func (s *Store) AddTests(project, key string, outcomes []TestOutcome, sources []TestSource, now time.Time) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	at := unix(now)
	stmt, err := tx.Prepare(`INSERT INTO test_stats(project,check_id,key,test_id,passes,fails,first_at,last_at)
		VALUES(?,?,?,?,?,?,?,?) ON CONFLICT(project,check_id,key,test_id) DO UPDATE SET
		passes=passes+excluded.passes, fails=fails+excluded.fails, last_at=excluded.last_at`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, o := range outcomes {
		if _, err := stmt.Exec(project, o.Check, key, o.TestID, !o.Failed, o.Failed, at, at); err != nil {
			return err
		}
	}
	for _, src := range sources {
		_, err := tx.Exec(`INSERT INTO test_sources(project,check_id,last_at,ok,reason)
			VALUES(?,?,?,?,?) ON CONFLICT(project,check_id) DO UPDATE SET
			last_at=excluded.last_at, ok=excluded.ok, reason=excluded.reason`, project, src.Check, at, src.OK, src.Reason)
		if err != nil {
			return err
		}
	}
	cutoff := unix(now.Add(-keepTestsAge))
	if _, err := tx.Exec(`DELETE FROM test_stats WHERE last_at < ?`, cutoff); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM test_sources WHERE last_at < ?`, cutoff); err != nil {
		return err
	}
	return tx.Commit()
}

// Filter individual code keys before aggregating across them.
const flakyKeys = ` FROM test_stats WHERE project=? AND last_at>=? AND passes>0 AND fails>0`

// FlakyCounts looks up the requested tests for a single check.
func (s *Store) FlakyCounts(project, check string, testIDs []string, since time.Time) (map[string]TestCounts, error) {
	counts := make(map[string]TestCounts)
	// Keep each IN list below SQLite's bound-parameter limit.
	for ids := range slices.Chunk(testIDs, 900) {
		if err := s.readFlakyCounts(project, check, ids, since, counts); err != nil {
			return nil, err
		}
	}
	return counts, nil
}

func (s *Store) readFlakyCounts(project, check string, ids []string, since time.Time, counts map[string]TestCounts) error {
	args := []any{project, unix(since), check}
	for _, id := range ids {
		args = append(args, id)
	}
	params := strings.Repeat("?,", len(ids)-1) + "?"
	rows, err := s.db.Query(`SELECT test_id,SUM(passes),SUM(fails),MAX(last_at)`+flakyKeys+
		` AND check_id=? AND test_id IN (`+params+`) GROUP BY test_id`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var c TestCounts
		var last float64
		if err := rows.Scan(&id, &c.Passes, &c.Fails, &last); err != nil {
			return err
		}
		c.LastAt = fromUnix(last)
		counts[id] = c
	}
	return rows.Err()
}

// FlakyTests lists named tests with both outcomes on at least one recent key.
func (s *Store) FlakyTests(project string, since time.Time) ([]FlakyTest, error) {
	rows, err := s.db.Query(`SELECT check_id,test_id,SUM(passes),SUM(fails),MAX(last_at)`+flakyKeys+
		` AND test_id!='' GROUP BY check_id,test_id ORDER BY SUM(fails) DESC,check_id,test_id`, project, unix(since))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FlakyTest
	for rows.Next() {
		var test FlakyTest
		var last float64
		if err := rows.Scan(&test.Check, &test.TestID, &test.Passes, &test.Fails, &last); err != nil {
			return nil, err
		}
		test.LastAt = fromUnix(last)
		out = append(out, test)
	}
	return out, rows.Err()
}

// FlakyChecks lists check-level fallback results for each recent flaky key.
func (s *Store) FlakyChecks(project string, since time.Time) ([]FlakyCheck, error) {
	rows, err := s.db.Query(`SELECT check_id,key,passes,fails,last_at`+flakyKeys+
		` AND test_id='' ORDER BY fails DESC,last_at DESC`, project, unix(since))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FlakyCheck
	for rows.Next() {
		var check FlakyCheck
		var last float64
		if err := rows.Scan(&check.Check, &check.Key, &check.Passes, &check.Fails, &last); err != nil {
			return nil, err
		}
		check.LastAt = fromUnix(last)
		out = append(out, check)
	}
	return out, rows.Err()
}

// MissingTestSources lists checks whose latest report was unavailable.
func (s *Store) MissingTestSources(project string, since time.Time) ([]TestSource, error) {
	rows, err := s.db.Query(`SELECT check_id,reason,last_at FROM test_sources
		WHERE project=? AND ok=0 AND last_at>=? ORDER BY check_id`, project, unix(since))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TestSource
	for rows.Next() {
		var src TestSource
		var last float64
		if err := rows.Scan(&src.Check, &src.Reason, &last); err != nil {
			return nil, err
		}
		src.LastAt = fromUnix(last)
		out = append(out, src)
	}
	return out, rows.Err()
}
