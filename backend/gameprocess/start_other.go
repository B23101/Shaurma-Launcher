//go:build !windows

package gameprocess

import (
	"os"
	"os/exec"
)

func HandleHelper() {}

func startSeparate(cmd *exec.Cmd, _, _ *os.File) (*os.Process, error) {
	return startDirect(cmd)
}
