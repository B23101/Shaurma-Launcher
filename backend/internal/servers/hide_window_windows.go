//go:build windows

package servers

import (
	"os/exec"
	"syscall"
)

// hideConsoleWindow приховує консольне вікно для допоміжних процесів.
func hideConsoleWindow(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= 0x08000000
}
