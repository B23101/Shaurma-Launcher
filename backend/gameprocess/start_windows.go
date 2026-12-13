package gameprocess

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"syscall"
	"time"
)

const helperFlag = "--shaurma-start-runtime"
const createNoWindow = 0x08000000

type launchRequest struct {
	Path, Dir string
	Args, Env []string
	Input     syscall.Handle
	Flags     uint32
}

type launchReply struct {
	PID   int
	Error string
}

// The short-lived shell starts the runtime and exits once the launcher owns a
// handle to it. No persistent launcher process is its immediate parent.
func startSeparate(cmd *exec.Cmd, stdin, log *os.File) (*os.Process, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	self, err := syscall.GetCurrentProcess()
	if err != nil {
		return nil, err
	}
	var input syscall.Handle
	err = syscall.DuplicateHandle(self, syscall.Handle(stdin.Fd()), self, &input, 0, true, syscall.DUPLICATE_SAME_ACCESS)
	runtime.KeepAlive(stdin)
	if err != nil {
		return nil, err
	}
	defer syscall.CloseHandle(input)

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	helper := exec.CommandContext(ctx, exe, helperFlag)
	helper.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow, AdditionalInheritedHandles: []syscall.Handle{input}}
	helper.Stderr = log
	request, err := helper.StdinPipe()
	if err != nil {
		return nil, err
	}
	defer request.Close()
	reply, err := helper.StdoutPipe()
	if err != nil {
		return nil, err
	}
	defer reply.Close()
	if err := helper.Start(); err != nil {
		return nil, err
	}
	defer func() {
		request.Close()
		helper.Wait()
	}()
	req := launchRequest{Path: cmd.Path, Args: cmd.Args, Dir: cmd.Dir, Env: cmd.Environ(), Input: input}
	if cmd.SysProcAttr != nil {
		req.Flags = cmd.SysProcAttr.CreationFlags
	}
	if err := json.NewEncoder(request).Encode(req); err != nil {
		return nil, err
	}
	var result launchReply
	if err := json.NewDecoder(reply).Decode(&result); err != nil {
		return nil, fmt.Errorf("runtime launch reply: %w", err)
	}
	if result.Error != "" {
		return nil, fmt.Errorf("runtime launch: %s", result.Error)
	}
	proc, err := os.FindProcess(result.PID)
	if err != nil {
		return nil, err
	}
	if err := json.NewEncoder(request).Encode(true); err != nil {
		proc.Release()
		return nil, err
	}
	return proc, nil
}

func HandleHelper() {
	if len(os.Args) == 2 && os.Args[1] == helperFlag {
		os.Exit(runHelper())
	}
}

func runHelper() int {
	var req launchRequest
	control := json.NewDecoder(os.Stdin)
	if err := control.Decode(&req); err != nil {
		return 1
	}
	input := os.NewFile(uintptr(req.Input), "runtime stdin")
	if input == nil {
		return 1
	}
	defer input.Close()
	proc, err := startDirect(&exec.Cmd{
		Path: req.Path, Args: req.Args, Dir: req.Dir, Env: req.Env,
		Stdin: input, Stdout: os.Stderr, Stderr: os.Stderr,
		SysProcAttr: &syscall.SysProcAttr{CreationFlags: req.Flags},
	})
	out := json.NewEncoder(os.Stdout)
	if err != nil {
		out.Encode(launchReply{Error: err.Error()})
		return 1
	}
	defer proc.Release()
	var ack bool
	if err := out.Encode(launchReply{PID: proc.Pid}); err == nil {
		if err := control.Decode(&ack); err == nil && ack {
			return 0
		}
	}
	proc.Kill()
	return 1
}
