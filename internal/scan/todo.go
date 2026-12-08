// Package scan measures a whole project for `hugin-ci scan`: complexity,
// hotspot churn, duplication, dead code, per-file coverage and TODO counts.
// It reuses the analyzers of the push gate (internal/quality) on whole files.
package scan

import (
	"bytes"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Tefouet/hugin-ci/internal/quality"
)

// Lang returns the language label of a path: go, js (js, jsx, mjs, cjs, ts,
// tsx), python, rust, or other.
func Lang(p string) string {
	switch strings.ToLower(path.Ext(p)) {
	case ".go":
		return "go"
	case ".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx":
		return "js"
	case ".py":
		return "python"
	case ".rs":
		return "rust"
	}
	return "other"
}

// todoMarkers are the words CountTodos counts.
var todoMarkers = map[string]bool{"TODO": true, "FIXME": true, "HACK": true, "XXX": true}

// CountTodos counts TODO, FIXME, HACK and XXX as whole words (case
// sensitive) inside the comments of src, as the duplication tokenizer finds
// them (quality.Comments). It returns 0 for content that is not valid UTF-8
// or holds a NUL byte.
func CountTodos(src []byte, p string) int {
	if !utf8.Valid(src) || bytes.IndexByte(src, 0) >= 0 {
		return 0
	}
	n := 0
	for _, c := range quality.Comments(src, p) {
		for _, w := range strings.FieldsFunc(c.Text, func(r rune) bool {
			return r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r)
		}) {
			if todoMarkers[w] {
				n++
			}
		}
	}
	return n
}
