package security

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// Accept marks the findings whose fingerprint matches as a false positive
// or an accepted risk: they stay listed and are left out of the counts.
type Accept struct {
	Fingerprint string // the full fingerprint, or a prefix of at least 12 characters
	Status      string // false_positive or accepted_risk
	Reason      string
}

// minAcceptPrefix is the shortest fingerprint prefix that may match: the
// HTML report shows the first 12 characters.
const minAcceptPrefix = 12

// Fingerprint identifies a finding across scans: the SHA-256, in hex, of its
// category, tool, rule and file, plus the package, version and advisory for
// dependencies and licenses, or the whitespace-trimmed redacted line (the
// title when there is none) for the others. The line number is never part
// of it, so a finding that moves stays the same. It is "" when a part is
// missing: such a finding is unmatched, never new, fixed or merged.
func Fingerprint(f Finding) string {
	if f.Rule == "" || (f.File == "" && f.Package == "") {
		return ""
	}
	parts := []string{f.Category, f.Tool, f.Rule, f.File}
	if f.Category == CategoryDeps || f.Category == CategoryLicenses {
		// Licenses have a translated title: the package identifies them.
		if f.Package == "" {
			return ""
		}
		parts = append(parts, f.Package, f.Version, f.Rule)
	} else {
		text := strings.TrimSpace(f.Redacted)
		if text == "" {
			text = strings.TrimSpace(f.Title)
		}
		if text == "" {
			return ""
		}
		parts = append(parts, text)
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])
}

// applyAccept sets Status and Reason on the findings that an entry of
// accept matches, by full fingerprint or by a prefix of at least 12
// characters.
func applyAccept(fs []Finding, accept []Accept) {
	for i := range fs {
		fp := fs[i].Fingerprint
		if fp == "" {
			continue
		}
		for _, a := range accept {
			want := strings.ToLower(strings.TrimSpace(a.Fingerprint))
			if want == fp || (len(want) >= minAcceptPrefix && strings.HasPrefix(fp, want)) {
				fs[i].Status, fs[i].Reason = a.Status, a.Reason
				break
			}
		}
	}
}

// Compare marks the findings of cur that prev did not have as New and
// returns the number of new fingerprints, of fixed ones (in prev, absent from
// cur, and their tool ran again successfully) and of unchecked ones (absent
// from cur but their tool did not run). Each fingerprint counts once;
// unmatched findings (no fingerprint) and accepted ones (a Status) are left
// out. With no previous scan (nil prev), nothing is new.
func Compare(prev, cur *Result) (newCount, fixed, unchecked int) {
	for i := range cur.Findings {
		cur.Findings[i].New = false
	}
	if prev == nil {
		return 0, 0, 0
	}
	before := map[string]bool{}
	for _, f := range prev.Findings {
		if f.Fingerprint != "" {
			before[f.Fingerprint] = true
		}
	}
	now := map[string]bool{}
	counted := map[string]bool{}
	for i, f := range cur.Findings {
		if f.Fingerprint == "" {
			continue
		}
		now[f.Fingerprint] = true
		if f.Status != "" || before[f.Fingerprint] {
			continue
		}
		cur.Findings[i].New = true
		if !counted[f.Fingerprint] {
			counted[f.Fingerprint] = true
			newCount++
		}
	}
	ran := map[[2]string]bool{}
	for _, t := range cur.Tools {
		if t.Ran {
			ran[[2]string{t.Name, t.Category}] = true
		}
	}
	gone := map[string]bool{}
	for _, f := range prev.Findings {
		if f.Fingerprint == "" || f.Status != "" || now[f.Fingerprint] || gone[f.Fingerprint] {
			continue
		}
		gone[f.Fingerprint] = true
		if ran[[2]string{f.Tool, f.Category}] {
			fixed++
		} else {
			unchecked++
		}
	}
	return newCount, fixed, unchecked
}
