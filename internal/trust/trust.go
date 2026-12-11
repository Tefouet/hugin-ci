// Package trust records which repository commands the user approved, so the
// hooks can tell when a repository asks to run something new.
package trust

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/Tefouet/hugin-ci/internal/checks"
)

// ErrCorrupt reports a trust.json that cannot be read: it is treated as
// empty, and the next approval rewrites it.
var ErrCorrupt = errors.New("trust.json is corrupt")

const (
	fileName  = "trust.json"
	lockWait  = 10 * time.Second
	lockPoll  = 10 * time.Millisecond
	staleLock = 30 * time.Second
)

// Entry is the approved command set of one project root.
type Entry struct {
	Root        string             `json:"root"`
	Fingerprint string             `json:"fingerprint"`
	Items       []checks.TrustItem `json:"items"`
	ApprovedAt  time.Time          `json:"approved_at"`
}

type file struct {
	Version  int     `json:"version"`
	Projects []Entry `json:"projects"`
}

// Store is the trust.json file of a data directory.
type Store struct{ path string }

// Open returns the store of dataDir; the file is created on first approval.
func Open(dataDir string) Store { return Store{path: filepath.Join(dataDir, fileName)} }

// Fingerprint is the hex SHA-256 of the items, independent of their order.
func Fingerprint(items []checks.TrustItem) string {
	sorted := sortedItems(items)
	h := sha256.New()
	for _, it := range sorted {
		fmt.Fprintf(h, "%s\x00%s\n", it.Check, it.Command)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func sortedItems(items []checks.TrustItem) []checks.TrustItem {
	s := slices.Clone(items)
	slices.SortFunc(s, func(a, b checks.TrustItem) int {
		return cmp.Or(cmp.Compare(a.Check, b.Check), cmp.Compare(a.Command, b.Command))
	})
	return s
}

// Diff is what changed between an approved command set and the current one.
type Diff struct{ Added, Removed []checks.TrustItem }

// Compare lists the items of cur missing from old (Added) and the reverse.
func Compare(old, cur []checks.TrustItem) Diff {
	var d Diff
	for _, it := range sortedItems(cur) {
		if !slices.Contains(old, it) {
			d.Added = append(d.Added, it)
		}
	}
	for _, it := range sortedItems(old) {
		if !slices.Contains(cur, it) {
			d.Removed = append(d.Removed, it)
		}
	}
	return d
}

// key is the form a root is stored under: absolute, clean, symlinks resolved
// when possible.
func key(root string) string {
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real
	}
	return filepath.Clean(root)
}

func (s Store) read() (file, error) {
	b, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return file{Version: 1}, nil
	}
	if err != nil {
		return file{Version: 1}, err
	}
	var f file
	if err := json.Unmarshal(b, &f); err != nil {
		return file{Version: 1}, fmt.Errorf("%w: %v", ErrCorrupt, err)
	}
	return f, nil
}

// Get returns the approved entry of root.
func (s Store) Get(root string) (Entry, bool, error) {
	f, err := s.read()
	if err != nil {
		return Entry{}, false, err
	}
	k := key(root)
	for _, e := range f.Projects {
		if e.Root == k {
			return e, true, nil
		}
	}
	return Entry{}, false, nil
}

// List returns every approved project.
func (s Store) List() ([]Entry, error) {
	f, err := s.read()
	return f.Projects, err
}

// Approve records items as the approved command set of root.
func (s Store) Approve(root string, items []checks.TrustItem) error {
	return s.update(func(f *file) {
		k := key(root)
		f.Projects = slices.DeleteFunc(f.Projects, func(e Entry) bool { return e.Root == k })
		f.Projects = append(f.Projects, Entry{Root: k, Fingerprint: Fingerprint(items), Items: sortedItems(items), ApprovedAt: time.Now().UTC()})
	})
}

// Forget removes the approval of root.
func (s Store) Forget(root string) error {
	return s.update(func(f *file) {
		k := key(root)
		f.Projects = slices.DeleteFunc(f.Projects, func(e Entry) bool { return e.Root == k })
	})
}

// update rewrites the file under a lock, atomically. A corrupt file is
// replaced.
func (s Store) update(change func(*file)) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	unlock, err := s.lock()
	if err != nil {
		return err
	}
	defer unlock()
	f, err := s.read()
	if err != nil && !errors.Is(err, ErrCorrupt) {
		return err
	}
	f.Version = 1
	change(&f)
	slices.SortFunc(f.Projects, func(a, b Entry) int { return cmp.Compare(a.Root, b.Root) })
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.path), fileName+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(b, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o600); err != nil && !errors.Is(err, errors.ErrUnsupported) {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), s.path)
}

// lock takes trust.json.lock; a lock older than 30 s is taken over.
func (s Store) lock() (func(), error) {
	path := s.path + ".lock"
	deadline := time.Now().Add(lockWait)
	for {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			f.Close()
			return func() { os.Remove(path) }, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
		if fi, err := os.Stat(path); err == nil && time.Since(fi.ModTime()) > staleLock {
			os.Remove(path)
			continue
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("trust.json is locked by another hugin-ci (%s)", path)
		}
		time.Sleep(lockPoll)
	}
}
