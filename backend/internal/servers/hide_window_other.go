//go:build !windows

package servers

import "os/exec"

// hideConsoleWindow — no-op на Linux/macOS.
func hideConsoleWindow(cmd *exec.Cmd) {}
