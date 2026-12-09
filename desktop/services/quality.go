package services

import (
	"errors"
	"maps"
	"os"
	"slices"
	"time"

	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/record"
	"github.com/Tefouet/hugin-ci/internal/scan"
)

type Quality struct{ dataDir string }

func NewQuality(dataDir string) *Quality { return &Quality{dataDir: dataDir} }

type QualityView struct {
	Series []Series
	Latest *ScanView
}

type Series struct {
	Profile string
	Points  []Point
}

type Point struct {
	At    time.Time
	Score *float64
	Break bool
}

type ScanView struct {
	ID, Profile, Commit string
	At                  time.Time
	Score               *float64
	Parts               []scan.PartView
	PartsOK             bool
	TodoTotal           int
	HTMLPath            string
	HTMLExists          bool
	// Details is nil when the scan's JSON report is missing or unreadable.
	Details *Details
}

func (q *Quality) Load(root string) (QualityView, error) {
	view := QualityView{Series: []Series{}}
	store, err := record.OpenReadOnly(q.dataDir)
	if errors.Is(err, record.ErrNoHistory) {
		return view, nil
	}
	if err != nil {
		return view, historyError(err)
	}
	defer store.Close()
	rows, err := store.Scans(record.ProjectID(root), 100)
	if err != nil {
		return view, historyError(err)
	}
	if len(rows) == 0 {
		return view, nil
	}

	last := rows[0]
	view.Latest = newScanView(last)
	view.Latest.Details, _ = readDetails(last.JSONPath, root)

	byProfile := make(map[string][]record.ScanRow)
	for _, row := range slices.Backward(rows) {
		byProfile[row.Profile] = append(byProfile[row.Profile], row)
	}
	for _, profile := range slices.Sorted(maps.Keys(byProfile)) {
		rows := byProfile[profile]
		series := Series{Profile: profile, Points: make([]Point, len(rows))}
		for i, row := range rows {
			series.Points[i] = Point{
				At: row.At, Score: row.Score,
				Break: row.Score == nil || (i > 0 && !scan.Comparable(rows[i-1], row)),
			}
		}
		view.Series = append(view.Series, series)
	}
	return view, nil
}

// newScanView is the summary of one scan, without its details.
func newScanView(row record.ScanRow) *ScanView {
	parts, ok := scan.PartViews(row.Parts)
	return &ScanView{
		ID: row.ID, Profile: row.Profile, Commit: row.Commit, At: row.At, Score: row.Score,
		Parts: parts, PartsOK: ok, TodoTotal: row.TodoTotal,
		HTMLPath: row.HTMLPath, HTMLExists: reportExists(row.HTMLPath),
	}
}

func reportExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func (q *Quality) ReportPath(id string) (string, error) {
	store, err := record.OpenReadOnly(q.dataDir)
	if err != nil {
		return "", historyError(err)
	}
	defer store.Close()
	row, err := store.Scan(id)
	if err != nil {
		return "", historyError(err)
	}
	if !reportExists(row.HTMLPath) {
		return "", errors.New(i18n.T("app.err.reportmissing"))
	}
	return row.HTMLPath, nil
}
