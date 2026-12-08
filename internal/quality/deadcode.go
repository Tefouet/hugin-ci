package quality

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
	if filepath.IsAbs(p) {
		rel, err := filepath.Rel(root, p)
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

// runTool runs one tool and returns its stdout. Exit codes in okCodes count as
// success (a tool may exit non-zero when it reports findings); any other
// failure names the tool.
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
	var ee *exec.ExitError
	if errors.As(err, &ee) && slices.Contains(okCodes, ee.ExitCode()) {
		return stdout.Bytes(), nil
	}
	return nil, fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(stderr.String()))
}

// FindUnused runs the dead-code tools that apply to root and are available:
// deadcode (go.mod), knip (package.json + node_modules/.bin/knip) and vulture
// (Python files). ran lists the tools run; missing the applicable tools not found.
func FindUnused(ctx context.Context, root string, lookPath func(string) (string, error), env []string) (items []Unused, ran, missing []string, err error) {
	if exists(filepath.Join(root, "go.mod")) {
		if bin, lerr := lookPath("deadcode"); lerr != nil {
			missing = append(missing, "deadcode")
		} else {
			out, rerr := runTool(ctx, "deadcode", bin, []int{0, 1}, []string{"./..."}, root, env)
			if rerr != nil {
				return nil, ran, missing, rerr
			}
			got, _ := ParseDeadcode(bytes.NewReader(out), root)
			items, ran = append(items, got...), append(ran, "deadcode")
		}
	}
	if pkg := filepath.Join(root, "package.json"); exists(pkg) {
		bin := filepath.Join(root, "node_modules", ".bin", "knip")
		if !exists(bin) {
			missing = append(missing, "knip")
		} else {
			out, rerr := runTool(ctx, "knip", bin, []int{0, 1}, []string{"--reporter", "json", "--no-progress"}, root, env)
			if rerr != nil {
				return nil, ran, missing, rerr
			}
			pkgSrc, _ := os.ReadFile(pkg)
			got, perr := ParseKnipJSON(bytes.NewReader(out), pkgSrc)
			if perr != nil {
				return nil, ran, missing, perr
			}
			items, ran = append(items, got...), append(ran, "knip")
		}
	}
	if hasPython(root) {
		if bin, lerr := lookPath("vulture"); lerr != nil {
			missing = append(missing, "vulture")
		} else {
			out, rerr := runTool(ctx, "vulture", bin, []int{0, 3}, []string{"."}, root, env)
			if rerr != nil {
				return nil, ran, missing, rerr
			}
			got, _ := ParseVulture(bytes.NewReader(out), root)
			items, ran = append(items, got...), append(ran, "vulture")
		}
	}
	return items, ran, missing, nil
}

// NewUnused keeps the items declared on changed lines (changed: file -> lines).
func NewUnused(items []Unused, changed map[string][]int) []Violation {
	var out []Violation
	for _, it := range items {
		for _, l := range changed[it.File] {
			if l == it.Line {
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
