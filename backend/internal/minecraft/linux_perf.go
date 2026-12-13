package minecraft

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// LinuxPerf — перемикачі продуктивності й сумісності гри на Linux (на інших ОС ігноруються).
type LinuxPerf struct {
	GameMode     bool
	MangoHud     bool
	Zink         bool
	SystemGLFW   bool
	SystemOpenAL bool
}

func (p LinuxPerf) any() bool {
	return p.GameMode || p.MangoHud || p.Zink || p.SystemGLFW || p.SystemOpenAL
}

// linuxPerfSetup — що додати до запуску гри для обраних перемикачів.
type linuxPerfSetup struct {
	env      []string
	jvmArgs  []string
	notes    []string // що увімкнено (для консолі)
	warnings []string // що увімкнути не вдалося
}

// prepareLinuxPerf готує змінні середовища й JVM-аргументи. env — уже зібране середовище гри (для LD_PRELOAD).
func prepareLinuxPerf(p LinuxPerf, env []string) linuxPerfSetup {
	var s linuxPerfSetup
	if runtime.GOOS != "linux" || !p.any() {
		return s
	}
	if p.Zink {
		s.env = append(s.env, "MESA_LOADER_DRIVER_OVERRIDE=zink", "GALLIUM_DRIVER=zink")
		s.notes = append(s.notes, "Zink (OpenGL через Vulkan)")
	}
	if p.MangoHud {
		if libs := mangoHudPreload(findMangoHudLibrary()); len(libs) > 0 {
			preload := libs
			if cur := envValue(env, "LD_PRELOAD"); cur != "" {
				preload = append(strings.Split(cur, ":"), libs...)
			}
			s.env = append(s.env, "LD_PRELOAD="+strings.Join(preload, ":"), "MANGOHUD=1", "MANGOHUD_DLSYM=1")
			s.notes = append(s.notes, "MangoHud")
		} else {
			s.warnings = append(s.warnings, "MangoHud не знайдено: встановіть MangoHud (у Flatpak — розширення org.freedesktop.Platform.VulkanLayer.MangoHud)")
		}
	}
	if p.SystemGLFW {
		if lib := findSystemLibrary("libglfw.so.3"); lib != "" {
			s.jvmArgs = append(s.jvmArgs, "-Dorg.lwjgl.glfw.libname="+lib)
			s.notes = append(s.notes, "системна GLFW ("+lib+")")
		} else {
			s.warnings = append(s.warnings, "Системну GLFW (libglfw.so.3) не знайдено — гра використає вбудовану")
		}
	}
	if p.SystemOpenAL {
		if lib := findSystemLibrary("libopenal.so.1"); lib != "" {
			s.jvmArgs = append(s.jvmArgs, "-Dorg.lwjgl.openal.libname="+lib)
			s.notes = append(s.notes, "системна OpenAL ("+lib+")")
		} else {
			s.warnings = append(s.warnings, "Системну OpenAL (libopenal.so.1) не знайдено — гра використає вбудовану")
		}
	}
	return s
}

func envValue(env []string, key string) string {
	for i := len(env) - 1; i >= 0; i-- {
		if k, v, ok := strings.Cut(env[i], "="); ok && k == key {
			return v
		}
	}
	return ""
}

// linuxArchDirs — каталоги бібліотек для поточної архітектури (Debian/Ubuntu multiarch, Fedora/Arch, Flatpak).
func linuxArchDirs() []string {
	triplet := "x86_64-linux-gnu"
	switch runtime.GOARCH {
	case "arm64":
		triplet = "aarch64-linux-gnu"
	case "386":
		triplet = "i386-linux-gnu"
	}
	return []string{
		"/usr/lib/" + triplet, "/lib/" + triplet,
		"/usr/lib64", "/lib64", "/usr/lib", "/lib",
		"/usr/local/lib", "/usr/local/lib64",
		"/app/lib", "/run/host/usr/lib/" + triplet, "/run/host/usr/lib64",
	}
}

var libSearchDirs = func() []string {
	var dirs []string
	for _, d := range filepath.SplitList(os.Getenv("LD_LIBRARY_PATH")) {
		if d = strings.TrimSpace(d); d != "" {
			dirs = append(dirs, d)
		}
	}
	return append(dirs, linuxArchDirs()...)
}

// findSystemLibrary шукає спільну бібліотеку в стандартних каталогах; повертає абсолютний шлях або "".
func findSystemLibrary(name string) string {
	for _, d := range libSearchDirs() {
		p := filepath.Join(d, name)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			if real, err := filepath.EvalSymlinks(p); err == nil {
				return real
			}
			return p
		}
	}
	return ""
}

// mangoHudLayerDirs — де шукати маніфест Vulkan-шару MangoHud (той самий порядок, що й у завантажувача Vulkan).
func mangoHudLayerDirs() []string {
	home, _ := os.UserHomeDir()
	var dirs []string
	if v := os.Getenv("VK_LAYER_PATH"); v != "" {
		dirs = append(dirs, filepath.SplitList(v)...)
	}
	dataDirs := os.Getenv("XDG_DATA_DIRS")
	if dataDirs == "" {
		dataDirs = "/usr/local/share:/usr/share"
	}
	for _, d := range filepath.SplitList(dataDirs) {
		dirs = append(dirs, filepath.Join(d, "vulkan", "implicit_layer.d"))
	}
	dataHome := os.Getenv("XDG_DATA_HOME")
	if dataHome == "" && home != "" {
		dataHome = filepath.Join(home, ".local", "share")
	}
	if dataHome != "" {
		dirs = append(dirs, filepath.Join(dataHome, "vulkan", "implicit_layer.d"))
	}
	dirs = append(dirs, "/etc/vulkan/implicit_layer.d")
	// Flatpak: розширення org.freedesktop.Platform.VulkanLayer.MangoHud.
	dirs = append(dirs, "/app/lib/extensions/vulkan/share/vulkan/implicit_layer.d")
	for _, pattern := range []string{
		"/app/lib/extensions/vulkan/*/share/vulkan/implicit_layer.d",
		"/usr/lib/extensions/vulkan/*/share/vulkan/implicit_layer.d",
	} {
		if ext, _ := filepath.Glob(pattern); len(ext) > 0 {
			dirs = append(dirs, ext...)
		}
	}
	return dirs
}

// findMangoHudLibrary повертає library_path з маніфесту MangoHud (може містити $LIB — його розгортає ld.so).
func findMangoHudLibrary() string {
	arch := "x86_64"
	if runtime.GOARCH == "arm64" {
		arch = "aarch64"
	}
	for _, dir := range mangoHudLayerDirs() {
		for _, name := range []string{"MangoHud." + arch + ".json", "MangoHud.json"} {
			data, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				continue
			}
			var m struct {
				Layer struct {
					LibraryPath string `json:"library_path"`
				} `json:"layer"`
			}
			if json.Unmarshal(data, &m) != nil || m.Layer.LibraryPath == "" {
				continue
			}
			lib := m.Layer.LibraryPath
			if !strings.HasPrefix(lib, "/") {
				if found := findSystemLibrary(lib); found != "" {
					lib = found
				} else if rel := filepath.Join(dir, lib); fileExistsPlain(rel) {
					lib = rel
				}
			}
			return lib
		}
	}
	return ""
}

// mangoHudPreload — бібліотеки для LD_PRELOAD: OpenGL-частини MangoHud поруч з основною (якщо є) і сама основна.
func mangoHudPreload(lib string) []string {
	if lib == "" {
		return nil
	}
	var out []string
	dir := filepath.Dir(lib)
	if !strings.Contains(dir, "$") {
		for _, n := range []string{"libMangoHud_dlsym.so", "libMangoHud_opengl.so", "libMangoHud_shim.so"} {
			if p := filepath.Join(dir, n); p != lib && fileExistsPlain(p) {
				out = append(out, p)
			}
		}
	}
	return append(out, lib)
}

func fileExistsPlain(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}
