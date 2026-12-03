//go:build !windows

package servers

import "os/exec"

// setNewProcessGroup — no-op на Linux/macOS.
func setNewProcessGroup(cmd *exec.Cmd) {}
