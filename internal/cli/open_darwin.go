package cli

import "os/exec"

// openWithOS opens p with the default application.
func openWithOS(p string) error { return exec.Command("open", p).Start() }
