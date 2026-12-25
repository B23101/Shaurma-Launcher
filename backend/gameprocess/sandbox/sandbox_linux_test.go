package sandbox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBwrapArgs(t *testing.T) {
	pack := t.TempDir()
	all := func(string) bool { return true }
	s := Spec{Exe: "/java", Args: []string{"-version"}, Dir: pack, Home: "/sbhome", ReadWrite: []string{pack}}
	got := strings.Join(bwrapArgs(s, map[string]string{"DISPLAY": ":1.0", "XDG_RUNTIME_DIR": "/run/user/1", "WAYLAND_DISPLAY": "wayland-0"}, all), " ")
	for _, want := range []string{"--unshare-net", "--bind " + pack, "/tmp/.X11-unix/X1", "/run/user/1/wayland-0", "--setenv HOME /sbhome", "-- /java -version"} {
		if !strings.Contains(got, want) {
			t.Errorf("немає %q", want)
		}
	}
	for _, bad := range []string{"--bind / ", "--ro-bind / ", "--ro-bind /etc ", "--ro-bind /home", "/run/user/1/bus", "docker.sock"} {
		if strings.Contains(got, bad) {
			t.Errorf("зайвий доступ: %q", bad)
		}
	}
	s.Network = true
	if strings.Contains(strings.Join(bwrapArgs(s, nil, all), " "), "--unshare-net") {
		t.Error("мережу вимкнено")
	}
}

func TestSandboxHidesHome(t *testing.T) {
	if err := Available(); err != nil {
		t.Skip(err)
	}
	root := t.TempDir()
	pack, secret := filepath.Join(root, "pack"), filepath.Join(root, "secret")
	os.MkdirAll(pack, 0o755)
	os.WriteFile(secret, []byte("x"), 0o644)
	log, _ := os.Create(filepath.Join(root, "log"))
	p, err := Start(Spec{Exe: "/bin/sh", Args: []string{"-c", "echo ok > file; cat " + secret + " && echo LEAK; true"}, Dir: pack, Home: filepath.Join(root, "home"),
		Env: FilterEnv(os.Environ(), nil), ReadWrite: []string{pack}, Log: log})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Wait(); err != nil {
		t.Fatal(err)
	}
	out, _ := os.ReadFile(filepath.Join(root, "log"))
	if strings.Contains(string(out), "LEAK") {
		t.Fatal("файл поза пісочницею прочитано")
	}
	if _, err := os.Stat(filepath.Join(pack, "file")); err != nil {
		t.Fatalf("запис у теку збірки не працює: %s", out)
	}
}
