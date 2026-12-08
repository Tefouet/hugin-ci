package checks

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Tefouet/hugin-ci/internal/i18n"
)

type packageJSON struct {
	Scripts        map[string]json.RawMessage `json:"scripts"`
	PackageManager string                     `json:"packageManager"`
}

// lockfiles in detection order.
var lockfiles = []struct{ manager, file string }{
	{"pnpm", "pnpm-lock.yaml"},
	{"yarn", "yarn.lock"},
	{"bun", "bun.lock"},
	{"bun", "bun.lockb"},
	{"npm", "package-lock.json"},
	{"npm", "npm-shrinkwrap.json"},
}

var supportedManagers = map[string]bool{"npm": true, "pnpm": true, "yarn": true, "bun": true}

// ManagerSupported reports whether the node check can run this package manager.
func ManagerSupported(name string) bool { return supportedManagers[name] }

func readPackageJSON(root string) (packageJSON, error) {
	var pkg packageJSON
	data, err := os.ReadFile(filepath.Join(root, "package.json"))
	if err != nil {
		return pkg, err
	}
	return pkg, json.Unmarshal(data, &pkg)
}

// nodeManager picks the package manager: the packageManager field prefix,
// else the first lockfile found, else npm.
func nodeManager(root string, pkg packageJSON) string {
	if pm := strings.TrimSpace(pkg.PackageManager); pm != "" {
		name, _, _ := strings.Cut(pm, "@")
		return name
	}
	for _, l := range lockfiles {
		if _, err := os.Stat(filepath.Join(root, l.file)); err == nil {
			return l.manager
		}
	}
	return "npm"
}

// nodeScripts returns the scripts to run: ci:local alone if present,
// else those of lint, typecheck, test, build that exist, in that order.
func nodeScripts(pkg packageJSON) []string {
	if _, ok := pkg.Scripts["ci:local"]; ok {
		return []string{"ci:local"}
	}
	var scripts []string
	for _, s := range []string{"lint", "typecheck", "test", "build"} {
		if _, ok := pkg.Scripts[s]; ok {
			scripts = append(scripts, s)
		}
	}
	return scripts
}

func detectNode(root string) bool { return fileExists(filepath.Join(root, "package.json")) }

// nodeTools lists the binary the node check needs (the package manager).
func nodeTools(root string) []string {
	pkg, err := readPackageJSON(root)
	if err != nil {
		return []string{"npm"}
	}
	return []string{nodeManager(root, pkg)}
}

// runNode also reports whether an earlier failure prevented the test script from running.
func runNode(ctx context.Context, root string, out io.Writer) (Outcome, bool) {
	pkg, err := readPackageJSON(root)
	if err != nil {
		var syn *json.SyntaxError
		var typ *json.UnmarshalTypeError
		if errors.As(err, &syn) || errors.As(err, &typ) {
			return failWith(out, i18n.T("checks.node.err.json", err)), false
		}
		return failWith(out, i18n.T("checks.node.err.read", err)), false
	}
	manager := nodeManager(root, pkg)
	if !supportedManagers[manager] {
		return failWith(out, i18n.T("checks.node.err.manager", manager)), false
	}
	scripts := nodeScripts(pkg)
	if len(scripts) == 0 {
		return Outcome{Passed, i18n.T("checks.node.noscripts")}, false
	}
	var steps []func(context.Context) Outcome
	testPending := slices.Contains(scripts, "test")
	for _, s := range scripts {
		steps = append(steps, func(ctx context.Context) Outcome {
			if s == "test" {
				testPending = false
			}
			return runCmd(ctx, root, out, 0, manager, "run", s)
		})
	}
	o := runSteps(ctx, steps)
	return o, testPending
}
