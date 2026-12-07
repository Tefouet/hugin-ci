package checks

import (
	"reflect"
	"strings"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/gitx"
)

func TestNodeManagerSelection(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"packageManager wins over lockfile", map[string]string{"package.json": `{"packageManager":"yarn@4.1.0"}`, "pnpm-lock.yaml": ""}, "yarn"},
		{"pnpm lock", map[string]string{"package.json": "{}", "pnpm-lock.yaml": "", "yarn.lock": ""}, "pnpm"},
		{"yarn lock", map[string]string{"package.json": "{}", "yarn.lock": "", "package-lock.json": ""}, "yarn"},
		{"bun.lock", map[string]string{"package.json": "{}", "bun.lock": ""}, "bun"},
		{"bun.lockb", map[string]string{"package.json": "{}", "bun.lockb": ""}, "bun"},
		{"package-lock", map[string]string{"package.json": "{}", "package-lock.json": ""}, "npm"},
		{"shrinkwrap", map[string]string{"package.json": "{}", "npm-shrinkwrap.json": ""}, "npm"},
		{"default", map[string]string{"package.json": "{}"}, "npm"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, tt.files)
			pkg, err := readPackageJSON(root)
			if err != nil {
				t.Fatal(err)
			}
			if got := nodeManager(root, pkg); got != tt.want {
				t.Fatalf("manager = %q, want %q", got, tt.want)
			}
		})
	}
}

func parse(t *testing.T, js string) packageJSON {
	t.Helper()
	root := t.TempDir()
	write(t, root, map[string]string{"package.json": js})
	pkg, err := readPackageJSON(root)
	if err != nil {
		t.Fatal(err)
	}
	return pkg
}

func TestNodeScripts(t *testing.T) {
	pkg := parse(t, `{"scripts":{"build":"b","test":"t","ci:local":"c","lint":"l"}}`)
	if got := nodeScripts(pkg); !reflect.DeepEqual(got, []string{"ci:local"}) {
		t.Fatalf("scripts = %v, want [ci:local]", got)
	}
	pkg = parse(t, `{"scripts":{"build":"b","test":"t","other":"o","lint":"l","typecheck":"tc"}}`)
	want := []string{"lint", "typecheck", "test", "build"}
	if got := nodeScripts(pkg); !reflect.DeepEqual(got, want) {
		t.Fatalf("scripts = %v, want %v", got, want)
	}
}

func nodeCheck(t *testing.T, files map[string]string) (Outcome, string) {
	t.Helper()
	root := t.TempDir()
	write(t, root, files)
	checks := PrePush(gitx.Repo{Root: root}, newConfig())
	if len(checks) != 1 || checks[0].ID != "node" {
		t.Fatalf("checks = %v", ids(checks))
	}
	var buf syncBuf
	o := checks[0].Run(t.Context(), &buf)
	return o, buf.String()
}

func TestUnsupportedManager(t *testing.T) {
	o, _ := nodeCheck(t, map[string]string{"package.json": `{"packageManager":"foo@1"}`})
	if o.Status != Failed || !strings.Contains(o.Reason, "unsupported package manager: foo") {
		t.Fatalf("outcome = %+v", o)
	}
}

func TestInvalidPackageJSON(t *testing.T) {
	o, _ := nodeCheck(t, map[string]string{"package.json": `{nope`})
	if o.Status != Failed {
		t.Fatalf("outcome = %+v, want Failed", o)
	}
}

func TestNoScripts(t *testing.T) {
	o, _ := nodeCheck(t, map[string]string{"package.json": `{"scripts":{"start":"x"}}`})
	if o.Status != Passed || o.Reason != "no scripts" {
		t.Fatalf("outcome = %+v", o)
	}
}
