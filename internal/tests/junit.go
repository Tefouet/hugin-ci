package tests

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Tefouet/hugin-ci/internal/glob"
)

// DefaultJUnitGlobs are the repo-relative patterns used without an override.
var DefaultJUnitGlobs = []string{"junit.xml", "**/junit*.xml", "test-results/**/*.xml"}

// JUnitGlobs returns the patterns used for both discovery and key exclusion.
func JUnitGlobs(configured []string) []string {
	if len(configured) == 0 {
		return DefaultJUnitGlobs
	}
	patterns := make([]string, len(configured))
	for i, pattern := range configured {
		patterns[i] = strings.ReplaceAll(pattern, `\`, "/")
	}
	return patterns
}

// ParseJUnit returns completed test cases in document order.
func ParseJUnit(data []byte) ([]Result, error) {
	decoder := xml.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte("\uFEFF"))))
	var results []Result
	var seenRoot bool
	depth := 0
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			if !seenRoot {
				return nil, errors.New("missing JUnit root")
			}
			return results, nil
		}
		if err != nil {
			return nil, err
		}
		switch element := token.(type) {
		case xml.StartElement:
			name := element.Name.Local
			if depth == 0 {
				if seenRoot || (name != "testsuite" && name != "testsuites") {
					return nil, errors.New("invalid JUnit root")
				}
				seenRoot = true
			}
			switch name {
			case "testsuite", "testsuites":
				depth++
			case "testcase":
				var tc struct {
					Class   string    `xml:"classname,attr"`
					Name    string    `xml:"name,attr"`
					Failure *struct{} `xml:"failure"`
					Error   *struct{} `xml:"error"`
					Skipped *struct{} `xml:"skipped"`
				}
				if err := decoder.DecodeElement(&tc, &element); err != nil {
					return nil, err
				}
				if tc.Skipped == nil && tc.Name != "" {
					id := tc.Name
					if tc.Class != "" {
						id = tc.Class + "::" + tc.Name
					}
					results = append(results, Result{ID: id, Failed: tc.Failure != nil || tc.Error != nil})
				}
			default:
				if err := decoder.Skip(); err != nil {
					return nil, err
				}
			}
		case xml.EndElement:
			depth--
		case xml.CharData:
			if depth == 0 && len(bytes.TrimSpace(element)) != 0 {
				return nil, errors.New("unexpected text outside JUnit root")
			}
		}
	}
}

// FindJUnit returns sorted absolute paths of matching reports modified since
// the check started, allowing for file systems with whole-second timestamps.
func FindJUnit(root string, globs []string, since time.Time) []string {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil
	}
	globs = JUnitGlobs(globs)
	cutoff := since.Truncate(time.Second)
	var files []string
	_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.IsDir() {
			switch entry.Name() {
			case ".git", "node_modules", "target", ".venv", "venv", "vendor", "__pycache__", ".tox":
				return filepath.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		for _, pattern := range globs {
			if glob.Match(pattern, rel) {
				info, err := entry.Info()
				if err == nil && !info.ModTime().Before(cutoff) {
					files = append(files, path)
				}
				break
			}
		}
		return nil
	})
	slices.Sort(files)
	return files
}
