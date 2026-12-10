// Package failsum summarises why a CI run failed from its log output.
package failsum

import (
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

	noiseRe  = regexp.MustCompile(`(?i)"error"\s*:|\b0 errors|potentially fixable|stderr \||\b0 failed`)
	strongRe = regexp.MustCompile(`(?i)^(×|✕|✗ \.github/|FAIL\s)|error TS\d+|assertionerror|panicked at|test result: failed|^--- FAIL|^error(\[\w+\])?:|^\w*error: |exception:|leaks found|^finding:|could not find|^fatal:|cannot find|unexpected key|::error|^[^\s:]+\.[A-Za-z]{1,5}:\d+:\d+`)
	weakRe   = regexp.MustCompile(`(?i)elifecycle|exited \(\d+\)|command failed|^✗ |level=error|job failed|error|failed`)

	eslintRowRe = regexp.MustCompile(`^(\d+:\d+)\s+error\s+(.*)$`)
	barePathRe  = regexp.MustCompile(`^(?:\.{0,2}/)?[\w@.\-/]*/[\w@.\-]+\.[A-Za-z]{1,5}$`)
	locationRe  = regexp.MustCompile(`(?:^|[\s(])((?:\.{0,2}/)?[\w@.\-/]+\.[A-Za-z]{1,5}):(\d+)(?::(\d+))?`)
)

// cleaner classifies log lines one at a time; it remembers the last bare path
// so ESLint rows (which only carry line:col) can be given their file.
type cleaner struct{ lastPath string }

// classify cleans one raw log line and rates it: 2 strong, 1 weak, 0 not kept.
func classify(line string) (string, int) { return (&cleaner{}).line(line) }

func (c *cleaner) line(raw string) (string, int) {
	text := strings.TrimSpace(actTimePrefix.ReplaceAllString(strings.TrimSpace(raw), ""))
	match := strings.TrimSpace(turboPrefix.ReplaceAllString(text, ""))

	if barePathRe.MatchString(match) {
		c.lastPath = match
		return "", strengthNone
	}
	if m := eslintRowRe.FindStringSubmatch(match); m != nil && c.lastPath != "" {
		return c.lastPath + ":" + m[1] + "  " + strings.TrimSpace(m[2]), strengthStrong
	}
	switch {
	case noiseRe.MatchString(match):
		return "", strengthNone
	case strongRe.MatchString(match):
		return text, strengthStrong
	case weakRe.MatchString(match):
		return text, strengthWeak
	}
	return "", strengthNone
}

// locate finds the first file:line[:col] in text that lies inside root. Paths
// are returned relative to root; anything that escapes root is ignored.
func locate(text, root string) (path string, line, col int) {
	root = filepath.Clean(root)
	for _, m := range locationRe.FindAllStringSubmatch(text, -1) {
		p := filepath.Clean(m[1])
		if filepath.IsAbs(p) {
			if !strings.HasPrefix(p, root+"/") {
				continue
			}
			p = strings.TrimPrefix(p, root+"/")
		}
		if !filepath.IsLocal(p) {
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
