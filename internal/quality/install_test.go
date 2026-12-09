package quality

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/toolget"
)

func lookOnly(names ...string) func(string) (string, error) {
	return func(name string) (string, error) {
		for _, n := range names {
			if n == name {
				return "/bin/" + name, nil
			}
		}
		return "", exec.ErrNotFound
	}
}

func TestInstallCommandPinsGo(t *testing.T) {
	pinned := regexp.MustCompile(`@v\d+(\.\d+)*$`)
	for _, tool := range []string{"deadcode", "gosec", "osv-scanner"} {
		cmd, ok := InstallCommand(tool, "", lookOnly("go"))
		last := cmd.Args[len(cmd.Args)-1]
		if !ok || !pinned.MatchString(last) || strings.Contains(last, "latest") {
			t.Errorf("%s: want a pinned version, got %q", tool, last)
		}
	}
}

func TestInstallCommandUsesPinnedGoVersion(t *testing.T) {
	saved := pinFor
	t.Cleanup(func() { pinFor = saved })
	pinFor = func(tool string) (toolget.Pin, toolget.Asset, bool) {
		return toolget.Pin{Tool: tool, Version: "9.8.7"}, toolget.Asset{}, tool == "gosec"
	}
	cmd, _ := InstallCommand("gosec", "", lookOnly("go"))
	if got := cmd.Args[len(cmd.Args)-1]; !strings.HasSuffix(got, "gosec@v9.8.7") {
		t.Errorf("gosec should follow the pin: %q", got)
	}
}

func TestInstallCommandPinsPip(t *testing.T) {
	for _, tool := range []string{"lizard", "vulture", "bandit", "semgrep"} {
		for _, found := range [][]string{{"pipx"}, {"uv"}} {
			cmd, ok := InstallCommand(tool, "", lookOnly(found...))
			if !ok || !strings.Contains(cmd.String(), tool+"==") || strings.HasSuffix(cmd.String(), "==") {
				t.Errorf("%s with %v: %q", tool, found, cmd)
			}
		}
	}
}

func TestInstallHintDownloadable(t *testing.T) {
	saved := downloadable
	t.Cleanup(func() { downloadable = saved })
	downloadable = func(tool string) bool { return tool == "trivy" }
	if got := InstallHint("trivy", "", lookOnly("brew")); got != "hugin-ci install --tools" {
		t.Errorf("downloadable: %q", got)
	}
	if got := InstallHint("hadolint", "", lookOnly("brew")); got != "brew install hadolint" {
		t.Errorf("installer: %q", got)
	}
	if got := InstallHint("hadolint", "", lookOnly()); got != ToolSite("hadolint") {
		t.Errorf("site: %q", got)
	}
}

func TestInstallCommand(t *testing.T) {
	root := t.TempDir()
	cases := []struct {
		tool  string
		found []string
		want  string
	}{
		{"lizard", []string{"pipx", "uv"}, "pipx install lizard==" + pipVersions["lizard"]},
		{"lizard", []string{"uv"}, "uv tool install lizard==" + pipVersions["lizard"]},
		{"vulture", nil, "pipx install vulture==" + pipVersions["vulture"]},
		{"deadcode", nil, "go install golang.org/x/tools/cmd/deadcode@v" + deadcodeVersion},
		{"gosec", nil, "go install github.com/securego/gosec/v2/cmd/gosec@v" + goFallbackVersions["gosec"]},
		{"osv-scanner", nil, "go install github.com/google/osv-scanner/v2/cmd/osv-scanner@v" + goFallbackVersions["osv-scanner"]},
		{"bandit", []string{"pipx"}, "pipx install bandit==" + pipVersions["bandit"]},
		{"bandit", []string{"uv"}, "uv tool install bandit==" + pipVersions["bandit"]},
		{"semgrep", nil, "pipx install semgrep==" + pipVersions["semgrep"]},
		{"semgrep", []string{"uv"}, "uv tool install semgrep==" + pipVersions["semgrep"]},
		{"trivy", []string{"brew"}, "brew install trivy"},
		{"hadolint", []string{"brew"}, "brew install hadolint"},
		{"zizmor", []string{"brew"}, "brew install zizmor"},
	}
	for _, c := range cases {
		got, ok := InstallCommand(c.tool, root, lookOnly(c.found...))
		if !ok || got.String() != c.want || got.Dir != "" {
			t.Errorf("%s with %v: got %q (dir %q), want %q", c.tool, c.found, got, got.Dir, c.want)
		}
	}
	if _, ok := InstallCommand("rm", root, lookOnly()); ok {
		t.Fatal("an unknown tool must have no command")
	}

	for _, tool := range []string{"trivy", "hadolint", "zizmor"} {
		if cmd, ok := InstallCommand(tool, root, lookOnly("pipx", "uv", "go")); ok || len(cmd.Args) != 0 {
			t.Errorf("%s without brew must have no command, got %q", tool, cmd)
		}
		if !strings.HasPrefix(ToolSite(tool), "https://") {
			t.Errorf("%s needs a site, got %q", tool, ToolSite(tool))
		}
	}
	for _, tool := range SecurityTools {
		if ToolSite(tool) == "" {
			t.Errorf("%s has no site", tool)
		}
		if _, ok := InstallCommand(tool, root, lookOnly("brew")); !ok {
			t.Errorf("%s has no install command", tool)
		}
	}
	if ToolSite("lizard") != "" {
		t.Error("only the security tools have a site")
	}

	knip, _ := InstallCommand("knip", root, lookOnly())
	if knip.Dir != root || strings.Join(knip.Args, " ") != "npm install --save-dev knip" {
		t.Fatalf("npm project: got %+v", knip)
	}
	for _, f := range []string{"pnpm-lock.yaml", "pnpm-workspace.yaml"} {
		if err := os.WriteFile(filepath.Join(root, f), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	knip, _ = InstallCommand("knip", root, lookOnly())
	if strings.Join(knip.Args, " ") != "pnpm add -D -w knip" {
		t.Fatalf("pnpm workspace: got %+v", knip)
	}
	if runtime.GOOS != "windows" && !strings.HasPrefix(knip.String(), "cd '"+root+"' && ") {
		t.Fatalf("knip runs in the project: %q", knip.String())
	}
}

func TestInstallRun(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script as the installer")
	}
	bin := t.TempDir()
	script := "#!/bin/sh\necho installing \"$@\" in \"$(pwd)\"\n"
	if err := os.WriteFile(filepath.Join(bin, "pipx"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	env := []string{"PATH=" + bin}
	var out bytes.Buffer
	dir := t.TempDir()
	cmd := InstallCmd{Tool: "lizard", Dir: dir, Args: []string{"pipx", "install", "lizard"}}
	if err := cmd.Run(context.Background(), env, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "installing install lizard in") {
		t.Fatalf("output: %q", out.String())
	}

	err := InstallCmd{Tool: "deadcode", Args: []string{"go", "install", "x"}}.Run(context.Background(), env, &out)
	if !errors.Is(err, ErrNoInstaller) {
		t.Fatalf("a missing installer must wrap ErrNoInstaller, got %v", err)
	}
}
