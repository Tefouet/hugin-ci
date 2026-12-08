package paths

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestUserDirectories(t *testing.T) {
	home, data, config := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_DATA_HOME", data)
	t.Setenv("LOCALAPPDATA", data)
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("APPDATA", config)
	want := filepath.Join(data, "hugin-ci")
	if runtime.GOOS == "darwin" || runtime.GOOS == "ios" {
		want = filepath.Join(home, "Library", "Application Support", "hugin-ci")
	}
	if got, err := DataDir(); err != nil || got != want {
		t.Fatalf("DataDir = %q, %v; want %q", got, err, want)
	}
	want, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := ConfigDir(); err != nil || got != want {
		t.Fatalf("ConfigDir = %q, %v; want %q", got, err, want)
	}
}
