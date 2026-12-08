//go:build !windows

package act

import (
	"os/exec"
	"syscall"
	"time"
)

func prepareProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func stopProcess(cmd *exec.Cmd) {
	group := -cmd.Process.Pid
	if syscall.Kill(group, syscall.SIGINT) == syscall.ESRCH {
		return
	}
	// The leader may exit on SIGINT while a descendant keeps running, even
	// after closing its inherited output. Check the group until the deadline.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if syscall.Kill(group, 0) == syscall.ESRCH {
			return
		}
		time.Sleep(min(25*time.Millisecond, time.Until(deadline)))
	}
	_ = syscall.Kill(group, syscall.SIGKILL)
}
