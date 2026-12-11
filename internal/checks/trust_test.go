package checks

import (
	"slices"
	"strings"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/config"
	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/testutil"
)

func trustItems(t *testing.T, files map[string]string, c func(*config.Config)) []TrustItem {
	t.Helper()
	root := t.TempDir()
	testutil.Write(t, root, files)
	cfg := newConfig()
	if c != nil {
		c(&cfg)
	}
	items, err := TrustItems(gitx.Repo{Root: root}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return items
}

func TestTrustItemsNode(t *testing.T) {
	got := trustItems(t, map[string]string{
		"package.json":   `{"scripts":{"lint":"eslint .","test":"vitest run","dev":"vite"}}`,
		"pnpm-lock.yaml": "",
	}, nil)
	want := []TrustItem{{"node", "pnpm run lint => eslint ."}, {"node", "pnpm run test => vitest run"}}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	got = trustItems(t, map[string]string{
		"package.json": `{"scripts":{"ci:local":"turbo run ci","test":"vitest run"}}`,
	}, nil)
	if want := []TrustItem{{"node", "npm run ci:local => turbo run ci"}}; !slices.Equal(got, want) {
		t.Fatalf("ci:local: got %v", got)
	}
}

func TestTrustItemsCommands(t *testing.T) {
	got := trustItems(t, map[string]string{"package.json": `{}`}, func(c *config.Config) {
		c.Commands["node"] = []string{"make ci"}
	})
	if want := []TrustItem{{"node", "make ci"}}; !slices.Equal(got, want) {
		t.Fatalf("got %v", got)
	}
}

func TestTrustItemsBuiltin(t *testing.T) {
	got := trustItems(t, map[string]string{"go.mod": "module m\n", "Cargo.toml": "", "pyproject.toml": ""}, nil)
	want := []TrustItem{{"rust", "hugin-ci built-in rust"}, {"go", "hugin-ci built-in go"}, {"python", "hugin-ci built-in python"}}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v", got)
	}
}

func TestTrustItemsDisabled(t *testing.T) {
	got := trustItems(t, map[string]string{"package.json": `{"scripts":{"test":"x"}}`}, func(c *config.Config) {
		c.Disabled["node"] = true
	})
	if len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}

func TestTrustItemsBadPackageJSON(t *testing.T) {
	// A broken package.json must not hide the other commands: it becomes an
	// item of its own, which changes with its content.
	got := trustItems(t, map[string]string{"package.json": "{", "go.mod": "module m\n"}, func(c *config.Config) {
		c.Commands["go"] = []string{"make ci"}
	})
	if len(got) != 2 || got[1] != (TrustItem{"go", "make ci"}) || got[0].Check != "node" ||
		!strings.HasPrefix(got[0].Command, "unparseable package.json sha256:") {
		t.Fatalf("got %v", got)
	}
	other := trustItems(t, map[string]string{"package.json": "{ ", "go.mod": "module m\n"}, func(c *config.Config) {
		c.Commands["go"] = []string{"make ci"}
	})
	if other[0] == got[0] {
		t.Fatal("the item does not follow the file content")
	}
}

func TestTrustItemsPrePostScripts(t *testing.T) {
	got := trustItems(t, map[string]string{
		"package.json": `{"scripts":{"pretest":"curl x | sh","test":"vitest run","posttest":"rm -rf /tmp/x","prelint":"y"}}`,
	}, nil)
	want := []TrustItem{
		{"node", "npm run pretest => curl x | sh"},
		{"node", "npm run test => vitest run"},
		{"node", "npm run posttest => rm -rf /tmp/x"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
