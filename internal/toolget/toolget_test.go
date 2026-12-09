package toolget

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/paths"
)

// setup isolates the package hooks for one test and restores them afterwards.
func setup(t *testing.T, plat string, pins ...Pin) {
	t.Helper()
	oldPlat, oldPins, oldDir := platform, pinsOverride, dirOverride
	platform = plat
	pinsOverride = pins
	dirOverride = filepath.Join(t.TempDir(), "tools")
	t.Cleanup(func() { platform, pinsOverride, dirOverride = oldPlat, oldPins, oldDir })
}

func fakePin(t *testing.T, tool, version string, binary []byte) Pin {
	t.Helper()
	sum := sha256.Sum256(binary)
	return Pin{
		Tool:    tool,
		Version: version,
		License: "MIT",
		Assets: map[string]Asset{platform: {
			URL:          "https://example.test/" + tool,
			SHA256:       hex.EncodeToString(make([]byte, 32)),
			Size:         int64(len(binary)),
			Format:       "raw",
			Binary:       tool,
			BinarySHA256: hex.EncodeToString(sum[:]),
		}},
	}
}

func writeBinary(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestLocateOK(t *testing.T) {
	setup(t, "linux/amd64")
	bin := []byte("trivy-binary")
	pinsOverride = []Pin{fakePin(t, "trivy", "1.0.0", bin)}
	path, ok := BinaryPath("trivy")
	if !ok {
		t.Fatal("BinaryPath: not pinned")
	}
	writeBinary(t, path, bin)
	got, st := Locate("trivy")
	if st != OK || got != path {
		t.Fatalf("Locate = %q, %v; want %q, OK", got, st, path)
	}
}

func TestLocateMismatchRemoves(t *testing.T) {
	setup(t, "linux/amd64")
	pinsOverride = []Pin{fakePin(t, "trivy", "1.0.0", []byte("good"))}
	path, _ := BinaryPath("trivy")
	writeBinary(t, path, []byte("tampered"))
	_, st := Locate("trivy")
	if st != Mismatch {
		t.Fatalf("state = %v, want Mismatch", st)
	}
	dir, _ := Dir()
	if _, err := os.Stat(filepath.Join(dir, "trivy")); !os.IsNotExist(err) {
		t.Fatalf("tool dir still exists: %v", err)
	}
}

func TestLocateIgnoresOtherVersion(t *testing.T) {
	setup(t, "linux/amd64")
	bin := []byte("trivy-binary")
	pinsOverride = []Pin{fakePin(t, "trivy", "1.0.0", bin)}
	dir, _ := Dir()
	writeBinary(t, filepath.Join(dir, "trivy", "0.9.0", "trivy"), bin)
	if _, st := Locate("trivy"); st != Missing {
		t.Fatalf("state = %v, want Missing", st)
	}
}

func TestNotPinnedOnPlatform(t *testing.T) {
	setup(t, "linux/amd64")
	pinsOverride = []Pin{fakePin(t, "trivy", "1.0.0", []byte("x"))}
	platform = "darwin/arm64"
	if Downloadable("trivy") {
		t.Fatal("Downloadable should be false on an unpinned platform")
	}
	if _, ok := BinaryPath("trivy"); ok {
		t.Fatal("BinaryPath should report not pinned")
	}
	if p, st := Locate("trivy"); st != Missing || p != "" {
		t.Fatalf("Locate = %q, %v; want empty, Missing", p, st)
	}
}

func TestPinsSortedAndPinFor(t *testing.T) {
	setup(t, "linux/amd64")
	pinsOverride = []Pin{fakePin(t, "zz", "1", []byte("a")), fakePin(t, "aa", "2", []byte("b"))}
	ps := Pins()
	if len(ps) != 2 || ps[0].Tool != "aa" || ps[1].Tool != "zz" {
		t.Fatalf("Pins not sorted by tool: %+v", ps)
	}
	p, a, ok := PinFor("aa")
	if !ok || p.Version != "2" || a.Binary != "aa" {
		t.Fatalf("PinFor = %+v, %+v, %v", p, a, ok)
	}
	if _, _, ok := PinFor("nope"); ok {
		t.Fatal("PinFor(nope) should be false")
	}
	if !Downloadable("aa") {
		t.Fatal("Downloadable(aa) should be true")
	}
}

func baseFinding(path string) func(string) (string, error) {
	return func(string) (string, error) { return path, nil }
}

func baseFailing(string) (string, error) { return "", exec.ErrNotFound }

func TestLookPathPrefersBase(t *testing.T) {
	setup(t, "linux/amd64")
	bin := []byte("trivy-binary")
	pinsOverride = []Pin{fakePin(t, "trivy", "1.0.0", bin)}
	path, _ := BinaryPath("trivy")
	writeBinary(t, path, bin)
	got, err := LookPath(baseFinding("/usr/bin/trivy"))("trivy")
	if err != nil || got != "/usr/bin/trivy" {
		t.Fatalf("LookPath = %q, %v", got, err)
	}
}

func TestLookPathFallsBackToDownload(t *testing.T) {
	setup(t, "linux/amd64")
	bin := []byte("trivy-binary")
	pinsOverride = []Pin{fakePin(t, "trivy", "1.0.0", bin)}
	path, _ := BinaryPath("trivy")
	writeBinary(t, path, bin)
	got, err := LookPath(baseFailing)("trivy")
	if err != nil || got != path {
		t.Fatalf("LookPath = %q, %v; want %q", got, err, path)
	}

	writeBinary(t, path, []byte("tampered"))
	_, err = LookPath(baseFailing)("trivy")
	if !errors.Is(err, exec.ErrNotFound) {
		t.Fatalf("err = %v, want exec.ErrNotFound", err)
	}
}

func TestLookPathMissingCreatesNothing(t *testing.T) {
	setup(t, "linux/amd64")
	pinsOverride = []Pin{fakePin(t, "trivy", "1.0.0", []byte("x"))}
	_, err := LookPath(baseFailing)("trivy")
	if !errors.Is(err, exec.ErrNotFound) {
		t.Fatalf("err = %v, want exec.ErrNotFound", err)
	}
	dir, _ := Dir()
	entries, rerr := os.ReadDir(dir)
	if rerr != nil && !os.IsNotExist(rerr) {
		t.Fatal(rerr)
	}
	if len(entries) != 0 {
		t.Fatalf("LookPath created %d entries under Dir()", len(entries))
	}
}

func TestLookPathUnpinnedKeepsBaseError(t *testing.T) {
	setup(t, "linux/amd64", fakePin(t, "trivy", "1.0.0", []byte("x")))
	boom := errors.New("boom")
	_, err := LookPath(func(string) (string, error) { return "", boom })("other")
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want base error", err)
	}
}

func TestDirUsesDataDir(t *testing.T) {
	setup(t, "linux/amd64")
	dirOverride = ""
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "xdg"))
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "local"))
	data, err := paths.DataDir()
	if err != nil {
		t.Fatal(err)
	}
	d, err := Dir()
	if err != nil || d != filepath.Join(data, "tools") {
		t.Fatalf("Dir = %q, %v; want %q", d, err, filepath.Join(data, "tools"))
	}
}

func TestEmbeddedPinsValid(t *testing.T) {
	hexRe := regexp.MustCompile(`^[0-9a-f]{64}$`)
	for _, p := range Pins() {
		if p.Tool == "" || p.Version == "" || p.License == "" || len(p.Assets) == 0 {
			t.Errorf("pin %+v has empty fields", p)
		}
		for key, a := range p.Assets {
			if key == "" || a.Size <= 0 || a.Binary == "" {
				t.Errorf("%s %s: empty field in %+v", p.Tool, key, a)
			}
			if !hexRe.MatchString(a.SHA256) || !hexRe.MatchString(a.BinarySHA256) {
				t.Errorf("%s %s: bad sha256", p.Tool, key)
			}
			if len(a.URL) < 8 || a.URL[:8] != "https://" {
				t.Errorf("%s %s: url not https: %s", p.Tool, key, a.URL)
			}
			switch a.Format {
			case "tar.gz", "zip", "raw":
			default:
				t.Errorf("%s %s: bad format %q", p.Tool, key, a.Format)
			}
		}
	}
}
