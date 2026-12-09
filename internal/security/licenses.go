package security

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/quality"
)

func init() {
	runners = append(runners, runner{Category: CategoryLicenses, Run: runLicenses})
}

// sbomName is the file name of the CycloneDX SBOM, next to the reports.
const sbomName = "sbom.cdx.json"

// trivyOfflineArgs keeps Trivy from sending project data, and from downloading
// its databases when offline.
// The license scan and the SBOM do not need the vulnerability database, but
// Trivy may still fetch it, and the Java index for jar files; both flags are
// accepted by `trivy fs` whatever the scanners.
func trivyOfflineArgs(o Options) []string {
	// --offline-scan always: without it Trivy looks jar hashes up on Maven
	// Central, which would send project data over the network.
	if o.Offline {
		return []string{"--offline-scan", "--skip-db-update", "--skip-java-db-update"}
	}
	return []string{"--offline-scan"}
}

// trivyLicenseArgs is the Trivy command line for the dependencies' licenses.
func trivyLicenseArgs(o Options) []string {
	args := append([]string{"fs", "--scanners", "license", "--format", "json", "--quiet"}, trivyOfflineArgs(o)...)
	return append(args, ".")
}

// sbomArgs is the Trivy command line that writes the CycloneDX SBOM to file.
func sbomArgs(o Options, file string) []string {
	args := append([]string{"fs", "--format", "cyclonedx", "--output", file}, trivyOfflineArgs(o)...)
	return append(args, ".")
}

// runLicenses lists the dependencies' licenses with Trivy, reports the
// denied ones, and writes the SBOM next to the reports.
func runLicenses(ctx context.Context, _ gitx.Repo, o Options) Output {
	if !hasTool(o, "trivy") {
		if line, ok := fetchFailed(o, CategoryLicenses, "trivy"); ok {
			return Output{NotRun: []string{line}}
		}
		return Output{NotRun: []string{i18n.T("security.notrun.licenses.notrivy", CategoryLabel(CategoryLicenses), quality.InstallHint("trivy", "", installLookPath))}}
	}
	tool := ToolRun{Name: "trivy", Category: CategoryLicenses}
	var out Output
	var raw json.RawMessage
	if line, ok := toolJSON(ctx, o, CategoryLicenses, tool.Name, &raw, trivyLicenseArgs(o)...); !ok {
		out.NotRun = append(out.NotRun, line)
	} else if hits, err := parseTrivyLicenses(raw); err != nil {
		out.NotRun = append(out.NotRun, notRun(CategoryLicenses, tool.Name, err))
	} else {
		tool.Ran = true
		tool.Version, _ = trivyVersion(ctx, o)
		out.Licenses, out.Findings = denyLicenses(hits, o.DenyLicenses)
	}
	out.Tools = []ToolRun{tool}
	sbom, line := writeSBOM(ctx, o)
	out.SBOM = sbom
	if line != "" {
		out.NotRun = append(out.NotRun, line)
	}
	return out
}

// writeSBOM has Trivy write the SBOM into o.ReportDir and returns its path.
// Without a report folder there is no SBOM; a report folder inside the
// repository gets none either, as the scan never writes into the project.
func writeSBOM(ctx context.Context, o Options) (path, notRunLine string) {
	if o.ReportDir == "" {
		return "", ""
	}
	label := CategoryLabel(CategoryLicenses)
	dir, err := filepath.Abs(o.ReportDir)
	if err != nil {
		return "", i18n.T("security.notrun.sbom", label, err)
	}
	if insideRepo(o.root, dir) {
		return "", i18n.T("security.notrun.sbom.inrepo", label, dir)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", i18n.T("security.notrun.sbom", label, err)
	}
	// A symlink may still lead into the repository.
	if real, err := filepath.EvalSymlinks(dir); err == nil && insideRepo(o.root, real) {
		return "", i18n.T("security.notrun.sbom.inrepo", label, dir)
	}
	file := filepath.Join(dir, sbomName)
	// The tool runs in the repository root: the path must be absolute.
	if _, err := runTool(ctx, o, "trivy", sbomArgs(o, file)...); err != nil {
		return "", i18n.T("security.notrun.sbom", label, err)
	}
	if _, err := os.Stat(file); err != nil {
		return "", i18n.T("security.notrun.sbom", label, err)
	}
	_ = os.Chmod(file, 0o600)
	return file, ""
}

// insideRepo reports whether the absolute path p is the repository root or
// under it.
func insideRepo(root, p string) bool {
	if root == "" {
		return false
	}
	for _, r := range rootForms(root) {
		rel, err := filepath.Rel(r, p)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel) {
			return true
		}
	}
	return false
}

// licenseHit is one license of one package, with where Trivy found it.
type licenseHit struct {
	License
	File string
	Line int
}

// parseTrivyLicenses reads Trivy's license report. The license results give
// the package and the license; the version and the line come from the
// package list of the same target. A license file without a package (with
// --license-full) is listed under its path.
func parseTrivyLicenses(data []byte) ([]licenseHit, error) {
	var rep struct {
		Results []struct {
			Target   string `json:"Target"`
			Class    string `json:"Class"`
			Packages []struct {
				Name      string `json:"Name"`
				Version   string `json:"Version"`
				Locations []struct {
					StartLine int `json:"StartLine"`
				} `json:"Locations"`
			} `json:"Packages"`
			Licenses []struct {
				PkgName  string `json:"PkgName"`
				FilePath string `json:"FilePath"`
				Name     string `json:"Name"`
			} `json:"Licenses"`
		} `json:"Results"`
	}
	if err := json.Unmarshal(data, &rep); err != nil {
		return nil, err
	}
	type pkgInfo struct {
		version string
		line    int
	}
	pkgs := map[string]pkgInfo{} // target + NUL + name
	for _, r := range rep.Results {
		for _, p := range r.Packages {
			info := pkgInfo{version: p.Version}
			if len(p.Locations) > 0 {
				info.line = p.Locations[0].StartLine
			}
			pkgs[r.Target+"\x00"+p.Name] = info
		}
	}
	out := []licenseHit{}
	seen := map[string]bool{}
	for _, r := range rep.Results {
		for _, l := range r.Licenses {
			name := strings.TrimSpace(l.Name)
			if name == "" {
				continue
			}
			file := filepath.ToSlash(l.FilePath)
			if file == "" {
				file = filepath.ToSlash(r.Target)
			}
			h := licenseHit{License: License{Package: l.PkgName, Name: name}, File: file}
			if h.Package == "" {
				h.Package = file
			} else {
				info, ok := pkgs[r.Target+"\x00"+l.PkgName]
				if !ok {
					info = pkgs[l.FilePath+"\x00"+l.PkgName]
				}
				h.Version, h.Line = info.version, info.line
			}
			key := h.Package + "\x00" + h.Version + "\x00" + h.Name
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, h)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Package != b.Package {
			return a.Package < b.Package
		}
		if a.Version != b.Version {
			return a.Version < b.Version
		}
		return a.Name < b.Name
	})
	return out, nil
}

// denyLicenses marks the licenses whose SPDX id is in deny (exact match,
// case ignored) and makes each of them a medium finding.
func denyLicenses(hits []licenseHit, deny []string) ([]License, []Finding) {
	denied := map[string]bool{}
	for _, d := range deny {
		if d = strings.TrimSpace(d); d != "" {
			denied[strings.ToLower(d)] = true
		}
	}
	licenses := make([]License, 0, len(hits))
	findings := []Finding{}
	for _, h := range hits {
		l := h.License
		l.Denied = denied[strings.ToLower(l.Name)]
		licenses = append(licenses, l)
		if !l.Denied {
			continue
		}
		findings = append(findings, Finding{
			Category: CategoryLicenses, Tool: "trivy", Rule: l.Name, Severity: Medium,
			File: h.File, Line: h.Line, Title: i18n.T("security.licenses.denied", l.Name),
			Package: l.Package, Version: l.Version, Confidence: "reported",
		})
	}
	return licenses, findings
}
