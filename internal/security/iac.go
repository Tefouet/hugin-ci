package security

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"

	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/quality"
)

func init() {
	runners = append(runners,
		runner{Category: CategoryIaC, Run: runIaC},
		runner{Category: CategoryWorkflows, Run: runWorkflows},
	)
}

// installLookPath finds the installers a not-run hint may name; tests replace it.
var installLookPath = exec.LookPath

// missingTool is the not-run line of a tool that applies but is not
// installed, with how to get it (a pinned download, an installer or its site).
// A tool whose download failed gets the download error instead.
func missingTool(o Options, category, tool string) string {
	if line, ok := fetchFailed(o, category, tool); ok {
		return line
	}
	return i18n.T("security.notrun.missing", CategoryLabel(category), tool, quality.InstallHint(tool, "", installLookPath))
}

// maxIaCYAML bounds the size of a YAML file read to tell whether it is a
// Kubernetes manifest.
const maxIaCYAML = 1 << 20

// runIaC lints the tracked Dockerfiles with Hadolint and, when IaC files are
// tracked, runs Trivy's misconfiguration checks.
func runIaC(ctx context.Context, repo gitx.Repo, o Options) Output {
	files := trackedFiles(ctx, repo)
	var out Output
	add := func(o Output) {
		out.Findings = append(out.Findings, o.Findings...)
		out.Tools = append(out.Tools, o.Tools...)
		out.NotRun = append(out.NotRun, o.NotRun...)
	}
	if dockerfiles := dockerfilesOf(files); len(dockerfiles) > 0 {
		add(runHadolint(ctx, o, dockerfiles))
	}
	if HasIaC(o.root, files) {
		add(runTrivyConfig(ctx, o))
	}
	return out
}

// trackedFiles lists the files tracked by Git, with slashes.
func trackedFiles(ctx context.Context, repo gitx.Repo) []string {
	listing, err := repo.Git(ctx, "ls-files", "-z")
	if err != nil {
		return nil
	}
	var out []string
	for _, p := range strings.Split(string(listing), "\x00") {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// IsDockerfile matches Dockerfile, Dockerfile.* and *.Dockerfile.
func IsDockerfile(p string) bool {
	base := path.Base(p)
	return base == "Dockerfile" || strings.HasPrefix(base, "Dockerfile.") || strings.HasSuffix(base, ".Dockerfile")
}

func dockerfilesOf(files []string) []string {
	var out []string
	for _, f := range files {
		if IsDockerfile(f) {
			out = append(out, f)
		}
	}
	return out
}

// HasIaC reports whether one of the files is infrastructure as code that
// Trivy checks. Kept simple on purpose: a Dockerfile, a Terraform file
// (.tf), a Helm chart (Chart.yaml), or a YAML file of at most 1 MiB that
// contains both "apiVersion:" and "kind:" (a Kubernetes manifest).
func HasIaC(root string, files []string) bool {
	for _, f := range files {
		base := path.Base(f)
		switch {
		case IsDockerfile(f), strings.HasSuffix(base, ".tf"), base == "Chart.yaml":
			return true
		case strings.HasSuffix(base, ".yaml") || strings.HasSuffix(base, ".yml"):
			if isKubernetesYAML(filepath.Join(root, filepath.FromSlash(f))) {
				return true
			}
		}
	}
	return false
}

func isKubernetesYAML(file string) bool {
	st, err := os.Stat(file)
	if err != nil || !st.Mode().IsRegular() || st.Size() > maxIaCYAML {
		return false
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return false
	}
	s := string(b)
	return strings.Contains(s, "apiVersion:") && strings.Contains(s, "kind:")
}

func runHadolint(ctx context.Context, o Options, dockerfiles []string) Output {
	if !hasTool(o, "hadolint") {
		return Output{NotRun: []string{missingTool(o, CategoryIaC, "hadolint")}}
	}
	tool := ToolRun{Name: "hadolint", Category: CategoryIaC}
	var raw json.RawMessage
	// Hadolint exits 1 when it finds issues: valid JSON is a result.
	args := append([]string{"-f", "json"}, dockerfiles...)
	if line, ok := toolJSON(ctx, o, CategoryIaC, tool.Name, &raw, args...); !ok {
		return Output{Tools: []ToolRun{tool}, NotRun: []string{line}}
	}
	fs, err := parseHadolint(raw, o.root)
	if err != nil {
		return Output{Tools: []ToolRun{tool}, NotRun: []string{notRun(CategoryIaC, tool.Name, err)}}
	}
	tool.Ran = true
	if v, err := runTool(ctx, o, tool.Name, "--version"); err == nil {
		tool.Version = lastField(v)
	}
	return Output{Tools: []ToolRun{tool}, Findings: fs}
}

// trivyConfigArgs is the Trivy command line for misconfigurations. Trivy
// embeds its checks; offline, it does not fetch newer ones.
func trivyConfigArgs(o Options) []string {
	args := []string{"config", "--format", "json", "--quiet"}
	if o.Offline {
		args = append(args, "--skip-check-update")
	}
	return append(args, ".")
}

func runTrivyConfig(ctx context.Context, o Options) Output {
	if !hasTool(o, "trivy") {
		return Output{NotRun: []string{missingTool(o, CategoryIaC, "trivy")}}
	}
	tool := ToolRun{Name: "trivy", Category: CategoryIaC}
	var raw json.RawMessage
	if line, ok := toolJSON(ctx, o, CategoryIaC, tool.Name, &raw, trivyConfigArgs(o)...); !ok {
		return Output{Tools: []ToolRun{tool}, NotRun: []string{line}}
	}
	fs, err := parseTrivyConfig(raw)
	if err != nil {
		return Output{Tools: []ToolRun{tool}, NotRun: []string{notRun(CategoryIaC, tool.Name, err)}}
	}
	tool.Ran = true
	tool.Version, _ = trivyVersion(ctx, o)
	return Output{Tools: []ToolRun{tool}, Findings: fs}
}

// runWorkflows audits the GitHub Actions workflows with zizmor, offline.
func runWorkflows(ctx context.Context, _ gitx.Repo, o Options) Output {
	if st, err := os.Stat(filepath.Join(o.root, ".github", "workflows")); err != nil || !st.IsDir() {
		return Output{}
	}
	if !hasTool(o, "zizmor") {
		return Output{NotRun: []string{missingTool(o, CategoryWorkflows, "zizmor")}}
	}
	tool := ToolRun{Name: "zizmor", Category: CategoryWorkflows}
	var raw json.RawMessage
	// zizmor exits with a non-zero code that encodes the worst finding:
	// valid JSON is a result.
	if line, ok := toolJSON(ctx, o, CategoryWorkflows, tool.Name, &raw, "--offline", "--format", "json", "."); !ok {
		return Output{Tools: []ToolRun{tool}, NotRun: []string{line}}
	}
	fs, err := parseZizmor(raw, o.root)
	if err != nil {
		return Output{Tools: []ToolRun{tool}, NotRun: []string{notRun(CategoryWorkflows, tool.Name, err)}}
	}
	tool.Ran = true
	if v, err := runTool(ctx, o, tool.Name, "--version"); err == nil {
		tool.Version = lastField(v)
	}
	return Output{Tools: []ToolRun{tool}, Findings: fs}
}

// parseHadolint turns Hadolint's JSON into findings.
func parseHadolint(data []byte, root string) ([]Finding, error) {
	var rep []struct {
		Code    string `json:"code"`
		File    string `json:"file"`
		Level   string `json:"level"`
		Line    int    `json:"line"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(data, &rep); err != nil {
		return nil, err
	}
	out := []Finding{}
	for _, r := range rep {
		title := oneLine(r.Message)
		if title == "" {
			title = r.Code
		}
		out = append(out, Finding{
			Category: CategoryIaC, Tool: "hadolint", Rule: r.Code, Severity: hadolintSeverity(r.Level),
			File: relFile(root, r.File), Line: r.Line, Title: title, Confidence: "reported",
		})
	}
	return out, nil
}

// hadolintSeverity maps Hadolint's level: error is medium, warning low,
// info and style info.
func hadolintSeverity(level string) Severity {
	switch strings.ToLower(level) {
	case "error":
		return Medium
	case "warning":
		return Low
	}
	return Info
}

// parseTrivyConfig turns Trivy's misconfiguration report into findings,
// failures only. Targets are relative to the project root.
func parseTrivyConfig(data []byte) ([]Finding, error) {
	var rep struct {
		Results []struct {
			Target            string `json:"Target"`
			Misconfigurations []struct {
				ID            string `json:"ID"`
				Title         string `json:"Title"`
				Message       string `json:"Message"`
				Severity      string `json:"Severity"`
				Status        string `json:"Status"`
				CauseMetadata struct {
					StartLine int `json:"StartLine"`
				} `json:"CauseMetadata"`
			} `json:"Misconfigurations"`
		} `json:"Results"`
	}
	if err := json.Unmarshal(data, &rep); err != nil {
		return nil, err
	}
	out := []Finding{}
	for _, r := range rep.Results {
		for _, m := range r.Misconfigurations {
			if m.Status != "" && !strings.EqualFold(m.Status, "FAIL") {
				continue
			}
			title := oneLine(m.Title)
			if title == "" {
				title = oneLine(m.Message)
			}
			if title == "" {
				title = m.ID
			}
			out = append(out, Finding{
				Category: CategoryIaC, Tool: "trivy", Rule: m.ID, Severity: trivySeverity(m.Severity),
				File: filepath.ToSlash(r.Target), Line: m.CauseMetadata.StartLine, Title: title, Confidence: "reported",
			})
		}
	}
	return out, nil
}

// zizmorLocation is one location of a zizmor finding.
type zizmorLocation struct {
	Symbolic struct {
		Key struct {
			Local *struct {
				Path string `json:"verbatim_path"`
			} `json:"Local"`
		} `json:"key"`
		Kind string `json:"kind"`
	} `json:"symbolic"`
	Concrete struct {
		Location struct {
			Start struct {
				Row int `json:"row"`
			} `json:"start_point"`
		} `json:"location"`
	} `json:"concrete"`
}

// parseZizmor turns zizmor's JSON into findings, at the primary location of
// each. zizmor's rows count from 0: the line is row + 1.
func parseZizmor(data []byte, root string) ([]Finding, error) {
	var rep []struct {
		Ident          string `json:"ident"`
		Desc           string `json:"desc"`
		Determinations struct {
			Severity string `json:"severity"`
		} `json:"determinations"`
		Locations []zizmorLocation `json:"locations"`
		Ignored   bool             `json:"ignored"`
	}
	if err := json.Unmarshal(data, &rep); err != nil {
		return nil, err
	}
	out := []Finding{}
	for _, r := range rep {
		if r.Ignored {
			continue
		}
		var loc *zizmorLocation
		for i := range r.Locations {
			if r.Locations[i].Symbolic.Kind == "Primary" {
				loc = &r.Locations[i]
				break
			}
		}
		if loc == nil && len(r.Locations) > 0 {
			loc = &r.Locations[0]
		}
		f := Finding{
			Category: CategoryWorkflows, Tool: "zizmor", Rule: r.Ident, Severity: zizmorSeverity(r.Determinations.Severity),
			Title: oneLine(r.Desc), Confidence: "reported",
		}
		if f.Title == "" {
			f.Title = r.Ident
		}
		if loc != nil {
			if l := loc.Symbolic.Key.Local; l != nil {
				f.File = relFile(root, l.Path)
			}
			f.Line = loc.Concrete.Location.Start.Row + 1
		}
		out = append(out, f)
	}
	return out, nil
}

// zizmorSeverity maps zizmor's severity; informational and unknown are info.
func zizmorSeverity(s string) Severity {
	switch strings.ToLower(s) {
	case "high":
		return High
	case "medium":
		return Medium
	case "low":
		return Low
	}
	return Info
}

// lastField is the last word of the first line of a --version output, such
// as 2.15.1 in "Haskell Dockerfile Linter 2.15.1" or 1.33.1 in "zizmor
// 1.33.1".
func lastField(out []byte) string {
	first, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	fields := strings.Fields(first)
	if len(fields) < 2 {
		return ""
	}
	return strings.TrimPrefix(fields[len(fields)-1], "v")
}
