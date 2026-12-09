package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/internal/quality"
	"github.com/Tefouet/hugin-ci/internal/record"
	"github.com/Tefouet/hugin-ci/internal/security"
	"github.com/Tefouet/hugin-ci/internal/toolget"
)

func writeJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "scan.json")
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

// fakeLook finds only the named programs.
func fakeLook(found ...string) func(string) (string, error) {
	return func(name string) (string, error) {
		if slices.Contains(found, name) {
			return "/bin/" + name, nil
		}
		return "", errors.New("not found")
	}
}

func TestSecurityNoScan(t *testing.T) {
	view, err := NewSecurity(t.TempDir()).Load(t.TempDir())
	if err != nil || view.Scan != nil || view.Sections == nil || view.Gaps == nil || view.Licenses == nil || view.Tools == nil || view.NotRun == nil {
		t.Fatalf("view %+v, %v", view, err)
	}
}

// A schema 1 report has no security part: the screen shows the last scan
// that had one, even when later scans did not.
func TestSecurityReadsSchema2AndSkipsSchema1(t *testing.T) {
	dir, root := t.TempDir(), t.TempDir()
	sbom := filepath.Join(t.TempDir(), "sbom.cdx.json")
	if err := os.WriteFile(sbom, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	findings := []security.Finding{
		{Category: "deps", Tool: "trivy", Rule: "CVE-1", Severity: security.Medium, File: "go.sum", Package: "x", Version: "1.0", Fixed: "1.1", Fingerprint: "m"},
		{Category: "deps", Tool: "trivy", Rule: "CVE-2", Severity: security.Critical, File: "go.sum", Status: "accepted_risk", Reason: "not reachable", Fingerprint: "accepted"},
		{Category: "deps", Tool: "trivy", Rule: "CVE-3", Severity: security.High, File: "go.sum", Fingerprint: "h", New: true},
		{Category: "secrets", Tool: "gitleaks", Rule: "aws", Severity: security.High, File: "a.env", Line: 3, Redacted: "KEY=REDACTED", Fingerprint: "s"},
	}
	for i := range findingLimit + 3 {
		findings = append(findings, security.Finding{Category: "sast", Tool: "gosec", Rule: "G101", Severity: security.Low, File: fmt.Sprintf("f%d.go", i)})
	}
	result := security.Result{
		Findings: findings,
		Counts:   map[security.Severity]int{security.High: 2, security.Medium: 1, security.Low: findingLimit + 3},
		Tools: []security.ToolRun{
			{Name: "trivy", Version: "0.60", Category: "deps", Ran: true, DBDate: "2026-12-01"},
			{Name: "gosec", Category: "sast", Ran: false},
			{Name: "bandit", Category: "sast", Ran: false},
		},
		NotRun: []string{
			"Code: gosec not run: not found in PATH",
			"Code: bandit not run: not found in PATH",
			"IaC: hadolint not run: it is not installed; to install it: https://github.com/hadolint/hadolint",
			"Workflows: Zizmor not run: it is not installed; to install it: https://docs.zizmor.sh",
			"Code: opengrep not run: the project has no rules of its own (.semgrep.yml, .semgrep.yaml or a .semgrep folder)",
			"Licenses: trivy failed",
		},
		Licenses: []security.License{
			{Package: "a", Version: "1", Name: "MIT"},
			{Package: "b", Version: "2", Name: "GPL-3.0", Denied: true},
		},
		SBOM: sbom, New: 1, Fixed: 2, Unchecked: 3,
	}
	withSecurity := writeJSON(t, map[string]any{"schema": 2, "security": result})
	schema1 := writeJSON(t, map[string]any{"schema": 1, "parts": []any{}})
	s := openWriter(t, dir)
	for i, row := range []record.ScanRow{
		{ID: "old", JSONPath: schema1},
		{ID: "sec", JSONPath: withSecurity, Profile: "full", Commit: "abc"},
		{ID: "missing", JSONPath: filepath.Join(dir, "gone.json")},
		{ID: "new", JSONPath: schema1},
	} {
		row.Project, row.At = record.ProjectID(root), time.Unix(int64(i+1), 0)
		if err := s.AddScan(row); err != nil {
			t.Fatal(err)
		}
	}

	sec := NewSecurity(dir)
	// gosec and hadolint are still missing; bandit was installed since;
	// zizmor is missing and there is no Homebrew.
	sec.lookPath = fakeLook("bandit", "trivy")
	view, err := sec.Load(root)
	if err != nil || view.Scan == nil || view.Scan.ID != "sec" || view.Scan.Commit != "abc" || !view.Older {
		t.Fatalf("scan %+v, %v", view.Scan, err)
	}
	if view.Counts["critical"] != 0 || view.Counts["high"] != 2 || view.Counts["info"] != 0 || len(view.Counts) != 5 {
		t.Fatalf("counts %v", view.Counts)
	}
	if view.New != 1 || view.Fixed != 2 || view.Unchecked != 3 {
		t.Fatalf("new %d fixed %d unchecked %d", view.New, view.Fixed, view.Unchecked)
	}
	var names []string
	for _, section := range view.Sections {
		names = append(names, section.Name)
	}
	if !slices.Equal(names, []string{"secrets", "deps", "sast"}) {
		t.Fatalf("sections %v", names)
	}
	deps := view.Sections[1]
	if deps.Total != 3 || deps.Rows[0].Fingerprint != "h" || deps.Rows[1].Fingerprint != "m" || deps.Rows[2].Status != "accepted_risk" || deps.Rows[2].Reason != "not reachable" || !deps.Rows[0].New {
		t.Fatalf("deps %+v", deps)
	}
	if secret := view.Sections[0].Rows[0]; secret.Redacted != "KEY=REDACTED" || secret.Line != 3 {
		t.Fatalf("secret %+v", secret)
	}
	if sast := view.Sections[2]; sast.Total != findingLimit+3 || len(sast.Rows) != findingLimit {
		t.Fatalf("sast total %d rows %d", sast.Total, len(sast.Rows))
	}
	if len(view.Tools) != 3 || view.Tools[0] != (ToolView{Name: "trivy", Version: "0.60", Category: "deps", Ran: true, DBDate: "2026-12-01"}) {
		t.Fatalf("tools %+v", view.Tools)
	}
	gosec, _ := quality.InstallCommand("gosec", root, sec.lookPath)
	if !strings.Contains(gosec.String(), "gosec@v") {
		t.Fatalf("gosec installs a pinned version, got %q", gosec)
	}
	want := []GapView{
		{Kind: "tool", Tool: "gosec", Install: gosec.String(), Site: "https://github.com/securego/gosec"},
		{Kind: "tool", Tool: "hadolint", Site: "https://github.com/hadolint/hadolint"},
		{Kind: "tool", Tool: "zizmor", Site: "https://docs.zizmor.sh"},
	}
	if !slices.Equal(view.Gaps, want) {
		t.Fatalf("gaps %+v", view.Gaps)
	}
	if view.LicenseTotal != 2 || view.Licenses[0].Name != "GPL-3.0" || !view.Licenses[0].Denied || view.Licenses[1].Name != "MIT" {
		t.Fatalf("licenses %+v", view.Licenses)
	}
	if view.SBOM != sbom || !view.SBOMExists {
		t.Fatalf("sbom %q %v", view.SBOM, view.SBOMExists)
	}

	// With Homebrew, a Homebrew tool gets its command.
	sec.lookPath = fakeLook("brew")
	view, _ = sec.Load(root)
	if i := slices.IndexFunc(view.Gaps, func(g GapView) bool { return g.Tool == "zizmor" }); i < 0 || view.Gaps[i].Install != "brew install zizmor" {
		t.Fatalf("gaps with brew %+v", view.Gaps)
	}

	// The latest scan with a security part is not Older.
	if err := os.Remove(sbom); err != nil {
		t.Fatal(err)
	}
	row := record.ScanRow{ID: "latest", Project: record.ProjectID(root), At: time.Unix(10, 0), JSONPath: withSecurity}
	if err := s.AddScan(row); err != nil {
		t.Fatal(err)
	}
	view, err = sec.Load(root)
	if err != nil || view.Scan.ID != "latest" || view.Older || view.SBOMExists {
		t.Fatalf("latest %+v older %v sbom %v, %v", view.Scan, view.Older, view.SBOMExists, err)
	}
}

func TestMentionsTool(t *testing.T) {
	for _, tc := range []struct {
		line, tool string
		want       bool
	}{
		{"Dependencies: not examined: neither osv-scanner nor Trivy is installed", "trivy", true},
		{"Dependencies: not examined: neither osv-scanner nor Trivy is installed", "osv-scanner", true},
		{"Code: opengrep not run: no rules (.semgrep.yml)", "semgrep", false},
		{"see https://github.com/securego/gosec", "gosec", false},
		{"Code: gosec-ng not run", "gosec", false},
		{"Licences : non examiné : Trivy n'est pas installé", "trivy", true},
	} {
		if got := mentions([]string{tc.line}, tc.tool); got != tc.want {
			t.Errorf("mentions(%q, %q) = %v", tc.line, tc.tool, got)
		}
	}
}

func TestSecurityGapForDownloadableToolShowsTheDownload(t *testing.T) {
	saved := toolDownloadable
	t.Cleanup(func() { toolDownloadable = saved })
	toolDownloadable = func(tool string) bool { return tool == "gosec" }
	dir, root := t.TempDir(), t.TempDir()
	result := security.Result{
		Tools:  []security.ToolRun{{Name: "gosec", Category: "sast"}},
		NotRun: []string{"Code: gosec not run: not found in PATH"},
	}
	path := writeJSON(t, map[string]any{"schema": 2, "security": result})
	row := record.ScanRow{ID: "dl", JSONPath: path, Project: record.ProjectID(root), At: time.Unix(1, 0)}
	if err := openWriter(t, dir).AddScan(row); err != nil {
		t.Fatal(err)
	}
	sec := NewSecurity(dir)
	sec.lookPath = fakeLook()
	view, err := sec.Load(root)
	if err != nil || len(view.Gaps) != 1 || view.Gaps[0].Tool != "gosec" || view.Gaps[0].Install != "hugin-ci install --tools" {
		t.Fatalf("gaps %+v, %v", view.Gaps, err)
	}
}

func TestSecurityGapShowsInstallerWhenDownloadsOff(t *testing.T) {
	saved := toolDownloadable
	t.Cleanup(func() { toolDownloadable = saved })
	toolDownloadable = func(tool string) bool { return tool == "gosec" }
	downloadsOff(t)
	dir, root := t.TempDir(), t.TempDir()
	result := security.Result{
		Tools:  []security.ToolRun{{Name: "gosec", Category: "sast"}},
		NotRun: []string{"Code: gosec not run: not found in PATH"},
	}
	path := writeJSON(t, map[string]any{"schema": 2, "security": result})
	row := record.ScanRow{ID: "off", JSONPath: path, Project: record.ProjectID(root), At: time.Unix(1, 0)}
	if err := openWriter(t, dir).AddScan(row); err != nil {
		t.Fatal(err)
	}
	sec := NewSecurity(dir)
	sec.lookPath = fakeLook("go")
	view, err := sec.Load(root)
	if err != nil || len(view.Gaps) != 1 || !strings.HasPrefix(view.Gaps[0].Install, "go install github.com/securego/gosec") {
		t.Fatalf("gaps %+v, %v", view.Gaps, err)
	}
}

// A tool downloaded since the scan (the Install button) is no longer a gap.
func TestSecurityGapGoneOnceDownloaded(t *testing.T) {
	savedD, savedL := toolDownloadable, toolLocate
	t.Cleanup(func() { toolDownloadable, toolLocate = savedD, savedL })
	toolDownloadable = func(tool string) bool { return tool == "gosec" }
	toolLocate = func(tool string) (string, toolget.State) {
		if tool == "gosec" {
			return "/data/tools/gosec/2.0/gosec", toolget.OK
		}
		return "", toolget.Missing
	}
	t.Setenv("PATH", t.TempDir())
	dir, root := t.TempDir(), t.TempDir()
	result := security.Result{
		Tools:  []security.ToolRun{{Name: "gosec", Category: "sast"}},
		NotRun: []string{"Code: gosec not run: not found in PATH"},
	}
	path := writeJSON(t, map[string]any{"schema": 2, "security": result})
	row := record.ScanRow{ID: "got", JSONPath: path, Project: record.ProjectID(root), At: time.Unix(1, 0)}
	if err := openWriter(t, dir).AddScan(row); err != nil {
		t.Fatal(err)
	}
	view, err := NewSecurity(dir).Load(root)
	if err != nil || len(view.Gaps) != 0 {
		t.Fatalf("gaps %+v, %v", view.Gaps, err)
	}
}
