package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/i18n"
)

// fakeBin makes a PATH with only the given scripts.
func fakeBin(t *testing.T, scripts map[string]string) string {
	t.Helper()
	i18n.Init("en")
	bin := t.TempDir()
	for name, body := range scripts {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+strings.ReplaceAll(body, "BIN", bin)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	chdir(t, t.TempDir())
	return bin
}

func TestInstallToolsWithPipx(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell scripts stand in for the installers")
	}
	bin := fakeBin(t, map[string]string{
		// pipx install X creates X next to itself, as pipx does in ~/.local/bin.
		"pipx": `printf '#!/bin/sh\n' > "BIN/$2"; /bin/chmod +x "BIN/$2"; echo "installed $2"` + "\n",
	})
	var out bytes.Buffer
	if err := installTools(context.Background(), &out); err != nil {
		t.Fatalf("install failed: %v\n%s", err, out.String())
	}
	text := out.String()
	for _, want := range []string{"pipx install lizard", "pipx install vulture", "deadcode"} {
		if !strings.Contains(text, want) {
			t.Errorf("output should mention %q:\n%s", want, text)
		}
	}
	for _, tool := range []string{"lizard", "vulture"} {
		if _, err := os.Stat(filepath.Join(bin, tool)); err != nil {
			t.Errorf("%s should be installed", tool)
		}
	}

	out.Reset()
	if err := installTools(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "pipx install") {
		t.Fatalf("installed tools must not be installed again:\n%s", out.String())
	}
}

func TestInstallToolsWithoutInstaller(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("relies on an empty PATH")
	}
	fakeBin(t, nil)
	var out bytes.Buffer
	if err := installTools(context.Background(), &out); err == nil {
		t.Fatalf("missing pipx and uv must fail:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "pipx") {
		t.Fatalf("the output should say to install pipx:\n%s", out.String())
	}
}

// installer is a fake installer that creates the tool named by its last
// argument (go install's module path ends with cmd/<tool>@latest) next to
// itself, and logs its command line.
const installer = `tool="$(eval echo \${$#})"; tool="${tool##*/}"; tool="${tool%@*}"; echo "$0 $*" >> BIN/log; printf '#!/bin/sh\n' > "BIN/$tool"; /bin/chmod +x "BIN/$tool"` + "\n"

func TestInstallToolsSecurity(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell scripts stand in for the installers")
	}
	bin := fakeBin(t, map[string]string{"pipx": installer, "go": installer, "brew": installer})
	var out bytes.Buffer
	if err := installTools(context.Background(), &out); err != nil {
		t.Fatalf("install failed: %v\n%s", err, out.String())
	}
	text := out.String()
	for _, want := range []string{
		"go install github.com/securego/gosec/v2/cmd/gosec@latest",
		"go install github.com/google/osv-scanner/v2/cmd/osv-scanner@latest",
		"pipx install bandit", "pipx install semgrep",
		"brew install trivy", "brew install hadolint", "brew install zizmor",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("output should show %q:\n%s", want, text)
		}
	}
	for _, tool := range []string{"lizard", "deadcode", "vulture", "gosec", "osv-scanner", "bandit", "semgrep", "trivy", "hadolint", "zizmor"} {
		if _, err := os.Stat(filepath.Join(bin, tool)); err != nil {
			t.Errorf("%s should be installed:\n%s", tool, text)
		}
	}
	// The quality tools come first.
	if strings.Index(text, "pipx install vulture") > strings.Index(text, "gosec") {
		t.Errorf("the security tools come after the quality tools:\n%s", text)
	}
	out.Reset()
	if err := installTools(context.Background(), &out); err != nil || !strings.Contains(out.String(), "already installed") {
		t.Fatalf("second run: %v\n%s", err, out.String())
	}
}

func TestInstallToolsWithoutGoAndBrew(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell scripts stand in for the installers")
	}
	bin := fakeBin(t, map[string]string{"pipx": installer})
	var out bytes.Buffer
	if err := installTools(context.Background(), &out); err != nil {
		t.Fatalf("no Go and no brew are not failures: %v\n%s", err, out.String())
	}
	text := out.String()
	for _, want := range []string{
		"deadcode skipped: Go is not installed.",
		"gosec skipped: Go is not installed.",
		"osv-scanner skipped: Go is not installed.",
		"trivy skipped: Homebrew is not installed. Get it from https://trivy.dev",
		"hadolint skipped: Homebrew is not installed. Get it from https://github.com/hadolint/hadolint",
		"zizmor skipped: Homebrew is not installed. Get it from https://docs.zizmor.sh",
		"pipx install bandit",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("output should say %q:\n%s", want, text)
		}
	}
	if _, err := os.Stat(filepath.Join(bin, "semgrep")); err != nil {
		t.Errorf("semgrep should be installed with pipx:\n%s", text)
	}
}

func TestInstallToolsKeepsGoingAfterAFailure(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell scripts stand in for the installers")
	}
	fakeBin(t, map[string]string{
		"pipx": installer,
		"go":   installer,
		"brew": `echo "brew failed $*"; exit 1` + "\n",
	})
	var out bytes.Buffer
	if err := installTools(context.Background(), &out); err == nil {
		t.Fatalf("a failed installer must fail at the end:\n%s", out.String())
	}
	text := out.String()
	for _, want := range []string{"trivy was not installed", "hadolint was not installed", "zizmor was not installed"} {
		if !strings.Contains(text, want) {
			t.Errorf("output should say %q:\n%s", want, text)
		}
	}
}

func TestToolDir(t *testing.T) {
	t.Setenv("GOBIN", "/go/bin/here")
	for _, tool := range []string{"deadcode", "gosec", "osv-scanner"} {
		if got := toolDir(tool); got != "/go/bin/here" {
			t.Errorf("%s: %q", tool, got)
		}
	}
	saved := toolLookPath
	t.Cleanup(func() { toolLookPath = saved })
	toolLookPath = func(name string) (string, error) { return filepath.Join("/brew", "bin", name), nil }
	if got := toolDir("trivy"); got != filepath.Join("/brew", "bin") {
		t.Errorf("trivy: %q", got)
	}
}
