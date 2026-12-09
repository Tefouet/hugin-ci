package scan

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Tefouet/hugin-ci/internal/config"
	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/quality"
)

// Measures is everything Measure found in the project.
type Measures struct {
	Files      []string                // tracked source files measured, minus quality.ignore
	CodeLines  map[string]int          // per lang: lines with at least one token
	Funcs      []quality.Func          // all measured functions
	Measured   map[string]bool         // per lang: complexity measured
	Duplicates []quality.Block         // every duplicated block, each pair once
	DupLines   int                     // distinct duplicated lines (current side of each block)
	Unused     []quality.Unused        // dead-code items in Files
	DeadRan    map[string]bool         // per lang: a dead-code tool ran
	Coverage   map[string]FileCoverage // per file
	CovLangs   map[string]bool         // per lang: at least one report covered it
	Reports    []quality.ReportInfo    // coverage reports loaded
	Todos      map[string]int          // per file, files with at least one marker
	Churn      map[string]int          // per file, commits in the period
	NotRun     []string                // translated reasons
	Gaps       []Gap                   // why a score part, or a language of it, was not measured
}

// FileCoverage is a file's covered and instrumented line counts.
type FileCoverage struct{ Covered, Total int }

// deadTools maps a dead-code tool to the language it measures.
var deadTools = map[string]string{"deadcode": "go", "knip": "js", "vulture": "python"}

// Measure measures the whole project at repo.Root. The files are the
// tracked source files (quality.SourceFile, minus cfg.Quality.Ignore) read
// from the working tree; a file that is not a regular file, not valid UTF-8
// or holds a NUL byte is skipped. Coverage comes from
// quality.ScanCoverage(root, cfg.Quality.CoverageReports, extraReports),
// churn from the commits since now - cfg.Scan.Period. Duplication is skipped
// when cfg.Quality.Duplication is 0, dead code when cfg.Quality.DeadCode is
// false. A part that cannot be measured adds a translated NotRun line; an
// error is returned only when git fails.
func Measure(ctx context.Context, repo gitx.Repo, cfg config.Config, extraReports []string, now time.Time, lookPath func(string) (string, error), env []string) (Measures, error) {
	return measureWith(ctx, repo, cfg, extraReports, now, lookPath, env, nil)
}

// measureWith is Measure telling p when each part starts and ends: history,
// complexity, duplication, deadcode, coverage, then todos.
func measureWith(ctx context.Context, repo gitx.Repo, cfg config.Config, extraReports []string, now time.Time, lookPath func(string) (string, error), env []string, p *progress) (Measures, error) {
	q := cfg.Quality
	root := repo.Root
	m := Measures{
		CodeLines: map[string]int{}, Measured: map[string]bool{}, DeadRan: map[string]bool{},
		Coverage: map[string]FileCoverage{}, CovLangs: map[string]bool{}, Todos: map[string]int{},
		Churn: map[string]int{},
	}
	p.start(PhaseHistory)
	tracked, err := quality.TrackedFiles(ctx, repo)
	if err != nil {
		return m, err
	}
	src := readSources(root, tracked, q.Ignore)
	m.Files = sortedKeys(src)
	in := make(map[string]bool, len(m.Files))
	codeLines := map[string]int{}
	for _, f := range m.Files {
		in[f] = true
		codeLines[f] = countCodeLines(src[f])
		m.CodeLines[Lang(f)] += codeLines[f]
	}
	churn, err := Churn(ctx, repo, now.Add(-cfg.Scan.Period))
	if err != nil {
		return m, err
	}
	for f, n := range churn {
		if in[f] {
			m.Churn[f] = n
		}
	}
	p.done(PhaseHistory, len(m.Churn))

	p.start(PhaseComplexity)
	m.measureComplexity(ctx, src, lookPath, env)
	p.done(PhaseComplexity, aboveThreshold(&m, q))

	if q.Duplication > 0 {
		p.start(PhaseDuplication)
		m.Duplicates = quality.AllDuplicates(src, q.Duplication)
		m.DupLines = dupLines(m.Duplicates)
		p.done(PhaseDuplication, len(m.Duplicates))
	} else {
		m.Gaps = append(m.Gaps, Gap{Part: "duplication", Kind: "off"})
		p.skip(PhaseDuplication, []string{i18n.T("scan.progress.off", "quality.duplication: 0")})
	}

	if q.DeadCode {
		p.start(PhaseDeadCode)
		before := len(m.NotRun)
		m.measureDeadCode(ctx, root, tracked, in, lookPath, env)
		ran := false
		for _, ok := range m.DeadRan {
			ran = ran || ok
		}
		if ran || len(m.Unused) > 0 {
			p.done(PhaseDeadCode, len(m.Unused))
		} else {
			p.skip(PhaseDeadCode, m.NotRun[before:])
		}
	} else {
		m.Gaps = append(m.Gaps, Gap{Part: "deadcode", Kind: "off"})
		p.skip(PhaseDeadCode, []string{i18n.T("scan.progress.off", "quality.deadcode: false")})
	}

	p.start(PhaseCoverage)
	before := len(m.NotRun)
	m.measureCoverage(root, q.CoverageReports, extraReports, codeLines)
	if len(m.Reports) > 0 {
		p.done(PhaseCoverage, len(m.Reports))
	} else {
		p.skip(PhaseCoverage, m.NotRun[before:])
	}

	p.start(PhaseTodos)
	total := 0
	for _, f := range m.Files {
		if n := CountTodos(src[f], f); n > 0 {
			m.Todos[f] = n
			total += n
		}
	}
	p.done(PhaseTodos, total)
	return m, nil
}

// readSources reads the tracked source files that are not ignored and are
// regular, valid UTF-8 files without NUL bytes.
func readSources(root string, tracked, ignore []string) map[string][]byte {
	out := map[string][]byte{}
	for _, f := range tracked {
		if !quality.SourceFile(f, ignore) {
			continue
		}
		p := filepath.Join(root, filepath.FromSlash(f))
		if st, err := os.Lstat(p); err != nil || !st.Mode().IsRegular() {
			continue
		}
		b, err := os.ReadFile(p)
		if err != nil || !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
			continue
		}
		out[f] = b
	}
	return out
}

func countCodeLines(src []byte) int {
	lines := map[int]bool{}
	for _, t := range quality.Tokenize(src) {
		lines[t.Line] = true
	}
	return len(lines)
}

// measureComplexity measures every file; a language with no measurer gets
// one NotRun line.
func (m *Measures) measureComplexity(ctx context.Context, src map[string][]byte, lookPath func(string) (string, error), env []string) {
	measure := quality.NewMeasurer(lookPath, env)
	missing := map[string]bool{}
	for _, f := range m.Files {
		fs, ok, err := measure(ctx, f, src[f])
		switch {
		case !ok:
			missing[Lang(f)] = true
		case err != nil:
			m.Measured[Lang(f)] = true
			m.NotRun = append(m.NotRun, i18n.T("quality.notrun.complexity.file", f, err))
		default:
			m.Measured[Lang(f)] = true
			m.Funcs = append(m.Funcs, fs...)
		}
	}
	for _, lang := range sortedKeys(missing) {
		if !m.Measured[lang] {
			m.NotRun = append(m.NotRun, i18n.T("scan.notrun.complexity", lang))
			m.Gaps = append(m.Gaps, Gap{Part: "complexity", Lang: lang, Kind: "tool", Tool: "lizard"})
		}
	}
}

// dupLines counts the distinct lines of the reporting side of each block.
func dupLines(blocks []quality.Block) int {
	seen := map[string]map[int]bool{}
	n := 0
	for _, b := range blocks {
		if seen[b.File] == nil {
			seen[b.File] = map[int]bool{}
		}
		for l := b.Line; l <= b.EndLine; l++ {
			if !seen[b.File][l] {
				seen[b.File][l] = true
				n++
			}
		}
	}
	return n
}

// measureDeadCode runs the dead-code tools and keeps the items in files.
func (m *Measures) measureDeadCode(ctx context.Context, root string, tracked []string, files map[string]bool, lookPath func(string) (string, error), env []string) {
	res, err := quality.FindUnused(ctx, root, tracked, lookPath, env)
	for _, tool := range res.Ran {
		m.DeadRan[deadTools[tool]] = true
	}
	// A tool that does not apply (deadcode in a Go library) leaves its part
	// unmeasured: say why, with the gate's note.
	for _, tool := range res.NotApplicable {
		m.DeadRan[deadTools[tool]] = false
		m.NotRun = append(m.NotRun, i18n.T("quality.na."+tool))
		m.Gaps = append(m.Gaps, Gap{Part: "deadcode", Lang: deadTools[tool], Kind: "na", Tool: tool})
	}
	for _, tool := range res.Missing {
		m.NotRun = append(m.NotRun, i18n.T("scan.notrun.deadcode", deadTools[tool], tool))
		m.Gaps = append(m.Gaps, Gap{Part: "deadcode", Lang: deadTools[tool], Kind: "tool", Tool: tool})
	}
	if err != nil {
		m.NotRun = append(m.NotRun, i18n.T("quality.notrun.deadcode.err", err))
	}
	read := func(p string) ([]byte, bool) {
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(p)))
		return b, err == nil
	}
	for _, it := range quality.GoSpans(res.Items, read) {
		if files[it.File] {
			m.Unused = append(m.Unused, it)
		}
	}
}

// measureCoverage fills Coverage, CovLangs and Reports. A JS/TS or Python
// source file (not a test, not a .d.ts) that no report names counts as
// fully uncovered when its language has a report. A language detected in
// the project (go.mod, package.json, a Python file) without a report gets a
// NotRun line.
func (m *Measures) measureCoverage(root string, reports, extra []string, codeLines map[string]int) {
	hits, used, reasons := quality.ScanCoverage(root, reports, extra)
	m.Reports = used
	for _, r := range reasons {
		m.NotRun = append(m.NotRun, i18n.T("quality.notrun.coverage", r))
	}
	for f := range hits {
		if l := Lang(f); l != "other" {
			m.CovLangs[l] = true
		}
	}
	for _, f := range m.Files {
		lines, named := hits[f]
		if named {
			c := FileCoverage{Total: len(lines)}
			for _, covered := range lines {
				if covered {
					c.Covered++
				}
			}
			if c.Total > 0 {
				m.Coverage[f] = c
			}
			continue
		}
		l := Lang(f)
		if (l == "js" || l == "python") && m.CovLangs[l] && !quality.IsTestFile(f) &&
			!strings.HasSuffix(strings.ToLower(f), ".d.ts") && codeLines[f] > 0 {
			m.Coverage[f] = FileCoverage{0, codeLines[f]}
		}
	}

	detected := map[string]bool{
		"go": isFile(filepath.Join(root, "go.mod")),
		"js": isFile(filepath.Join(root, "package.json")),
	}
	for _, f := range m.Files {
		if Lang(f) == "python" {
			detected["python"] = true
		}
	}
	for _, l := range sortedKeys(detected) {
		if detected[l] && !m.CovLangs[l] {
			m.NotRun = append(m.NotRun, i18n.T("scan.notrun.coverage", l))
			m.Gaps = append(m.Gaps, Gap{Part: "coverage", Lang: l, Kind: "noreport"})
		}
	}
}

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
