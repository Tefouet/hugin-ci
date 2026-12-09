// Command pins regenerates internal/toolget/pins.json from tools/pins/pins.yaml.
// It downloads every listed asset, checks it against the checksum its
// publisher released, and records the SHA-256 of the extracted binary.
// Run it from the repository root: go run ./tools/pins
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/Tefouet/hugin-ci/internal/toolget"
)

const (
	sourceFile = "tools/pins/pins.yaml"
	outputFile = "internal/toolget/pins.json"
	maxSize    = 500 << 20
)

// source is one tool in pins.yaml. In URLs, {version} is replaced by
// Version; in Checksums, {asset} is also replaced by the asset's file name.
type source struct {
	Tool      string                 `yaml:"tool"`
	Version   string                 `yaml:"version"`
	License   string                 `yaml:"license"`
	Checksums string                 `yaml:"checksums"`
	Assets    map[string]sourceAsset `yaml:"assets"`
}

type sourceAsset struct {
	URL    string `yaml:"url"`
	Format string `yaml:"format"`
	Binary string `yaml:"binary"`
}

var hexRe = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)

// parseChecksums reads "<sha>  <name>" and "<sha> *<name>" lines, and a bare
// "<sha>" line as found in per-asset files. Keys are base names; a bare hash
// is stored under "". Other lines are ignored.
func parseChecksums(data []byte) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 || !hexRe.MatchString(fields[0]) {
			continue
		}
		sha := strings.ToLower(fields[0])
		switch len(fields) {
		case 1:
			out[""] = sha
		case 2:
			name := strings.TrimPrefix(fields[1], "*")
			out[path.Base(strings.ReplaceAll(name, `\`, "/"))] = sha
		}
	}
	return out
}

// build downloads and checks every asset of src. An asset with no published
// checksum is left out with a warning; a checksum mismatch or any other
// failure aborts with no pins.
func build(ctx context.Context, c *http.Client, src []source) ([]toolget.Pin, []string, error) {
	var pins []toolget.Pin
	var warnings []string
	sumFiles := map[string]map[string]string{} // checksum URL -> parsed file
	for _, s := range src {
		if s.Tool == "" || s.Version == "" || s.License == "" || s.Checksums == "" {
			return nil, nil, fmt.Errorf("%q: tool, version, license and checksums are required", s.Tool)
		}
		pin := toolget.Pin{Tool: s.Tool, Version: s.Version, License: s.License, Assets: map[string]toolget.Asset{}}
		for _, plat := range sortedKeys(s.Assets) {
			sa := s.Assets[plat]
			url := strings.ReplaceAll(sa.URL, "{version}", s.Version)
			name := path.Base(url)
			sumURL := strings.ReplaceAll(strings.ReplaceAll(s.Checksums, "{version}", s.Version), "{asset}", name)
			sums, ok := sumFiles[sumURL]
			if !ok {
				data, err := get(ctx, c, sumURL)
				switch {
				case errors.Is(err, errNotFound):
					sums = map[string]string{}
				case err != nil:
					return nil, nil, fmt.Errorf("%s: checksums: %w", s.Tool, err)
				default:
					sums = parseChecksums(data)
				}
				sumFiles[sumURL] = sums
			}
			want, ok := sums[name]
			if !ok && strings.Contains(s.Checksums, "{asset}") {
				want, ok = sums[""]
			}
			if !ok {
				warnings = append(warnings, fmt.Sprintf("%s %s %s: no published checksum for %s, left out", s.Tool, s.Version, plat, name))
				continue
			}
			a, err := fetchAsset(ctx, c, url, sa, want)
			if err != nil {
				return nil, nil, fmt.Errorf("%s %s: %w", s.Tool, plat, err)
			}
			pin.Assets[plat] = a
		}
		if len(pin.Assets) == 0 {
			warnings = append(warnings, fmt.Sprintf("%s %s: no asset left, tool left out", s.Tool, s.Version))
			continue
		}
		pins = append(pins, pin)
	}
	sort.Slice(pins, func(i, j int) bool { return pins[i].Tool < pins[j].Tool })
	return pins, warnings, nil
}

// fetchAsset downloads url to a temporary file, checks it against want and
// hashes the extracted binary with toolget.Extract.
func fetchAsset(ctx context.Context, c *http.Client, url string, sa sourceAsset, want string) (toolget.Asset, error) {
	switch sa.Format {
	case "tar.gz", "zip", "raw":
	default:
		return toolget.Asset{}, fmt.Errorf("%s: unsupported format %q", url, sa.Format)
	}
	if sa.Binary == "" {
		return toolget.Asset{}, fmt.Errorf("%s: binary is required", url)
	}
	f, err := os.CreateTemp("", "pins-*")
	if err != nil {
		return toolget.Asset{}, err
	}
	defer os.Remove(f.Name())
	defer f.Close()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return toolget.Asset{}, err
	}
	resp, err := c.Do(req)
	if err != nil {
		return toolget.Asset{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return toolget.Asset{}, fmt.Errorf("%s: %s", url, resp.Status)
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, maxSize+1))
	if err != nil {
		return toolget.Asset{}, fmt.Errorf("%s: %w", url, err)
	}
	if n > maxSize {
		return toolget.Asset{}, fmt.Errorf("%s: larger than %d bytes", url, maxSize)
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		return toolget.Asset{}, fmt.Errorf("%s: SHA-256 %s does not match the published %s", url, got, want)
	}
	if err := f.Close(); err != nil {
		return toolget.Asset{}, err
	}
	bh := sha256.New()
	if err := toolget.Extract(sa.Format, f.Name(), sa.Binary, bh); err != nil {
		return toolget.Asset{}, fmt.Errorf("%s: %w", url, err)
	}
	return toolget.Asset{
		URL:          url,
		SHA256:       want,
		Size:         n,
		Format:       sa.Format,
		Binary:       sa.Binary,
		BinarySHA256: hex.EncodeToString(bh.Sum(nil)),
	}, nil
}

var errNotFound = errors.New("not found")

// get reads a small file (a checksum list); a 404 is errNotFound.
func get(ctx context.Context, c *http.Client, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, fmt.Errorf("%s: %w", url, errNotFound)
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 1<<20))
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func newClient() *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = http.ProxyFromEnvironment
	return &http.Client{
		Timeout:   10 * time.Minute,
		Transport: tr,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if req.URL.Scheme != "https" {
				return fmt.Errorf("redirect to %s refused: not https", req.URL.Redacted())
			}
			if len(via) >= 10 {
				return errors.New("too many redirects")
			}
			return nil
		},
	}
}

func run() error {
	data, err := os.ReadFile(sourceFile)
	if err != nil {
		return err
	}
	var src []source
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&src); err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("%s: %w", sourceFile, err)
	}
	for _, s := range src {
		for plat, a := range s.Assets {
			if !strings.HasPrefix(a.URL, "https://") {
				return fmt.Errorf("%s %s: url must be https: %s", s.Tool, plat, a.URL)
			}
		}
		if !strings.HasPrefix(s.Checksums, "https://") {
			return fmt.Errorf("%s: checksums url must be https: %s", s.Tool, s.Checksums)
		}
	}
	pins, warnings, err := build(context.Background(), newClient(), src)
	for _, w := range warnings {
		fmt.Fprintln(os.Stderr, "warning:", w)
	}
	if err != nil {
		return err
	}
	if pins == nil {
		pins = []toolget.Pin{}
	}
	out, err := json.MarshalIndent(pins, "", "  ") // map keys (platforms) come out sorted
	if err != nil {
		return err
	}
	out = append(out, '\n')
	if err := os.WriteFile(outputFile, out, 0o644); err != nil {
		return err
	}
	fmt.Printf("wrote %s: %d tools\n", outputFile, len(pins))
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "pins:", err)
		os.Exit(1)
	}
}
