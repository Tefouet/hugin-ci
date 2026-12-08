package act

import (
	"os/exec"
	"time"
)

func prepareProcess(cmd *exec.Cmd) {
	// Descendants can retain output handles after the process is killed.
	cmd.WaitDelay = time.Second
}

func stopProcess(cmd *exec.Cmd) { _ = cmd.Process.Kill() }
