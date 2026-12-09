package toolget

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/Tefouet/hugin-ci/internal/i18n"
)

var (
	// ErrNotPinned means the tool has no pinned asset for this platform.
	ErrNotPinned = errors.New("no pinned download for this platform")
	// ErrMismatch means a downloaded or extracted file did not match its pin.
	ErrMismatch = errors.New("checksum mismatch")
)

// Test hooks.
var (
	httpClient       = newHTTPClient()
	maxSize    int64 = 500 << 20
	staleLock        = 15 * time.Minute
)

// lockPollTime is how often a waiting Fetch checks the lock again.
const lockPollTime = 500 * time.Millisecond

// newHTTPClient builds the download client: proxy from the environment,
// a 10-minute timeout, and HTTPS-only redirects, 10 hops at most.
func newHTTPClient() *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = http.ProxyFromEnvironment
	return &http.Client{
		Timeout:       10 * time.Minute,
		Transport:     tr,
		CheckRedirect: checkRedirect,
	}
}

func checkRedirect(req *http.Request, via []*http.Request) error {
	if req.URL.Scheme != "https" {
		return fmt.Errorf("redirect to %s refused: not https", req.URL.Redacted())
	}
	if len(via) >= 10 {
		return errors.New("too many redirects")
	}
	return nil
}

// Fetch returns the path of the verified pinned binary of tool, downloading
// it first when needed. The download is checked against the pinned archive
// SHA-256, the one named entry is extracted and checked against the pinned
// binary SHA-256, and only then renamed into place. Nothing is left behind
// on failure. One process downloads a tool at a time; the others wait.
func Fetch(ctx context.Context, tool string, progress io.Writer) (string, error) {
	pin, asset, ok := PinFor(tool)
	if !ok {
		return "", fmt.Errorf("%s: %w", tool, ErrNotPinned)
	}
	if p, st := Locate(tool); st == OK {
		return p, nil
	}
	if progress == nil {
		progress = io.Discard
	}
	u, err := url.Parse(asset.URL)
	if err != nil || u.Scheme != "https" {
		return "", fmt.Errorf("%s: download URL must be https: %s", tool, asset.URL)
	}
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	unlock, found, err := acquireLock(ctx, dir, tool)
	if err != nil {
		return "", fmt.Errorf("%s: %w", tool, err)
	}
	if found != "" {
		return found, nil
	}
	defer unlock()
	// Another process may have finished between our check and the lock.
	if p, st := Locate(tool); st == OK {
		return p, nil
	}

	toolDir := filepath.Join(dir, tool)
	if err := os.MkdirAll(toolDir, 0o755); err != nil {
		return "", err
	}
	fmt.Fprintln(progress, i18n.T("toolget.downloading", tool, pin.Version, HumanSize(asset.Size)))

	archive, err := download(ctx, asset, toolDir)
	if archive != "" {
		defer os.Remove(archive)
	}
	if err != nil {
		return "", fmt.Errorf("%s: %w", tool, err)
	}

	bin, err := extractVerified(asset, archive, toolDir)
	if bin != "" {
		defer os.Remove(bin)
	}
	if err != nil {
		return "", fmt.Errorf("%s: %w", tool, err)
	}

	final, ok := BinaryPath(tool)
	if !ok {
		return "", fmt.Errorf("%s: %w", tool, ErrNotPinned)
	}
	if err := os.MkdirAll(filepath.Dir(final), 0o755); err != nil {
		return "", err
	}
	if err := os.Rename(bin, final); err != nil {
		return "", err
	}
	removeSiblings(toolDir, pin.Version)
	fmt.Fprintln(progress, i18n.T("toolget.done", tool))
	return final, nil
}

// acquireLock takes <dir>/<tool>.lock. A lock older than staleLock is taken
// over. While another holder keeps it, it polls until ctx ends, and returns
// the binary path as soon as Locate finds a verified copy.
func acquireLock(ctx context.Context, dir, tool string) (unlock func(), found string, err error) {
	lockPath := filepath.Join(dir, tool+".lock")
	for {
		f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			_ = f.Close()
			return func() { _ = os.Remove(lockPath) }, "", nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, "", err
		}
		fi, serr := os.Stat(lockPath)
		if errors.Is(serr, fs.ErrNotExist) {
			continue // released between the two calls
		}
		if serr == nil && time.Since(fi.ModTime()) > staleLock {
			if rerr := os.Remove(lockPath); rerr != nil && !errors.Is(rerr, fs.ErrNotExist) {
				return nil, "", rerr
			}
			continue
		}
		if p, st := Locate(tool); st == OK {
			return nil, p, nil
		}
		select {
		case <-ctx.Done():
			return nil, "", ctx.Err()
		case <-time.After(lockPollTime):
		}
	}
}

// download writes the asset to a temp file in toolDir and checks its size
// and SHA-256. It returns the temp file path, if one was created, even on
// error, so the caller removes it.
func download(ctx context.Context, asset Asset, toolDir string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, asset.URL, nil)
	if err != nil {
		return "", err
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GET %s: %s", req.URL.Redacted(), resp.Status)
	}
	if resp.ContentLength > maxSize {
		return "", fmt.Errorf("download larger than %d bytes", maxSize)
	}
	f, err := os.CreateTemp(toolDir, ".dl-*")
	if err != nil {
		return "", err
	}
	name := f.Name()
	h := sha256.New()
	n, err := io.Copy(f, io.TeeReader(io.LimitReader(resp.Body, maxSize+1), h))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return name, err
	}
	if n > maxSize {
		return name, fmt.Errorf("download larger than %d bytes", maxSize)
	}
	if err := checkSum(h, asset.SHA256, "download"); err != nil {
		return name, err
	}
	return name, nil
}

// extractVerified extracts the named binary to a temp file in toolDir,
// checks its SHA-256 and makes it executable.
func extractVerified(asset Asset, archive, toolDir string) (string, error) {
	f, err := os.CreateTemp(toolDir, ".bin-*")
	if err != nil {
		return "", err
	}
	name := f.Name()
	h := sha256.New()
	err = Extract(asset.Format, archive, asset.Binary, io.MultiWriter(f, h))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return name, err
	}
	if err := checkSum(h, asset.BinarySHA256, "binary"); err != nil {
		return name, err
	}
	if err := os.Chmod(name, 0o755); err != nil {
		return name, err
	}
	return name, nil
}

func checkSum(h hash.Hash, want, what string) error {
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		return fmt.Errorf("%s sha256 %s, pinned %s: %w", what, got, want, ErrMismatch)
	}
	return nil
}

// removeSiblings deletes everything in toolDir but the current version:
// older versions and temp files left by an interrupted download.
func removeSiblings(toolDir, version string) {
	entries, err := os.ReadDir(toolDir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.Name() != version {
			_ = os.RemoveAll(filepath.Join(toolDir, e.Name()))
		}
	}
}

// HumanSize formats a byte count in decimal units of the current language,
// e.g. "150 MB" or "150 Mo".
func HumanSize(n int64) string {
	switch {
	case n >= 1_000_000:
		return i18n.T("size.mb", (n+500_000)/1_000_000)
	case n >= 1_000:
		return i18n.T("size.kb", (n+500)/1_000)
	default:
		return i18n.T("size.b", n)
	}
}
