//go:build windows

package checks

import (
	"os/exec"
	"syscall"
)

// killTree is a no-op on windows: the default cancellation kills the process.
func killTree(cmd *exec.Cmd) {}

// shellCommand runs a user command line through cmd.exe. The command line is
// set raw (SysProcAttr.CmdLine): Go's argument escaping follows
// CommandLineToArgv rules, which cmd.exe does not parse, and would mangle
// quotes in the entry.
func shellCommand(entry string) (string, []string, func(*exec.Cmd)) {
	return "cmd", nil, func(cmd *exec.Cmd) {
		if cmd.SysProcAttr == nil {
			cmd.SysProcAttr = &syscall.SysProcAttr{}
		}
		cmd.SysProcAttr.CmdLine = windowsCmdLine(entry)
	}
}
