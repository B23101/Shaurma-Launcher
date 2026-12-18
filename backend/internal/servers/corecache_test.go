package servers

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeCore struct{ runs *atomic.Int32 }

func (fakeCore) installed(*Server) bool { return false }

func (f fakeCore) install(_ context.Context, srv *Server, _ string, on ServerInstallProgressFunc) (string, LaunchConfig, error) {
	f.runs.Add(1)
	on(ServerInstallProgress{Stage: "core", Percent: 10})
	time.Sleep(200 * time.Millisecond)
	if err := os.MkdirAll(filepath.Join(srv.Dir, "libraries"), 0755); err != nil {
		return "", LaunchConfig{}, err
	}
	for name, body := range map[string]string{"libraries/a.jar": "lib", "user_jvm_args.txt": "new", "forge-installer.jar": "x"} {
		if err := os.WriteFile(filepath.Join(srv.Dir, name), []byte(body), 0644); err != nil {
			return "", LaunchConfig{}, err
		}
	}
	return srv.LoaderVer, LaunchConfig{JarPath: "libraries/a.jar"}, nil
}

func TestCoreInstalledOnceForManyServers(t *testing.T) {
	SetCoreCacheDir(t.TempDir())
	defer SetCoreCacheDir("")
	var runs atomic.Int32
	install := func(dir string) {
		srv := &Server{Dir: dir, Core: CoreForge, MCVersion: "1.20.1", LoaderVer: "47.4.10"}
		_, cfg, err := installThroughCache(srv, fakeCore{&runs}, "java", func(ServerInstallProgress) {})
		if err != nil || cfg.JarPath != "libraries/a.jar" {
			t.Errorf("%v %+v", err, cfg)
		}
		if _, err := os.Stat(filepath.Join(dir, "libraries", "a.jar")); err != nil {
			t.Error(err)
		}
		if _, err := os.Stat(filepath.Join(dir, "forge-installer.jar")); err == nil {
			t.Error("інсталятор не має потрапляти в теку сервера")
		}
	}
	first, second, third := t.TempDir(), t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(third, "user_jvm_args.txt"), []byte("mine"), 0644); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for _, dir := range []string{first, second} {
		wg.Add(1)
		go func() { defer wg.Done(); install(dir) }()
	}
	wg.Wait()
	install(third)
	if runs.Load() != 1 {
		t.Fatalf("runs = %d", runs.Load())
	}
	if b, _ := os.ReadFile(filepath.Join(third, "user_jvm_args.txt")); string(b) != "mine" {
		t.Fatalf("перезаписано налаштування: %q", b)
	}
}
