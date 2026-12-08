package record

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func openScanStore(t *testing.T) (*Store, string) {
	t.Helper()
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, dir
}

func TestProjectIDDistinct(t *testing.T) {
	a, b := ProjectID("/a/app"), ProjectID("/b/app")
	if a == b {
		t.Fatalf("same id %q", a)
	}
	for _, id := range []string{a, b} {
		if !strings.HasPrefix(id, "app-") || len(id) != len("app-")+8 {
			t.Fatalf("bad id %q", id)
		}
	}
	if ProjectID("/a/app") != a || ProjectID("/a/app/") != a {
		t.Fatal("id not stable")
	}
}

func TestAddScanLast(t *testing.T) {
	s, _ := openScanStore(t)
	now := time.Now()
	sc := 80.0
	if err := s.AddScan(ScanRow{ID: "1", Project: "p", Profile: "x", At: now.Add(-time.Hour), Score: &sc, Commit: "aaa", Parts: `{}`, TodoTotal: 2}); err != nil {
		t.Fatal(err)
	}
	if err := s.AddScan(ScanRow{ID: "2", Project: "p", Profile: "x", At: now, Commit: "bbb"}); err != nil {
		t.Fatal(err)
	}
	if err := s.AddScan(ScanRow{ID: "3", Project: "p", Profile: "other", At: now.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	r, ok, err := s.LastScan("p", "x")
	if err != nil || !ok || r.ID != "2" || r.Commit != "bbb" {
		t.Fatalf("got %+v %v %v", r, ok, err)
	}
	if _, ok, _ := s.LastScan("p", "none"); ok {
		t.Fatal("unexpected row")
	}
}

func TestScanPruneDeletesOnlyDataFiles(t *testing.T) {
	s, dir := openScanStore(t)
	inDir := filepath.Join(dir, "scans", "p")
	if err := os.MkdirAll(inDir, 0o700); err != nil {
		t.Fatal(err)
	}
	evilDir := filepath.Join(dir, "scans-evil")
	os.MkdirAll(evilDir, 0o700)
	outDir := t.TempDir()
	mk := func(p string) string {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	oldHTML, oldJSON := mk(filepath.Join(inDir, "old.html")), mk(filepath.Join(inDir, "old.json"))
	outside := mk(filepath.Join(outDir, "report.html"))
	evil := mk(filepath.Join(evilDir, "r.json"))
	base := time.Now().Add(-48 * time.Hour)
	add := func(id string, i int, h, j string) {
		if err := s.AddScan(ScanRow{ID: id, Project: "p", Profile: "x", At: base.Add(time.Duration(i) * time.Minute), HTMLPath: h, JSONPath: j}); err != nil {
			t.Fatal(err)
		}
	}
	add("oldest", 0, oldHTML, oldJSON)
	add("out", 1, outside, evil)
	for i := 2; i < 101; i++ {
		add("r"+string(rune('a'+i%26))+strings.Repeat("z", i), i, "", "")
	}
	// 101 rows now: oldest pruned.
	if _, err := os.Stat(oldHTML); !os.IsNotExist(err) {
		t.Fatalf("old html should be deleted: %v", err)
	}
	if _, err := os.Stat(oldJSON); !os.IsNotExist(err) {
		t.Fatal("old json should be deleted")
	}
	add("last", 200, "", "")
	// "out" is now pruned too: its outside files must survive.
	for _, p := range []string{outside, evil} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("outside file deleted: %s", p)
		}
	}
	var n int
	s.db.QueryRow(`SELECT count(*) FROM scans WHERE project='p'`).Scan(&n)
	if n != 100 {
		t.Fatalf("rows=%d want 100", n)
	}
	var gone int
	s.db.QueryRow(`SELECT count(*) FROM scans WHERE id='out'`).Scan(&gone)
	if gone != 0 {
		t.Fatal("out row should be pruned")
	}
}

func TestScanNullScore(t *testing.T) {
	s, _ := openScanStore(t)
	if err := s.AddScan(ScanRow{ID: "1", Project: "p", Profile: "x", At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	r, ok, err := s.LastScan("p", "x")
	if err != nil || !ok || r.Score != nil {
		t.Fatalf("got %+v %v %v", r, ok, err)
	}
}

func TestScansOrderAllProfiles(t *testing.T) {
	s, _ := openScanStore(t)
	at := time.Unix(120, 0)
	for _, row := range []ScanRow{
		{ID: "first", Project: "p", Profile: "release", At: at},
		{ID: "second", Project: "p", Profile: "quick", At: at},
		{ID: "older", Project: "p", Profile: "full", At: at.Add(-time.Second)},
		{ID: "other", Project: "q", Profile: "quick", At: at.Add(time.Minute)},
	} {
		if err := s.AddScan(row); err != nil {
			t.Fatal(err)
		}
	}
	for limit, want := range map[int][]string{2: {"second", "first"}, 100: {"second", "first", "older"}} {
		rows, err := s.Scans("p", limit)
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, row := range rows {
			ids = append(ids, row.ID)
		}
		if !slices.Equal(ids, want) {
			t.Errorf("limit %d: got %v, want %v", limit, ids, want)
		}
	}
}

func TestScanByID(t *testing.T) {
	s, _ := openScanStore(t)
	score := 0.0
	for _, want := range []ScanRow{
		{ID: "scored", Project: "p", Profile: "full", At: time.Unix(120, 0), Commit: "abc",
			Score: &score, Parts: "[]", TodoTotal: 3, HTMLPath: "report.html", JSONPath: "report.json"},
		{ID: "empty", Project: "p", Profile: "quick", At: time.Unix(130, 0)},
	} {
		if err := s.AddScan(want); err != nil {
			t.Fatal(err)
		}
		got, err := s.Scan(want.ID)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("Scan(%q) = %+v, %v; want %+v", want.ID, got, err, want)
		}
	}
	if _, err := s.Scan("missing"); !errors.Is(err, ErrNoScan) {
		t.Fatalf("unknown scan: %v", err)
	}
}
