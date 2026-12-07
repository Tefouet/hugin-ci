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
// followed by a NUL so concatenations cannot collide.
func Worktree(ctx context.Context, r gitx.Repo, salt string) (string, error) {
	index, err := r.Git(ctx, "ls-files", "-s", "-z")
	if err != nil {
		return "", err
	}
	changed, err := r.Git(ctx, "ls-files", "-m", "-o", "--exclude-standard", "-z")
	if err != nil {
		return "", err
	}
	var paths []string
	for _, p := range bytes.Split(changed, []byte{0}) {
		if len(p) > 0 {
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
