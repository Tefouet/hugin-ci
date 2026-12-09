// Package toolget describes the external tools hugin-ci can download, each
// pinned to an exact version and SHA-256, and locates verified copies on disk.
package toolget

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"sync"

	"github.com/Tefouet/hugin-ci/internal/paths"
)

// Asset is one downloadable file for one platform.
type Asset struct {
	URL          string `json:"url"`
	SHA256       string `json:"sha256"`        // of the downloaded file
	Size         int64  `json:"size"`          // bytes, for the "will download" line
	Format       string `json:"format"`        // "tar.gz" | "zip" | "raw"
	Binary       string `json:"binary"`        // entry path in the archive; file name for raw; ".exe" included on windows
	BinarySHA256 string `json:"binary_sha256"` // of the extracted executable
}

// Pin fixes a tool to one version, with one asset per "goos/goarch".
type Pin struct {
	Tool    string           `json:"tool"`
	Version string           `json:"version"`
	License string           `json:"license"` // SPDX
	Assets  map[string]Asset `json:"assets"`
}

// State is the result of looking for a downloaded tool.
type State int

const (
	// Missing means no file for the pinned version exists on disk.
	Missing State = iota
	// OK means the file exists and its SHA-256 matches the pin.
	OK
	// Mismatch means the file did not match the pin and was removed.
	Mismatch
)

//go:embed pins.json
var embeddedPins []byte

// Test hooks.
var (
	platform     = runtime.GOOS + "/" + runtime.GOARCH
	pinsOverride []Pin
	dirOverride  string
)

var (
	parseOnce  sync.Once
	parsedPins []Pin
)

// Pins returns the pinned tools, sorted by Tool.
func Pins() []Pin {
	if pinsOverride != nil {
		return sorted(pinsOverride)
	}
	parseOnce.Do(func() {
		var ps []Pin
		if err := json.Unmarshal(embeddedPins, &ps); err != nil {
			panic(fmt.Sprintf("toolget: invalid embedded pins.json: %v", err))
		}
		parsedPins = sorted(ps)
	})
	return parsedPins
}

func sorted(ps []Pin) []Pin {
	out := append([]Pin(nil), ps...)
	sort.Slice(out, func(i, j int) bool { return out[i].Tool < out[j].Tool })
	return out
}

// PinFor returns the pin and the asset for the current platform.
func PinFor(tool string) (Pin, Asset, bool) {
	for _, p := range Pins() {
		if p.Tool != tool {
			continue
		}
		a, ok := p.Assets[platform]
		return p, a, ok
	}
	return Pin{}, Asset{}, false
}

// Downloadable reports whether tool has a pinned asset for this platform.
func Downloadable(tool string) bool {
	_, _, ok := PinFor(tool)
	return ok
}

// Dir is the directory holding downloaded tools.
func Dir() (string, error) {
	if dirOverride != "" {
		return dirOverride, nil
	}
	d, err := paths.DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "tools"), nil
}

// BinaryPath is where the pinned binary of tool lives; false when tool is not
// pinned for this platform.
func BinaryPath(tool string) (string, bool) {
	p, a, ok := PinFor(tool)
	if !ok {
		return "", false
	}
	dir, err := Dir()
	if err != nil {
		return "", false
	}
	return filepath.Join(dir, tool, p.Version, filepath.Base(a.Binary)), true
}

// Locate finds the downloaded binary of tool and verifies it against the
// pinned SHA-256 on every call. A file that does not match is deleted along
// with its tool directory.
func Locate(tool string) (string, State) {
	_, a, ok := PinFor(tool)
	if !ok {
		return "", Missing
	}
	path, ok := BinaryPath(tool)
	if !ok {
		return "", Missing
	}
	sum, err := hashFile(path)
	if err != nil {
		return "", Missing
	}
	if sum != a.BinarySHA256 {
		if dir, derr := Dir(); derr == nil {
			_ = os.RemoveAll(filepath.Join(dir, tool))
		}
		return "", Mismatch
	}
	return path, OK
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// LookPath wraps base: it prefers base, then falls back to a verified
// download. It never downloads anything itself.
func LookPath(base func(string) (string, error)) func(string) (string, error) {
	return func(tool string) (string, error) {
		path, err := base(tool)
		if err == nil {
			return path, nil
		}
		if !Downloadable(tool) {
			return "", err
		}
		if p, st := Locate(tool); st == OK {
			return p, nil
		}
		return "", fmt.Errorf("%s: %w", tool, exec.ErrNotFound)
	}
}
