package gitx

import (
	"bytes"
	"context"
	"fmt"
	"regexp"
	"strconv"
)

// StagedFile is an added or modified, non-binary file as staged in the index.
type StagedFile struct {
	Path       string
	Content    []byte // staged content (index version)
	AddedLines []int  // 1-based line numbers added or changed in the index
}

var hunkRe = regexp.MustCompile(`(?m)^@@ -\d+(?:,\d+)? \+(\d+)(?:,(\d+))? @@`)

// Staged returns the added/modified non-binary files in the index. Without a
// HEAD commit Git diffs against the empty tree.
func (r Repo) Staged(ctx context.Context) ([]StagedFile, error) {
	raw, err := r.Git(ctx, "diff", "--cached", "--raw", "-z", "--no-renames", "--no-color", "--no-ext-diff", "--no-textconv", "--diff-filter=AM")
	if err != nil {
		return nil, err
	}
	var files []StagedFile
	// -z raw format: ":<old mode> <new mode> <old sha> <new sha> <status>\0<path>\0"
	toks := bytes.Split(raw, []byte{0})
	for i := 0; i+1 < len(toks); i += 2 {
		meta := bytes.Fields(toks[i])
		if len(meta) < 5 {
			return nil, fmt.Errorf("unexpected git diff --raw output: %q", toks[i])
		}
		if string(meta[1]) == "160000" { // submodule gitlink: no content to scan
			continue
		}
		path := string(toks[i+1])
		// cat-file gives the raw blob: no textconv, no filters.
		content, err := r.Git(ctx, "cat-file", "blob", ":0:"+path) // ":0:" so a path like "1:x" is not read as stage 1
		if err != nil {
			return nil, err
		}
		if isBinary(content) {
			continue
		}
		diff, err := r.Git(ctx, "--literal-pathspecs", "diff", "--cached", "-U0", "--no-renames", "--no-color", "--no-ext-diff", "--no-textconv", "--", path)
		if err != nil {
			return nil, err
		}
		lines, err := addedLines(diff)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		files = append(files, StagedFile{Path: path, Content: content, AddedLines: lines})
	}
	return files, nil
}

func isBinary(b []byte) bool {
	if len(b) > 8000 {
		b = b[:8000]
	}
	return bytes.IndexByte(b, 0) >= 0
}

func addedLines(diff []byte) ([]int, error) {
	var lines []int
	for _, m := range hunkRe.FindAllSubmatch(diff, -1) {
		start, err := strconv.Atoi(string(m[1]))
		if err != nil {
			return nil, err
		}
		count := 1
		if len(m[2]) > 0 {
			if count, err = strconv.Atoi(string(m[2])); err != nil {
				return nil, err
			}
		}
		for i := 0; i < count; i++ {
			lines = append(lines, start+i)
		}
	}
	return lines, nil
}
