package gitx

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
)

// EmptyTree is the object name of the empty tree, the base when there is none.
const EmptyTree = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

// HeadSHA returns the commit HEAD points to.
func (r Repo) HeadSHA(ctx context.Context) (string, error) {
	out, err := r.Git(ctx, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// HasCommit reports whether sha names a commit present in the repository.
func (r Repo) HasCommit(ctx context.Context, sha string) bool {
	_, err := r.Git(ctx, "cat-file", "-e", sha+"^{commit}")
	return err == nil
}

// MergeBase returns the best common ancestor of a and b; ok is false when
// there is none or either ref is unknown.
func (r Repo) MergeBase(ctx context.Context, a, b string) (string, bool) {
	out, err := r.Git(ctx, "merge-base", a, b)
	if err != nil {
		return "", false
	}
	sha := strings.TrimSpace(string(out))
	return sha, sha != ""
}

// IsAncestor reports whether a is an ancestor of b (a commit is its own
// ancestor). Any failure, such as an unknown commit, reports false.
func (r Repo) IsAncestor(ctx context.Context, a, b string) bool {
	_, err := r.Git(ctx, "merge-base", "--is-ancestor", a, b)
	return err == nil
}

// ChangedLines maps repo-relative slash paths to the sorted 1-based line
// numbers added or modified in the working tree compared with base
// (EmptyTree when base == ""). Tracked files only; deleted files absent;
// binary files absent.
func (r Repo) ChangedLines(ctx context.Context, base string) (map[string][]int, error) {
	if base == "" {
		base = EmptyTree
	}
	diff, err := r.Git(ctx, "-c", "core.quotePath=false", "diff", "--no-ext-diff", "--no-color", "--no-renames", "--unified=0", "--src-prefix=a/", "--dst-prefix=b/", base, "--")
	if err != nil {
		return nil, err
	}
	out := map[string][]int{}
	for _, sec := range splitDiff(diff) {
		if sec.badHeader != "" {
			return nil, fmt.Errorf("unrecognised diff header %q", sec.badHeader)
		}
		if sec.path == "" {
			continue
		}
		lines, err := addedLines(sec.body)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", sec.path, err)
		}
		if len(lines) > 0 {
			out[sec.path] = lines
		}
	}
	return out, nil
}

type diffSection struct {
	path string // "" for deleted or binary files
	// badHeader is a "+++" line that is neither /dev/null nor "b/<path>",
	// seen on a section that has hunks: dropping it would hide changes.
	badHeader string
	header    string
	body      []byte // the section text, for addedLines
}

// splitDiff cuts a multi-file diff into per-file sections. The "+++" header
// is only looked for before the first hunk, since an added line whose content
// starts with "++ " also begins with "+++".
func splitDiff(diff []byte) []diffSection {
	var secs []diffSection
	inHunk := false
	for _, line := range bytes.SplitAfter(diff, []byte("\n")) {
		switch {
		case bytes.HasPrefix(line, []byte("diff --git ")):
			secs = append(secs, diffSection{})
			inHunk = false
		case len(secs) == 0:
		case inHunk:
		case bytes.HasPrefix(line, []byte("@@ ")):
			inHunk = true
			if s := &secs[len(secs)-1]; s.path == "" && s.header != "" && s.header != "/dev/null" {
				s.badHeader = s.header
			}
		case bytes.HasPrefix(line, []byte("+++ ")):
			s := &secs[len(secs)-1]
			s.header = strings.TrimRight(string(line[4:]), "\r\n")
			s.path = headerPath(s.header)
		}
		if len(secs) > 0 {
			s := &secs[len(secs)-1]
			s.body = append(s.body, line...)
		}
	}
	return secs
}

// headerPath extracts the path from the text after "+++ ": "b/<path>",
// optionally quoted, optionally followed by a tab; "/dev/null" gives "".
func headerPath(s string) string {
	s = strings.TrimRight(s, "\r\n")
	if strings.HasPrefix(s, `"`) {
		if u, err := strconv.Unquote(s); err == nil {
			s = u
		}
	} else if i := strings.IndexByte(s, '\t'); i >= 0 {
		s = s[:i]
	}
	if !strings.HasPrefix(s, "b/") {
		return ""
	}
	return s[2:]
}

// ReadTree returns the content at rev of every file for which keep(path)
// is true, using one `git cat-file --batch` process.
func (r Repo) ReadTree(ctx context.Context, rev string, keep func(path string) bool) (map[string][]byte, error) {
	listing, err := r.Git(ctx, "ls-tree", "-r", "-z", "--full-tree", rev)
	if err != nil {
		return nil, err
	}
	var paths []string
	var req bytes.Buffer
	for _, ent := range bytes.Split(listing, []byte{0}) {
		meta, path, ok := bytes.Cut(ent, []byte{'\t'})
		if !ok {
			continue
		}
		f := bytes.Fields(meta) // mode type sha
		if len(f) != 3 || string(f[1]) != "blob" || !keep(string(path)) {
			continue
		}
		paths = append(paths, string(path))
		req.Write(f[2])
		req.WriteByte('\n')
	}
	out := map[string][]byte{}
	if len(paths) == 0 {
		return out, nil
	}
	cmd := exec.CommandContext(ctx, "git", "cat-file", "--batch")
	cmd.Dir = r.Root
	cmd.Stdin = &req
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	br := bufio.NewReader(stdout)
	readErr := func() error {
		for _, p := range paths {
			header, err := br.ReadString('\n') // "<sha> <type> <size>"
			if err != nil {
				return err
			}
			f := strings.Fields(header)
			if len(f) != 3 || f[1] != "blob" {
				return fmt.Errorf("unexpected cat-file header for %s: %q", p, header)
			}
			size, err := strconv.Atoi(f[2])
			if err != nil {
				return err
			}
			buf := make([]byte, size+1) // content plus the trailing newline
			if _, err := io.ReadFull(br, buf); err != nil {
				return err
			}
			out[p] = buf[:size]
		}
		return nil
	}()
	if readErr != nil {
		_ = cmd.Process.Kill()
	}
	waitErr := cmd.Wait()
	if readErr != nil {
		return nil, wrap([]string{"cat-file", "--batch"}, stderr.Bytes(), readErr)
	}
	if waitErr != nil {
		return nil, wrap([]string{"cat-file", "--batch"}, stderr.Bytes(), waitErr)
	}
	return out, nil
}

// Show returns the content of path at rev; ok=false when absent.
func (r Repo) Show(ctx context.Context, rev, path string) ([]byte, bool, error) {
	// ls-tree fails on an unknown rev but prints nothing for an absent path,
	// which cat-file cannot tell apart.
	listing, err := r.Git(ctx, "ls-tree", "-z", "--full-tree", rev, "--", path)
	if err != nil {
		return nil, false, err
	}
	for _, ent := range bytes.Split(listing, []byte{0}) {
		meta, name, ok := bytes.Cut(ent, []byte{'\t'})
		if !ok || string(name) != path {
			continue
		}
		f := bytes.Fields(meta)
		if len(f) != 3 || string(f[1]) != "blob" {
			return nil, false, nil // a directory or submodule
		}
		content, err := r.Git(ctx, "cat-file", "blob", string(f[2]))
		if err != nil {
			return nil, false, err
		}
		return content, true, nil
	}
	return nil, false, nil
}
