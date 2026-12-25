package sandbox

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func inFlatpak() bool {
	_, err := os.Stat("/.flatpak-info")
	return err == nil
}

// Available — чи є bubblewrap і чи дозволяє система створювати простори імен.
func Available() error {
	if inFlatpak() {
		return fmt.Errorf("%w: у версії Flatpak пісочниця ще не підтримується", ErrUnavailable)
	}
	bwrap, err := exec.LookPath("bwrap")
	if err != nil {
		return fmt.Errorf("%w: встановіть пакет bubblewrap", ErrUnavailable)
	}
	cmd := exec.Command(bwrap, "--ro-bind", "/", "/", "--unshare-pid", "--", "/bin/sh", "-c", "exit 0")
	timer := time.AfterFunc(5*time.Second, func() { _ = cmd.Process.Kill() })
	defer timer.Stop()
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%w: %s", ErrUnavailable, strings.TrimSpace(string(out)))
	}
	return nil
}

// Setup на Linux не потрібен.
func Setup(Spec) ([]string, bool, error) { return nil, false, nil }
func SetupElevated([]string) error       { return nil }
func Release([]string) error             { return nil }

// Start запускає процес у bubblewrap. Лаунчер можна закрити — гра працюватиме далі.
func Start(s Spec) (*os.Process, error) {
	bwrap, err := exec.LookPath("bwrap")
	if err != nil {
		return nil, ErrUnavailable
	}
	if s.Home == "" {
		return nil, errors.New("не вказано домашню теку пісочниці")
	}
	if err := os.MkdirAll(s.Home, 0o700); err != nil {
		return nil, err
	}
	env := map[string]string{}
	for _, kv := range s.Env {
		if k, v, ok := strings.Cut(kv, "="); ok {
			env[k] = v
		}
	}
	cmd := exec.Command(bwrap, bwrapArgs(s, env, func(p string) bool { _, err := os.Stat(p); return err == nil })...)
	cmd.Dir = "/"
	cmd.Env = s.Env
	cmd.Stdout, cmd.Stderr = s.Log, s.Log
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd.Process, nil
}

func bwrapArgs(s Spec, env map[string]string, exists func(string) bool) []string {
	a := []string{"--unshare-user", "--unshare-pid", "--unshare-ipc", "--unshare-uts", "--unshare-cgroup-try", "--new-session"}
	if !s.Network {
		a = append(a, "--unshare-net")
	}
	try := func(flag string, paths ...string) {
		for _, p := range paths {
			if p != "" && exists(p) {
				a = append(a, flag, p, p)
			}
		}
	}
	// Система: програми, бібліотеки, шрифти, драйвери. З /etc — лише те, що потрібно мережі, часу й графіці.
	try("--ro-bind", "/usr", "/opt", "/nix", "/gnu", "/run/current-system", "/run/opengl-driver", "/run/opengl-driver-32")
	for _, d := range []string{"/bin", "/sbin", "/lib", "/lib32", "/lib64", "/libx32"} {
		try("--ro-bind", d)
	}
	try("--ro-bind", "/etc/ld.so.cache", "/etc/ld.so.conf", "/etc/ld.so.conf.d", "/etc/alternatives", "/etc/resolv.conf", "/etc/hosts", "/etc/nsswitch.conf",
		"/etc/host.conf", "/etc/gai.conf", "/etc/ssl", "/etc/pki", "/etc/ca-certificates", "/etc/crypto-policies", "/etc/localtime", "/etc/timezone", "/etc/fonts",
		"/etc/glvnd", "/etc/vulkan", "/etc/drirc", "/etc/OpenCL", "/etc/pulse", "/etc/pipewire", "/etc/alsa", "/etc/asound.conf", "/etc/java",
		"/etc/machine-id", "/etc/passwd", "/etc/group", "/etc/static", "/run/systemd/resolve", "/run/NetworkManager/resolv.conf")
	a = append(a, "--proc", "/proc", "--dev", "/dev", "--tmpfs", "/tmp", "--dir", "/var")
	try("--dev-bind", "/dev/dri", "/dev/snd", "/dev/input", "/dev/shm", "/dev/nvidia0", "/dev/nvidia1", "/dev/nvidiactl", "/dev/nvidia-modeset", "/dev/nvidia-uvm", "/dev/nvidia-uvm-tools", "/dev/nvidia-caps", "/dev/kfd")
	try("--ro-bind", "/sys/dev", "/sys/devices", "/sys/bus", "/sys/class", "/sys/module", "/run/udev")

	// Вікно і звук: лише потрібні сокети, а не вся тека сеансу (там шини D-Bus і сховище паролів).
	if d := env["DISPLAY"]; d != "" {
		num, _, _ := strings.Cut(d[strings.LastIndex(d, ":")+1:], ".")
		if _, err := strconv.Atoi(num); err == nil {
			try("--ro-bind", "/tmp/.X11-unix/X"+num)
		}
		try("--ro-bind", env["XAUTHORITY"])
	}
	if rt := env["XDG_RUNTIME_DIR"]; rt != "" {
		a = append(a, "--perms", "0700", "--dir", rt)
		if w := env["WAYLAND_DISPLAY"]; w != "" {
			if !filepath.IsAbs(w) {
				w = filepath.Join(rt, w)
			}
			try("--ro-bind", w)
		}
		try("--ro-bind", filepath.Join(rt, "pulse", "native"), filepath.Join(rt, "pipewire-0"))
	}

	a = append(a, "--bind", s.Home, s.Home)
	for _, p := range existing(s.ReadOnly) {
		a = append(a, "--ro-bind", p, p)
	}
	for _, p := range existing(s.ReadWrite) {
		a = append(a, "--bind", p, p)
	}
	a = append(a, "--setenv", "HOME", s.Home, "--setenv", "XDG_DATA_HOME", s.Home+"/.local/share", "--setenv", "XDG_CONFIG_HOME", s.Home+"/.config",
		"--setenv", "XDG_CACHE_HOME", s.Home+"/.cache", "--setenv", "TMPDIR", "/tmp", "--chdir", s.Dir, "--", s.Exe)
	return append(a, s.Args...)
}
