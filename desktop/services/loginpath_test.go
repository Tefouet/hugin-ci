package services

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
	"time"
)

func TestCLIPathOrder(t *testing.T) {
	override := filepath.Join(t.TempDir(), "cli")
	found := filepath.Join(t.TempDir(), "hugin-ci")
	look := func(name string) (string, error) {
		if name != "hugin-ci" {
			t.Fatalf("lookup %q", name)
		}
		return found, nil
	}
	if got := CLIPath(override, nil); got != override {
		t.Fatalf("override = %q", got)
	}
	if got := CLIPath("relative", look); got != found {
		t.Fatalf("lookup = %q", got)
	}
	if got := CLIPath("", func(string) (string, error) { return "", exec.ErrNotFound }); got != "" {
		t.Fatalf("missing = %q", got)
	}
}

func TestChildEnvFallback(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix fallback paths")
	}
	base := []string{"A=b", "PATH=/bin:/usr/local/bin"}
	want := []string{"A=b", "PATH=/bin:/usr/local/bin:/opt/homebrew/bin:/home/me/go/bin:/home/me/.cargo/bin:/home/me/.local/bin"}
	if got := ChildEnv(base, "", false, "/home/me"); !reflect.DeepEqual(got, want) {
		t.Fatalf("fallback = %v", got)
	}
	// A login PATH replaces the inherited one and keeps its order; the install
	// directories it lacks still come last (a login shell skips ~/.zshrc).
	login := []string{"A=b", "PATH=/login/bin:/opt/homebrew/bin:/usr/local/bin:/home/me/go/bin:/home/me/.cargo/bin:/home/me/.local/bin"}
	if got := ChildEnv(base, "/login/bin", true, "/home/me"); !reflect.DeepEqual(got, login) {
		t.Fatalf("login = %v", got)
	}
	// Directories the login PATH already lists keep their place.
	if got := ChildEnv(base, "/home/me/go/bin:/login/bin", true, "/home/me"); !reflect.DeepEqual(got,
		[]string{"A=b", "PATH=/home/me/go/bin:/login/bin:/opt/homebrew/bin:/usr/local/bin:/home/me/.cargo/bin:/home/me/.local/bin"}) {
		t.Fatalf("login with go/bin = %v", got)
	}
	if base[1] != "PATH=/bin:/usr/local/bin" {
		t.Fatal("mutated base environment")
	}
}

func TestLoginPATH(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix shell")
	}
	shell := filepath.Join(t.TempDir(), "shell")
	if err := os.WriteFile(shell, []byte("#!/bin/sh\n[ \"$1\" = -l ] && [ \"$2\" = -c ] || exit 2\nPATH='/login path/bin'\neval \"$3\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if got, ok := LoginPATH(shell, 10*time.Second); !ok || got != "/login path/bin" {
		t.Fatalf("path=%q, ok=%v", got, ok)
	}
	if err := os.WriteFile(shell, []byte("#!/bin/sh\nexec sleep 10\n"), 0700); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if _, ok := LoginPATH(shell, 50*time.Millisecond); ok || time.Since(start) >= 10*time.Second {
		t.Fatal("login shell timeout not enforced")
	}
}
