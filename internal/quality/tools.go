package quality

import (
	"go/parser"
	"go/token"
	"path"
	"path/filepath"
	"strings"

	"github.com/Tefouet/hugin-ci/internal/config"
)

// MissingTools lists the optional measuring tools that apply to the
// repository at root and are not found, in the order lizard, deadcode, knip,
// vulture. tracked is the repository's file list (slash paths). A tool is
// listed only when a rule that uses it is on, and is looked up as the gate
// looks it up: lizard, deadcode and vulture with lookPath, knip in the
// project's node_modules/.bin.
func MissingTools(root string, tracked []string, q config.Quality, lookPath func(string) (string, error)) []string {
	var missing []string
	absent := func(tool string) bool { _, err := lookPath(tool); return err != nil }
	if q.Complexity > 0 && absent("lizard") && hasLizardFile(tracked, q.Ignore) {
		missing = append(missing, "lizard")
	}
	if q.DeadCode {
		if exists(filepath.Join(root, "go.mod")) && hasMainPackage(root, tracked) && absent("deadcode") {
			missing = append(missing, "deadcode")
		}
		if exists(filepath.Join(root, "package.json")) && !exists(filepath.Join(root, "node_modules", ".bin", "knip")) {
			missing = append(missing, "knip")
		}
		if hasPython(root) && absent("vulture") {
			missing = append(missing, "vulture")
		}
	}
	return missing
}

// hasLizardFile reports whether a gated file is in a language only lizard
// measures (Go is measured in-process).
func hasLizardFile(tracked, ignore []string) bool {
	for _, f := range tracked {
		if lizardExts[strings.ToLower(path.Ext(f))] && SourceFile(f, ignore) {
			return true
		}
	}
	return false
}

// hasMainPackage reports whether a tracked non-test Go file outside testdata
// declares package main; without one deadcode has nothing to measure. A file
// that does not parse is skipped.
func hasMainPackage(root string, tracked []string) bool {
	fset := token.NewFileSet()
	for _, f := range tracked {
		if path.Ext(f) != ".go" || strings.HasSuffix(f, "_test.go") || inTestdata(f) {
			continue
		}
		file, err := parser.ParseFile(fset, filepath.Join(root, filepath.FromSlash(f)), nil, parser.PackageClauseOnly)
		if err == nil && file.Name.Name == "main" {
			return true
		}
	}
	return false
}

func inTestdata(f string) bool {
	for _, seg := range strings.Split(f, "/") {
		if seg == "testdata" {
			return true
		}
	}
	return false
}
