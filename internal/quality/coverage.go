package quality

import (
	"bufio"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Tefouet/hugin-ci/internal/checks"
	"github.com/Tefouet/hugin-ci/internal/i18n"
)

// LineHits: repo-relative slash path -> line -> covered.
// Only instrumented lines are present.
type LineHits map[string]map[int]bool

// mark records one instrumented line; a line covered once stays covered.
func (h LineHits) mark(file string, line int, covered bool) {
	m := h[file]
	if m == nil {
		m = map[int]bool{}
		h[file] = m
	}
	m[line] = m[line] || covered
}

// touch registers a file a report names, even when it has no instrumented
// line, so that it is known as measured.
func (h LineHits) touch(file string) {
	if h[file] == nil {
		h[file] = map[int]bool{}
	}
}

func (h LineHits) merge(o LineHits) {
	for f, lines := range o {
		h.touch(f)
		for l, c := range lines {
			h.mark(f, l, c)
		}
	}
}

// isRooted reports whether p is absolute, or rooted without a volume
// ("\\x" or "/x" on Windows, which reports and tools print): such a path is
// taken on root's volume rather than as relative to root.
func isRooted(p string) bool {
	return filepath.IsAbs(p) || (p != "" && os.IsPathSeparator(p[0]))
}

// onVolume gives a rooted path (see isRooted) root's volume when it has
// none (Windows "\\x"); a path with its own volume, or any path on other
// systems, where there are no volumes, is unchanged.
func onVolume(root, p string) string {
	own := filepath.VolumeName(p)
	vol := own
	if vol == "" {
		vol = filepath.VolumeName(root)
	}
	return vol + p[len(own):]
}

// relToRoot makes p repo-relative with forward slashes. Absolute paths are
// taken relative to root; paths outside root are dropped (ok=false).
func relToRoot(root, p string) (string, bool) {
	p = filepath.FromSlash(strings.ReplaceAll(p, `\`, "/"))
	if isRooted(p) {
		rel, err := filepath.Rel(root, onVolume(root, p))
		if err != nil {
			return "", false
		}
		p = rel
	}
	p = filepath.Clean(p)
	if p == "." || p == ".." || strings.HasPrefix(p, ".."+string(filepath.Separator)) {
		return "", false
	}
	return filepath.ToSlash(p), true
}

func newScanner(r io.Reader) *bufio.Scanner {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	return sc
}

// ParseGoProfile reads a Go cover profile. File names look like
// "module/path/x.go" and are mapped to "path/x.go"; files outside the module
// are dropped. A line is covered if any block spanning it has count > 0.
func ParseGoProfile(r io.Reader, modulePath string) (LineHits, error) {
	hits := LineHits{}
	prefix := modulePath + "/"
	sc := newScanner(r)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "mode:") {
			continue
		}
		colon := strings.LastIndex(line, ":")
		f := strings.Fields(line)
		if colon < 0 || len(f) != 3 {
			return nil, fmt.Errorf("go profile line %d: malformed %q", n, line)
		}
		var sl, sc2, el, ec int
		if _, err := fmt.Sscanf(line[colon+1:], "%d.%d,%d.%d", &sl, &sc2, &el, &ec); err != nil {
			return nil, fmt.Errorf("go profile line %d: %w", n, err)
		}
		count, err := strconv.Atoi(f[2])
		if err != nil {
			return nil, fmt.Errorf("go profile line %d: %w", n, err)
		}
		name := line[:colon]
		if !strings.HasPrefix(name, prefix) {
			continue
		}
		file := filepath.ToSlash(strings.TrimPrefix(name, prefix))
		for l := sl; l <= el; l++ {
			hits.mark(file, l, count > 0)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return hits, nil
}

// ParseLCOV reads SF:/DA: records. Absolute paths are made relative to root.
func ParseLCOV(r io.Reader, root string) (LineHits, error) {
	return parseLCOV(r, root, "")
}

// searchDirs lists where a relative report path is looked for: dir (the
// report's directory), then each parent directory up to root, then root.
// Coverage tools write paths relative to the directory they ran in (Jest or
// Vitest in web/ write SF:src/a.js into web/coverage/lcov.info), which is
// the report's directory or one of its parents. A dir outside root yields
// dir and root only.
func searchDirs(root, dir string) []string {
	root = filepath.Clean(root)
	if dir == "" {
		return []string{root}
	}
	var dirs []string
	for d := filepath.Clean(dir); d != root; d = filepath.Dir(d) {
		dirs = append(dirs, d)
		if _, ok := relToRoot(root, d); !ok || filepath.Dir(d) == d {
			break
		}
	}
	return append(dirs, root)
}

// isFile reports whether p names an existing regular file (or a link to one).
func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// lcovPath resolves an SF path. A relative path is taken against the first
// of searchDirs(root, dir) where the file exists, else against root.
func lcovPath(root, dir, p string) (string, bool) {
	q := filepath.FromSlash(strings.ReplaceAll(p, `\`, "/"))
	if !isRooted(q) {
		for _, d := range searchDirs(root, dir) {
			if c := filepath.Join(d, q); isFile(c) {
				if rel, ok := relToRoot(root, c); ok {
					return rel, true
				}
			}
		}
	}
	return relToRoot(root, p)
}

func parseLCOV(r io.Reader, root, dir string) (LineHits, error) {
	hits := LineHits{}
	file, keep := "", false
	sc := newScanner(r)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		switch {
		case strings.HasPrefix(line, "SF:"):
			file, keep = lcovPath(root, dir, line[3:])
			if keep {
				hits.touch(file)
			}
		case strings.HasPrefix(line, "DA:") && keep:
			parts := strings.Split(line[3:], ",")
			if len(parts) < 2 {
				continue
			}
			ln, err1 := strconv.Atoi(parts[0])
			cnt, err2 := strconv.ParseFloat(parts[1], 64)
			if err1 != nil || err2 != nil {
				continue
			}
			hits.mark(file, ln, cnt > 0)
		case line == "end_of_record":
			file, keep = "", false
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return hits, nil
}

type coberturaDoc struct {
	XMLName xml.Name
	Sources []string `xml:"sources>source"`
	Classes []struct {
		Filename string `xml:"filename,attr"`
		Lines    []struct {
			Number int `xml:"number,attr"`
			Hits   int `xml:"hits,attr"`
		} `xml:"lines>line"`
	} `xml:"packages>package>classes>class"`
}

// ParseCobertura reads a Cobertura XML report. Each class filename is joined
// to the <source> prefixes; the first source under root where the file exists
// wins, else the first one under root. With no source, filename is used as is.
func ParseCobertura(r io.Reader, root string) (LineHits, error) {
	return parseCobertura(r, root, "")
}

// parseCobertura is ParseCobertura for a report in dir: a relative <source>
// (or a relative filename with no source) is looked for in each of
// searchDirs(root, dir), as coverage.py and others write it relative to the
// directory they ran in.
func parseCobertura(r io.Reader, root, dir string) (LineHits, error) {
	var doc coberturaDoc
	if err := xml.NewDecoder(r).Decode(&doc); err != nil {
		return nil, err
	}
	if doc.XMLName.Local != "coverage" {
		return nil, errNoRecord
	}
	hits := LineHits{}
	for _, c := range doc.Classes {
		file, ok := coberturaPath(root, dir, doc.Sources, c.Filename)
		if !ok {
			continue
		}
		hits.touch(file)
		for _, l := range c.Lines {
			hits.mark(file, l.Number, l.Hits > 0)
		}
	}
	return hits, nil
}

func coberturaPath(root, dir string, sources []string, filename string) (string, bool) {
	if isRooted(filepath.FromSlash(strings.ReplaceAll(filename, `\`, "/"))) {
		return relToRoot(root, filename)
	}
	if len(sources) == 0 {
		return lcovPath(root, dir, filename)
	}
	first := ""
	for _, s := range sources {
		src := filepath.FromSlash(strings.ReplaceAll(s, `\`, "/"))
		var bases []string
		if isRooted(src) {
			bases = []string{onVolume(root, src)}
		} else {
			for _, d := range searchDirs(root, dir) {
				bases = append(bases, filepath.Join(d, src))
			}
		}
		for _, b := range bases {
			rel, ok := relToRoot(root, filepath.Join(b, filename))
			if !ok {
				continue
			}
			if isFile(filepath.Join(root, filepath.FromSlash(rel))) {
				return rel, true
			}
		}
		// Fallback, as before: the source taken against root (the last of
		// bases for a relative source).
		if rel, ok := relToRoot(root, filepath.Join(bases[len(bases)-1], filename)); ok && first == "" {
			first = rel
		}
	}
	return first, first != ""
}

// defaultReports are tried in order when no report is configured.
var defaultReports = []string{
	"coverage/lcov.info", "lcov.info", "coverage.xml", "cobertura.xml",
	"coverage/cobertura-coverage.xml",
}

// ScanReports are the extra defaults only scan looks for: Go profiles. The
// gate ignores them (a leftover profile would be reported stale on every
// push; it uses its own artifacts profile).
var ScanReports = []string{"cover.out", "coverage.out"}

// firstDefault returns the first existing default report, as the gate uses.
func firstDefault(root string) []string {
	for _, c := range defaultReports {
		if isFile(filepath.Join(root, filepath.FromSlash(c))) {
			return []string{c}
		}
	}
	return nil
}

// ReportInfo names a coverage report that was loaded.
type ReportInfo struct {
	Path    string
	ModTime time.Time
}

// loadReports parses each candidate report into hits. A zero since means no
// age limit. A missing report is a reason only when configured; stale and
// unparsable reports always are.
func loadReports(root string, candidates []string, configured bool, since time.Time, hits LineHits) (used []ReportInfo, reasons []string) {
	for _, c := range candidates {
		path := c
		if !filepath.IsAbs(path) {
			path = filepath.Join(root, filepath.FromSlash(c))
		}
		st, err := os.Stat(path)
		if err != nil || st.IsDir() {
			if configured {
				reasons = append(reasons, i18n.T("quality.coverage.missing", c))
			}
			continue
		}
		if !since.IsZero() && st.ModTime().Before(since) {
			reasons = append(reasons, i18n.T("quality.coverage.stale", c))
			continue
		}
		h, err := parseReport(path, root)
		if err != nil {
			reasons = append(reasons, i18n.T("quality.coverage.unparsable", c, err))
			continue
		}
		hits.merge(h)
		used = append(used, ReportInfo{Path: c, ModTime: st.ModTime()})
	}
	return used, reasons
}

// ScanCoverage loads every configured report, or every existing default
// report when none is configured, with no age limit. extra holds absolute
// paths always added when they exist (such as the Go profile written by the
// full profile). reasons (translated) name reports that are missing
// (configured only) or unreadable.
func ScanCoverage(root string, reports []string, extra []string) (hits LineHits, used []ReportInfo, reasons []string) {
	hits = LineHits{}
	candidates, configured := reports, len(reports) > 0
	if !configured {
		candidates = nil
		for _, c := range append(append([]string(nil), defaultReports...), ScanReports...) {
			if isFile(filepath.Join(root, filepath.FromSlash(c))) {
				candidates = append(candidates, c)
			}
		}
	}
	used, reasons = loadReports(root, candidates, configured, time.Time{}, hits)
	var xs []string
	for _, e := range extra {
		if isFile(e) {
			xs = append(xs, e)
		}
	}
	u2, r2 := loadReports(root, xs, false, time.Time{}, hits)
	return hits, append(used, u2...), append(reasons, r2...)
}

// LoadCoverage reads <artifacts>/go.cover (module path from root/go.mod),
// then each configured report, or else the first existing of
// coverage/lcov.info, lcov.info, coverage.xml, cobertura.xml,
// coverage/cobertura-coverage.xml. When several reports are usable they are
// merged: a line covered in any of them counts as covered. ok is false when
// nothing usable was found.
//
// reasons (translated) name each report that could not be used: a
// configured report that is absent, or any report older than since (not
// regenerated by this run) or that does not parse. They are returned even
// when another report loaded: in a Go + JS repository the Go profile always
// loads, and a stale JS report must not leave the JS lines silently
// unmeasured. With ok false and no such report, reasons is "no report".
func LoadCoverage(root, artifacts string, reports []string, since time.Time) (hits LineHits, ok bool, reasons []string) {
	hits = LineHits{}
	if h, found := loadGoProfile(root, artifacts); found {
		hits.merge(h)
		ok = true
	}

	candidates, configured := reports, len(reports) > 0
	if !configured {
		candidates = firstDefault(root)
	}
	used, rs := loadReports(root, candidates, configured, since, hits)
	reasons = rs
	ok = ok || len(used) > 0
	if !ok {
		hits = nil
		if len(reasons) == 0 {
			reasons = []string{i18n.T("quality.coverage.none")}
		}
	}
	return hits, ok, reasons
}

// errNoRecord is a report with no coverage record: not a coverage report
// of the expected format (an HTML page, a truncated or empty file).
var errNoRecord = errors.New("no coverage record")

func parseReport(path, root string) (LineHits, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if isGoProfile(src) {
		mod := modulePath(root)
		if mod == "" {
			return nil, errors.New(i18n.T("quality.err.goprofile.nomodule"))
		}
		return ParseGoProfile(bytes.NewReader(src), mod)
	}
	if strings.EqualFold(filepath.Ext(path), ".xml") {
		return parseCobertura(bytes.NewReader(src), root, filepath.Dir(path))
	}
	if !lcovRecord.Match(src) {
		return nil, errNoRecord
	}
	return parseLCOV(bytes.NewReader(src), root, filepath.Dir(path))
}

// isGoProfile reports whether the first non-empty line starts with "mode:".
func isGoProfile(src []byte) bool {
	for _, l := range bytes.Split(src, []byte("\n")) {
		if l = bytes.TrimSpace(l); len(l) > 0 {
			return bytes.HasPrefix(l, []byte("mode:"))
		}
	}
	return false
}

// lcovRecord matches the SF: line that starts every LCOV record.
var lcovRecord = regexp.MustCompile(`(?m)^\s*SF:`)

func loadGoProfile(root, artifacts string) (LineHits, bool) {
	if artifacts == "" {
		return nil, false
	}
	f, err := os.Open(filepath.Join(artifacts, checks.GoCoverFile))
	if err != nil {
		return nil, false
	}
	defer f.Close()
	mod := modulePath(root)
	if mod == "" {
		return nil, false
	}
	h, err := ParseGoProfile(f, mod)
	if err != nil {
		return nil, false
	}
	return h, true
}

// modulePath returns the module line of root/go.mod, or "" when absent.
func modulePath(root string) string {
	f, err := os.Open(filepath.Join(root, "go.mod"))
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := newScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(line, "module") {
			continue
		}
		rest := strings.TrimPrefix(line, "module")
		if rest == "" || (rest[0] != ' ' && rest[0] != '\t') {
			continue
		}
		if i := strings.Index(rest, "//"); i >= 0 {
			rest = rest[:i]
		}
		return strings.Trim(strings.TrimSpace(rest), "\"`")
	}
	return ""
}

// Loc is a file:line location.
type Loc struct {
	File string
	Line int
}

// CoverageResult is the changed-line coverage. Total counts only changed
// lines that are instrumented.
type CoverageResult struct {
	Covered, Total int
	Percent        float64
	Uncovered      []Loc
}

// ChangedCoverage measures coverage of the changed lines. Lines that are not
// instrumented are ignored; Total==0 gives Percent 100.
func ChangedCoverage(changed map[string][]int, hits LineHits) CoverageResult {
	var res CoverageResult
	files := make([]string, 0, len(changed))
	for f := range changed {
		files = append(files, f)
	}
	sort.Strings(files)
	for _, f := range files {
		lines := append([]int(nil), changed[f]...)
		sort.Ints(lines)
		for _, l := range lines {
			covered, instrumented := hits[f][l]
			if !instrumented {
				continue
			}
			res.Total++
			if covered {
				res.Covered++
			} else {
				res.Uncovered = append(res.Uncovered, Loc{File: f, Line: l})
			}
		}
	}
	res.Percent = 100
	if res.Total > 0 {
		res.Percent = float64(res.Covered) * 100 / float64(res.Total)
	}
	return res
}
