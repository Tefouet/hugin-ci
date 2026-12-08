package quality

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"

	"github.com/Tefouet/hugin-ci/internal/i18n"
)

// AcceptedPath is the repo-relative slash path of the committed exceptions.
const AcceptedPath = ".hugin-ci/accepted.json"

// acceptedVersion is the only format version this build reads and writes.
const acceptedVersion = 1

// Entry is one accepted degradation: the rule, the violation key and the
// accepted measured value.
type Entry struct {
	Rule  string  `json:"rule"`
	Key   string  `json:"key"`
	Value float64 `json:"value"`
}

// Accepted is the content of .hugin-ci/accepted.json.
type Accepted struct {
	Version int     `json:"version"`
	Entries []Entry `json:"entries"`
}

// LoadAccepted reads root/.hugin-ci/accepted.json. A missing file gives an
// empty store; a malformed file or another version gives an error starting
// with the file path.
func LoadAccepted(root string) (Accepted, error) {
	path := filepath.Join(root, filepath.FromSlash(AcceptedPath))
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Accepted{Version: acceptedVersion}, nil
	}
	if err != nil {
		return Accepted{}, errors.New(path + ": " + i18n.T("quality.accepted.err.read", err))
	}
	var a Accepted
	if err := json.Unmarshal(data, &a); err != nil {
		return Accepted{}, errors.New(path + ": " + i18n.T("quality.accepted.err.parse", err))
	}
	if a.Version != acceptedVersion {
		return Accepted{}, errors.New(path + ": " + i18n.T("quality.accepted.err.version", a.Version))
	}
	return a, nil
}

// lowerIsWorse reports whether a smaller measure is the degradation (coverage);
// for every other rule a larger measure is.
func lowerIsWorse(rule string) bool { return rule == "coverage" }

// Waives reports whether an entry with the same Rule and Key accepts v: the
// measured value is not worse than the accepted one (coverage: >=, others: <=).
func (a Accepted) Waives(v Violation) bool {
	e, ok := a.entry(v)
	if !ok {
		return false
	}
	if lowerIsWorse(v.Rule) {
		return v.Measured >= e.Value
	}
	return v.Measured <= e.Value
}

// value is the accepted value of the entry matching v, 0 when none.
func (a Accepted) value(v Violation) float64 {
	e, _ := a.entry(v)
	return e.Value
}

func (a Accepted) entry(v Violation) (Entry, bool) {
	if v.Key == "" {
		return Entry{}, false
	}
	for _, e := range a.Entries {
		if e.Rule == v.Rule && e.Key == v.Key {
			return e, true
		}
	}
	return Entry{}, false
}

// Save writes the store to root/.hugin-ci/accepted.json, entries sorted by
// Rule then Key, indented with two spaces and ending with a newline.
func (a Accepted) Save(root string) error {
	out := Accepted{Version: acceptedVersion, Entries: append([]Entry{}, a.Entries...)}
	sortEntries(out.Entries)
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(root, filepath.FromSlash(AcceptedPath))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// With returns the store that accepts exactly the current violations: one
// entry per Rule+Key (the worst measured value when several share it),
// replacing the old value. Entries with no current violation are dropped:
// the degradation is gone, back under its threshold, or keyed on content that
// is no longer the current one. a's entries are otherwise not consulted.
func (a Accepted) With(current []Violation) Accepted {
	type id struct{ rule, key string }
	worst := map[id]float64{}
	for _, v := range current {
		if v.Key == "" {
			continue
		}
		k := id{v.Rule, v.Key}
		old, seen := worst[k]
		if !seen || (lowerIsWorse(v.Rule) && v.Measured < old) || (!lowerIsWorse(v.Rule) && v.Measured > old) {
			worst[k] = v.Measured
		}
	}
	out := Accepted{Version: acceptedVersion, Entries: []Entry{}}
	for k, val := range worst {
		out.Entries = append(out.Entries, Entry{Rule: k.rule, Key: k.key, Value: val})
	}
	sortEntries(out.Entries)
	return out
}

func sortEntries(es []Entry) {
	sort.Slice(es, func(i, j int) bool {
		if es[i].Rule != es[j].Rule {
			return es[i].Rule < es[j].Rule
		}
		return es[i].Key < es[j].Key
	})
}
