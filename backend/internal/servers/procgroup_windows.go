//go:build windows

package servers

import (
	"os/exec"
	"syscall"
)

// setNewProcessGroup ставить CREATE_NEW_PROCESS_GROUP для дочірнього java-процесу сервера.
func setNewProcessGroup(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= syscall.CREATE_NEW_PROCESS_GROUP
}
