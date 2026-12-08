package scan

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"time"

	"github.com/Tefouet/hugin-ci/internal/checks"
	"github.com/Tefouet/hugin-ci/internal/i18n"
)

// outdatedTimeout bounds each dependency command; a variable so tests can
// lower it.
var outdatedTimeout = 60 * time.Second

// Outdated is a dependency with a newer version available.
type Outdated struct {
	Ecosystem, Name, Current, Latest string
}

// FindOutdated asks each detected ecosystem for its outdated dependencies,
// one bounded command per ecosystem. A missing tool, a timeout or output it
// cannot parse yields one translated notRun line for that ecosystem, never
// an error.
func FindOutdated(ctx context.Context, root string, lookPath func(string) (string, error), env []string) (deps []Outdated, notRun []string) {
	type ecosystem struct {
		name   string
		detect bool
		run    func() ([]Outdated, string)
	}
	has := func(names ...string) bool {
		for _, n := range names {
			if _, err := os.Stat(filepath.Join(root, n)); err == nil {
				return true
			}
		}
		return false
	}
	run := func(eco, tool string, accept1 bool, parse func([]byte) ([]Outdated, error), args ...string) ([]Outdated, string) {
		bin, err := lookPath(tool)
		if err != nil {
			return nil, i18n.T("scan.notrun.outdated.tool", eco, tool)
		}
		return runOutdated(ctx, root, env, eco, bin, accept1, parse, args...)
	}
	ecosystems := []ecosystem{
		{"npm", has("package.json"), func() ([]Outdated, string) {
			return run("npm", "npm", true, parseNPM, "outdated", "--json")
		}},
		{"go", has("go.mod"), func() ([]Outdated, string) {
			return run("go", "go", false, parseGo, "list", "-m", "-u", "-json", "all")
		}},
		{"python", has("pyproject.toml", "requirements.txt", "setup.py"), func() ([]Outdated, string) {
			pip, venv := checks.VenvBinary(root, "pip")
			if venv {
				return runOutdated(ctx, root, env, "python", pip, false, parsePip, "list", "--outdated", "--format", "json")
			}
			return run("python", "pip", false, parsePip, "list", "--outdated", "--format", "json")
		}},
		{"rust", has("Cargo.toml"), func() ([]Outdated, string) {
			if _, err := lookPath("cargo-outdated"); err != nil {
				return nil, i18n.T("scan.notrun.outdated.cargo")
			}
			return run("rust", "cargo", false, parseCargo, "outdated", "--format", "json", "--root-deps-only")
		}},
	}
	for _, e := range ecosystems {
		if !e.detect {
			continue
		}
		found, msg := e.run()
		if msg != "" {
			notRun = append(notRun, msg)
			continue
		}
		deps = append(deps, found...)
	}
	return deps, notRun
}

// runOutdated runs one command under outdatedTimeout and parses its stdout.
// npm exits 1 when it finds outdated packages, so exit 1 is accepted there
// as long as the output parses.
func runOutdated(ctx context.Context, root string, env []string, eco, bin string, accept1 bool, parse func([]byte) ([]Outdated, error), args ...string) ([]Outdated, string) {
	ctx, cancel := context.WithTimeout(ctx, outdatedTimeout)
	defer cancel()
	var out bytes.Buffer
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = root
	cmd.Env = env
	cmd.Stdout = &out
	cmd.WaitDelay = time.Second
	err := cmd.Run()
	if ctx.Err() != nil {
		return nil, timeoutOrErr(eco, ctx.Err())
	}
	var ee *exec.ExitError
	if err != nil && !(accept1 && errors.As(err, &ee) && ee.ExitCode() == 1) {
		return nil, i18n.T("scan.notrun.outdated.err", eco, err)
	}
	deps, perr := parse(out.Bytes())
	if perr != nil {
		return nil, i18n.T("scan.notrun.outdated.err", eco, perr)
	}
	return deps, ""
}

func sorted(deps []Outdated) []Outdated {
	sort.Slice(deps, func(i, j int) bool { return deps[i].Name < deps[j].Name })
	return deps
}

func parseNPM(b []byte) ([]Outdated, error) {
	if len(bytes.TrimSpace(b)) == 0 {
		return nil, nil
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, errors.New(i18n.T("scan.err.outdated.unreadable", err))
	}
	// npm's failure payload is {"error": {"code": ..., "summary": ...}}; a
	// package named "error" has a "latest" field instead.
	if e, ok := m["error"]; ok {
		var obj map[string]json.RawMessage
		if json.Unmarshal(e, &obj) == nil {
			if _, has := obj["latest"]; !has {
				return nil, errors.New(i18n.T("scan.err.outdated.npm", e))
			}
		}
	}
	var deps []Outdated
	for name, raw := range m {
		var v struct{ Current, Latest string }
		if json.Unmarshal(raw, &v) != nil || v.Latest == "" {
			continue
		}
		deps = append(deps, Outdated{"npm", name, v.Current, v.Latest})
	}
	return sorted(deps), nil
}

func parseGo(b []byte) ([]Outdated, error) {
	var deps []Outdated
	dec := json.NewDecoder(bytes.NewReader(b))
	for {
		var mod struct {
			Path, Version string
			Main          bool
			Update        *struct{ Version string }
		}
		if err := dec.Decode(&mod); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, errors.New(i18n.T("scan.err.outdated.unreadable", err))
		}
		if mod.Main || mod.Update == nil {
			continue
		}
		deps = append(deps, Outdated{"go", mod.Path, mod.Version, mod.Update.Version})
	}
	return deps, nil
}

func parsePip(b []byte) ([]Outdated, error) {
	var list []struct {
		Name, Version string
		Latest        string `json:"latest_version"`
	}
	if err := json.Unmarshal(b, &list); err != nil {
		return nil, errors.New(i18n.T("scan.err.outdated.unreadable", err))
	}
	var deps []Outdated
	for _, p := range list {
		deps = append(deps, Outdated{"python", p.Name, p.Version, p.Latest})
	}
	return deps, nil
}

func parseCargo(b []byte) ([]Outdated, error) {
	var doc struct {
		Dependencies []struct{ Name, Project, Latest string }
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil, errors.New(i18n.T("scan.err.outdated.unreadable", err))
	}
	var deps []Outdated
	for _, d := range doc.Dependencies {
		deps = append(deps, Outdated{"rust", d.Name, d.Project, d.Latest})
	}
	return deps, nil
}

func timeoutOrErr(eco string, err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return i18n.T("scan.notrun.outdated.timeout", eco, outdatedTimeout)
	}
	return i18n.T("scan.notrun.outdated.err", eco, err)
}
