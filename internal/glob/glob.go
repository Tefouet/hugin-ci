package glob

import (
	"path"
	"strings"
)

// Match matches a slash path against a pattern anchored at the root.
// Each segment is matched with path.Match; a segment equal to "**" matches
// any number of path segments, including zero.
func Match(pattern, slashPath string) bool {
	return matchSegs(strings.Split(pattern, "/"), strings.Split(slashPath, "/"))
}

func matchSegs(pat, segs []string) bool {
	for len(pat) > 0 {
		if pat[0] == "**" {
			rest := pat[1:]
			for i := 0; i <= len(segs); i++ {
				if matchSegs(rest, segs[i:]) {
					return true
				}
			}
			return false
		}
		if len(segs) == 0 {
			return false
		}
		if ok, err := path.Match(pat[0], segs[0]); err != nil || !ok {
			return false
		}
		pat, segs = pat[1:], segs[1:]
	}
	return len(segs) == 0
}
