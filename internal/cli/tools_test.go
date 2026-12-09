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
