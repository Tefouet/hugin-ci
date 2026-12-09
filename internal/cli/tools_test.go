package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/toolget"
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
	userConfig(t, "")
	return bin
}

// userConfig points installTools at a user config dir of the test holding
// body as hugin-ci/config.yml (nothing when body is empty).
func userConfig(t *testing.T, body string) {
	t.Helper()
	dir := t.TempDir()
	if body != "" {
		if err := os.MkdirAll(filepath.Join(dir, "hugin-ci"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "hugin-ci", "config.yml"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	saved := toolConfigDir
	t.Cleanup(func() { toolConfigDir = saved })
	toolConfigDir = func() string { return dir }
}

func TestInstallToolsWithPipx(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell scripts stand in for the installers")
	}
	bin := fakeBin(t, map[string]string{
		// pipx install X creates X next to itself, as pipx does in ~/.local/bin.
		"pipx": `n="${2%%==*}"; printf '#!/bin/sh\n' > "BIN/$n"; /bin/chmod +x "BIN/$n"; echo "installed $n"` + "\n",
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
// argument (go install's module path ends with cmd/<tool>@vX; pipx's ends with <tool>==X) next to
// itself, and logs its command line.
const installer = `tool="$(eval echo \${$#})"; tool="${tool##*/}"; tool="${tool%@*}"; tool="${tool%%==*}"; echo "$0 $*" >> BIN/log; printf '#!/bin/sh\n' > "BIN/$tool"; /bin/chmod +x "BIN/$tool"` + "\n"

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
		"go install github.com/securego/gosec/v2/cmd/gosec@v",
		"go install github.com/google/osv-scanner/v2/cmd/osv-scanner@v",
		"pipx install bandit==", "pipx install semgrep==",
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
		"pipx install bandit==",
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

// fakeDownloads makes the named tools downloadable, never located, and
// fetched by fetch.
func fakeDownloads(t *testing.T, fetch func(context.Context, string, io.Writer) (string, error), tools ...string) {
	t.Helper()
	savedD, savedL, savedF := toolDownloadable, toolLocate, toolFetch
	t.Cleanup(func() { toolDownloadable, toolLocate, toolFetch = savedD, savedL, savedF })
	toolDownloadable = func(tool string) bool { return slices.Contains(tools, tool) }
	toolLocate = func(string) (string, toolget.State) { return "", toolget.Missing }
	toolFetch = fetch
}

func TestInstallToolsFetchesPinned(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell scripts stand in for the installers")
	}
	bin := fakeBin(t, map[string]string{"pipx": installer, "go": installer, "brew": installer})
	var fetched []string
	fakeDownloads(t, func(_ context.Context, tool string, _ io.Writer) (string, error) {
		fetched = append(fetched, tool)
		return "/data/tools/" + tool + "/1.0/" + tool, nil
	}, "gosec", "trivy")
	var out bytes.Buffer
	if err := installTools(context.Background(), &out); err != nil {
		t.Fatalf("install failed: %v\n%s", err, out.String())
	}
	if !slices.Equal(fetched, []string{"gosec", "trivy"}) {
		t.Fatalf("fetched %v", fetched)
	}
	text := out.String()
	for _, want := range []string{"gosec downloaded and verified: /data/tools/gosec/1.0/gosec", "trivy downloaded and verified"} {
		if !strings.Contains(text, want) {
			t.Errorf("output should say %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "go install github.com/securego") || strings.Contains(text, "brew install trivy") {
		t.Errorf("a pinned tool must not use its installer:\n%s", text)
	}
	if !strings.Contains(text, "brew install hadolint") {
		t.Errorf("an unpinned tool keeps its installer:\n%s", text)
	}
	if _, err := os.Stat(filepath.Join(bin, "gosec")); err == nil {
		t.Error("gosec must not be installed by go install")
	}
}

// tools.download: false in the user config forbids every download: a pinned
// tool goes through its installer.
func TestInstallToolsHonorsDownloadOff(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell scripts stand in for the installers")
	}
	fakeBin(t, map[string]string{"pipx": installer, "go": installer, "brew": installer})
	userConfig(t, "tools:\n  download: false\n")
	fakeDownloads(t, func(context.Context, string, io.Writer) (string, error) {
		t.Fatal("downloads are off: nothing must be fetched")
		return "", nil
	}, "gosec", "trivy")
	var out bytes.Buffer
	if err := installTools(context.Background(), &out); err != nil {
		t.Fatalf("install failed: %v\n%s", err, out.String())
	}
	for _, want := range []string{"go install github.com/securego/gosec/v2/cmd/gosec@v", "brew install trivy"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output should show %q:\n%s", want, out.String())
		}
	}
}

func TestInstallToolsSkipsVerifiedDownload(t *testing.T) {
	fakeBin(t, nil)
	fakeDownloads(t, func(context.Context, string, io.Writer) (string, error) {
		t.Fatal("a verified download must not be fetched again")
		return "", nil
	}, "trivy")
	toolLocate = func(tool string) (string, toolget.State) { return "/data/" + tool, toolget.OK }
	var out bytes.Buffer
	_ = installTools(context.Background(), &out)
	if strings.Contains(out.String(), "trivy") {
		t.Errorf("trivy is already there:\n%s", out.String())
	}
}

func TestInstallToolsFallsBackWhenNotPinnedHere(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell scripts stand in for the installers")
	}
	fakeBin(t, map[string]string{"pipx": installer, "go": installer, "brew": installer})
	fakeDownloads(t, func(context.Context, string, io.Writer) (string, error) {
		t.Fatal("nothing is pinned here: nothing must be fetched")
		return "", nil
	}) // no downloadable tool, as on a platform without assets
	var out bytes.Buffer
	if err := installTools(context.Background(), &out); err != nil {
		t.Fatalf("install failed: %v\n%s", err, out.String())
	}
	for _, want := range []string{"go install github.com/securego/gosec/v2/cmd/gosec@v", "brew install trivy"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output should show %q:\n%s", want, out.String())
		}
	}
}

func TestInstallToolsFetchErrorReported(t *testing.T) {
	fakeBin(t, nil)
	fakeDownloads(t, func(_ context.Context, tool string, _ io.Writer) (string, error) {
		return "", errors.New("checksum mismatch")
	}, "trivy")
	var out bytes.Buffer
	err := installTools(context.Background(), &out)
	var code exitCode
	if !errors.As(err, &code) || code != 1 {
		t.Fatalf("want exit code 1, got %v", err)
	}
	if !strings.Contains(out.String(), "trivy was not installed: checksum mismatch") {
		t.Errorf("the message should name the tool and the error:\n%s", out.String())
	}
}

func TestToolDirForDownloadedTool(t *testing.T) {
	saved, savedD := toolBinaryPath, toolDownloadable
	t.Cleanup(func() { toolBinaryPath, toolDownloadable = saved, savedD })
	toolDownloadable = func(string) bool { return true }
	toolBinaryPath = func(tool string) (string, bool) { return filepath.Join("/data", "tools", tool, "1.0", tool), true }
	if got := toolDir("trivy"); got != filepath.Join("/data", "tools", "trivy", "1.0") {
		t.Errorf("trivy: %q", got)
	}
}
