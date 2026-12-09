package security

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/i18n"
)

func init() {
	runners = append(runners, runner{Category: CategorySAST, Run: runSAST})
}

// semgrepRules are the project rule files or folders Semgrep and Opengrep
// use, in order of preference. Registry rules need the network: never used.
var semgrepRules = []string{".semgrep.yml", ".semgrep.yaml", ".semgrep"}

// runSAST runs the static analysers that apply to the repository: gosec for
// a Go module, Bandit when Python files are tracked, Semgrep or Opengrep
// with the project's own rules.
func runSAST(ctx context.Context, repo gitx.Repo, o Options) Output {
	var out Output
	add := func(o Output) {
		out.Findings = append(out.Findings, o.Findings...)
		out.Tools = append(out.Tools, o.Tools...)
		out.NotRun = append(out.NotRun, o.NotRun...)
	}
	if exists(filepath.Join(o.root, "go.mod")) {
		add(runGosec(ctx, o))
	}
	if tracksPython(ctx, repo) {
		add(runBandit(ctx, o))
	}
	add(runSemgrep(ctx, o, uncoveredLanguages(ctx, repo)))
	return out
}

// uncoveredExts maps the extensions of the languages that only Semgrep or
// Opengrep analyse (gosec covers Go, Bandit Python) to their names.
var uncoveredExts = []struct {
	name string
	exts []string
}{
	{"JavaScript/TypeScript", []string{".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx", ".mts", ".cts"}},
	{"Rust", []string{".rs"}},
}

// uncoveredLanguages names the tracked languages that have no static
// analysis without Semgrep or Opengrep, in uncoveredExts order.
func uncoveredLanguages(ctx context.Context, repo gitx.Repo) []string {
	listing, err := repo.Git(ctx, "ls-files", "-z")
	if err != nil {
		return nil
	}
	found := map[string]bool{}
	for _, p := range strings.Split(string(listing), "\x00") {
		ext := strings.ToLower(path.Ext(p))
		for _, l := range uncoveredExts {
			if slices.Contains(l.exts, ext) {
				found[l.name] = true
			}
		}
	}
	var names []string
	for _, l := range uncoveredExts {
		if found[l.name] {
			names = append(names, l.name)
		}
	}
	return names
}

func runGosec(ctx context.Context, o Options) Output {
	tool := ToolRun{Name: "gosec", Category: CategorySAST}
	var raw json.RawMessage
	// gosec exits 1 when it finds issues: valid JSON is a result.
	if line, ok := toolJSON(ctx, o, CategorySAST, tool.Name, &raw, "-fmt", "json", "-quiet", "./..."); !ok {
		return Output{Tools: []ToolRun{tool}, NotRun: []string{line}}
	}
	fs, version, err := parseGosec(raw, o.root)
	if err != nil {
		return Output{Tools: []ToolRun{tool}, NotRun: []string{notRun(CategorySAST, tool.Name, err)}}
	}
	tool.Ran, tool.Version = true, version
	return Output{Tools: []ToolRun{tool}, Findings: fs}
}

// banditArgs is Bandit's command line. A pyproject.toml with a [tool.bandit]
// table is passed with -c; a .bandit INI file is read by Bandit itself with
// -r (passing it to -c, which expects YAML or TOML, would fail).
func banditArgs(root string) []string {
	args := []string{"-r", "-f", "json", "-q"}
	if pyprojectHasBandit(filepath.Join(root, "pyproject.toml")) {
		args = append(args, "-c", "pyproject.toml")
	}
	return append(args, ".")
}

func runBandit(ctx context.Context, o Options) Output {
	tool := ToolRun{Name: "bandit", Category: CategorySAST}
	var raw json.RawMessage
	// Bandit exits 1 when it finds issues: valid JSON is a result.
	if line, ok := toolJSON(ctx, o, CategorySAST, tool.Name, &raw, banditArgs(o.root)...); !ok {
		return Output{Tools: []ToolRun{tool}, NotRun: []string{line}}
	}
	fs, err := parseBandit(raw, o.root)
	if err != nil {
		return Output{Tools: []ToolRun{tool}, NotRun: []string{notRun(CategorySAST, tool.Name, err)}}
	}
	tool.Ran = true
	if v, err := runTool(ctx, o, tool.Name, "--version"); err == nil {
		tool.Version = parseBanditVersion(v)
	}
	return Output{Tools: []ToolRun{tool}, Findings: fs}
}

// runSemgrep runs Semgrep, else Opengrep with the same flags, only with the
// project's own rules and with metrics off. uncovered names the tracked
// languages only they analyse: when neither is installed, those languages
// get a not-run line instead of passing for clean.
func runSemgrep(ctx context.Context, o Options, uncovered []string) Output {
	name := "semgrep"
	if !hasTool(o, name) && hasTool(o, "opengrep") {
		name = "opengrep"
	}
	config := ""
	for _, r := range semgrepRules {
		if exists(filepath.Join(o.root, r)) {
			config = r
			break
		}
	}
	if config == "" {
		if hasTool(o, name) {
			return Output{NotRun: []string{i18n.T("security.notrun.semgrep.norules", CategoryLabel(CategorySAST), name)}}
		}
		if len(uncovered) > 0 {
			return Output{NotRun: []string{i18n.T("security.notrun.sast.uncovered", CategoryLabel(CategorySAST), strings.Join(uncovered, ", "))}}
		}
		return Output{}
	}
	tool := ToolRun{Name: name, Category: CategorySAST}
	var raw json.RawMessage
	if line, ok := toolJSON(ctx, o, CategorySAST, name, &raw, "scan", "--json", "--metrics=off", "--config", config, "."); !ok {
		return Output{Tools: []ToolRun{tool}, NotRun: []string{line}}
	}
	fs, version, err := parseSemgrep(raw, name, o.root)
	if err != nil {
		return Output{Tools: []ToolRun{tool}, NotRun: []string{notRun(CategorySAST, name, err)}}
	}
	tool.Ran, tool.Version = true, version
	return Output{Tools: []ToolRun{tool}, Findings: fs}
}

// parseGosec turns gosec's JSON into findings, leaving out the issues
// suppressed with #nosec. It also returns gosec's version.
func parseGosec(data []byte, root string) ([]Finding, string, error) {
	var rep struct {
		Issues []struct {
			Severity     string            `json:"severity"`
			Confidence   string            `json:"confidence"`
			RuleID       string            `json:"rule_id"`
			Details      string            `json:"details"`
			File         string            `json:"file"`
			Line         string            `json:"line"`
			NoSec        bool              `json:"nosec"`
			Suppressions []json.RawMessage `json:"suppressions"`
		} `json:"Issues"`
		Version string `json:"GosecVersion"`
	}
	if err := json.Unmarshal(data, &rep); err != nil {
		return nil, "", err
	}
	out := []Finding{}
	for _, is := range rep.Issues {
		if is.NoSec || len(is.Suppressions) > 0 {
			continue
		}
		out = append(out, Finding{
			Category: CategorySAST, Tool: "gosec", Rule: is.RuleID, Severity: sastSeverity(is.Severity, is.Confidence),
			File: relFile(root, is.File), Line: firstLine(is.Line), Title: oneLine(is.Details), Confidence: "reported",
		})
	}
	return out, rep.Version, nil
}

// parseBandit turns Bandit's JSON into findings.
func parseBandit(data []byte, root string) ([]Finding, error) {
	var rep struct {
		Results []struct {
			Filename   string `json:"filename"`
			Confidence string `json:"issue_confidence"`
			Severity   string `json:"issue_severity"`
			Text       string `json:"issue_text"`
			Line       int    `json:"line_number"`
			TestID     string `json:"test_id"`
		} `json:"results"`
	}
	if err := json.Unmarshal(data, &rep); err != nil {
		return nil, err
	}
	out := []Finding{}
	for _, r := range rep.Results {
		out = append(out, Finding{
			Category: CategorySAST, Tool: "bandit", Rule: r.TestID, Severity: sastSeverity(r.Severity, r.Confidence),
			File: relFile(root, r.Filename), Line: r.Line, Title: oneLine(r.Text), Confidence: "reported",
		})
	}
	return out, nil
}

// parseSemgrep turns Semgrep's (or Opengrep's) JSON into findings of tool.
// It also returns the version the report gives.
func parseSemgrep(data []byte, tool, root string) ([]Finding, string, error) {
	var rep struct {
		Version string `json:"version"`
		Results []struct {
			CheckID string `json:"check_id"`
			Path    string `json:"path"`
			Start   struct {
				Line int `json:"line"`
			} `json:"start"`
			Extra struct {
				Message  string `json:"message"`
				Severity string `json:"severity"`
			} `json:"extra"`
		} `json:"results"`
	}
	if err := json.Unmarshal(data, &rep); err != nil {
		return nil, "", err
	}
	out := []Finding{}
	for _, r := range rep.Results {
		title := oneLine(r.Extra.Message)
		if title == "" {
			title = r.CheckID
		}
		out = append(out, Finding{
			Category: CategorySAST, Tool: tool, Rule: r.CheckID, Severity: semgrepSeverity(r.Extra.Severity),
			File: relFile(root, r.Path), Line: r.Start.Line, Title: title, Confidence: "reported",
		})
	}
	return out, rep.Version, nil
}

// sastSeverity maps gosec's and Bandit's severity, one level lower when
// their confidence is LOW. An undefined severity is low.
func sastSeverity(severity, confidence string) Severity {
	var s Severity
	switch strings.ToUpper(severity) {
	case "CRITICAL":
		s = Critical
	case "HIGH":
		s = High
	case "MEDIUM":
		s = Medium
	default:
		s = Low
	}
	if strings.EqualFold(confidence, "LOW") {
		s = s.Lower()
	}
	return s
}

// semgrepSeverity maps Semgrep's severity: ERROR is high, WARNING medium,
// INFO low; the newer CRITICAL, HIGH, MEDIUM and LOW keep their level, and
// anything else (INVENTORY, EXPERIMENT) is info.
func semgrepSeverity(s string) Severity {
	switch strings.ToUpper(s) {
	case "CRITICAL":
		return Critical
	case "ERROR", "HIGH":
		return High
	case "WARNING", "MEDIUM":
		return Medium
	case "INFO", "LOW":
		return Low
	}
	return Info
}

// parseBanditVersion reads "bandit X" from the first line of --version.
func parseBanditVersion(out []byte) string {
	first, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	if v, ok := strings.CutPrefix(strings.TrimSpace(first), "bandit "); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

// firstLine reads gosec's line, a number or a range such as "20-21".
func firstLine(s string) int {
	first, _, _ := strings.Cut(s, "-")
	n, _ := strconv.Atoi(strings.TrimSpace(first))
	return n
}

// oneLine collapses whitespace so that a message fits a table cell.
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// tracksPython reports whether the repository tracks a Python file.
func tracksPython(ctx context.Context, repo gitx.Repo) bool {
	listing, err := repo.Git(ctx, "ls-files", "-z")
	if err != nil {
		return false
	}
	for _, p := range strings.Split(string(listing), "\x00") {
		if strings.EqualFold(path.Ext(p), ".py") {
			return true
		}
	}
	return false
}

// pyprojectHasBandit reports whether a pyproject.toml has a [tool.bandit]
// table (or one of its sub-tables).
func pyprojectHasBandit(file string) bool {
	b, err := os.ReadFile(file)
	if err != nil {
		return false
	}
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if l == "[tool.bandit]" || strings.HasPrefix(l, "[tool.bandit.") {
			return true
		}
	}
	return false
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
