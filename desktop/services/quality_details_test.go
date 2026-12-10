package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/record"
)

func writeReport(t *testing.T, report map[string]any) string {
	t.Helper()
	b, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "scan.json")
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReadDetails(t *testing.T) {
	root := t.TempDir()
	dups := []map[string]any{}
	for i := range findingLimit + 5 {
		dups = append(dups, map[string]any{"file": fmt.Sprintf("f%d.go", i), "line": 1, "end_line": 9, "tokens": i, "other_file": "o.go", "other_line": 3})
	}
	path := writeReport(t, map[string]any{
		"parts": []map[string]any{
			{"name": "duplication", "weight": 15, "value": 77.5, "langs": []string{"go"}},
			{"name": "todo", "weight": 10, "value": 100, "langs": []string{"go"}},
		},
		"trend":       map[string]any{"comparable": true, "delta": 2.5, "changes": []string{"added x"}, "todo_delta": -1, "has_previous": true},
		"duplication": dups,
		"coverage": []map[string]any{
			{"file": "a.go", "covered": 9, "total": 10, "percent": 90},
			{"file": "b.go", "covered": 1, "total": 10, "percent": 10},
		},
		"checks": []map[string]any{
			{"check": "go", "step": "vet", "status": "passed"},
			{"check": "go", "step": "lint", "status": "not_run", "reason": "missing"},
			{"check": "go", "step": "test", "status": "failed", "tail": "FAIL"},
		},
		"not_run": []string{"complexity of go files not measured: install lizard"},
		"gaps": []map[string]any{
			{"part": "complexity", "lang": "go", "kind": "tool", "tool": "lizard"},
			{"part": "checks", "kind": "profile"},
		},
	})
	d, ok := readDetails(path, root)
	if !ok || !d.GapsKnown || d.Measured != 25 {
		t.Fatalf("details %+v, %v", d, ok)
	}
	if len(d.Criteria) != 6 {
		t.Fatalf("criteria %+v", d.Criteria)
	}
	byName := map[string]Criterion{}
	for _, c := range d.Criteria {
		byName[c.Name] = c
	}
	if c := byName["duplication"]; !c.Measured || c.Value != 77.5 || c.Weight != 15 {
		t.Errorf("duplication %+v", c)
	}
	if c := byName["complexity"]; c.Measured || len(c.Gaps) != 1 || !strings.HasPrefix(c.Gaps[0].Install, "pipx install lizard==") {
		t.Errorf("complexity %+v", c)
	}
	if c := byName["checks"]; len(c.Gaps) != 1 || c.Gaps[0].Kind != "profile" || c.Gaps[0].Install != "" {
		t.Errorf("checks %+v", c)
	}
	if !d.Trend.HasPrevious || d.Trend.Delta != 2.5 || d.Trend.TodoDelta != -1 || len(d.Trend.Changes) != 1 {
		t.Errorf("trend %+v", d.Trend)
	}
	sections := map[string]Section{}
	for _, s := range d.Sections {
		sections[s.Name] = s
	}
	if len(d.Sections) != 3 {
		t.Fatalf("sections %+v", d.Sections)
	}
	dup := sections["duplication"]
	if dup.Total != findingLimit+5 || len(dup.Rows) != findingLimit || dup.Rows[0].Value != findingLimit+4 || dup.Rows[0].Other != "o.go" {
		t.Errorf("duplication total %d, rows %d, first %+v", dup.Total, len(dup.Rows), dup.Rows[0])
	}
	if cov := sections["coverage"]; cov.Rows[0].File != "b.go" || cov.Rows[0].A != 1 || cov.Rows[0].B != 10 {
		t.Errorf("coverage %+v", cov.Rows)
	}
	if chk := sections["checks"].Rows; chk[0].Kind != "failed" || chk[0].Tail != "FAIL" || chk[1].Kind != "not_run" || chk[2].Kind != "passed" {
		t.Errorf("checks %+v", chk)
	}
}

// A report written before the scan recorded its gaps still shows its parts.
func TestReadDetailsWithoutGaps(t *testing.T) {
	path := writeReport(t, map[string]any{
		"parts":   []map[string]any{{"name": "todo", "weight": 10, "value": 100}},
		"not_run": []string{"reason"},
	})
	d, ok := readDetails(path, t.TempDir())
	if !ok || d.GapsKnown || d.Measured != 10 || len(d.NotRun) != 1 || len(d.Sections) != 0 {
		t.Fatalf("details %+v, %v", d, ok)
	}
	if _, ok := readDetails(filepath.Join(t.TempDir(), "missing.json"), ""); ok {
		t.Fatal("read a missing report")
	}
	bad := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(bad, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, ok := readDetails(bad, ""); ok {
		t.Fatal("read a broken report")
	}
}

func TestQualityLoadsDetails(t *testing.T) {
	dir, root := t.TempDir(), t.TempDir()
	path := writeReport(t, map[string]any{"parts": []map[string]any{{"name": "todo", "weight": 10, "value": 100}}, "gaps": []any{}})
	s := openWriter(t, dir)
	row := record.ScanRow{ID: "s", Project: record.ProjectID(root), At: time.Now(), Score: new(100.0), JSONPath: path}
	if err := s.AddScan(row); err != nil {
		t.Fatal(err)
	}
	view, err := NewQuality(dir).Load(root)
	if err != nil || view.Latest == nil || view.Latest.Details == nil || !view.Latest.Details.GapsKnown {
		t.Fatalf("view %+v, %v", view.Latest, err)
	}
}

func TestInstallCommand(t *testing.T) {
	root := t.TempDir()
	if got := installCommand("knip", root); !strings.HasPrefix(got, "cd ") || !strings.HasSuffix(got, " && npm install --save-dev knip") {
		t.Errorf("npm: %q", got)
	}
	for _, f := range []string{"pnpm-lock.yaml", "pnpm-workspace.yaml"} {
		if err := os.WriteFile(filepath.Join(root, f), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if got := installCommand("knip", root); !strings.HasSuffix(got, " && pnpm add -D -w knip") {
		t.Errorf("pnpm workspace: %q", got)
	}
	if got := installCommand("vulture", root); !strings.Contains(got, " install vulture==") {
		t.Errorf("vulture: %q", got)
	}
	if got := installCommand("unknown", root); got != "" {
		t.Errorf("unknown: %q", got)
	}
}

func TestInstallTool(t *testing.T) {
	i18n.Init("en")
	if runtime.GOOS == "windows" {
		t.Skip("a shell script stands in for pipx")
	}
	if err := InstallTool(context.Background(), "rm", t.TempDir(), nil); err == nil || !strings.Contains(err.Error(), "Unknown tool") {
		t.Fatalf("an unknown tool must be refused, got %v", err)
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "pipx"), []byte("#!/bin/sh\necho broken index >&2\nexit 3\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	env := []string{"PATH=" + bin}
	err := InstallTool(context.Background(), "lizard", t.TempDir(), env)
	if err == nil || !strings.Contains(err.Error(), "lizard was not installed") || !strings.Contains(err.Error(), "broken index") {
		t.Fatalf("a failed install must say so with the output, got %v", err)
	}
	err = InstallTool(context.Background(), "deadcode", t.TempDir(), env)
	if err == nil || !strings.Contains(err.Error(), "brew install go") {
		t.Fatalf("a missing installer must say what to install, got %v", err)
	}
}

func TestInstallToolFetchesPinned(t *testing.T) {
	i18n.Init("en")
	savedD, savedF := toolDownloadable, toolFetch
	t.Cleanup(func() { toolDownloadable, toolFetch = savedD, savedF })
	toolDownloadable = func(tool string) bool { return tool == "trivy" }
	var fetched []string
	toolFetch = func(_ context.Context, tool string, _ io.Writer) (string, error) {
		fetched = append(fetched, tool)
		return "/data/tools/" + tool, nil
	}
	t.Setenv("PATH", t.TempDir()) // no brew: only a download can install trivy
	if err := InstallTool(context.Background(), "trivy", t.TempDir(), nil); err != nil {
		t.Fatal(err)
	}
	if len(fetched) != 1 || fetched[0] != "trivy" {
		t.Fatalf("fetched %v", fetched)
	}
	toolFetch = func(context.Context, string, io.Writer) (string, error) { return "", errors.New("checksum mismatch") }
	err := InstallTool(context.Background(), "trivy", t.TempDir(), nil)
	if err == nil || !strings.Contains(err.Error(), "trivy was not installed") || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("a failed download must say so, got %v", err)
	}
}

// tools.download: false in the user config forbids the download: the
// installer runs instead.
func TestInstallToolHonorsDownloadOff(t *testing.T) {
	i18n.Init("en")
	savedD, savedF := toolDownloadable, toolFetch
	t.Cleanup(func() { toolDownloadable, toolFetch = savedD, savedF })
	toolDownloadable = func(tool string) bool { return tool == "trivy" }
	toolFetch = func(context.Context, string, io.Writer) (string, error) {
		t.Fatal("downloads are off: nothing must be fetched")
		return "", nil
	}
	downloadsOff(t)
	t.Setenv("PATH", t.TempDir()) // no brew: the installer cannot run
	err := InstallTool(context.Background(), "trivy", t.TempDir(), nil)
	if err == nil || !strings.Contains(err.Error(), "brew") {
		t.Fatalf("the installer path must be taken, got %v", err)
	}
}

func TestSourcePath(t *testing.T) {
	i18n.Init("en")
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "src"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "src", "a.go"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	// The resolved path is returned, the one that was checked (temp
	// directories are behind a symlink on macOS).
	want, err := filepath.EvalSymlinks(filepath.Join(root, "src", "a.go"))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := SourcePath(root, "src/a.go"); err != nil || got != want {
		t.Fatalf("path %q, %v, want %q", got, err, want)
	}
	for _, file := range []string{"", "../a.go", "/etc/hosts", "src", "src/missing.go"} {
		if _, err := SourcePath(root, file); err == nil {
			t.Errorf("accepted %q", file)
		}
	}
}

func TestSourcePathRefusesSymlinkOutside(t *testing.T) {
	i18n.Init("en")
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "hosts")
	if err := os.WriteFile(outside, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Skip("no symlinks:", err)
	}
	if err := os.WriteFile(filepath.Join(root, "real.go"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real.go", filepath.Join(root, "inside")); err != nil {
		t.Fatal(err)
	}
	if got, err := SourcePath(root, "link"); err == nil {
		t.Fatalf("followed a link out of the root: %q", got)
	}
	want, err := filepath.EvalSymlinks(filepath.Join(root, "real.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"real.go", "inside"} {
		if got, err := SourcePath(root, file); err != nil || got != want {
			t.Errorf("SourcePath(%q) = %q, %v, want %q", file, got, err, want)
		}
	}
}
