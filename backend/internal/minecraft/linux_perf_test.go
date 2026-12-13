package minecraft

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestFindSystemLibraryFromLDPath(t *testing.T) {
	dir := t.TempDir()
	lib := filepath.Join(dir, "libglfw.so.3")
	os.WriteFile(lib, []byte("x"), 0o644)
	t.Setenv("LD_LIBRARY_PATH", dir)
	got := findSystemLibrary("libglfw.so.3")
	if want, _ := filepath.EvalSymlinks(lib); got != want {
		t.Fatalf("отримали %q, очікували %q", got, want)
	}
	if findSystemLibrary("libnope-shaurma.so.9") != "" {
		t.Fatal("неіснуюча бібліотека знайдена")
	}
}

func TestFindMangoHudFromManifest(t *testing.T) {
	layers := t.TempDir()
	libDir := t.TempDir()
	main := filepath.Join(libDir, "libMangoHud.so")
	opengl := filepath.Join(libDir, "libMangoHud_opengl.so")
	os.WriteFile(main, []byte("x"), 0o644)
	os.WriteFile(opengl, []byte("x"), 0o644)
	manifest := `{"layer":{"name":"VK_LAYER_MANGOHUD_overlay","library_path":"` + filepath.ToSlash(main) + `"}}`
	arch := "x86_64"
	if runtime.GOARCH == "arm64" {
		arch = "aarch64"
	}
	os.WriteFile(filepath.Join(layers, "MangoHud."+arch+".json"), []byte(manifest), 0o644)
	t.Setenv("VK_LAYER_PATH", layers)

	lib := findMangoHudLibrary()
	if filepath.Clean(lib) != filepath.Clean(main) {
		t.Fatalf("library_path: %q", lib)
	}
	pre := mangoHudPreload(lib)
	if len(pre) != 2 || filepath.Clean(pre[0]) != filepath.Clean(opengl) || filepath.Clean(pre[1]) != filepath.Clean(main) {
		t.Fatalf("LD_PRELOAD: %v", pre)
	}
	if got := mangoHudPreload("/usr/$LIB/mangohud/libMangoHud.so"); len(got) != 1 || !strings.Contains(got[0], "$LIB") {
		t.Fatalf("шлях з $LIB має лишитись для ld.so: %v", got)
	}
}

func TestPrepareLinuxPerfOnlyOnLinux(t *testing.T) {
	s := prepareLinuxPerf(LinuxPerf{Zink: true}, nil)
	if runtime.GOOS != "linux" {
		if len(s.env) != 0 {
			t.Fatal("на не-Linux перемикачі мають ігноруватись")
		}
		return
	}
	if strings.Join(s.env, " ") != "MESA_LOADER_DRIVER_OVERRIDE=zink GALLIUM_DRIVER=zink" {
		t.Fatalf("Zink: %v", s.env)
	}
}
