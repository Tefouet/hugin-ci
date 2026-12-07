//go:build !windows

package cli

import (
	"errors"
	"syscall"
)

// pidAlive reports whether a process with this PID exists. EPERM means it
// exists but belongs to someone else. A reused PID reads as alive.
func pidAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
