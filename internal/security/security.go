// Package security runs the security part of a scan: secrets in the Git
// history, vulnerable dependencies, static analysis, Dockerfiles and IaC,
// workflows, and licenses. Each category has a runner that uses the tools
// found in PATH; what could not run is reported, never counted as clean.
package security

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"sort"

	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/glob"
	"github.com/Tefouet/hugin-ci/internal/i18n"
)

// Severity is the level of a finding, mapped from each tool's own scale.
type Severity string

// The five severities, from the worst.
const (
	Critical Severity = "critical"
	High     Severity = "high"
	Medium   Severity = "medium"
	Low      Severity = "low"
	Info     Severity = "info"
)

// Severities lists the severities from the worst.
var Severities = []Severity{Critical, High, Medium, Low, Info}

// Rank orders severities: critical is 4, info is 0, an unknown value -1.
func (s Severity) Rank() int {
	switch s {
	case Critical:
		return 4
	case High:
		return 3
	case Medium:
		return 2
	case Low:
		return 1
	case Info:
		return 0
	}
	return -1
}

// Lower returns the next severity down; info stays info.
func (s Severity) Lower() Severity {
	switch s {
	case Critical:
		return High
	case High:
		return Medium
	case Medium:
		return Low
	}
	return Info
}

// The categories of findings.
const (
	CategorySecrets   = "secrets"
	CategoryDeps      = "deps"
	CategorySAST      = "sast"
	CategoryIaC       = "iac"
	CategoryWorkflows = "workflows"
	CategoryLicenses  = "licenses"
)

// Categories lists the categories in report order.
var Categories = []string{CategorySecrets, CategoryDeps, CategorySAST, CategoryIaC, CategoryWorkflows, CategoryLicenses}

// Finding is one result of one tool. Secrets keep only the redacted line.
type Finding struct {
	Category    string   `json:"category"`
	Tool        string   `json:"tool"`
	Rule        string   `json:"rule"`
	Severity    Severity `json:"severity"`
	File        string   `json:"file"`
	Line        int      `json:"line"`
	Title       string   `json:"title"`
	Package     string   `json:"package"`
	Version     string   `json:"version"`
	Fixed       string   `json:"fixed"`
	Redacted    string   `json:"redacted"`
	Fingerprint string   `json:"fingerprint"`
	Confidence  string   `json:"confidence"`       // verified or reported
	Status      string   `json:"status"`           // "", false_positive or accepted_risk
	Reason      string   `json:"reason,omitempty"` // why it was accepted, from security.accept
	New         bool     `json:"new"`
}

// ToolRun says whether a tool ran, with its version and, for the
// vulnerability scanners, the date of their database when they report it.
type ToolRun struct {
	Name     string `json:"name"`
	Version  string `json:"version"`
	Category string `json:"category"`
	Ran      bool   `json:"ran"`
	DBDate   string `json:"db_date,omitempty"`
}

// License is the license of one dependency.
type License struct {
	Package string `json:"package"`
	Version string `json:"version"`
	Name    string `json:"name"`
	Denied  bool   `json:"denied"`
}

// Options are the inputs of the security part besides the repository.
type Options struct {
	Offline      bool                         // never download a vulnerability database
	Ignore       []string                     // globs of files whose findings are left out
	DenyLicenses []string                     // SPDX ids reported as medium
	LookPath     func(string) (string, error) // nil means exec.LookPath
	Env          []string                     // environment of the tools; nil inherits
	Log          io.Writer                    // progress; nil discards
	ReportDir    string                       // where the SBOM goes; empty means no SBOM
	Accept       []Accept                     // triaged findings, by fingerprint

	root string // repository root, set by Run: the tools' working directory
}

// Result is the security part of a scan.
type Result struct {
	Findings   []Finding        `json:"findings"`
	Counts     map[Severity]int `json:"counts"`      // by severity, accepted findings left out
	ByCategory map[string]int   `json:"by_category"` // likewise
	Tools      []ToolRun        `json:"tools"`
	NotRun     []string         `json:"not_run"`
	Licenses   []License        `json:"licenses"`
	SBOM       string           `json:"sbom"`
	New        int              `json:"new"`
	Fixed      int              `json:"fixed"`
	Unchecked  int              `json:"unchecked"` // previous findings whose tool did not run again
}

// Output is what one category runner returns.
type Output struct {
	Findings []Finding
	Tools    []ToolRun
	NotRun   []string
	Licenses []License
	SBOM     string
}

// runner measures one category.
type runner struct {
	Category string
	Run      func(ctx context.Context, repo gitx.Repo, o Options) Output
}

// runners is the registry of category runners, run in order. Each category
// adds its entry here.
var runners = []runner{}

// NetworkTools lists the tools that may download a vulnerability database
// into their own cache, none when o.Offline.
func NetworkTools(o Options) []string {
	if o.Offline {
		return nil
	}
	return []string{"osv-scanner", "trivy"}
}

// Run runs every category runner in sequence and returns their findings,
// worst first, with the counts. It never fails: a runner that cannot run, or
// that panics, becomes a not-run line.
func Run(ctx context.Context, repo gitx.Repo, o Options) Result {
	o.root = repo.Root
	if o.Log == nil {
		o.Log = io.Discard
	}
	res := Result{
		Findings: []Finding{}, Tools: []ToolRun{}, NotRun: []string{}, Licenses: []License{},
		Counts: map[Severity]int{}, ByCategory: map[string]int{},
	}
	for _, r := range runners {
		out := runOne(ctx, repo, o, r)
		for _, f := range out.Findings {
			if !ignored(f.File, o.Ignore) {
				res.Findings = append(res.Findings, f)
			}
		}
		res.Tools = append(res.Tools, out.Tools...)
		res.NotRun = append(res.NotRun, out.NotRun...)
		res.Licenses = append(res.Licenses, out.Licenses...)
		if out.SBOM != "" {
			res.SBOM = out.SBOM
		}
	}
	for i := range res.Findings {
		res.Findings[i].Fingerprint = Fingerprint(res.Findings[i])
	}
	applyAccept(res.Findings, o.Accept)
	SortFindings(res.Findings)
	res.Count()
	return res
}

// runOne runs r, turning a panic into a not-run line.
func runOne(ctx context.Context, repo gitx.Repo, o Options, r runner) (out Output) {
	defer func() {
		if p := recover(); p != nil {
			out = Output{NotRun: []string{i18n.T("security.notrun.category", CategoryLabel(r.Category), fmt.Sprint(p))}}
		}
	}()
	return r.Run(ctx, repo, o)
}

func ignored(file string, globs []string) bool {
	if file == "" {
		return false
	}
	p := filepath.ToSlash(file)
	for _, g := range globs {
		if glob.Match(g, p) {
			return true
		}
	}
	return false
}

// SortFindings sorts worst first, then by file and line.
func SortFindings(fs []Finding) {
	sort.SliceStable(fs, func(i, j int) bool {
		a, b := fs[i], fs[j]
		if a.Severity.Rank() != b.Severity.Rank() {
			return a.Severity.Rank() > b.Severity.Rank()
		}
		if a.File != b.File {
			return a.File < b.File
		}
		return a.Line < b.Line
	})
}

// Count recomputes Counts and ByCategory. Accepted findings (a non-empty
// Status) stay listed but are not counted.
func (r *Result) Count() {
	r.Counts = map[Severity]int{}
	for _, s := range Severities {
		r.Counts[s] = 0
	}
	r.ByCategory = map[string]int{}
	for _, f := range r.Findings {
		if f.Status != "" {
			continue
		}
		r.Counts[f.Severity]++
		r.ByCategory[f.Category]++
	}
}

// CategoryLabel is the translated name of a category.
func CategoryLabel(c string) string { return i18n.T("security.category." + c) }

// SeverityLabel is the translated name of a severity.
func SeverityLabel(s Severity) string { return i18n.T("security.severity." + string(s)) }
