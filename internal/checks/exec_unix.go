//go:build !windows

package checks

import (
	"os/exec"
	"syscall"
)

// killTree puts the command in its own process group and kills the whole
// group on cancellation, so child processes do not outlive a timeout.
func killTree(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}

// shellCommand runs a user command line through sh -c.
func shellCommand(entry string) (string, []string, func(*exec.Cmd)) {
	return "sh", []string{"-c", entry}, nil
}
