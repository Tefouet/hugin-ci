package services

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"regexp"
	"slices"

	"github.com/Tefouet/hugin-ci/internal/quality"
	"github.com/Tefouet/hugin-ci/internal/record"
	"github.com/Tefouet/hugin-ci/internal/security"
	"github.com/Tefouet/hugin-ci/internal/toolget"
)

// Security reads the security part of the scans.
type Security struct {
	dataDir  string
	lookPath func(string) (string, error)
}

func NewSecurity(dataDir string) *Security {
	return &Security{dataDir: dataDir, lookPath: securityLookPath}
}

// securityLookPath finds a tool in PATH, else as a verified download, as the
// scan does (toolget.LookPath, with this package's test hooks).
func securityLookPath(tool string) (string, error) {
	path, err := exec.LookPath(tool)
	if err == nil {
		return path, nil
	}
	if toolDownloadable(tool) {
		if p, st := toolLocate(tool); st == toolget.OK {
			return p, nil
		}
	}
	return "", err
}

// SecurityView is the last scan of a project that has a security part. Scan
// is nil when no recorded scan has one.
type SecurityView struct {
	Scan *ScanView
	// Older is true when later scans did not include the security part.
	Older bool
	// Counts is the number of findings by severity, accepted ones left out.
	Counts                map[string]int
	New, Fixed, Unchecked int
	Sections              []SecuritySection
	Tools                 []ToolView
	NotRun                []string
	// Gaps are the security tools the scan missed that are still not
	// installed, with how to install them or where to get them.
	Gaps         []GapView
	Licenses     []LicenseView // denied first, at most findingLimit
	LicenseTotal int
	SBOM         string
	SBOMExists   bool
}

// SecuritySection lists the findings of one category, worst first and the
// accepted ones last, at most findingLimit.
type SecuritySection struct {
	Name  string // secrets, deps, sast, iac, workflows, licenses
	Total int
	Rows  []SecurityFinding
}

// SecurityFinding is one finding. A secret keeps only its redacted line.
type SecurityFinding struct {
	Tool, Rule, Severity    string
	File                    string
	Line                    int
	Title                   string
	Package, Version, Fixed string
	Redacted                string
	Fingerprint, Confidence string
	Status, Reason          string // Status: "", false_positive or accepted_risk
	New                     bool
}

// ToolView says whether a security tool ran, with its version and the date
// of its vulnerability database when it reports one.
type ToolView struct {
	Name, Version, Category string
	Ran                     bool
	DBDate                  string
}

// LicenseView is the license of one dependency.
type LicenseView struct {
	Package, Version, Name string
	Denied                 bool
}

// securityJSON is the part of a scan report the screen reads; a schema 1
// report has no security object.
type securityJSON struct {
	Security *security.Result `json:"security"`
}

// scanLimit is how many recent scans are searched for a security part.
const scanLimit = 100

// Load returns the latest scan of root whose JSON report has a security part.
func (s *Security) Load(root string) (SecurityView, error) {
	view := emptySecurityView()
	store, err := record.OpenReadOnly(s.dataDir)
	if errors.Is(err, record.ErrNoHistory) {
		return view, nil
	}
	if err != nil {
		return view, historyError(err)
	}
	defer store.Close()
	rows, err := store.Scans(record.ProjectID(root), scanLimit)
	if err != nil {
		return view, historyError(err)
	}
	for i, row := range rows {
		result := readSecurity(row.JSONPath)
		if result == nil {
			continue
		}
		view = s.securityView(*result, root)
		view.Scan = newScanView(row)
		view.Older = i > 0
		return view, nil
	}
	return view, nil
}

func emptySecurityView() SecurityView {
	return SecurityView{
		Counts: map[string]int{}, Sections: []SecuritySection{}, Tools: []ToolView{},
		NotRun: []string{}, Gaps: []GapView{}, Licenses: []LicenseView{},
	}
}

// readSecurity returns the security part of the JSON report at path, nil
// when the report is missing, unreadable or has none.
func readSecurity(path string) *security.Result {
	if path == "" {
		return nil
	}
	b, err := os.ReadFile(path)
	if err != nil || !bytes.Contains(b, []byte(`"security"`)) {
		return nil
	}
	var r securityJSON
	if json.Unmarshal(b, &r) != nil {
		return nil
	}
	return r.Security
}

func (s *Security) securityView(r security.Result, root string) SecurityView {
	view := emptySecurityView()
	for _, sev := range security.Severities {
		view.Counts[string(sev)] = r.Counts[sev]
	}
	view.New, view.Fixed, view.Unchecked = r.New, r.Fixed, r.Unchecked
	view.NotRun = nonNil(r.NotRun)
	view.SBOM = r.SBOM
	view.SBOMExists = r.SBOM != "" && reportExists(r.SBOM)

	for _, category := range security.Categories {
		var rows []SecurityFinding
		for _, f := range r.Findings {
			if f.Category == category {
				rows = append(rows, SecurityFinding{
					Tool: f.Tool, Rule: f.Rule, Severity: string(f.Severity), File: f.File, Line: f.Line,
					Title: f.Title, Package: f.Package, Version: f.Version, Fixed: f.Fixed,
					Redacted: f.Redacted, Fingerprint: f.Fingerprint, Confidence: f.Confidence,
					Status: f.Status, Reason: f.Reason, New: f.New,
				})
			}
		}
		if len(rows) == 0 {
			continue
		}
		SortSecurityFindings(rows)
		view.Sections = append(view.Sections, SecuritySection{Name: category, Total: len(rows), Rows: rows[:min(len(rows), findingLimit)]})
	}

	ran := map[string]bool{}
	for _, t := range r.Tools {
		view.Tools = append(view.Tools, ToolView{Name: t.Name, Version: t.Version, Category: t.Category, Ran: t.Ran, DBDate: t.DBDate})
		ran[t.Name] = ran[t.Name] || t.Ran
	}
	for _, tool := range quality.SecurityTools {
		if ran[tool] || !mentions(view.NotRun, tool) {
			continue
		}
		if _, err := s.lookPath(tool); err == nil {
			continue // installed since the scan: the next scan runs it
		}
		gap := GapView{Kind: "tool", Tool: tool, Site: quality.ToolSite(tool)}
		if downloadAllowed(tool) {
			gap.Install = quality.InstallToolsCommand // what the Install button does
		} else if cmd, ok := quality.InstallCommand(tool, root, s.lookPath); ok {
			gap.Install = cmd.String()
		}
		view.Gaps = append(view.Gaps, gap)
	}

	for _, l := range r.Licenses {
		view.Licenses = append(view.Licenses, LicenseView{Package: l.Package, Version: l.Version, Name: l.Name, Denied: l.Denied})
	}
	slices.SortStableFunc(view.Licenses, func(a, b LicenseView) int {
		return cmp.Compare(firstIf(a.Denied), firstIf(b.Denied))
	})
	view.LicenseTotal = len(view.Licenses)
	view.Licenses = view.Licenses[:min(len(view.Licenses), findingLimit)]
	return view
}

// firstIf orders true before false.
func firstIf(b bool) int {
	if b {
		return 0
	}
	return 1
}

// SortSecurityFindings puts the counted findings first, worst first, and the
// accepted ones last; the order is otherwise kept.
func SortSecurityFindings(rows []SecurityFinding) {
	slices.SortStableFunc(rows, func(a, b SecurityFinding) int {
		return cmp.Or(
			cmp.Compare(firstIf(a.Status == ""), firstIf(b.Status == "")),
			cmp.Compare(security.Severity(b.Severity).Rank(), security.Severity(a.Severity).Rank()),
		)
	})
}

// mentions reports whether a not-run line names tool as a word, whatever
// its case: "Trivy" in a sentence, "osv-scanner" but not "osv", and not a
// file or URL part such as ".semgrep.yml" or "securego/gosec".
func mentions(lines []string, tool string) bool {
	word := regexp.MustCompile(`(?i)(^|[^a-z0-9._/-])` + regexp.QuoteMeta(tool) + `($|[^a-z0-9_/-])`)
	return slices.ContainsFunc(lines, word.MatchString)
}
