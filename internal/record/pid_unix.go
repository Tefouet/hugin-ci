//go:build !windows

package record

import (
	"errors"
	"syscall"
)

// PIDAlive reports whether a process with this PID exists. EPERM means it
// exists but belongs to someone else. A reused PID reads as alive.
func PIDAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
