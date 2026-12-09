package services

import (
	"os"
	"path/filepath"
	"testing"
)

// TestMain keeps the tests away from the real user config: the user config
// dir is an empty temporary one unless a test sets its own.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "hugin-ci-config")
	if err != nil {
		panic(err)
	}
	userConfigDir = func() (string, error) { return dir, nil }
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// downloadsOff gives the test a user config with tools.download: false.
func downloadsOff(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "hugin-ci"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "hugin-ci", "config.yml"), []byte("tools:\n  download: false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	saved := userConfigDir
	t.Cleanup(func() { userConfigDir = saved })
	userConfigDir = func() (string, error) { return dir, nil }
}
