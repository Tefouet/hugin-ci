package quality

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// Func is one measured function. Line and EndLine are 1-based and inclusive.
type Func struct {
	File, Name                string
	Line, EndLine, Complexity int
}

// GoFuncs measures every function declaration of a Go file with the gocyclo
// rules: 1 + each if, for, range, non-default case, non-default comm clause,
// && and ||. Function literals count toward the enclosing declaration.
// Methods are named "(T).M" or "(*T).M".
func GoFuncs(file string, src []byte) ([]Func, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, src, 0)
	if err != nil {
		return nil, err
	}
	var out []Func
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Body == nil {
			continue
		}
		out = append(out, Func{
			File:       file,
			Name:       goFuncName(fd),
			Line:       fset.Position(fd.Pos()).Line,
			EndLine:    fset.Position(fd.End()).Line,
			Complexity: goComplexity(fd),
		})
	}
	return out, nil
}

func goComplexity(fd *ast.FuncDecl) int {
	c := 1
	ast.Inspect(fd, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt:
			c++
		case *ast.CaseClause:
			if n.List != nil {
				c++
			}
		case *ast.CommClause:
			if n.Comm != nil {
				c++
			}
		case *ast.BinaryExpr:
			if n.Op == token.LAND || n.Op == token.LOR {
				c++
			}
		}
		return true
	})
	return c
}

func goFuncName(fd *ast.FuncDecl) string {
	if fd.Recv == nil || len(fd.Recv.List) == 0 {
		return fd.Name.Name
	}
	return "(" + recvTypeName(fd.Recv.List[0].Type) + ")." + fd.Name.Name
}

func recvTypeName(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.StarExpr:
		return "*" + recvTypeName(t.X)
	case *ast.Ident:
		return t.Name
	case *ast.IndexExpr:
		return recvTypeName(t.X)
	case *ast.IndexListExpr:
		return recvTypeName(t.X)
	case *ast.ParenExpr:
		return recvTypeName(t.X)
	}
	return "?"
}

// ParseLizardCSV reads `lizard --csv` output (columns NLOC, CCN, token, PARAM,
// length, location, file, function, long_name, start, end). Lizard reports its
// temp-file path; every row is mapped to root, the repo-relative path.
func ParseLizardCSV(r io.Reader, root string) ([]Func, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	var out []Func
	for {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, fmt.Errorf("lizard csv: %w", err)
		}
		if len(rec) < 11 {
			return nil, fmt.Errorf("lizard csv: want 11 columns, got %d", len(rec))
		}
		ccn, err1 := strconv.Atoi(rec[1])
		start, err2 := strconv.Atoi(rec[9])
		end, err3 := strconv.Atoi(rec[10])
		if err := errors.Join(err1, err2, err3); err != nil {
			return nil, fmt.Errorf("lizard csv: %w", err)
		}
		out = append(out, Func{File: root, Name: rec[7], Line: start, EndLine: end, Complexity: ccn})
	}
}

// Measurer measures one file's content. ok=false means there is no measurer
// for this language (lizard missing or unsupported extension).
type Measurer func(ctx context.Context, file string, src []byte) (fs []Func, ok bool, err error)

var lizardExts = map[string]bool{
	".js": true, ".jsx": true, ".mjs": true, ".cjs": true, ".ts": true, ".tsx": true,
	".py": true, ".rs": true, ".java": true, ".kt": true, ".swift": true,
	".c": true, ".h": true, ".cc": true, ".cpp": true, ".hpp": true,
	".cs": true, ".rb": true, ".php": true,
}

// NewMeasurer returns a Measurer: Go through GoFuncs, other languages through
// `lizard --csv` when lizard is found with lookPath. env is passed as-is to
// lizard and must already be scrubbed by the caller.
func NewMeasurer(lookPath func(string) (string, error), env []string) Measurer {
	return func(ctx context.Context, file string, src []byte) ([]Func, bool, error) {
		ext := strings.ToLower(filepath.Ext(file))
		if ext == ".go" {
			fs, err := GoFuncs(file, src)
			return fs, true, err
		}
		if !lizardExts[ext] {
			return nil, false, nil
		}
		bin, err := lookPath("lizard")
		if err != nil {
			return nil, false, nil
		}
		fs, err := runLizard(ctx, bin, env, file, ext, src)
		if err != nil {
			return nil, true, err
		}
		return fs, true, nil
	}
}

func runLizard(ctx context.Context, bin string, env []string, file, ext string, src []byte) ([]Func, error) {
	dir, err := os.MkdirTemp("", "hugin-lizard-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	tmp := filepath.Join(dir, "input"+ext)
	if err := os.WriteFile(tmp, src, 0o600); err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, bin, "--csv", tmp)
	cmd.Env = env
	cmd.WaitDelay = toolWaitDelay // a child holding the pipes must not outlive a cancel
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("lizard %s: %w: %s", file, err, strings.TrimSpace(stderr.String()))
	}
	return ParseLizardCSV(strings.NewReader(stdout.String()), file)
}

// ComplexityViolations compares current and base functions of one file. A
// function whose lines include a changed line is a violation when its
// Complexity exceeds threshold and it is either absent at base (by Name) or
// more complex than at base.
func ComplexityViolations(cur, base []Func, changed []int, threshold int) []Violation {
	baseMax := map[string]int{}
	for _, b := range base {
		if c, ok := baseMax[b.Name]; !ok || b.Complexity > c {
			baseMax[b.Name] = b.Complexity
		}
	}
	var out []Violation
	for _, f := range cur {
		if f.Complexity <= threshold || !touches(f, changed) {
			continue
		}
		if bc, ok := baseMax[f.Name]; ok && f.Complexity <= bc {
			continue
		}
		out = append(out, Violation{
			Rule:      "complexity",
			File:      f.File,
			Line:      f.Line,
			Symbol:    f.Name,
			Measured:  float64(f.Complexity),
			Threshold: float64(threshold),
			Key:       f.File + "#" + f.Name,
		})
	}
	return out
}

func touches(f Func, changed []int) bool {
	for _, l := range changed {
		if l >= f.Line && l <= f.EndLine {
			return true
		}
	}
	return false
}
