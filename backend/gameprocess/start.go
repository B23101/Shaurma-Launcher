// Package gameprocess starts game clients and local servers with file-backed I/O.
package gameprocess

import (
	"os"
	"os/exec"
	"sync/atomic"
)

// HelperAvailable is supplied by the host shell during backend initialization.
var HelperAvailable atomic.Bool

func Start(cmd *exec.Cmd, input, log *os.File) (*os.Process, error) {
	if cmd.Err != nil {
		return nil, cmd.Err
	}
	if input == nil {
		null, err := os.Open(os.DevNull)
		if err != nil {
			return nil, err
		}
		defer null.Close()
		input = null
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = input, log, log
	if HelperAvailable.Load() {
		return startSeparate(cmd, input, log)
	}
	return startDirect(cmd)
}

// All three streams are files, so exec.Cmd has no I/O pumps to wait for.
func startDirect(cmd *exec.Cmd) (*os.Process, error) {
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	proc := cmd.Process
	cmd.Process = nil
	return proc, nil
}
