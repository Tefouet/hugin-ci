// Package failsum summarises why a CI run failed from its log output.
package failsum

import (
	pathpkg "path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const (
	strengthNone   = 0
	strengthWeak   = 1
	strengthStrong = 2

	maxStrong  = 6
	maxWeak    = 3
	maxLineLen = 300
)

var (
	// actTimePrefix is the `time="..." ` prefix act puts on its own log lines.
	actTimePrefix = regexp.MustCompile(`^time="[^"]*"\s+`)
	// turboPrefix is the `package:task: ` prefix Turborepo puts on each line.
	turboPrefix = regexp.MustCompile(`^[@\w./-]+:[A-Za-z][\w:-]*:\s+`)

	// ansiRe is a CSI escape sequence (colours, cursor moves).
	ansiRe = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]`)

	// The rules below run on the lowercased line, and only once a cheap
	// substring test says they can match: most lines match none, and a
	// case-insensitive unanchored pattern over each of them was the whole cost.
	noiseRe = regexp.MustCompile(`"error"\s*:|\b0 errors|potentially fixable|stderr \||\b0 failed|\b0 vulnerabilities`)
	// strongStartRe holds the strong rules anchored at the start of the line.
	strongStartRe = regexp.MustCompile(`^(?:×|✕|✗ \.github/|fail\s|--- fail|error(?:\[\w+\])?:|\w*error: |finding:|fatal:|exitcode '\d+'|[^\s:]+\.[a-z]{1,5}:\d+:\d+)`)
	errorTSRe     = regexp.MustCompile(`error ts\d+`)
	exitedRe      = regexp.MustCompile(`exited \(\d+\)`)

	eslintRowRe = regexp.MustCompile(`^(\d+:\d+)\s+error\s+(.*)$`)
	barePathRe  = regexp.MustCompile(`^(?:\.{0,2}/)?[\w@.\-/]*/[\w@.\-]+\.[A-Za-z]{1,5}$`)
	locationRe  = regexp.MustCompile(`(?:^|[\s(])((?:\.{0,2}/)?[\w@.\-/]+\.[A-Za-z]{1,5}):(\d+)(?::(\d+))?`)
)

// strongWords are the strong rules that may match anywhere in a line.
var strongWords = []string{
	"assertionerror", "panicked at", "test result: failed", "exception:", "leaks found",
	"could not find", "cannot find", "unexpected key", "::error", "command not found",
	"vulnerabilities found",
}

// noiseWords are the substrings one of which a noise line contains.
var noiseWords = []string{`"error"`, "0 error", "0 failed", "0 vulnerabilities", "potentially fixable", "stderr |"}

// stripANSI removes terminal escape sequences.
func stripANSI(s string) string {
	if strings.IndexByte(s, 0x1b) < 0 {
		return s
	}
	return ansiRe.ReplaceAllString(s, "")
}

func containsAny(s string, words []string) bool {
	for _, w := range words {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

// strength rates a cleaned line (lowercased): strong, weak or not kept.
func strength(lower string) int {
	if containsAny(lower, noiseWords) && noiseRe.MatchString(lower) {
		return strengthNone
	}
	if strongStartRe.MatchString(lower) || containsAny(lower, strongWords) ||
		(strings.Contains(lower, "error ts") && errorTSRe.MatchString(lower)) {
		return strengthStrong
	}
	if strings.Contains(lower, "error") || strings.Contains(lower, "failed") ||
		strings.Contains(lower, "elifecycle") || strings.HasPrefix(lower, "✗ ") ||
		(strings.Contains(lower, "exited (") && exitedRe.MatchString(lower)) {
		return strengthWeak
	}
	return strengthNone
}

// cleaner classifies log lines one at a time; it remembers the last bare path
// so ESLint rows (which only carry line:col) can be given their file.
type cleaner struct{ lastPath string }

// classify cleans one raw log line and rates it: 2 strong, 1 weak, 0 not kept.
func classify(line string) (string, int) { return (&cleaner{}).line(line) }

func (c *cleaner) line(raw string) (string, int) {
	text := strings.TrimSpace(stripANSI(raw))
	if strings.HasPrefix(text, "time=") {
		text = strings.TrimSpace(actTimePrefix.ReplaceAllString(text, ""))
	}
	match := text
	if strings.IndexByte(text, ':') > 0 {
		match = strings.TrimSpace(turboPrefix.ReplaceAllString(text, ""))
	}

	if match != "" && !strings.ContainsAny(match, " \t") && strings.Contains(match, "/") && barePathRe.MatchString(match) {
		c.lastPath = match
		return "", strengthNone
	}
	if match != "" && match[0] >= '0' && match[0] <= '9' && c.lastPath != "" {
		if m := eslintRowRe.FindStringSubmatch(match); m != nil {
			return c.lastPath + ":" + m[1] + "  " + strings.TrimSpace(m[2]), strengthStrong
		}
	}
	s := strength(strings.ToLower(match))
	if s == strengthNone {
		return "", strengthNone
	}
	return text, s
}

// locate finds the first file:line[:col] in text that lies inside root. Paths
// are returned relative to root; anything that escapes root is ignored.
func locate(text, root string) (path string, line, col int) {
	// locationRe matches slash paths only, as tools print them on every
	// system: work in slash form, so Windows gets the same paths.
	root = pathpkg.Clean(filepath.ToSlash(root))
	for _, m := range locationRe.FindAllStringSubmatch(text, -1) {
		p := pathpkg.Clean(m[1])
		if pathpkg.IsAbs(p) {
			if !strings.HasPrefix(p, root+"/") {
				continue
			}
			p = strings.TrimPrefix(p, root+"/")
		}
		if !filepath.IsLocal(filepath.FromSlash(p)) {
			continue
		}
		line, _ = strconv.Atoi(m[2])
		if m[3] != "" {
			col, _ = strconv.Atoi(m[3])
		}
		return p, line, col
	}
	return "", 0, 0
}

// lineSet collects the lines worth showing: duplicates (ignoring case) are
// dropped, at most 6 strong lines are kept, and up to 3 weak ones only when
// there is no strong line.
type lineSet struct {
	seen         map[string]bool
	strong, weak []string
	// strongAt and weakAt hold, per kept line, the 1-based log line it came from.
	strongAt, weakAt []int
}

func (s *lineSet) add(text string, strength int) { s.addAt(text, strength, 0) }

// addAt is add for a line read at log line at (0 when it has no log line).
func (s *lineSet) addAt(text string, strength, at int) {
	if strength == strengthNone {
		return
	}
	if r := []rune(text); len(r) > maxLineLen {
		text = string(r[:maxLineLen])
	}
	key := strings.ToLower(text)
	if s.seen[key] {
		return
	}
	switch {
	case strength >= strengthStrong && len(s.strong) < maxStrong:
		s.strong = append(s.strong, text)
		s.strongAt = append(s.strongAt, at)
	case strength == strengthWeak && len(s.weak) < maxWeak:
		s.weak = append(s.weak, text)
		s.weakAt = append(s.weakAt, at)
	default:
		return
	}
	if s.seen == nil {
		s.seen = map[string]bool{}
	}
	s.seen[key] = true
}

func (s *lineSet) lines() []string {
	if len(s.strong) > 0 {
		return s.strong
	}
	return s.weak
}

// positions returns, for each text lines() returns, its log line.
func (s *lineSet) positions() []int {
	if len(s.strong) > 0 {
		return s.strongAt
	}
	return s.weakAt
}
