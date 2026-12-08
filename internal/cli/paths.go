package cli

import (
	"os"

	"github.com/Tefouet/hugin-ci/internal/paths"
)

// DataDir returns the shared hugin-ci data directory.
func DataDir() (string, error) { return paths.DataDir() }

// ConfigDir returns the OS user configuration directory.
func ConfigDir() (string, error) { return paths.ConfigDir() }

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
