package gameprocess

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	HandleHelper()
	if len(os.Args) == 3 && os.Args[1] == "--runtime-test" {
		wd, _ := os.Getwd()
		fmt.Fprintln(os.Stdout, os.Getppid())
		fmt.Fprintln(os.Stdout, wd)
		fmt.Fprintln(os.Stderr, os.Args[2], os.Getenv("RUNTIME_TEST"))
		scanner := bufio.NewScanner(os.Stdin)
		if scanner.Scan() && scanner.Text() == "stop" {
			os.Exit(7)
		}
		os.Exit(1)
	}
	os.Exit(m.Run())
}

func TestSeparateRuntime(t *testing.T) {
	HelperAvailable.Store(true)
	defer HelperAvailable.Store(false)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	input, commands, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer input.Close()
	defer commands.Close()
	log, err := os.Create(filepath.Join(dir, "console.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	cmd := exec.Command(exe, "--runtime-test", "Збірка з пробілами")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "RUNTIME_TEST=ok")
	proc, err := Start(cmd, input, log)
	if err != nil {
		t.Fatal(err)
	}
	defer proc.Kill()
	if _, err := fmt.Fprintln(commands, "stop"); err != nil {
		t.Fatal(err)
	}
	done := make(chan int, 1)
	go func() {
		state, err := proc.Wait()
		if err != nil {
			done <- -1
			return
		}
		done <- state.ExitCode()
	}()
	select {
	case code := <-done:
		if code != 7 {
			t.Fatalf("runtime exit code %d", code)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("runtime did not receive stop")
	}
	content, err := os.ReadFile(log.Name())
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(content)), "\n")
	if len(lines) != 3 || !strings.EqualFold(lines[1], dir) || lines[2] != "Збірка з пробілами ok" {
		t.Fatalf("unexpected console log %q", content)
	}
	parent, err := strconv.Atoi(lines[0])
	if err != nil || parent <= 0 || parent == os.Getpid() {
		t.Fatalf("unexpected runtime parent %q", lines[0])
	}
	if handle, err := syscall.OpenProcess(syscall.SYNCHRONIZE, false, uint32(parent)); err == nil {
		defer syscall.CloseHandle(handle)
		if status, err := syscall.WaitForSingleObject(handle, 0); err != nil || status != syscall.WAIT_OBJECT_0 {
			t.Fatal("launch helper still running")
		}
	}
}
