package record

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const keepScans = 100

// ScanRow is one `hugin-ci scan` result. HTMLPath and JSONPath are empty when
// the reports were written to a user-chosen --out location.
type ScanRow struct {
	ID, Project, Profile, Commit string
	At                           time.Time
	Score                        *float64
	Parts                        string // JSON
	TodoTotal                    int
	HTMLPath, JSONPath           string
}

// ProjectID returns a per-path project id: base name plus 8 hex chars of the
// SHA-256 of the absolute, cleaned root.
func ProjectID(root string) string {
	abs, err := filepath.Abs(root)
	if err != nil {
		abs = filepath.Clean(root)
	}
	sum := sha256.Sum256([]byte(abs))
	return filepath.Base(abs) + "-" + hex.EncodeToString(sum[:])[:8]
}

// AddScan inserts r, then prunes the project to its last 100 rows by At.
// Report files of pruned rows are deleted only inside <dataDir>/scans/.
func (s *Store) AddScan(r ScanRow) error {
	var score sql.NullFloat64
	if r.Score != nil {
		score = sql.NullFloat64{Float64: *r.Score, Valid: true}
	}
	_, err := s.db.Exec(`INSERT INTO scans(id,project,profile,at,commit_sha,score,parts,todo_total,html,json)
		VALUES(?,?,?,?,?,?,?,?,?,?)`,
		r.ID, r.Project, r.Profile, unix(r.At), r.Commit, score, r.Parts, r.TodoTotal, r.HTMLPath, r.JSONPath)
	if err != nil {
		return err
	}
	return s.pruneScans(r.Project)
}

func (s *Store) pruneScans(project string) error {
	rows, err := s.db.Query(`SELECT id,html,json FROM scans WHERE project=? AND id NOT IN
		(SELECT id FROM scans WHERE project=? ORDER BY at DESC, rowid DESC LIMIT ?)`, project, project, keepScans)
	if err != nil {
		return err
	}
	type old struct{ id, html, json string }
	var olds []old
	for rows.Next() {
		var o old
		var h, j sql.NullString
		if err := rows.Scan(&o.id, &h, &j); err != nil {
			rows.Close()
			return err
		}
		o.html, o.json = h.String, j.String
		olds = append(olds, o)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, o := range olds {
		if _, err := s.db.Exec(`DELETE FROM scans WHERE id=?`, o.id); err != nil {
			return err
		}
		s.removeScanFile(o.html)
		s.removeScanFile(o.json)
	}
	return nil
}

// removeScanFile deletes p only if its cleaned absolute path is inside
// <dataDir>/scans/ (separator-aware, so scans-evil/ does not match).
func (s *Store) removeScanFile(p string) {
	if p == "" {
		return
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return
	}
	root, err := filepath.Abs(filepath.Join(s.dir, "scans"))
	if err != nil {
		return
	}
	if !strings.HasPrefix(abs, root+string(filepath.Separator)) {
		return
	}
	os.Remove(abs)
}

// LastScan returns the latest row for the project and profile.
func (s *Store) LastScan(project, profile string) (ScanRow, bool, error) {
	var r ScanRow
	var at float64
	var score sql.NullFloat64
	var commit, parts, h, j sql.NullString
	var todo sql.NullInt64
	err := s.db.QueryRow(`SELECT id,project,profile,at,commit_sha,score,parts,todo_total,html,json FROM scans
		WHERE project=? AND profile=? ORDER BY at DESC, rowid DESC LIMIT 1`, project, profile).
		Scan(&r.ID, &r.Project, &r.Profile, &at, &commit, &score, &parts, &todo, &h, &j)
	if err == sql.ErrNoRows {
		return ScanRow{}, false, nil
	}
	if err != nil {
		return ScanRow{}, false, err
	}
	r.At = fromUnix(at)
	if score.Valid {
		v := score.Float64
		r.Score = &v
	}
	r.Commit, r.Parts, r.HTMLPath, r.JSONPath = commit.String, parts.String, h.String, j.String
	r.TodoTotal = int(todo.Int64)
	return r, true, nil
}
