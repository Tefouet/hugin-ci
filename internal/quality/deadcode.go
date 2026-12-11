package quality

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Unused is one dead-code finding reported by an external tool.
type Unused struct {
	File         string
	Line         int
	EndLine      int // last line of the item's declaration; 0 = declaration line only
	Symbol, Kind string
}

var (
	deadcodeLine = regexp.MustCompile(`^(.+):(\d+):\d+: unreachable (\S+): (.+)$`)
	vultureLine  = regexp.MustCompile(`^(.+?):(\d+): unused (.+?) '(.+)' \(\d+% confidence\)$`)
)

// knipKinds are the knip issue types kept, in output order.
var knipKinds = []string{"exports", "nsExports", "types", "nsTypes", "enumMembers", "dependencies", "devDependencies"}

// repoRel makes a tool-reported path repo-relative with forward slashes.
// Paths outside root are rejected.
func repoRel(root, p string) (string, bool) {
	if isRooted(p) {
		rel, err := filepath.Rel(root, onVolume(root, p))
		if err != nil {
			return "", false
		}
		p = rel
	}
	p = filepath.ToSlash(filepath.Clean(p))
	if p == ".." || strings.HasPrefix(p, "../") || p == "." {
		return "", false
	}
	return p, true
}

// parseLines applies re to each line of r. groups maps the regexp submatches
// to file (1), line (2) and the given kind and symbol indexes.
func parseLines(r io.Reader, root string, re *regexp.Regexp, kindIdx, symIdx int) ([]Unused, error) {
	var out []Unused
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		m := re.FindStringSubmatch(strings.TrimSpace(sc.Text()))
		if m == nil {
			continue
		}
		file, ok := repoRel(root, m[1])
		if !ok {
			continue
		}
		line, _ := strconv.Atoi(m[2])
		out = append(out, Unused{File: file, Line: line, Kind: m[kindIdx], Symbol: m[symIdx]})
	}
	return out, sc.Err()
}

// ParseDeadcode reads `deadcode` output: "path/f.go:12:6: unreachable func: Name".
func ParseDeadcode(r io.Reader, root string) ([]Unused, error) {
	return parseLines(r, root, deadcodeLine, 3, 4)
}

// ParseVulture reads `vulture` output: "f.py:12: unused function 'foo' (60% confidence)".
func ParseVulture(r io.Reader, root string) ([]Unused, error) {
	return parseLines(r, root, vultureLine, 3, 4)
}

type knipItem struct {
	Name string `json:"name"`
	Line int    `json:"line"`
}

// ParseKnipJSON reads the knip JSON reporter output. Dependencies carry no
// line, so they get the line of `"<name>"` in pkgJSON (0 when absent).
func ParseKnipJSON(r io.Reader, pkgJSON []byte) ([]Unused, error) {
	var doc struct {
		Issues []map[string]json.RawMessage `json:"issues"`
	}
	if err := json.NewDecoder(r).Decode(&doc); err != nil {
		return nil, fmt.Errorf("knip: %w", err)
	}
	var out []Unused
	for _, issue := range doc.Issues {
		var file string
		if raw, ok := issue["file"]; ok {
			if err := json.Unmarshal(raw, &file); err != nil {
				return nil, fmt.Errorf("knip: file: %w", err)
			}
		}
		for _, kind := range knipKinds {
			raw, ok := issue[kind]
			if !ok {
				continue
			}
			var items []knipItem
			if err := json.Unmarshal(raw, &items); err != nil {
				return nil, fmt.Errorf("knip: %s: %w", kind, err)
			}
			for _, it := range items {
				line := it.Line
				if line == 0 && strings.HasSuffix(kind, "ependencies") {
					line = lineOf(pkgJSON, `"`+it.Name+`"`)
				}
				out = append(out, Unused{File: file, Line: line, Symbol: it.Name, Kind: kind})
			}
		}
	}
	return out, nil
}

// lineOf returns the 1-based line of the first occurrence of needle, or 0.
func lineOf(src []byte, needle string) int {
	i := bytes.Index(src, []byte(needle))
	if i < 0 {
		return 0
	}
	return bytes.Count(src[:i], []byte("\n")) + 1
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// hasPython reports whether any *.py file exists under root, outside
// node_modules, vendor, .venv and .git.
func hasPython(root string) bool {
	errFound := errors.New("found")
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			switch d.Name() {
			case "node_modules", "vendor", ".venv", ".git":
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(d.Name(), ".py") {
			return errFound
		}
		return nil
	})
	return errors.Is(err, errFound)
}

// toolWaitDelay bounds the wait for a tool's output pipes after its context
// is cancelled: a killed tool's children may still hold them open.
const toolWaitDelay = 2 * time.Second

// toolError is a tool run that failed: not started, killed, or an exit code
// outside the accepted ones. Its message names the tool.
type toolError struct {
	name   string
	err    error
	code   int    // exit code; -1 when the tool did not exit normally
	stderr string // trimmed
}

func (e *toolError) Error() string { return fmt.Sprintf("%s: %v: %s", e.name, e.err, e.stderr) }
func (e *toolError) Unwrap() error { return e.err }

// runTool runs one tool and returns its stdout. Exit codes in okCodes count as
// success (a tool may exit non-zero when it reports findings); any other
// failure is a *toolError.
func runTool(ctx context.Context, name, bin string, okCodes []int, args []string, root string, env []string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = root
	cmd.Env = env
	cmd.WaitDelay = toolWaitDelay // a child holding the pipes must not outlive a cancel
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if err == nil {
		return stdout.Bytes(), nil
	}
	code := -1
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		if slices.Contains(okCodes, ee.ExitCode()) {
			return stdout.Bytes(), nil
		}
		code = ee.ExitCode()
	}
	return nil, &toolError{name: name, err: err, code: code, stderr: strings.TrimSpace(stderr.String())}
}

// deadcodeNoMain reports whether err is deadcode refusing a module without a
// main package. deadcode exits 0 with or without findings and 1 on every
// error (log.Fatal); "no main packages" is the one error that only means
// the tool does not apply: it measures reachability from main functions.
func deadcodeNoMain(err error) bool {
	var te *toolError
	return errors.As(err, &te) && te.code == 1 && strings.HasSuffix(te.stderr, "no main packages")
}

// UnusedRun is what FindUnused found and which tools it ran.
type UnusedRun struct {
	Items         []Unused
	Ran           []string // tools that ran and reported
	Missing       []string // applicable tools not found
	NotApplicable []string // tools found that do not apply (deadcode without a main package)
}

// FindUnused runs the dead-code tools that apply to root and are available:
// deadcode (go.mod), knip (package.json + node_modules/.bin/knip) and vulture
// (Python files). Accepted exit codes: deadcode 0 (1 is always an error),
// knip 0 and 1 (findings), vulture 0 and 3 (findings). tracked is the
// repository's file list (slash paths). A Go module with no tracked main
// package (a library; the check doctor uses, hasMainPackage) lists deadcode
// in NotApplicable whether or not the tool is installed: deadcode measures
// reachability from main functions and can never report there. deadcode
// failing with "no main packages" is listed in NotApplicable too, not as an
// error.
func FindUnused(ctx context.Context, root string, tracked []string, lookPath func(string) (string, error), env []string) (res UnusedRun, err error) {
	if exists(filepath.Join(root, "go.mod")) {
		if !hasMainPackage(root, tracked) {
			res.NotApplicable = append(res.NotApplicable, "deadcode")
		} else if bin, lerr := lookPath("deadcode"); lerr != nil {
			res.Missing = append(res.Missing, "deadcode")
		} else {
			out, rerr := runTool(ctx, "deadcode", bin, []int{0}, []string{"./..."}, root, env)
			switch {
			case rerr != nil && deadcodeNoMain(rerr):
				res.NotApplicable = append(res.NotApplicable, "deadcode")
			case rerr != nil:
				return res, rerr
			default:
				got, _ := ParseDeadcode(bytes.NewReader(out), root)
				res.Items, res.Ran = append(res.Items, got...), append(res.Ran, "deadcode")
			}
		}
	}
	if pkg := filepath.Join(root, "package.json"); exists(pkg) {
		bin := filepath.Join(root, "node_modules", ".bin", "knip")
		if !exists(bin) {
			res.Missing = append(res.Missing, "knip")
		} else {
			out, rerr := runTool(ctx, "knip", bin, []int{0, 1}, []string{"--reporter", "json", "--no-progress"}, root, env)
			if rerr != nil {
				return res, rerr
			}
			pkgSrc, _ := os.ReadFile(pkg)
			got, perr := ParseKnipJSON(bytes.NewReader(out), pkgSrc)
			if perr != nil {
				return res, perr
			}
			res.Items, res.Ran = append(res.Items, got...), append(res.Ran, "knip")
		}
	}
	if hasPython(root) {
		if bin, lerr := lookPath("vulture"); lerr != nil {
			res.Missing = append(res.Missing, "vulture")
		} else {
			out, rerr := runTool(ctx, "vulture", bin, []int{0, 3}, []string{"."}, root, env)
			if rerr != nil {
				return res, rerr
			}
			got, _ := ParseVulture(bytes.NewReader(out), root)
			res.Items, res.Ran = append(res.Items, got...), append(res.Ran, "vulture")
		}
	}
	return res, nil
}

// lineSpan is a declaration's first and last line.
type lineSpan struct{ start, end int }

// GoSpans sets EndLine on the Go items of items: the last line of the
// function, method, type, var or const declaration whose span (from its
// keyword line to its closing line) contains the item's Line. A grouped
// var/const/type uses the individual spec. read returns a repo-relative
// file's content; an unreadable or unparsable file leaves its items
// unchanged. items is not modified.
func GoSpans(items []Unused, read func(path string) ([]byte, bool)) []Unused {
	spans := map[string][]lineSpan{} // nil entry: file not usable
	spansOf := func(file string) []lineSpan {
		if sp, done := spans[file]; done {
			return sp
		}
		var sp []lineSpan
		if src, ok := read(file); ok {
			if funcs, err := GoFuncs(file, src); err == nil {
				for _, f := range funcs {
					sp = append(sp, lineSpan{f.Line, f.EndLine})
				}
				sp = append(sp, goGenSpans(file, src)...)
			}
		}
		spans[file] = sp
		return sp
	}
	out := slices.Clone(items)
	for i, it := range out {
		if !strings.HasSuffix(it.File, ".go") {
			continue
		}
		best := -1 // innermost (latest start) containing span
		sp := spansOf(it.File)
		for j, s := range sp {
			if s.start <= it.Line && it.Line <= s.end && (best < 0 || s.start >= sp[best].start) {
				best = j
			}
		}
		if best >= 0 {
			out[i].EndLine = sp[best].end
		}
	}
	return out
}

// goGenSpans returns the line spans of the type, var and const specs of src.
func goGenSpans(file string, src []byte) []lineSpan {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, src, 0)
	if err != nil {
		return nil
	}
	var out []lineSpan
	for _, d := range f.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok || gd.Tok == token.IMPORT {
			continue
		}
		for _, sp := range gd.Specs {
			start := fset.Position(sp.Pos()).Line
			if !gd.Lparen.IsValid() {
				start = fset.Position(gd.Pos()).Line
			}
			out = append(out, lineSpan{start, fset.Position(sp.End()).Line})
		}
	}
	return out
}

// NewUnused keeps the items with a changed line (changed: file -> lines) in
// [Line, max(Line, EndLine)]: the declaration line, or for a Go item its whole
// body. The key stays File#Symbol.
func NewUnused(items []Unused, changed map[string][]int) []Violation {
	var out []Violation
	for _, it := range items {
		end := max(it.Line, it.EndLine)
		for _, l := range changed[it.File] {
			if l >= it.Line && l <= end {
				out = append(out, Violation{
					Rule: "deadcode", File: it.File, Line: it.Line, Symbol: it.Symbol,
					Measured: 1, Threshold: 0, Key: it.File + "#" + it.Symbol,
				})
				break
			}
		}
	}
	return out
}
