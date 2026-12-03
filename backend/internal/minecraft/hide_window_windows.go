//go:build windows

package minecraft

import (
	"os/exec"
	"syscall"
)

// hideConsoleWindow — Windows-реалізація.
func hideConsoleWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: 0x08000000,
	}
}
