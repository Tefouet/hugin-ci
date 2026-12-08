package cli

import "os/exec"

// openWithOS opens p with the default application.
func openWithOS(p string) error {
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", p).Start()
}
