package security

import (
	"context"
	"encoding/json"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/i18n"
)

func init() {
	runners = append(runners, runner{Category: CategoryDeps, Run: runDeps})
}

// runDeps looks for vulnerable dependencies with osv-scanner, else Trivy.
// Both keep the project offline: they only download their database, and not
// even that when o.Offline.
func runDeps(ctx context.Context, _ gitx.Repo, o Options) Output {
	switch {
	case hasTool(o, "osv-scanner"):
		return runOSV(ctx, o)
	case hasTool(o, "trivy"):
		return runTrivyVuln(ctx, o)
	}
	if line, ok := fetchFailed(o, CategoryDeps, "trivy"); ok {
		return Output{NotRun: []string{line}}
	}
	return Output{NotRun: []string{i18n.T("security.notrun.deps.notools", CategoryLabel(CategoryDeps))}}
}

// osvArgs is the osv-scanner command line: the vulnerability database is
// local, downloaded or updated first unless offline.
func osvArgs(o Options) []string {
	args := []string{"scan", "source", "-r", "--format", "json"}
	if o.Offline {
		args = append(args, "--offline")
	} else {
		// --no-resolve: transitive resolution would send package names to deps.dev.
		args = append(args, "--offline-vulnerabilities", "--download-offline-databases", "--no-resolve")
	}
	return append(args, ".")
}

// trivyVulnArgs is the Trivy command line for vulnerable dependencies.
func trivyVulnArgs(o Options) []string {
	args := append([]string{"fs", "--scanners", "vuln", "--format", "json", "--quiet"}, trivyOfflineArgs(o)...)
	return append(args, ".")
}

func runOSV(ctx context.Context, o Options) Output {
	tool := ToolRun{Name: "osv-scanner", Category: CategoryDeps}
	var raw json.RawMessage
	// osv-scanner exits 1 when it finds vulnerabilities and 128 when there is
	// no lockfile: valid JSON is a result either way.
	if line, ok := toolJSON(ctx, o, CategoryDeps, tool.Name, &raw, osvArgs(o)...); !ok {
		return Output{Tools: []ToolRun{tool}, NotRun: []string{line}}
	}
	fs, err := parseOSV(raw, o.root)
	if err != nil {
		return Output{Tools: []ToolRun{tool}, NotRun: []string{notRun(CategoryDeps, tool.Name, err)}}
	}
	tool.Ran = true
	if out, err := runTool(ctx, o, tool.Name, "--version"); err == nil {
		tool.Version = parseOSVVersion(out)
	}
	return Output{Tools: []ToolRun{tool}, Findings: fs}
}

func runTrivyVuln(ctx context.Context, o Options) Output {
	tool := ToolRun{Name: "trivy", Category: CategoryDeps}
	var raw json.RawMessage
	if line, ok := toolJSON(ctx, o, CategoryDeps, tool.Name, &raw, trivyVulnArgs(o)...); !ok {
		return Output{Tools: []ToolRun{tool}, NotRun: []string{line}}
	}
	fs, err := parseTrivyVuln(raw)
	if err != nil {
		return Output{Tools: []ToolRun{tool}, NotRun: []string{notRun(CategoryDeps, tool.Name, err)}}
	}
	tool.Ran = true
	tool.Version, tool.DBDate = trivyVersion(ctx, o)
	return Output{Tools: []ToolRun{tool}, Findings: fs}
}

// trivyVersion asks Trivy for its version and the date of its vulnerability
// database; it reads only local files.
func trivyVersion(ctx context.Context, o Options) (version, dbDate string) {
	out, err := runTool(ctx, o, "trivy", "--version", "--format", "json")
	if err != nil {
		return "", ""
	}
	return parseTrivyVersion(out)
}

// osvReport is the part of osv-scanner's JSON report that is used.
type osvReport struct {
	Results []struct {
		Source struct {
			Path string `json:"path"`
		} `json:"source"`
		Packages []struct {
			Package struct {
				Name    string `json:"name"`
				Version string `json:"version"`
			} `json:"package"`
			Vulnerabilities []osvVuln `json:"vulnerabilities"`
			Groups          []struct {
				IDs         []string `json:"ids"`
				Aliases     []string `json:"aliases"`
				MaxSeverity string   `json:"max_severity"`
			} `json:"groups"`
		} `json:"packages"`
	} `json:"results"`
}

type osvVuln struct {
	ID               string          `json:"id"`
	Aliases          []string        `json:"aliases"`
	Summary          string          `json:"summary"`
	DatabaseSpecific json.RawMessage `json:"database_specific"`
	Affected         []struct {
		Package struct {
			Name string `json:"name"`
		} `json:"package"`
		Ranges []struct {
			Events []map[string]string `json:"events"`
		} `json:"ranges"`
	} `json:"affected"`
}

// dbSeverity is database_specific.severity when it is a string.
func (v osvVuln) dbSeverity() string {
	var d struct {
		Severity any `json:"severity"`
	}
	if json.Unmarshal(v.DatabaseSpecific, &d) != nil {
		return ""
	}
	s, _ := d.Severity.(string)
	return s
}

// fixedIn lists the versions that fix v for pkg.
func (v osvVuln) fixedIn(pkg string) []string {
	var out []string
	for _, a := range v.Affected {
		if a.Package.Name != pkg {
			continue
		}
		for _, r := range a.Ranges {
			for _, e := range r.Events {
				if f := e["fixed"]; f != "" {
					out = append(out, f)
				}
			}
		}
	}
	return out
}

// parseOSV turns osv-scanner's JSON into one finding per group of aliased
// vulnerabilities of each package. File is the lockfile, relative to root.
func parseOSV(data []byte, root string) ([]Finding, error) {
	var rep osvReport
	if err := json.Unmarshal(data, &rep); err != nil {
		return nil, err
	}
	out := []Finding{}
	for _, res := range rep.Results {
		file := relFile(root, res.Source.Path)
		for _, p := range res.Packages {
			byID := map[string]osvVuln{}
			for _, v := range p.Vulnerabilities {
				byID[v.ID] = v
			}
			type group struct {
				ids, aliases []string
				score        string
			}
			var groups []group
			for _, g := range p.Groups {
				groups = append(groups, group{g.IDs, g.Aliases, g.MaxSeverity})
			}
			if len(groups) == 0 { // older reports: one group per vulnerability
				for _, v := range p.Vulnerabilities {
					groups = append(groups, group{ids: []string{v.ID}, aliases: v.Aliases})
				}
			}
			for _, g := range groups {
				names := append(append([]string{}, g.ids...), g.aliases...)
				var dbSev, fixed []string
				title := ""
				for _, id := range g.ids {
					v, ok := byID[id]
					if !ok {
						continue
					}
					names = append(names, v.Aliases...)
					dbSev = append(dbSev, v.dbSeverity())
					fixed = append(fixed, v.fixedIn(p.Package.Name)...)
					if title == "" {
						title = strings.TrimSpace(v.Summary)
					}
				}
				rule := advisoryID(names)
				if rule == "" {
					continue
				}
				if title == "" {
					title = rule
				}
				out = append(out, Finding{
					Category: CategoryDeps, Tool: "osv-scanner", Rule: rule, Severity: osvSeverity(dbSev, g.score),
					File: file, Title: title, Package: p.Package.Name, Version: p.Package.Version,
					Fixed: strings.Join(unique(fixed), ", "), Confidence: "reported",
				})
			}
		}
	}
	return out, nil
}

// advisoryID picks the name a user searches for: a CVE id, else a GHSA id,
// else the first id.
func advisoryID(ids []string) string {
	sorted := unique(ids)
	sort.Strings(sorted)
	for _, prefix := range []string{"CVE-", "GHSA-"} {
		for _, id := range sorted {
			if strings.HasPrefix(id, prefix) {
				return id
			}
		}
	}
	for _, id := range ids {
		if id != "" {
			return id
		}
	}
	return ""
}

// osvSeverity is the worst database severity of a group (GitHub's CRITICAL,
// HIGH, MODERATE, LOW), else the CVSS score in bands (9 critical, 7 high, 4
// medium, above 0 low), else medium.
func osvSeverity(db []string, score string) Severity {
	best := Severity("")
	for _, s := range db {
		var sev Severity
		switch strings.ToUpper(strings.TrimSpace(s)) {
		case "CRITICAL":
			sev = Critical
		case "HIGH":
			sev = High
		case "MODERATE", "MEDIUM":
			sev = Medium
		case "LOW":
			sev = Low
		default:
			continue
		}
		if sev.Rank() > best.Rank() {
			best = sev
		}
	}
	if best != "" {
		return best
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(score), 64)
	switch {
	case err != nil || f <= 0:
		return Medium
	case f >= 9:
		return Critical
	case f >= 7:
		return High
	case f >= 4:
		return Medium
	}
	return Low
}

// parseOSVVersion reads "osv-scanner version: X" from --version.
func parseOSVVersion(out []byte) string {
	for _, l := range strings.Split(string(out), "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(l), "osv-scanner version:"); ok {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// trivyVulnReport is the part of Trivy's JSON report that is used.
type trivyVulnReport struct {
	Results []struct {
		Target          string `json:"Target"`
		Vulnerabilities []struct {
			VulnerabilityID  string `json:"VulnerabilityID"`
			PkgName          string `json:"PkgName"`
			InstalledVersion string `json:"InstalledVersion"`
			FixedVersion     string `json:"FixedVersion"`
			Title            string `json:"Title"`
			Severity         string `json:"Severity"`
		} `json:"Vulnerabilities"`
	} `json:"Results"`
}

// parseTrivyVuln turns Trivy's JSON into findings. Targets are paths
// relative to the scanned directory, the project root.
func parseTrivyVuln(data []byte) ([]Finding, error) {
	var rep trivyVulnReport
	if err := json.Unmarshal(data, &rep); err != nil {
		return nil, err
	}
	out := []Finding{}
	for _, r := range rep.Results {
		for _, v := range r.Vulnerabilities {
			title := strings.TrimSpace(v.Title)
			if title == "" {
				title = v.VulnerabilityID
			}
			out = append(out, Finding{
				Category: CategoryDeps, Tool: "trivy", Rule: v.VulnerabilityID, Severity: trivySeverity(v.Severity),
				File: filepath.ToSlash(r.Target), Title: title, Package: v.PkgName, Version: v.InstalledVersion,
				Fixed: v.FixedVersion, Confidence: "reported",
			})
		}
	}
	return out, nil
}

// trivySeverity maps Trivy's severity; UNKNOWN is medium.
func trivySeverity(s string) Severity {
	switch strings.ToUpper(s) {
	case "CRITICAL":
		return Critical
	case "HIGH":
		return High
	case "LOW":
		return Low
	}
	return Medium
}

// parseTrivyVersion reads `trivy --version --format json`: the version and
// the day the vulnerability database was built, when there is one.
func parseTrivyVersion(out []byte) (version, dbDate string) {
	var v struct {
		Version         string `json:"Version"`
		VulnerabilityDB *struct {
			UpdatedAt time.Time `json:"UpdatedAt"`
		} `json:"VulnerabilityDB"`
	}
	if json.Unmarshal(out, &v) != nil {
		return "", ""
	}
	if v.VulnerabilityDB != nil && !v.VulnerabilityDB.UpdatedAt.IsZero() {
		dbDate = v.VulnerabilityDB.UpdatedAt.UTC().Format(time.DateOnly)
	}
	return v.Version, dbDate
}

func unique(ss []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range ss {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
