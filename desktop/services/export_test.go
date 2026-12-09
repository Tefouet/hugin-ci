package services

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/record"
)

func TestExportLog(t *testing.T) {
	i18n.Init("en")
	dir := t.TempDir()
	store := openWriter(t, dir)
	h := NewHistory(dir, record.PIDAlive)

	r := begin(t, store, record.Meta{Project: "optistore", Branch: "main", Kind: "workflow", Source: "app"})
	io.WriteString(r.Output(), "\x1b[32m✅ Success\x1b[0m - build\n\x1b]0;title\x07plain line\nno newline")
	finish(t, r, 1)

	dest := filepath.Join(t.TempDir(), "run.log")
	if err := h.ExportLog(r.ID, dest); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	for _, want := range []string{"# hugin-ci · optistore · main · workflow\n", "# run " + r.ID + " · app · failed\n",
		"✅ Success - build\nplain line\nno newline"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "\x1b") {
		t.Fatalf("terminal sequences kept: %q", got)
	}
	if leftovers, _ := filepath.Glob(filepath.Join(filepath.Dir(dest), ".hugin-ci-export-*")); len(leftovers) != 0 {
		t.Fatalf("temporary files left: %v", leftovers)
	}

	if err := h.ExportLog("unknown", filepath.Join(t.TempDir(), "x.log")); err == nil {
		t.Fatal("exported an unknown run")
	}
	if err := h.ExportLog(r.ID, filepath.Join(t.TempDir(), "missing-dir", "x.log")); err == nil {
		t.Fatal("exported into a missing directory")
	}
}

func TestLogExportName(t *testing.T) {
	started := time.Date(2026, 12, 9, 0, 43, 39, 0, time.Local)
	if got := LogExportName(RunRow{Project: "Gestion de stock/optistore", Kind: "workflow", Started: started}); got != "Gestion-de-stock-optistore-workflow-20261209-004339.log" {
		t.Fatalf("name %q", got)
	}
	if got := LogExportName(RunRow{Started: started}); got != "hugin-ci-run-20261209-004339.log" {
		t.Fatalf("empty name %q", got)
	}
}
