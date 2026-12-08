//go:build !windows

package cli

import (
	"os"

	"golang.org/x/sys/unix"
)

func termInfo(f *os.File) (tty bool, width int) {
	size, err := unix.IoctlGetWinsize(int(f.Fd()), unix.TIOCGWINSZ)
	if err != nil {
		return false, 80
	}
	if size.Col == 0 {
		return true, 80
	}
	return true, int(size.Col)
}

// The Unix size query leaves the terminal mode unchanged.
func saveTermMode(*os.File) func() { return func() {} }
