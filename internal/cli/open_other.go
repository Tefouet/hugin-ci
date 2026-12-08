//go:build !darwin && !windows

package cli

import "os/exec"

// openWithOS opens p with the desktop's default application.
func openWithOS(p string) error { return exec.Command("xdg-open", p).Start() }
