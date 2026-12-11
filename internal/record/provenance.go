package record

import (
	"database/sql"
	"errors"
)

// Info is what a run checked: the commit, whether the working tree had
// changes, the hugin-ci version and, for act runs, the network mode.
type Info struct {
	Commit  string `json:"commit"`
	Dirty   bool   `json:"dirty"`
	Version string `json:"version"`
	Network string `json:"network,omitempty"`
}

// ToolUse is one tool a run used, with its version and where it came from:
// project, path, downloaded, or for act images pinned or actrc.
type ToolUse struct {
	Check   string `json:"check"`
	Tool    string `json:"tool"`
	Version string `json:"version"`
	Source  string `json:"source"`
}

// Provenance is the record of what a run ran. Recorded is false for runs
// made before it was kept.
type Provenance struct {
	Recorded bool      `json:"recorded"`
	Info     Info      `json:"info"`
	Tools    []ToolUse `json:"tools"`
}

const provenanceSchema = `
CREATE TABLE IF NOT EXISTS run_info(run_id TEXT PRIMARY KEY, commit_sha TEXT, dirty INTEGER, version TEXT, network TEXT);
CREATE TABLE IF NOT EXISTS run_tools(run_id TEXT, check_id TEXT, tool TEXT, version TEXT, source TEXT);
CREATE INDEX IF NOT EXISTS run_tools_run ON run_tools(run_id);`

// SetInfo records (or replaces) what the run checked.
func (r *Run) SetInfo(i Info) error {
	dirty := 0
	if i.Dirty {
		dirty = 1
	}
	_, err := r.s.db.Exec(`INSERT INTO run_info(run_id,commit_sha,dirty,version,network) VALUES(?,?,?,?,?)
        ON CONFLICT(run_id) DO UPDATE SET commit_sha=excluded.commit_sha, dirty=excluded.dirty,
        version=excluded.version, network=excluded.network`, r.ID, i.Commit, dirty, i.Version, i.Network)
	return err
}

// AddTools appends tools the run used.
func (r *Run) AddTools(ts []ToolUse) error {
	for _, t := range ts {
		if _, err := r.s.db.Exec(`INSERT INTO run_tools(run_id,check_id,tool,version,source) VALUES(?,?,?,?,?)`,
			r.ID, t.Check, t.Tool, t.Version, t.Source); err != nil {
			return err
		}
	}
	return nil
}

// Provenance returns what run id ran. A database written before the
// provenance tables existed (read-only, so not migrated) has none.
func (s *Store) Provenance(id string) (Provenance, error) {
	var tables int
	if err := s.db.QueryRow(`SELECT count(*) FROM sqlite_schema
        WHERE type='table' AND name IN ('run_info','run_tools')`).Scan(&tables); err != nil {
		return Provenance{}, err
	}
	if tables < 2 {
		return Provenance{}, nil
	}
	var p Provenance
	var dirty int
	err := s.db.QueryRow(`SELECT commit_sha, dirty, version, network FROM run_info WHERE run_id=?`, id).
		Scan(&p.Info.Commit, &dirty, &p.Info.Version, &p.Info.Network)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return Provenance{}, err
	default:
		p.Recorded = true
		p.Info.Dirty = dirty != 0
	}
	rows, err := s.db.Query(`SELECT check_id, tool, version, source FROM run_tools WHERE run_id=? ORDER BY rowid`, id)
	if err != nil {
		return Provenance{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var t ToolUse
		if err := rows.Scan(&t.Check, &t.Tool, &t.Version, &t.Source); err != nil {
			return Provenance{}, err
		}
		p.Tools = append(p.Tools, t)
		p.Recorded = true
	}
	return p, rows.Err()
}
