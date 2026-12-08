package cli

import (
	"os"

	"golang.org/x/sys/windows"
)

func termInfo(f *os.File) (tty bool, width int) {
	h := windows.Handle(f.Fd())
	var info windows.ConsoleScreenBufferInfo
	var mode uint32
	if windows.GetConsoleScreenBufferInfo(h, &info) != nil || windows.GetConsoleMode(h, &mode) != nil {
		return false, 80
	}
	const vt = windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING
	if mode&vt == 0 && windows.SetConsoleMode(h, mode|vt) != nil {
		return false, 80
	}
	return true, int(info.Window.Right) - int(info.Window.Left) + 1
}

// Save the VT bit before termInfo enables it. The console is shared with
// the parent shell, so leave unrelated settings alone when restoring it.
func saveTermMode(f *os.File) func() {
	h := windows.Handle(f.Fd())
	var initial uint32
	const vt = windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING
	if windows.GetConsoleMode(h, &initial) != nil || initial&vt != 0 {
		return func() {}
	}
	return func() {
		var mode uint32
		if windows.GetConsoleMode(h, &mode) == nil && mode&vt != 0 {
			_ = windows.SetConsoleMode(h, mode&^vt)
		}
	}
}
