package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func sum(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func tarGz(t *testing.T, name string, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(data)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func zipOf(t *testing.T, name string, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(name)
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

// serveFiles starts a TLS server answering each path in files with its body
// (404 otherwise) and returns its URL and a client that reaches it.
func serveFiles(t *testing.T, files map[string][]byte) (string, *http.Client) {
	return serveHandler(t, func(w http.ResponseWriter, r *http.Request) {
		b, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(b)
	})
}

// serveHandler starts a TLS server answering with h and returns its URL and
// a client that reaches it.
func serveHandler(t *testing.T, h http.HandlerFunc) (string, *http.Client) {
	t.Helper()
	ml := newMemListener()
	srv := &httptest.Server{Listener: ml, Config: &http.Server{Handler: h}}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	c := srv.Client()
	c.Transport.(*http.Transport).DialContext = ml.DialContext
	return srv.URL, c
}

func TestParseChecksums(t *testing.T) {
	a := strings.Repeat("a", 64)
	b := strings.Repeat("B", 64)
	got := parseChecksums([]byte(a + "  tool_1.0_linux_amd64.tar.gz\n" +
		b + " *dist/tool_1.0_windows_amd64.zip\r\n" +
		"\n# comment\nnot a checksum line\n"))
	if got["tool_1.0_linux_amd64.tar.gz"] != a {
		t.Errorf("two-space form: got %q", got["tool_1.0_linux_amd64.tar.gz"])
	}
	if got["tool_1.0_windows_amd64.zip"] != strings.ToLower(b) {
		t.Errorf("binary-mode form: got %q", got["tool_1.0_windows_amd64.zip"])
	}
	if len(got) != 2 {
		t.Errorf("want 2 entries, got %v", got)
	}

	bare := parseChecksums([]byte(a + "\n"))
	if bare[""] != a || len(bare) != 1 {
		t.Errorf("bare hash: got %v", bare)
	}
}

func TestBuildOK(t *testing.T) {
	linBin := []byte("linux binary")
	winBin := []byte("windows binary")
	linArc := tarGz(t, "tool", linBin)
	winArc := zipOf(t, "tool.exe", winBin)
	sums := sum(linArc) + "  tool_1.2.3_linux_amd64.tar.gz\n" + sum(winArc) + "  tool_1.2.3_windows_amd64.zip\n"
	url, c := serveFiles(t, map[string][]byte{
		"/v1.2.3/tool_1.2.3_linux_amd64.tar.gz": linArc,
		"/v1.2.3/tool_1.2.3_windows_amd64.zip":  winArc,
		"/v1.2.3/checksums.txt":                 []byte(sums),
	})
	src := []source{{
		Tool: "tool", Version: "1.2.3", License: "MIT",
		Checksums: url + "/v{version}/checksums.txt",
		Assets: map[string]sourceAsset{
			"linux/amd64":   {URL: url + "/v{version}/tool_{version}_linux_amd64.tar.gz", Format: "tar.gz", Binary: "tool"},
			"windows/amd64": {URL: url + "/v{version}/tool_{version}_windows_amd64.zip", Format: "zip", Binary: "tool.exe"},
		},
	}}
	pins, warnings, err := build(context.Background(), c, src)
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 0 {
		t.Errorf("unexpected warnings: %v", warnings)
	}
	if len(pins) != 1 || pins[0].Tool != "tool" || pins[0].Version != "1.2.3" || pins[0].License != "MIT" {
		t.Fatalf("pins = %+v", pins)
	}
	lin, win := pins[0].Assets["linux/amd64"], pins[0].Assets["windows/amd64"]
	if lin.URL != url+"/v1.2.3/tool_1.2.3_linux_amd64.tar.gz" {
		t.Errorf("url not expanded: %s", lin.URL)
	}
	if lin.SHA256 != sum(linArc) || lin.Size != int64(len(linArc)) || lin.BinarySHA256 != sum(linBin) ||
		lin.Format != "tar.gz" || lin.Binary != "tool" {
		t.Errorf("linux asset = %+v", lin)
	}
	if win.SHA256 != sum(winArc) || win.Size != int64(len(winArc)) || win.BinarySHA256 != sum(winBin) ||
		win.Format != "zip" || win.Binary != "tool.exe" {
		t.Errorf("windows asset = %+v", win)
	}
}

func TestBuildPerAssetChecksum(t *testing.T) {
	bin := []byte("raw binary")
	url, c := serveFiles(t, map[string][]byte{
		"/v2/tool-Linux-x86_64":         bin,
		"/v2/tool-Linux-x86_64.sha256":  []byte(sum(bin) + "  tool-Linux-x86_64\n"),
		"/v2/tool-Darwin-x86_64":        bin,
		"/v2/tool-Darwin-x86_64.sha256": []byte(sum(bin) + "\n"),
	})
	src := []source{{
		Tool: "tool", Version: "2", License: "GPL-3.0-only",
		Checksums: url + "/v{version}/{asset}.sha256",
		Assets: map[string]sourceAsset{
			"linux/amd64":  {URL: url + "/v{version}/tool-Linux-x86_64", Format: "raw", Binary: "tool"},
			"darwin/amd64": {URL: url + "/v{version}/tool-Darwin-x86_64", Format: "raw", Binary: "tool"},
		},
	}}
	pins, warnings, err := build(context.Background(), c, src)
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 0 || len(pins) != 1 || len(pins[0].Assets) != 2 {
		t.Fatalf("pins = %+v, warnings = %v", pins, warnings)
	}
	for k, a := range pins[0].Assets {
		if a.SHA256 != sum(bin) || a.BinarySHA256 != sum(bin) || a.Size != int64(len(bin)) {
			t.Errorf("%s: %+v", k, a)
		}
	}
}

func TestBuildSkipsAssetWithoutChecksum(t *testing.T) {
	linArc := tarGz(t, "tool", []byte("l"))
	macArc := tarGz(t, "tool", []byte("m"))
	url, c := serveFiles(t, map[string][]byte{
		"/linux.tar.gz":  linArc,
		"/darwin.tar.gz": macArc,
		"/checksums.txt": []byte(sum(linArc) + "  linux.tar.gz\n"),
	})
	src := []source{{
		Tool: "tool", Version: "1", License: "MIT",
		Checksums: url + "/checksums.txt",
		Assets: map[string]sourceAsset{
			"linux/amd64":  {URL: url + "/linux.tar.gz", Format: "tar.gz", Binary: "tool"},
			"darwin/arm64": {URL: url + "/darwin.tar.gz", Format: "tar.gz", Binary: "tool"},
		},
	}}
	pins, warnings, err := build(context.Background(), c, src)
	if err != nil {
		t.Fatal(err)
	}
	if len(pins) != 1 {
		t.Fatalf("pins = %+v", pins)
	}
	if _, ok := pins[0].Assets["darwin/arm64"]; ok {
		t.Error("asset without checksum kept")
	}
	if _, ok := pins[0].Assets["linux/amd64"]; !ok {
		t.Error("asset with checksum dropped")
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "darwin/arm64") || !strings.Contains(warnings[0], "tool") {
		t.Errorf("warnings = %v", warnings)
	}
}

func TestBuildAbortsOnMismatch(t *testing.T) {
	arc := tarGz(t, "tool", []byte("real"))
	url, c := serveFiles(t, map[string][]byte{
		"/linux.tar.gz":  arc,
		"/checksums.txt": []byte(sum([]byte("something else")) + "  linux.tar.gz\n"),
	})
	src := []source{{
		Tool: "tool", Version: "1", License: "MIT",
		Checksums: url + "/checksums.txt",
		Assets: map[string]sourceAsset{
			"linux/amd64": {URL: url + "/linux.tar.gz", Format: "tar.gz", Binary: "tool"},
		},
	}}
	pins, _, err := build(context.Background(), c, src)
	if err == nil {
		t.Fatal("want an error on checksum mismatch")
	}
	if pins != nil {
		t.Errorf("pins = %+v, want nil", pins)
	}
}

func TestBuildRejectsMissingEntry(t *testing.T) {
	arc := tarGz(t, "other", []byte("x"))
	url, c := serveFiles(t, map[string][]byte{
		"/a.tar.gz":      arc,
		"/checksums.txt": []byte(sum(arc) + "  a.tar.gz\n"),
	})
	src := []source{{
		Tool: "tool", Version: "1", License: "MIT", Checksums: url + "/checksums.txt",
		Assets: map[string]sourceAsset{"linux/amd64": {URL: url + "/a.tar.gz", Format: "tar.gz", Binary: "tool"}},
	}}
	if pins, _, err := build(context.Background(), c, src); err == nil || pins != nil {
		t.Fatalf("want error and nil pins, got %v %+v", err, pins)
	}
}

// noBackoff removes the retry delays and captures the retry log.
func noBackoff(t *testing.T) *bytes.Buffer {
	t.Helper()
	oldB, oldW := backoff, logw
	backoff = []time.Duration{0, 0}
	var buf bytes.Buffer
	logw = &buf
	t.Cleanup(func() { backoff, logw = oldB, oldW })
	return &buf
}

// countingServer serves files, counts requests per path, and lets fail
// answer a request first (returning true when it did).
func countingServer(t *testing.T, files map[string][]byte, fail func(w http.ResponseWriter, r *http.Request, n int) bool) (string, *http.Client, func(string) int) {
	t.Helper()
	var mu sync.Mutex
	counts := map[string]int{}
	url, c := serveHandler(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		counts[r.URL.Path]++
		n := counts[r.URL.Path]
		mu.Unlock()
		if fail != nil && fail(w, r, n) {
			return
		}
		b, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(b)))
		_, _ = w.Write(b)
	})
	return url, c, func(p string) int {
		mu.Lock()
		defer mu.Unlock()
		return counts[p]
	}
}

func oneAsset(url string) []source {
	return []source{{
		Tool: "tool", Version: "1", License: "MIT", Checksums: url + "/checksums.txt",
		Assets: map[string]sourceAsset{"linux/amd64": {URL: url + "/a.tar.gz", Format: "tar.gz", Binary: "tool"}},
	}}
}

func TestBuildRetriesNetworkErrors(t *testing.T) {
	arc := tarGz(t, "tool", []byte("bin"))
	files := map[string][]byte{"/a.tar.gz": arc, "/checksums.txt": []byte(sum(arc) + "  a.tar.gz\n")}
	cases := map[string]func(w http.ResponseWriter, r *http.Request, n int) bool{
		"503": func(w http.ResponseWriter, r *http.Request, n int) bool {
			if r.URL.Path == "/a.tar.gz" && n == 1 {
				w.WriteHeader(http.StatusServiceUnavailable)
				return true
			}
			return false
		},
		"429 on checksums": func(w http.ResponseWriter, r *http.Request, n int) bool {
			if r.URL.Path == "/checksums.txt" && n == 1 {
				w.WriteHeader(http.StatusTooManyRequests)
				return true
			}
			return false
		},
		"connection cut mid-body": func(w http.ResponseWriter, r *http.Request, n int) bool {
			if r.URL.Path == "/a.tar.gz" && n == 1 {
				w.Header().Set("Content-Length", strconv.Itoa(len(arc)))
				_, _ = w.Write(arc[:len(arc)/2])
				w.(http.Flusher).Flush()
				conn, _, err := w.(http.Hijacker).Hijack()
				if err == nil {
					_ = conn.Close()
				}
				return true
			}
			return false
		},
	}
	for name, fail := range cases {
		t.Run(name, func(t *testing.T) {
			log := noBackoff(t)
			url, c, count := countingServer(t, files, fail)
			pins, _, err := build(context.Background(), c, oneAsset(url))
			if err != nil {
				t.Fatal(err)
			}
			if len(pins) != 1 || pins[0].Assets["linux/amd64"].SHA256 != sum(arc) {
				t.Fatalf("pins = %+v", pins)
			}
			if got := count("/a.tar.gz") + count("/checksums.txt"); got != 3 {
				t.Errorf("requests = %d, want 3 (one retried)", got)
			}
			if !strings.Contains(log.String(), "tool linux/amd64") || !strings.Contains(log.String(), "attempt 1") {
				t.Errorf("retry log = %q", log.String())
			}
		})
	}
}

func TestBuildGivesUpAfterThreeAttempts(t *testing.T) {
	noBackoff(t)
	arc := tarGz(t, "tool", []byte("bin"))
	files := map[string][]byte{"/a.tar.gz": arc, "/checksums.txt": []byte(sum(arc) + "  a.tar.gz\n")}
	url, c, count := countingServer(t, files, func(w http.ResponseWriter, r *http.Request, n int) bool {
		if r.URL.Path == "/a.tar.gz" {
			w.WriteHeader(http.StatusBadGateway)
			return true
		}
		return false
	})
	if pins, _, err := build(context.Background(), c, oneAsset(url)); err == nil || pins != nil {
		t.Fatalf("want error and nil pins, got %v %+v", err, pins)
	}
	if got := count("/a.tar.gz"); got != 3 {
		t.Errorf("requests = %d, want 3", got)
	}
}

func TestBuildNoRetryOnMismatch(t *testing.T) {
	log := noBackoff(t)
	arc := tarGz(t, "tool", []byte("bin"))
	files := map[string][]byte{"/a.tar.gz": arc, "/checksums.txt": []byte(sum([]byte("other")) + "  a.tar.gz\n")}
	url, c, count := countingServer(t, files, nil)
	if pins, _, err := build(context.Background(), c, oneAsset(url)); err == nil || pins != nil {
		t.Fatalf("want error and nil pins, got %v %+v", err, pins)
	}
	if got := count("/a.tar.gz"); got != 1 {
		t.Errorf("requests = %d, want 1", got)
	}
	if log.Len() != 0 {
		t.Errorf("unexpected retry log %q", log.String())
	}
}

func TestBuildNoRetryOn404(t *testing.T) {
	log := noBackoff(t)
	arc := tarGz(t, "tool", []byte("bin"))
	files := map[string][]byte{"/checksums.txt": []byte(sum(arc) + "  a.tar.gz\n")} // asset missing
	url, c, count := countingServer(t, files, nil)
	if pins, _, err := build(context.Background(), c, oneAsset(url)); err == nil || pins != nil {
		t.Fatalf("want error and nil pins, got %v %+v", err, pins)
	}
	if got := count("/a.tar.gz"); got != 1 {
		t.Errorf("requests = %d, want 1", got)
	}
	if log.Len() != 0 {
		t.Errorf("unexpected retry log %q", log.String())
	}
}

// A 404 on a shared checksum file (no {asset} in its URL) is a typo or a
// moved release: it aborts instead of silently dropping the tool.
func TestBuildSharedChecksumNotFoundIsFatal(t *testing.T) {
	arc := tarGz(t, "tool", []byte("bin"))
	url, c := serveFiles(t, map[string][]byte{"/a.tar.gz": arc}) // no checksums.txt
	pins, _, err := build(context.Background(), c, oneAsset(url))
	if err == nil || pins != nil || !strings.Contains(err.Error(), "checksums") {
		t.Fatalf("want a checksums error and nil pins, got %v %+v", err, pins)
	}
}

// An empty result while pins.yaml lists tools is refused, and the existing
// file is left alone.
func TestWritePinsRefusesEmpty(t *testing.T) {
	out := filepath.Join(t.TempDir(), "pins.json")
	if err := os.WriteFile(out, []byte("[old]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writePins(out, nil, 2); err == nil {
		t.Fatal("an empty result for 2 listed tools must be refused")
	}
	if b, _ := os.ReadFile(out); string(b) != "[old]\n" {
		t.Fatalf("file changed: %q", b)
	}
	if err := writePins(out, nil, 0); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(out); string(b) != "[]\n" {
		t.Fatalf("empty list for no tools: %q", b)
	}
}
