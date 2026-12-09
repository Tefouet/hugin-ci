package security

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strings"
	"time"

	"github.com/zricethezav/gitleaks/v8/cmd/scm"
	"github.com/zricethezav/gitleaks/v8/report"
	"github.com/zricethezav/gitleaks/v8/sources"

	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/secrets"
)

// historyTimeout bounds the history scan; tests shorten it.
var historyTimeout = 10 * time.Minute

const (
	gitleaksModule  = "github.com/zricethezav/gitleaks/v8"
	gitleaksVersion = "v8.30.1" // the version in go.mod, when the build info lacks it
)

func init() {
	runners = append(runners, runner{Category: CategorySecrets, Run: runSecrets})
}

// runSecrets scans every commit of every ref for secrets with the built-in
// Gitleaks, honouring the project's .gitleaks.toml and .gitleaksignore. A
// secret whose line is still in the working tree is critical and verified;
// one only in the history is high and reported. Findings keep the redacted
// line only, never the value.
func runSecrets(ctx context.Context, repo gitx.Repo, _ Options) Output {
	tool := ToolRun{Name: "gitleaks", Version: i18n.T("security.tool.builtin", libraryVersion()), Category: CategorySecrets}
	detector, err := secrets.NewDetector(repo.Root)
	if err != nil {
		return Output{Tools: []ToolRun{tool}, NotRun: []string{notRun(CategorySecrets, tool.Name, err)}}
	}
	tool.Ran = true
	out := Output{Tools: []ToolRun{tool}}

	ctx, cancel := context.WithTimeout(ctx, historyTimeout)
	defer cancel()
	// An empty option list is Gitleaks' own default for a history scan:
	// git log -p -U0 --full-history --all --diff-filter=tuxdb.
	cmd, err := sources.NewGitLogCmdContext(ctx, repo.Root, "")
	if err == nil {
		// A nil Remote crashes Gitleaks' workers (DetectGit(cmd, nil) does
		// that): NoPlatform turns the links off. No remote is ever queried.
		_, err = detector.DetectSource(ctx, &sources.Git{
			Cmd: cmd, Config: &detector.Config, Sema: detector.Sema, MaxArchiveDepth: detector.MaxArchiveDepth,
			Remote: &sources.RemoteInfo{Platform: scm.NoPlatform},
		})
	}
	// On cancellation DetectSource returns before its workers end: wait for
	// them so that the findings are complete and safe to read.
	_ = detector.Sema.Wait()
	if cmd != nil && ctx.Err() != nil {
		// Gitleaks stops reading when cancelled: drain its channels so that
		// its parser and stderr goroutines can end.
		go func() {
			for range cmd.DiffFilesCh() {
			}
		}()
		go func() {
			for range cmd.ErrCh() {
			}
		}()
	}
	switch {
	case ctx.Err() != nil:
		out.NotRun = append(out.NotRun, i18n.T("security.notrun.secrets.partial", CategoryLabel(CategorySecrets), historyTimeout))
	case err != nil:
		out.NotRun = append(out.NotRun, notRun(CategorySecrets, tool.Name, err))
	}
	out.Findings = historyFindings(repo.Root, detector.Findings())
	return out
}

// historyFindings turns Gitleaks findings into redacted findings, one per
// rule, file, line and redacted line.
func historyFindings(root string, found []report.Finding) []Finding {
	type lineKey struct {
		commit, file string
		line         int
	}
	// Every secret seen on a given line of a given commit, so one finding
	// never shows another secret of the same line in clear text.
	targets := map[lineKey][]string{}
	for _, g := range found {
		t := g.Secret
		if t == "" {
			t = g.Match
		}
		k := lineKey{g.Commit, g.File, g.StartLine}
		targets[k] = append(targets[k], t)
	}
	// Deterministic order whatever the order of Gitleaks' workers.
	sort.SliceStable(found, func(i, j int) bool {
		a, b := found[i], found[j]
		if a.File != b.File {
			return a.File < b.File
		}
		if a.StartLine != b.StartLine {
			return a.StartLine < b.StartLine
		}
		if a.RuleID != b.RuleID {
			return a.RuleID < b.RuleID
		}
		return a.Commit < b.Commit
	})
	files := map[string][]string{}
	seen := map[string]bool{}
	out := []Finding{}
	for _, g := range found {
		line := strings.Trim(g.Line, "\r\n")
		redacted := secrets.Redact(line, targets[lineKey{g.Commit, g.File, g.StartLine}])
		f := Finding{
			Category: CategorySecrets, Tool: "gitleaks", Rule: g.RuleID,
			Severity: High, Confidence: "reported", File: filepath.ToSlash(g.File), Line: g.StartLine,
			Title: i18n.T("security.secrets.history"), Redacted: redacted,
		}
		if n := lineInTree(root, g.File, line, files); n > 0 {
			f.Severity, f.Confidence, f.Line = Critical, "verified", n
			f.Title = i18n.T("security.secrets.present")
		}
		// The same line added by several commits (cherry-picks, branches) is
		// one finding.
		key := strings.Join([]string{f.Rule, f.File, redacted, string(f.Severity)}, "\x00")
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, f)
	}
	return out
}

// lineInTree returns the 1-based number of the first line of file, in the
// working tree, equal to line (ignoring surrounding blanks), or 0. Files are
// read once and cached in cache.
func lineInTree(root, file, line string, cache map[string][]string) int {
	want := strings.TrimSpace(line)
	if want == "" {
		return 0
	}
	lines, ok := cache[file]
	if !ok {
		lines = readLines(filepath.Join(root, filepath.FromSlash(file)))
		cache[file] = lines
	}
	for i, l := range lines {
		if strings.TrimSpace(l) == want {
			return i + 1
		}
	}
	return 0
}

func readLines(path string) []string {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var lines []string
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(make([]byte, 0, 64*1024), len(b)+1)
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	if errors.Is(sc.Err(), bufio.ErrTooLong) {
		return nil
	}
	return lines
}

// libraryVersion is the version of the Gitleaks module built in.
func libraryVersion() string {
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, d := range bi.Deps {
			if d.Path == gitleaksModule {
				if d.Replace != nil {
					d = d.Replace
				}
				if d.Version != "" && d.Version != "(devel)" {
					return d.Version
				}
			}
		}
	}
	return gitleaksVersion
}
