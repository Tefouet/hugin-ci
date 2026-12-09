package toolget

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/internal/i18n"
)

type tarEntry struct {
	name     string
	data     []byte
	typeflag byte
	linkname string
}

func buildTarGz(t *testing.T, entries ...tarEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		tf := e.typeflag
		if tf == 0 {
			tf = tar.TypeReg
		}
		hdr := &tar.Header{Name: e.name, Mode: 0o755, Size: int64(len(e.data)), Typeflag: tf, Linkname: e.linkname}
		if tf != tar.TypeReg {
			hdr.Size = 0
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if tf == tar.TypeReg {
			if _, err := tw.Write(e.data); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func buildZip(t *testing.T, name string, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("README.md")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("readme"))
	w, err = zw.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func sum(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// memListener is an in-memory net.Listener: the TLS test server runs over
// net.Pipe, so the tests need no local port and touch no network.
type memListener struct {
	conns  chan net.Conn
	closed chan struct{}
	once   sync.Once
}

func newMemListener() *memListener {
	return &memListener{conns: make(chan net.Conn), closed: make(chan struct{})}
}

func (l *memListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.conns:
		return c, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *memListener) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}

func (l *memListener) Addr() net.Addr { return memAddr{} }

func (l *memListener) DialContext(ctx context.Context, _, _ string) (net.Conn, error) {
	client, server := net.Pipe()
	select {
	case l.conns <- server:
		return client, nil
	case <-l.closed:
		return nil, net.ErrClosed
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

type memAddr struct{}

func (memAddr) Network() string { return "mem" }
func (memAddr) String() string  { return "127.0.0.1:443" }

// serve starts a TLS server answering every request with h, counts requests,
// and points httpClient at it with the production redirect policy.
func serve(t *testing.T, h http.HandlerFunc) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var n atomic.Int32
	ml := newMemListener()
	srv := &httptest.Server{
		Listener: ml,
		Config: &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			n.Add(1)
			h(w, r)
		})},
	}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	old := httpClient
	c := srv.Client()
	c.Transport.(*http.Transport).DialContext = ml.DialContext
	c.CheckRedirect = checkRedirect
	httpClient = c
	t.Cleanup(func() { httpClient = old })
	return srv, &n
}

func servePayload(t *testing.T, payload []byte) (*httptest.Server, *atomic.Int32) {
	return serve(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
		_, _ = w.Write(payload)
	})
}

// archivePin pins tool to the server's URL with the archive and binary hashes.
func archivePin(srvURL, tool, version, format, entry string, archive, binary []byte) Pin {
	return Pin{
		Tool:    tool,
		Version: version,
		License: "MIT",
		Assets: map[string]Asset{platform: {
			URL:          srvURL + "/" + tool + "." + format,
			SHA256:       sum(archive),
			Size:         int64(len(archive)),
			Format:       format,
			Binary:       entry,
			BinarySHA256: sum(binary),
		}},
	}
}

// filesUnder lists every non-directory entry below root.
func filesUnder(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if !d.IsDir() {
			out = append(out, p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func assertNoFiles(t *testing.T, root string) {
	t.Helper()
	if fs := filesUnder(t, root); len(fs) != 0 {
		t.Fatalf("files left under %s: %v", root, fs)
	}
}

func assertFetched(t *testing.T, tool string, got string, binary []byte) {
	t.Helper()
	want, _ := BinaryPath(tool)
	if got != want {
		t.Fatalf("Fetch path = %q, want %q", got, want)
	}
	data, err := os.ReadFile(got)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, binary) {
		t.Fatalf("content = %q, want %q", data, binary)
	}
	if runtime.GOOS != "windows" {
		fi, err := os.Stat(got)
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm() != 0o755 {
			t.Fatalf("mode = %v, want 0755", fi.Mode().Perm())
		}
	}
	if p, st := Locate(tool); st != OK || p != got {
		t.Fatalf("Locate = %q, %v; want %q, OK", p, st, got)
	}
}

func TestFetchTarGz(t *testing.T) {
	setup(t, "linux/amd64")
	i18n.Init("en")
	bin := []byte("trivy-binary-content")
	arc := buildTarGz(t, tarEntry{name: "LICENSE", data: []byte("mit")}, tarEntry{name: "trivy", data: bin})
	srv, _ := servePayload(t, arc)
	pinsOverride = []Pin{archivePin(srv.URL, "trivy", "1.0.0", "tar.gz", "trivy", arc, bin)}
	var progress bytes.Buffer
	got, err := Fetch(context.Background(), "trivy", &progress)
	if err != nil {
		t.Fatal(err)
	}
	assertFetched(t, "trivy", got, bin)
	want := i18n.T("toolget.downloading", "trivy", "1.0.0", HumanSize(int64(len(arc)))) + "\n" + i18n.T("toolget.done", "trivy") + "\n"
	if progress.String() != want || !bytes.Contains(progress.Bytes(), []byte("trivy 1.0.0")) {
		t.Fatalf("progress = %q, want %q", progress.String(), want)
	}
}

func TestFetchTarGzDotSlashEntry(t *testing.T) {
	setup(t, "linux/amd64")
	bin := []byte("osv")
	arc := buildTarGz(t, tarEntry{name: "./dist/osv-scanner", data: bin})
	srv, _ := servePayload(t, arc)
	pinsOverride = []Pin{archivePin(srv.URL, "osv", "2.0.0", "tar.gz", "dist/osv-scanner", arc, bin)}
	got, err := Fetch(context.Background(), "osv", nil)
	if err != nil {
		t.Fatal(err)
	}
	assertFetched(t, "osv", got, bin)
}

func TestFetchZip(t *testing.T) {
	setup(t, "windows/amd64")
	bin := []byte("gitleaks.exe-content")
	arc := buildZip(t, "gitleaks.exe", bin)
	srv, _ := servePayload(t, arc)
	pinsOverride = []Pin{archivePin(srv.URL, "gitleaks", "8.0.0", "zip", "gitleaks.exe", arc, bin)}
	got, err := Fetch(context.Background(), "gitleaks", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	assertFetched(t, "gitleaks", got, bin)
}

func TestFetchRaw(t *testing.T) {
	setup(t, "linux/amd64")
	bin := []byte("raw-binary")
	srv, _ := servePayload(t, bin)
	pinsOverride = []Pin{archivePin(srv.URL, "hadolint", "2.12.0", "raw", "hadolint", bin, bin)}
	got, err := Fetch(context.Background(), "hadolint", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	assertFetched(t, "hadolint", got, bin)
}

func TestFetchArchiveMismatch(t *testing.T) {
	setup(t, "linux/amd64")
	bin := []byte("bin")
	arc := buildTarGz(t, tarEntry{name: "trivy", data: bin})
	srv, _ := servePayload(t, append(arc, 0))
	pinsOverride = []Pin{archivePin(srv.URL, "trivy", "1.0.0", "tar.gz", "trivy", arc, bin)}
	_, err := Fetch(context.Background(), "trivy", io.Discard)
	if !errors.Is(err, ErrMismatch) {
		t.Fatalf("err = %v, want ErrMismatch", err)
	}
	assertNoFiles(t, filepath.Join(dirOverride, "trivy"))
	assertNoFiles(t, dirOverride)
}

func TestFetchBinaryMismatch(t *testing.T) {
	setup(t, "linux/amd64")
	arc := buildTarGz(t, tarEntry{name: "trivy", data: []byte("evil")})
	srv, _ := servePayload(t, arc)
	pinsOverride = []Pin{archivePin(srv.URL, "trivy", "1.0.0", "tar.gz", "trivy", arc, []byte("good"))}
	_, err := Fetch(context.Background(), "trivy", io.Discard)
	if !errors.Is(err, ErrMismatch) {
		t.Fatalf("err = %v, want ErrMismatch", err)
	}
	assertNoFiles(t, filepath.Join(dirOverride, "trivy"))
	assertNoFiles(t, dirOverride)
}

func TestFetchRefusesTraversal(t *testing.T) {
	setup(t, "linux/amd64")
	bin := []byte("x")
	arc := buildTarGz(t, tarEntry{name: "../x", data: bin})
	srv, _ := servePayload(t, arc)
	pinsOverride = []Pin{archivePin(srv.URL, "trivy", "1.0.0", "tar.gz", "../x", arc, bin)}
	if _, err := Fetch(context.Background(), "trivy", io.Discard); err == nil {
		t.Fatal("Fetch accepted a ../ entry")
	}
	assertNoFiles(t, filepath.Dir(dirOverride))
}

func TestFetchRefusesSymlink(t *testing.T) {
	setup(t, "linux/amd64")
	arc := buildTarGz(t, tarEntry{name: "trivy", typeflag: tar.TypeSymlink, linkname: "/bin/sh"})
	srv, _ := servePayload(t, arc)
	pinsOverride = []Pin{archivePin(srv.URL, "trivy", "1.0.0", "tar.gz", "trivy", arc, []byte("x"))}
	if _, err := Fetch(context.Background(), "trivy", io.Discard); err == nil {
		t.Fatal("Fetch accepted a symlink entry")
	}
	assertNoFiles(t, dirOverride)
}

func TestFetchRefusesHTTPRedirect(t *testing.T) {
	setup(t, "linux/amd64")
	bin := []byte("x")
	srv, n := serve(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://127.0.0.1:1/trivy", http.StatusFound)
	})
	pinsOverride = []Pin{archivePin(srv.URL, "trivy", "1.0.0", "raw", "trivy", bin, bin)}
	if _, err := Fetch(context.Background(), "trivy", io.Discard); err == nil {
		t.Fatal("Fetch followed a redirect to http")
	}
	if n.Load() != 1 {
		t.Fatalf("requests = %d, want 1", n.Load())
	}
	assertNoFiles(t, dirOverride)
}

func TestFetchSizeCap(t *testing.T) {
	setup(t, "linux/amd64")
	old := maxSize
	maxSize = 10
	t.Cleanup(func() { maxSize = old })
	bin := bytes.Repeat([]byte("a"), 100)
	t.Run("content-length", func(t *testing.T) {
		setup(t, "linux/amd64")
		srv, _ := servePayload(t, bin)
		pinsOverride = []Pin{archivePin(srv.URL, "trivy", "1.0.0", "raw", "trivy", bin, bin)}
		if _, err := Fetch(context.Background(), "trivy", io.Discard); err == nil {
			t.Fatal("Fetch accepted a payload over maxSize")
		}
		assertNoFiles(t, dirOverride)
	})
	t.Run("chunked", func(t *testing.T) {
		setup(t, "linux/amd64")
		srv, _ := serve(t, func(w http.ResponseWriter, r *http.Request) {
			w.(http.Flusher).Flush() // no Content-Length: the body is chunked
			_, _ = w.Write(bin)
		})
		pinsOverride = []Pin{archivePin(srv.URL, "trivy", "1.0.0", "raw", "trivy", bin, bin)}
		_, err := Fetch(context.Background(), "trivy", io.Discard)
		if err == nil || errors.Is(err, ErrMismatch) {
			t.Fatalf("err = %v, want a size error", err)
		}
		assertNoFiles(t, dirOverride)
	})
}

func TestFetchCutConnectionLeavesNothing(t *testing.T) {
	setup(t, "linux/amd64")
	bin := bytes.Repeat([]byte("b"), 4096)
	srv, _ := serve(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(bin)))
		_, _ = w.Write(bin[:len(bin)/2])
		w.(http.Flusher).Flush()
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		_ = conn.Close()
	})
	pinsOverride = []Pin{archivePin(srv.URL, "trivy", "1.0.0", "raw", "trivy", bin, bin)}
	if _, err := Fetch(context.Background(), "trivy", io.Discard); err == nil {
		t.Fatal("Fetch succeeded on a cut connection")
	}
	assertNoFiles(t, dirOverride)
}

func TestFetchUnwritableDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("permission bits do not apply on windows")
	}
	setup(t, "linux/amd64")
	if err := os.MkdirAll(dirOverride, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dirOverride, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dirOverride, 0o755) })
	bin := []byte("x")
	srv, _ := servePayload(t, bin)
	pinsOverride = []Pin{archivePin(srv.URL, "trivy", "1.0.0", "raw", "trivy", bin, bin)}
	if _, err := Fetch(context.Background(), "trivy", io.Discard); err == nil {
		t.Fatal("Fetch succeeded in an unwritable directory")
	}
}

func TestFetchRemovesOldVersions(t *testing.T) {
	setup(t, "linux/amd64")
	bin := []byte("new")
	srv, _ := servePayload(t, bin)
	pinsOverride = []Pin{archivePin(srv.URL, "trivy", "1.0.0", "raw", "trivy", bin, bin)}
	old := filepath.Join(dirOverride, "trivy", "0.9.0")
	writeBinary(t, filepath.Join(old, "trivy"), []byte("old"))
	got, err := Fetch(context.Background(), "trivy", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	assertFetched(t, "trivy", got, bin)
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("old version still present: %v", err)
	}
}

func TestFetchConcurrent(t *testing.T) {
	setup(t, "linux/amd64")
	bin := bytes.Repeat([]byte("c"), 1<<16)
	srv, n := serve(t, func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(100 * time.Millisecond)
		_, _ = w.Write(bin)
	})
	pinsOverride = []Pin{archivePin(srv.URL, "trivy", "1.0.0", "raw", "trivy", bin, bin)}
	var wg sync.WaitGroup
	paths := make([]string, 2)
	errs := make([]error, 2)
	for i := range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			paths[i], errs[i] = Fetch(ctx, "trivy", io.Discard)
		}()
	}
	wg.Wait()
	for i := range 2 {
		if errs[i] != nil {
			t.Fatalf("Fetch %d: %v", i, errs[i])
		}
	}
	if paths[0] != paths[1] {
		t.Fatalf("paths differ: %q vs %q", paths[0], paths[1])
	}
	if got := n.Load(); got > 2 {
		t.Fatalf("requests = %d, want at most 2", got)
	}
	assertFetched(t, "trivy", paths[0], bin)
}

func TestFetchStaleLock(t *testing.T) {
	setup(t, "linux/amd64")
	bin := []byte("x")
	srv, _ := servePayload(t, bin)
	pinsOverride = []Pin{archivePin(srv.URL, "trivy", "1.0.0", "raw", "trivy", bin, bin)}
	lock := filepath.Join(dirOverride, "trivy.lock")
	writeBinary(t, lock, nil)
	old := time.Now().Add(-20 * time.Minute)
	if err := os.Chtimes(lock, old, old); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	start := time.Now()
	got, err := Fetch(ctx, "trivy", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 400*time.Millisecond {
		t.Fatalf("Fetch waited %v on a stale lock", d)
	}
	assertFetched(t, "trivy", got, bin)
	if _, err := os.Stat(lock); !os.IsNotExist(err) {
		t.Fatalf("lock still present: %v", err)
	}
}

func TestFetchFreshLockWaitsForContext(t *testing.T) {
	setup(t, "linux/amd64")
	bin := []byte("x")
	srv, n := servePayload(t, bin)
	pinsOverride = []Pin{archivePin(srv.URL, "trivy", "1.0.0", "raw", "trivy", bin, bin)}
	writeBinary(t, filepath.Join(dirOverride, "trivy.lock"), nil)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	_, err := Fetch(ctx, "trivy", io.Discard)
	if !errors.Is(err, context.DeadlineExceeded) || !strings.HasPrefix(err.Error(), "trivy: ") {
		t.Fatalf("err = %v, want context.DeadlineExceeded naming trivy", err)
	}
	if n.Load() != 0 {
		t.Fatalf("requests = %d, want 0", n.Load())
	}
}

func TestFetchNotPinned(t *testing.T) {
	setup(t, "linux/amd64")
	srv, n := servePayload(t, []byte("x"))
	pinsOverride = []Pin{archivePin(srv.URL, "trivy", "1.0.0", "raw", "trivy", []byte("x"), []byte("x"))}
	platform = "darwin/arm64"
	_, err := Fetch(context.Background(), "trivy", io.Discard)
	if !errors.Is(err, ErrNotPinned) {
		t.Fatalf("err = %v, want ErrNotPinned", err)
	}
	if _, err := Fetch(context.Background(), "unknown", io.Discard); !errors.Is(err, ErrNotPinned) {
		t.Fatalf("unknown tool: err = %v, want ErrNotPinned", err)
	}
	if n.Load() != 0 {
		t.Fatalf("requests = %d, want 0", n.Load())
	}
}

func TestLookPathNeverDownloads(t *testing.T) {
	setup(t, "linux/amd64")
	bin := []byte("x")
	srv, n := servePayload(t, bin)
	pinsOverride = []Pin{archivePin(srv.URL, "trivy", "1.0.0", "raw", "trivy", bin, bin)}
	if _, err := LookPath(baseFailing)("trivy"); err == nil {
		t.Fatal("LookPath found a tool that is not on disk")
	}
	if n.Load() != 0 {
		t.Fatalf("requests = %d, want 0", n.Load())
	}
}

func TestHumanSize(t *testing.T) {
	t.Cleanup(func() { i18n.Init("en") })
	i18n.Init("en")
	for n, want := range map[int64]string{0: "0 B", 999: "999 B", 1500: "2 kB", 150_000_000: "150 MB", 149_600_000: "150 MB"} {
		if got := HumanSize(n); got != want {
			t.Errorf("HumanSize(%d) = %q, want %q", n, got, want)
		}
	}
	i18n.Init("fr")
	for n, want := range map[int64]string{999: "999 o", 1500: "2 ko", 150_000_000: "150 Mo"} {
		if got := HumanSize(n); got != want {
			t.Errorf("fr: HumanSize(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestHTTPClientPolicy(t *testing.T) {
	c := newHTTPClient()
	if c.Timeout != 10*time.Minute {
		t.Fatalf("Timeout = %v", c.Timeout)
	}
	tr, ok := c.Transport.(*http.Transport)
	if !ok || tr.Proxy == nil {
		t.Fatal("transport must use a proxy function")
	}
	req := func(raw string) *http.Request {
		u, _ := url.Parse(raw)
		return &http.Request{URL: u}
	}
	if err := c.CheckRedirect(req("http://example.test/x"), []*http.Request{req("https://a")}); err == nil {
		t.Fatal("redirect to http allowed")
	}
	if err := c.CheckRedirect(req("https://example.test/x"), []*http.Request{req("https://a")}); err != nil {
		t.Fatalf("https redirect refused: %v", err)
	}
	via := make([]*http.Request, 10)
	for i := range via {
		via[i] = req("https://a")
	}
	if err := c.CheckRedirect(req("https://example.test/x"), via); err == nil {
		t.Fatal("11th hop allowed")
	}
}

func TestFetchRefusesHTTPURL(t *testing.T) {
	setup(t, "linux/amd64")
	bin := []byte("x")
	pinsOverride = []Pin{archivePin("http://127.0.0.1:1", "trivy", "1.0.0", "raw", "trivy", bin, bin)}
	if _, err := Fetch(context.Background(), "trivy", io.Discard); err == nil {
		t.Fatal("Fetch accepted an http URL")
	}
}

func extractTo(t *testing.T, format string, archive []byte, binary string) ([]byte, error) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "a")
	if err := os.WriteFile(p, archive, 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err := Extract(format, p, binary, &out)
	return out.Bytes(), err
}

func TestExtractRules(t *testing.T) {
	good := []byte("payload")
	cases := []struct {
		name    string
		format  string
		archive []byte
		binary  string
		wantErr bool
	}{
		{"tar ok nested", "tar.gz", buildTarGz(t, tarEntry{name: "d/tool", data: good}), "d/tool", false},
		{"tar missing", "tar.gz", buildTarGz(t, tarEntry{name: "other", data: good}), "tool", true},
		{"tar abs", "tar.gz", buildTarGz(t, tarEntry{name: "/tool", data: good}), "/tool", true},
		{"tar dotdot inside", "tar.gz", buildTarGz(t, tarEntry{name: "a/../../tool", data: good}), "a/../../tool", true},
		{"tar hardlink", "tar.gz", buildTarGz(t, tarEntry{name: "tool", typeflag: tar.TypeLink, linkname: "other"}), "tool", true},
		{"tar symlink elsewhere ignored", "tar.gz", buildTarGz(t, tarEntry{name: "lnk", typeflag: tar.TypeSymlink, linkname: "/etc"}, tarEntry{name: "tool", data: good}), "tool", false},
		// The entry matches the wanted name once cleaned; its own name is refused.
		{"tar entry name dotdot", "tar.gz", buildTarGz(t, tarEntry{name: "x/../trivy", data: good}), "trivy", true},
		{"zip ok", "zip", buildZip(t, "bin/tool", good), "bin/tool", false},
		{"zip dotdot", "zip", buildZip(t, "../tool", good), "../tool", true},
		{"zip backslash dotdot", "zip", buildZip(t, `..\tool`, good), `..\tool`, true},
		{"zip entry name dotdot", "zip", buildZip(t, "x/../trivy", good), "trivy", true},
		{"raw", "raw", good, "tool", false},
		{"unknown format", "7z", good, "tool", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := extractTo(t, c.format, c.archive, c.binary)
			if c.wantErr {
				if err == nil {
					t.Fatal("want error")
				}
				if len(got) != 0 {
					t.Fatalf("a refused entry wrote %q", got)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, good) {
				t.Fatalf("got %q", got)
			}
		})
	}
}

func TestExtractZipSymlink(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	h := &zip.FileHeader{Name: "tool"}
	h.SetMode(fs.ModeSymlink | 0o777)
	w, err := zw.CreateHeader(h)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("/bin/sh"))
	_ = zw.Close()
	if _, err := extractTo(t, "zip", buf.Bytes(), "tool"); err == nil {
		t.Fatal("zip symlink accepted")
	}
}
