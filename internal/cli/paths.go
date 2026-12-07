package cli

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"

	"github.com/Tefouet/hugin-ci/internal/i18n"
)

// DataDir returns the hugin-ci data directory (history, logs, fallback
// hooks): ~/Library/Application Support/hugin-ci on macOS,
// %LOCALAPPDATA%\hugin-ci on Windows, $XDG_DATA_HOME/hugin-ci (default
// ~/.local/share/hugin-ci) elsewhere.
func DataDir() (string, error) {
	switch runtime.GOOS {
	case "windows":
		dir := os.Getenv("LOCALAPPDATA")
		if dir == "" {
			return "", errors.New(i18n.T("paths.err.localappdata"))
		}
		return filepath.Join(dir, "hugin-ci"), nil
	case "darwin", "ios":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, "Library", "Application Support", "hugin-ci"), nil
	default:
		if dir := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(dir) {
			return filepath.Join(dir, "hugin-ci"), nil
		}
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, ".local", "share", "hugin-ci"), nil
	}
}

// ConfigDir returns the OS user configuration directory, without the
// "hugin-ci" part: config.Load appends "hugin-ci/config.yml" itself.
func ConfigDir() (string, error) {
	return os.UserConfigDir()
}

// configDirOrEmpty returns ConfigDir, or "" (skip the user layer) on error.
func configDirOrEmpty() string {
	dir, err := ConfigDir()
	if err != nil {
		return ""
	}
	return dir
}

// executable returns the running hugin-ci binary as the OS reports it,
// without resolving symlinks: a package manager's stable symlink (e.g.
// /opt/homebrew/bin/hugin-ci) keeps working across upgrades, whereas its
// versioned target disappears. If the binary moves, run install again
// (doctor reports a missing executable).
func executable() (string, error) {
	return os.Executable()
}
