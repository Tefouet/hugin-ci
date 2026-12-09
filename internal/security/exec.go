package security

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Tefouet/hugin-ci/internal/i18n"
)

// toolTimeout bounds each external tool; tests shorten it.
var toolTimeout = 5 * time.Minute

// stderrTail is how much of a tool's stderr a not-run line keeps.
const stderrTail = 500

// errNotFound means the tool is not in PATH.
var errNotFound = errors.New("not found")

// ToolError is a tool that failed or timed out, with the end of its stderr.
type ToolError struct {
	Tool    string
	Err     error
	Stderr  string
	Timeout bool
}

func (e *ToolError) Error() string {
	var msg string
	switch {
	case e.Timeout:
		msg = i18n.T("security.err.timeout", toolTimeout)
	case errors.Is(e.Err, errNotFound):
		msg = i18n.T("security.err.notfound")
	default:
		msg = e.Err.Error()
	}
	if e.Stderr != "" {
		msg += ": " + e.Stderr
	}
	return msg
}

func (e *ToolError) Unwrap() error { return e.Err }

// runTool runs name with args, without a shell, in the repository root, with
// o.Env and a time limit. It returns stdout. The error is a *ToolError; a
// non-zero exit still returns what the tool printed, as some tools exit 1
// when they find something.
func runTool(ctx context.Context, o Options, name string, args ...string) ([]byte, error) {
	look := o.LookPath
	if look == nil {
		look = exec.LookPath
	}
	path, err := look(name)
	if err != nil {
		return nil, &ToolError{Tool: name, Err: errNotFound}
	}
	ctx, cancel := context.WithTimeout(ctx, toolTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Dir = o.root
	cmd.Env = o.Env
	cmd.WaitDelay = 5 * time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	if err == nil {
		return stdout.Bytes(), nil
	}
	return stdout.Bytes(), &ToolError{
		Tool: name, Err: err, Stderr: tail(stderr.Bytes()),
		Timeout: errors.Is(ctx.Err(), context.DeadlineExceeded),
	}
}

// tail returns the last stderrTail bytes of b, trimmed, on one line.
func tail(b []byte) string {
	if len(b) > stderrTail {
		b = b[len(b)-stderrTail:]
	}
	return strings.Join(strings.Fields(strings.ToValidUTF8(string(b), "")), " ")
}

// toolJSON runs a tool and decodes its stdout as JSON into v. Valid JSON is
// accepted whatever the exit code, unless the tool timed out. Otherwise it
// returns false and a not-run line naming the category, the tool and why.
func toolJSON(ctx context.Context, o Options, category, name string, v any, args ...string) (string, bool) {
	out, err := runTool(ctx, o, name, args...)
	var te *ToolError
	if errors.As(err, &te) && errors.Is(te.Err, errNotFound) {
		if line, ok := fetchFailed(o, category, name); ok {
			return line, false
		}
	}
	if errors.As(err, &te) && (te.Timeout || errors.Is(te.Err, errNotFound)) {
		return notRun(category, name, err), false
	}
	if jerr := json.Unmarshal(bytes.TrimSpace(out), v); jerr != nil {
		if err == nil {
			err = errors.New(i18n.T("security.err.output", jerr))
		}
		return notRun(category, name, err), false
	}
	return "", true
}

// notRun is the not-run line of a tool.
func notRun(category, tool string, err error) string {
	return i18n.T("security.notrun.tool", CategoryLabel(category), tool, err)
}

// fetchFailed is the not-run line of a tool whose download failed, and
// whether it failed.
func fetchFailed(o Options, category, tool string) (string, bool) {
	err := o.FetchErrors[tool]
	if err == nil {
		return "", false
	}
	return i18n.T("security.notrun.fetch", CategoryLabel(category), tool, err), true
}

// hasTool reports whether name is found with o.LookPath.
func hasTool(o Options, name string) bool {
	look := o.LookPath
	if look == nil {
		look = exec.LookPath
	}
	_, err := look(name)
	return err == nil
}

// relFile makes a path reported by a tool relative to the repository root,
// with slashes. A relative path is kept as it is, without a leading "./".
func relFile(root, p string) string {
	if p == "" {
		return ""
	}
	if filepath.IsAbs(p) || strings.HasPrefix(p, "/") {
		for _, r := range rootForms(root) {
			if rel, err := filepath.Rel(r, filepath.FromSlash(p)); err == nil && !strings.HasPrefix(rel, "..") {
				return filepath.ToSlash(rel)
			}
		}
		return filepath.ToSlash(p)
	}
	return strings.TrimPrefix(filepath.ToSlash(filepath.Clean(p)), "./")
}

// rootForms is root and, when it differs, root with its symlinks resolved
// (on macOS a temp dir under /var is reported as /private/var).
func rootForms(root string) []string {
	forms := []string{root}
	if r, err := filepath.EvalSymlinks(root); err == nil && r != root {
		forms = append(forms, r)
	}
	return forms
}
