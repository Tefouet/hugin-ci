package services

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/internal/record"
)

func TestQualitySeriesBreaks(t *testing.T) {
	dir, root := t.TempDir(), t.TempDir()
	q := NewQuality(dir)
	view, err := q.Load(root)
	if err != nil || view.Latest != nil || len(view.Series) != 0 {
		t.Fatalf("empty view %+v, %v", view, err)
	}
	s := openWriter(t, dir)
	const goParts = `[{"name":"coverage","langs":["go"]}]`
	const bothParts = `[{"name":"coverage","langs":["go","js"]}]`
	rows := []record.ScanRow{
		{ID: "a", Profile: "quick", Parts: goParts, Score: new(10.0)},
		{ID: "b", Profile: "full", Parts: bothParts, Score: new(20.0)},
		{ID: "c", Profile: "quick", Parts: goParts, Score: new(30.0)},
		{ID: "d", Profile: "quick", Parts: goParts},
		{ID: "e", Profile: "quick", Parts: bothParts, Score: new(50.0)},
		{ID: "f", Profile: "quick", Parts: goParts, Score: new(60.0), Commit: "abc", TodoTotal: 3},
	}
	for i, row := range rows {
		row.Project, row.At = record.ProjectID(root), time.Unix(int64(i+1), 0)
		if err := s.AddScan(row); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.AddScan(record.ScanRow{ID: "other", Project: "other", At: time.Unix(9, 0)}); err != nil {
		t.Fatal(err)
	}
	view, err = q.Load(root)
	if err != nil || len(view.Series) != 2 {
		t.Fatalf("series %+v, %v", view.Series, err)
	}
	for _, series := range view.Series {
		switch series.Profile {
		case "quick":
			want := []bool{false, false, true, true, true}
			if len(series.Points) != len(want) {
				t.Fatalf("quick %+v", series)
			}
			for i, p := range series.Points {
				at := []int64{1, 3, 4, 5, 6}[i]
				if p.At.Unix() != at || p.Break != want[i] || (p.Score == nil) != (i == 2) || (p.Score != nil && *p.Score != float64(at*10)) {
					t.Errorf("point %d: %+v", i, p)
				}
			}
		case "full":
			if len(series.Points) != 1 || series.Points[0].Break {
				t.Errorf("full %+v", series)
			}
		default:
			t.Errorf("unexpected profile %q", series.Profile)
		}
	}
	last := view.Latest
	if last == nil || last.ID != "f" || last.Profile != "quick" || last.Commit != "abc" || last.At.Unix() != 6 || last.Score == nil || *last.Score != 60 || !last.PartsOK || len(last.Parts) != 1 || last.Parts[0].Name != "coverage" || last.TodoTotal != 3 || last.HTMLExists {
		t.Fatalf("latest %+v", last)
	}
}

func TestReportPathMissing(t *testing.T) {
	dir, root := t.TempDir(), t.TempDir()
	path := filepath.Join(dir, "report.html")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	s := openWriter(t, dir)
	row := record.ScanRow{ID: "report", Project: record.ProjectID(root), At: time.Now(), HTMLPath: path, Parts: "bad", Score: new(12.0)}
	if err := s.AddScan(row); err != nil {
		t.Fatal(err)
	}
	q := NewQuality(dir)
	view, err := q.Load(root)
	if err != nil || view.Latest == nil || !view.Latest.HTMLExists || view.Latest.PartsOK || view.Latest.Score == nil {
		t.Fatalf("latest %+v, %v", view.Latest, err)
	}
	if got, err := q.ReportPath(row.ID); err != nil || got != path {
		t.Fatalf("path %q, %v", got, err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if got, err := q.ReportPath(row.ID); err == nil || got != "" {
		t.Fatalf("removed path %q, %v", got, err)
	}
	if got, err := q.ReportPath("unknown"); err == nil || got != "" {
		t.Fatalf("unknown path %q, %v", got, err)
	}
}
