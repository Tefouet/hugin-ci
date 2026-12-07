package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/internal/i18n"
)

// layout writes the optional user and repo config files and returns the two
// directories to pass to Load.
func layout(t *testing.T, user, repo string) (repoRoot, userDir string, userFile, repoFile string) {
	t.Helper()
	i18n.Init("en")
	repoRoot, userDir = t.TempDir(), t.TempDir()
	if user != "" {
		userFile = filepath.Join(userDir, "hugin-ci", "config.yml")
		if err := os.MkdirAll(filepath.Dir(userFile), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(userFile, []byte(user), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if repo != "" {
		repoFile = filepath.Join(repoRoot, ".hugin-ci.yml")
		if err := os.WriteFile(repoFile, []byte(repo), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return
}

func mustLoad(t *testing.T, user, repo string) Config {
	t.Helper()
	r, u, _, _ := layout(t, user, repo)
	cfg, err := Load(r, u)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return cfg
}

func TestDefaults(t *testing.T) {
	cfg := mustLoad(t, "", "")
	if cfg.Notify != "always" || cfg.PushMode != "worktree" || cfg.Timeout != 15*time.Minute {
		t.Fatalf("defaults = %+v", cfg)
	}
	if cfg.Strict || cfg.Lang != "" || len(cfg.Disabled) != 0 || len(cfg.Commands) != 0 {
		t.Fatalf("unexpected non-zero defaults: %+v", cfg)
	}
}

func TestEmptyDirsSkipLayers(t *testing.T) {
	cfg, err := Load("", "")
	if err != nil || cfg.Notify != "always" {
		t.Fatalf("Load(\"\", \"\") = %+v, %v", cfg, err)
	}
}

func TestEmptyFileIsFine(t *testing.T) {
	r, u, _, _ := layout(t, "# nothing\n", "# nothing\n")
	if _, err := Load(r, u); err != nil {
		t.Fatalf("Load: %v", err)
	}
}

func TestRepoOverridesUser(t *testing.T) {
	cfg := mustLoad(t, "notify: never\n", "notify: failures\n")
	if cfg.Notify != "failures" {
		t.Fatalf("Notify = %q", cfg.Notify)
	}
}

func TestUserLayerApplies(t *testing.T) {
	cfg := mustLoad(t, "lang: fr\ntimeout: 2m\n", "")
	if cfg.Lang != "fr" || cfg.Timeout != 2*time.Minute {
		t.Fatalf("cfg = %+v", cfg)
	}
}

func TestZeroValueInHigherLayerOverrides(t *testing.T) {
	cfg := mustLoad(t, "strict: true\n", "strict: false\n")
	if cfg.Strict {
		t.Fatal("repo strict: false must beat user strict: true")
	}
	cfg = mustLoad(t, "lang: fr\n", "lang: \"\"\n")
	if cfg.Lang != "" {
		t.Fatalf("Lang = %q, want empty", cfg.Lang)
	}
}

func TestListsAndMapsReplace(t *testing.T) {
	cfg := mustLoad(t,
		"disable: [gitleaks, go]\ncommands:\n  node: [\"npm test\"]\n  go: [\"go vet ./...\"]\n",
		"disable: [rust]\ncommands:\n  node: [\"pnpm test\", \"pnpm lint\"]\n")
	if !reflect.DeepEqual(cfg.Disabled, map[string]bool{"rust": true}) {
		t.Fatalf("Disabled = %v", cfg.Disabled)
	}
	want := map[string][]string{"node": {"pnpm test", "pnpm lint"}}
	if !reflect.DeepEqual(cfg.Commands, want) {
		t.Fatalf("Commands = %v", cfg.Commands)
	}
}

func TestUnknownKeyIsError(t *testing.T) {
	r, u, _, repoFile := layout(t, "", "colour: red\n")
	_, err := Load(r, u)
	if err == nil {
		t.Fatal("want error")
	}
	if !strings.Contains(err.Error(), repoFile) || !strings.Contains(err.Error(), "colour") {
		t.Fatalf("error must name file and key: %v", err)
	}
}

func TestMalformedYAMLNamesFile(t *testing.T) {
	r, u, userFile, _ := layout(t, "notify: [unclosed\n", "")
	_, err := Load(r, u)
	if err == nil || !strings.Contains(err.Error(), userFile) {
		t.Fatalf("err = %v", err)
	}
}

func TestCommitsModeNotYet(t *testing.T) {
	r, u, _, repoFile := layout(t, "", "push:\n  mode: commits\n")
	_, err := Load(r, u)
	if err == nil || !strings.Contains(err.Error(), "phase 2") || !strings.Contains(err.Error(), repoFile) {
		t.Fatalf("err = %v", err)
	}
}

func TestUnknownPushMode(t *testing.T) {
	r, u, _, _ := layout(t, "", "push:\n  mode: yolo\n")
	if _, err := Load(r, u); err == nil {
		t.Fatal("want error")
	}
}

func TestInvalidNotify(t *testing.T) {
	r, u, userFile, _ := layout(t, "notify: sometimes\n", "")
	_, err := Load(r, u)
	if err == nil || !strings.Contains(err.Error(), userFile) || !strings.Contains(err.Error(), "sometimes") {
		t.Fatalf("err = %v", err)
	}
}

func TestInvalidLang(t *testing.T) {
	r, u, _, _ := layout(t, "", "lang: de\n")
	if _, err := Load(r, u); err == nil {
		t.Fatal("want error")
	}
}

func TestInvalidTimeouts(t *testing.T) {
	for _, v := range []string{"soon", "0s", "-5m", "15"} {
		r, u, _, repoFile := layout(t, "", "timeout: \""+v+"\"\n")
		_, err := Load(r, u)
		if err == nil || !strings.Contains(err.Error(), repoFile) {
			t.Errorf("timeout %q: err = %v", v, err)
		}
	}
}

func TestHash(t *testing.T) {
	a := mustLoad(t, "", "commands:\n  node: [a]\n  go: [b]\ndisable: [go, rust]\n")
	b := mustLoad(t, "", "disable: [rust, go]\ncommands:\n  go: [b]\n  node: [a]\n")
	if a.Hash() != b.Hash() || len(a.Hash()) != 64 {
		t.Fatalf("hash not deterministic: %s vs %s", a.Hash(), b.Hash())
	}
	c := mustLoad(t, "", "strict: true\n")
	if c.Hash() == mustLoad(t, "", "").Hash() {
		t.Fatal("hash must change with the config")
	}
}
