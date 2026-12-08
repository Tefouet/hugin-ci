// Package fingerprint computes the cache key of a working tree.
package fingerprint

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/Tefouet/hugin-ci/internal/gitx"
)

// Worktree returns the hex sha256 of salt, the index (ls-files -s) and the path
// and content of every modified or untracked, non-ignored file. Every field is
// followed by a NUL so concatenations cannot collide. The repo-relative slash
// paths in exclude are left out of both the index and the file list, so
// editing, staging or committing them does not change the key.
func Worktree(ctx context.Context, r gitx.Repo, salt string, exclude ...string) (string, error) {
	return WorktreeKeep(ctx, r, salt, func(string) bool { return true }, exclude...)
}

// WorktreeKeep is Worktree, except that untracked, non-ignored files are
// hashed only when keepUntracked(path) is true (path is repo-relative, with
// slashes). Modified tracked files are always hashed.
func WorktreeKeep(ctx context.Context, r gitx.Repo, salt string, keepUntracked func(path string) bool, exclude ...string) (string, error) {
	index, err := r.Git(ctx, "ls-files", "-s", "-z")
	if err != nil {
		return "", err
	}
	modified, err := r.Git(ctx, "ls-files", "-m", "-z")
	if err != nil {
		return "", err
	}
	untracked, err := r.Git(ctx, "ls-files", "-o", "--exclude-standard", "-z")
	if err != nil {
		return "", err
	}
	if len(exclude) > 0 {
		index = dropIndexEntries(index, exclude)
	}
	var paths []string
	for _, p := range bytes.Split(modified, []byte{0}) {
		if len(p) > 0 && !slices.Contains(exclude, string(p)) {
			paths = append(paths, string(p))
		}
	}
	for _, p := range bytes.Split(untracked, []byte{0}) {
		if len(p) > 0 && !slices.Contains(exclude, string(p)) && keepUntracked(string(p)) {
			paths = append(paths, string(p))
		}
	}
	slices.Sort(paths)
	paths = slices.Compact(paths)

	h := sha256.New()
	field := func(b []byte) {
		h.Write(b)
		h.Write([]byte{0})
	}
	field([]byte(salt))
	field(index)
	for _, p := range paths {
		field([]byte(p))
		if err := hashContent(h, filepath.Join(r.Root, filepath.FromSlash(p))); err != nil {
			return "", fmt.Errorf("fingerprint %s: %w", p, err)
		}
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// dropIndexEntries removes from `ls-files -s -z` output the entries
// ("<mode> <sha> <stage>\t<path>") whose path is in exclude.
func dropIndexEntries(index []byte, exclude []string) []byte {
	var out []byte
	for _, ent := range bytes.SplitAfter(index, []byte{0}) {
		_, path, _ := bytes.Cut(bytes.TrimSuffix(ent, []byte{0}), []byte{'\t'})
		if !slices.Contains(exclude, string(path)) {
			out = append(out, ent...)
		}
	}
	return out
}

// hashContent streams a file's content into h. Symlinks hash their target,
// directories (e.g. a nested repository) the literal "<dir>", a missing file
// the literal "<deleted>".
func hashContent(h hash.Hash, path string) error {
	fi, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		io.WriteString(h, "<deleted>")
		return nil
	}
	if err != nil {
		return err
	}
	switch {
	case fi.Mode()&fs.ModeSymlink != 0:
		target, err := os.Readlink(path)
		if err != nil {
			return err
		}
		io.WriteString(h, target)
	case fi.IsDir():
		io.WriteString(h, "<dir>")
	default:
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		if _, err := io.Copy(h, f); err != nil {
			return err
		}
	}
	return nil
}
