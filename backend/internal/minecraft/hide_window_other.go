//go:build !windows

package minecraft

import "os/exec"

// hideConsoleWindow — no-op на Linux/macOS.
func hideConsoleWindow(cmd *exec.Cmd) {}
