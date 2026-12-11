// Package install_test runs install.sh and install.ps1, at the repository
// root, against a fake release served by an httptest server.
package install_test

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const version = "9.9.9"

// release is a fake GitHub release: its files by name.
type release map[string][]byte

func archiveName() string {
	ext := ".tar.gz"
	if runtime.GOOS == "windows" {
		ext = ".zip"
	}
	return fmt.Sprintf("hugin-ci_%s_%s_%s%s", version, runtime.GOOS, runtime.GOARCH, ext)
}

func tarGz(t *testing.T, name string, body []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, f := range []struct {
		name string
		body []byte
	}{{name, body}, {"LICENSE", []byte("MIT")}} {
		if err := tw.WriteHeader(&tar.Header{Name: f.name, Mode: 0o755, Size: int64(len(f.body))}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(f.body); err != nil {
			t.Fatal(err)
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

func zipped(t *testing.T, name string, body []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// fakeRelease builds the archive for this platform and its checksums.txt.
// A goodSum of false writes a wrong checksum.
func fakeRelease(t *testing.T, goodSum bool) release {
	t.Helper()
	var archive []byte
	if runtime.GOOS == "windows" {
		archive = zipped(t, "hugin-ci.exe", []byte("fake exe"))
	} else {
		archive = tarGz(t, "hugin-ci", []byte("#!/bin/sh\necho fake\n"))
	}
	sum := sha256.Sum256(archive)
	hexSum := hex.EncodeToString(sum[:])
	if !goodSum {
		hexSum = strings.Repeat("0", 64)
	}
	return release{
		archiveName():   archive,
		"checksums.txt": []byte(fmt.Sprintf("%s  %s\n%s  other.tar.gz\n", hexSum, archiveName(), strings.Repeat("1", 64))),
	}
}

// source is where the scripts download from.
type source struct {
	base   string // HUGIN_CI_BASE_URL
	latest string // HUGIN_CI_LATEST_URL
}

// files lays rel out under a temporary dir as v<version>/<name> and returns
// file:// URLs to it. Its latest URL points to a file that does not exist.
func files(t *testing.T, rel release) source {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "v"+version)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range rel {
		if err := os.WriteFile(filepath.Join(dir, name), body, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	u := "file://" + filepath.ToSlash(root)
	if !strings.HasPrefix(u, "file:///") {
		u = "file:///" + strings.TrimPrefix(u, "file://")
	}
	return source{base: u, latest: u + "/no-latest"}
}

// serve serves rel over HTTP under /download/v<version>/ and redirects
// /latest to /tag/v<version>, like GitHub. It skips the test where local
// ports cannot be opened (some sandboxes).
func serve(t *testing.T, rel release) source {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("cannot open a local port: %v", err)
	}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/latest":
			http.Redirect(w, r, "/tag/v"+version, http.StatusFound)
		case r.URL.Path == "/tag/v"+version:
			fmt.Fprint(w, "release page")
		case strings.HasPrefix(r.URL.Path, "/download/v"+version+"/"):
			body, ok := rel[strings.TrimPrefix(r.URL.Path, "/download/v"+version+"/")]
			if !ok {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write(body)
		default:
			http.NotFound(w, r)
		}
	}))
	srv.Listener = ln
	srv.Start()
	t.Cleanup(srv.Close)
	return source{base: srv.URL + "/download", latest: srv.URL + "/latest"}
}

type result struct {
	out  string
	err  error
	dir  string
	path string // the installed binary
}

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// run runs cmd with the install variables set, plus extra (KEY=VALUE).
func run(t *testing.T, src source, cmd *exec.Cmd, extra ...string) result {
	t.Helper()
	dir := t.TempDir()
	cmd.Env = append(os.Environ(),
		"HUGIN_CI_BASE_URL="+src.base,
		"HUGIN_CI_LATEST_URL="+src.latest,
		"HUGIN_CI_INSTALL_DIR="+dir,
	)
	cmd.Env = append(cmd.Env, extra...)
	out, err := cmd.CombinedOutput()
	bin := "hugin-ci"
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	return result{out: string(out), err: err, dir: dir, path: filepath.Join(dir, bin)}
}

func sh(t *testing.T) *exec.Cmd {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("install.sh is for macOS and Linux")
	}
	return exec.Command("sh", filepath.Join(repoRoot(t), "install.sh"))
}

func pwsh(t *testing.T) *exec.Cmd {
	t.Helper()
	if runtime.GOOS != "windows" {
		t.Skip("install.ps1 is for Windows")
	}
	shell, err := exec.LookPath("pwsh")
	if err != nil {
		if shell, err = exec.LookPath("powershell"); err != nil {
			t.Skip("no PowerShell")
		}
	}
	return exec.Command(shell, "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", filepath.Join(repoRoot(t), "install.ps1"))
}

func assertInstalled(t *testing.T, r result) {
	t.Helper()
	if r.err != nil {
		t.Fatalf("install failed: %v\n%s", r.err, r.out)
	}
	info, err := os.Stat(r.path)
	if err != nil {
		t.Fatalf("binary not installed: %v\n%s", err, r.out)
	}
	if runtime.GOOS != "windows" && info.Mode()&0o111 == 0 {
		t.Errorf("binary is not executable: %v", info.Mode())
	}
	for _, want := range []string{"hugin-ci install", "hugin-ci doctor"} {
		if !strings.Contains(r.out, want) {
			t.Errorf("output does not mention %q:\n%s", want, r.out)
		}
	}
}

func assertRefused(t *testing.T, r result, want string) {
	t.Helper()
	if r.err == nil {
		t.Fatalf("install succeeded, want a failure:\n%s", r.out)
	}
	if !strings.Contains(strings.ToLower(r.out), want) {
		t.Errorf("output does not mention %q:\n%s", want, r.out)
	}
	entries, _ := os.ReadDir(r.dir)
	if len(entries) != 0 {
		t.Errorf("install dir is not empty: %v", entries)
	}
}

func TestInstallSh_InstallsBinary(t *testing.T) {
	r := run(t, files(t, fakeRelease(t, true)), sh(t), "HUGIN_CI_VERSION="+version)
	assertInstalled(t, r)
}

func TestInstallSh_LatestFollowsRedirect(t *testing.T) {
	r := run(t, serve(t, fakeRelease(t, true)), sh(t))
	assertInstalled(t, r)
	if !strings.Contains(r.out, version) {
		t.Errorf("output does not name version %s:\n%s", version, r.out)
	}
}

func TestInstallSh_ChecksumMismatch(t *testing.T) {
	r := run(t, files(t, fakeRelease(t, false)), sh(t), "HUGIN_CI_VERSION="+version)
	assertRefused(t, r, "checksum")
}

func TestInstallSh_NoRelease(t *testing.T) {
	src := files(t, fakeRelease(t, true))
	// With no release, GitHub's latest page lands on the release list, not on a tag.
	list := filepath.Join(t.TempDir(), "releases")
	if err := os.WriteFile(list, []byte("no releases"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := run(t, src, sh(t), "HUGIN_CI_LATEST_URL=file://"+filepath.ToSlash(list))
	assertRefused(t, r, "no release")
}

func TestInstallSh_LatestUnreachable(t *testing.T) {
	src := files(t, fakeRelease(t, true)) // its latest URL names a file that does not exist
	r := run(t, src, sh(t))
	assertRefused(t, r, "could not reach")
	if strings.Contains(strings.ToLower(r.out), "no release") {
		t.Errorf("an unreachable lookup is reported as no release:\n%s", r.out)
	}
}

func TestInstallSh_NoCurl(t *testing.T) {
	cmd := sh(t)
	bin := t.TempDir()
	for _, tool := range []string{"sh", "uname", "tar", "gzip", "mkdir", "chmod", "mv", "rm", "shasum", "sha256sum", "awk", "mktemp", "cat"} {
		if p, err := exec.LookPath(tool); err == nil {
			if err := os.Symlink(p, filepath.Join(bin, tool)); err != nil {
				t.Fatal(err)
			}
		}
	}
	r := run(t, files(t, fakeRelease(t, true)), cmd, "HUGIN_CI_VERSION="+version, "PATH="+bin)
	assertRefused(t, r, "curl is needed")
}

func TestInstallSh_ShasumOnly(t *testing.T) {
	cmd := sh(t)
	// gzip: GNU tar runs it for -z; bsdtar does not need it.
	tools := []string{"sh", "uname", "tar", "gzip", "mkdir", "chmod", "mv", "rm", "curl", "shasum", "grep", "sed", "awk", "cat", "mktemp", "tr", "perl"}
	bin := t.TempDir()
	for _, tool := range tools {
		p, err := exec.LookPath(tool)
		if err != nil {
			if tool == "shasum" {
				t.Skip("no shasum on this machine")
			}
			continue
		}
		if err := os.Symlink(p, filepath.Join(bin, tool)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(bin, "sha256sum")); err == nil {
		t.Fatal("sha256sum must not be on the test PATH")
	}
	r := run(t, files(t, fakeRelease(t, true)), cmd, "HUGIN_CI_VERSION="+version, "PATH="+bin)
	assertInstalled(t, r)
}

func TestInstallSh_WarnsWhenNotOnPath(t *testing.T) {
	r := run(t, files(t, fakeRelease(t, true)), sh(t), "HUGIN_CI_VERSION="+version, "PATH=/usr/bin:/bin")
	assertInstalled(t, r)
	if !strings.Contains(r.out, r.dir) || !strings.Contains(r.out, "PATH") {
		t.Errorf("output does not warn that %s is not on PATH:\n%s", r.dir, r.out)
	}
}

func TestInstallPs1_InstallsBinary(t *testing.T) {
	r := run(t, serve(t, fakeRelease(t, true)), pwsh(t), "HUGIN_CI_VERSION="+version)
	assertInstalled(t, r)
}

func TestInstallPs1_ChecksumMismatch(t *testing.T) {
	r := run(t, serve(t, fakeRelease(t, false)), pwsh(t), "HUGIN_CI_VERSION="+version)
	assertRefused(t, r, "checksum")
}

func TestInstallPs1_LatestUnreachable(t *testing.T) {
	src := serve(t, fakeRelease(t, true))
	src.latest = "http://127.0.0.1:1/latest" // nothing listens on port 1
	r := run(t, src, pwsh(t))
	assertRefused(t, r, "could not reach")
}

// Run the way users run it, `irm … | iex`: the script must not leave its
// settings behind in the caller's session.
func TestInstallPs1_LeavesSessionAlone(t *testing.T) {
	src := serve(t, fakeRelease(t, true))
	cmd := pwsh(t)
	script := cmd.Args[len(cmd.Args)-1]
	cmd.Args = append(cmd.Args[:len(cmd.Args)-2], "-Command",
		"Invoke-Expression (Get-Content -Raw '"+script+"'); "+
			"Write-Output \"EAP=$ErrorActionPreference PP=$ProgressPreference FN=$([bool](Get-Command Stop-Install -ErrorAction SilentlyContinue))\"")
	r := run(t, src, cmd, "HUGIN_CI_VERSION="+version)
	assertInstalled(t, r)
	if !strings.Contains(r.out, "EAP=Continue PP=Continue FN=False") {
		t.Errorf("the session was changed by the script:\n%s", r.out)
	}
}

func TestInstallPs1_NoRelease(t *testing.T) {
	src := serve(t, fakeRelease(t, true))
	src.latest += "-none"
	r := run(t, src, pwsh(t))
	assertRefused(t, r, "no release")
}
