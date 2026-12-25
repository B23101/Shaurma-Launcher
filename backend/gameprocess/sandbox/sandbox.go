// Package sandbox запускає гру ізольовано: моди бачать лише теку своєї збірки, файли гри й теки, які дозволив гравець.
//
// Windows — AppContainer, Linux — bubblewrap.
package sandbox

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// ErrUnavailable — на цій системі пісочницю створити не можна.
var ErrUnavailable = errors.New("пісочниця недоступна на цій системі")

// Spec — що запускаємо і до чого даємо доступ.
type Spec struct {
	Exe  string
	Args []string // без назви програми
	Dir  string
	Env  []string
	// Home — окрема домашня тека для гри: справжню вона не бачить.
	Home string

	ReadOnly  []string
	ReadWrite []string

	Network bool
	// Log отримує stdout і stderr процесу.
	Log *os.File
}

// blockedNames — чутливі теки в домашній теці, які не відкриваються навіть на прохання гравця.
var blockedNames = []string{
	".ssh", ".gnupg", ".aws", ".azure", ".kube", ".docker", ".config/gcloud", ".local/share/keyrings", ".mozilla", ".thunderbird",
	"AppData/Roaming/Microsoft", "AppData/Local/Microsoft", "AppData/Roaming/Mozilla", "AppData/Roaming/discord",
	"AppData/Roaming/Telegram Desktop", "AppData/Local/Google/Chrome", "AppData/Local/BraveSoftware",
}

func clean(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	return filepath.Clean(p)
}

func inside(path, dir string) bool {
	rel, err := filepath.Rel(strings.ToLower(dir), strings.ToLower(path))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// CheckFolder каже, чи можна відкрити грі теку, яку вказав гравець. Заборонено диск цілком, домашню теку цілком,
// системні теки, сховища паролів і ключів та дані лаунчера (private).
func CheckFolder(dir string, private []string) error {
	if !filepath.IsAbs(dir) {
		return errors.New("потрібен повний шлях")
	}
	fi, err := os.Stat(dir)
	if err != nil || !fi.IsDir() {
		return errors.New("такої теки немає")
	}
	d := clean(dir)
	if filepath.Dir(d) == d {
		return errors.New("увесь диск відкривати не можна")
	}
	blocked := append([]string{}, private...)
	for _, env := range []string{"SystemRoot", "ProgramFiles", "ProgramFiles(x86)", "ProgramData", "APPDATA", "LOCALAPPDATA"} {
		blocked = append(blocked, os.Getenv(env))
	}
	if home, err := os.UserHomeDir(); err == nil {
		if inside(clean(home), d) {
			return errors.New("домашню теку цілком відкривати не можна")
		}
		for _, n := range blockedNames {
			blocked = append(blocked, filepath.Join(home, filepath.FromSlash(n)))
		}
	}
	for _, b := range blocked {
		if b == "" {
			continue
		}
		b = clean(b)
		if inside(d, b) || inside(b, d) {
			return errors.New("у цій теці є системні файли, паролі або дані лаунчера")
		}
	}
	return nil
}

// envAllowed — змінні середовища, потрібні грі. Решта (токени розробника, паролі) у пісочницю не потрапляє.
var envAllowed = func() map[string]bool {
	m := map[string]bool{}
	for _, k := range strings.Fields(`PATH PATHEXT SYSTEMROOT SYSTEMDRIVE WINDIR COMSPEC PROGRAMDATA PROGRAMFILES PROGRAMFILES(X86) PROGRAMW6432
		COMMONPROGRAMFILES PUBLIC ALLUSERSPROFILE APPDATA LOCALAPPDATA USERDOMAIN USERNAME SESSIONNAME DRIVERDATA OS NUMBER_OF_PROCESSORS
		PROCESSOR_ARCHITECTURE PROCESSOR_IDENTIFIER PROCESSOR_LEVEL PROCESSOR_REVISION
		LANG LANGUAGE LC_ALL LC_CTYPE LC_NUMERIC LC_TIME TZ DISPLAY WAYLAND_DISPLAY XAUTHORITY XDG_RUNTIME_DIR XDG_SESSION_TYPE
		XDG_CURRENT_DESKTOP DESKTOP_SESSION PULSE_SERVER PIPEWIRE_REMOTE DRI_PRIME MESA_LOADER_DRIVER_OVERRIDE MESA_VK_DEVICE_SELECT
		LIBGL_ALWAYS_SOFTWARE __GLX_VENDOR_LIBRARY_NAME __NV_PRIME_RENDER_OFFLOAD __NV_PRIME_RENDER_OFFLOAD_PROVIDER __VK_LAYER_NV_optimus
		__GL_THREADED_OPTIMIZATIONS VK_DRIVER_FILES VK_ICD_FILENAMES ALSOFT_DRIVERS SDL_AUDIODRIVER XMODIFIERS GLFW_IM_MODULE
		MANGOHUD MANGOHUD_CONFIG MANGOHUD_DLSYM LD_PRELOAD GALLIUM_DRIVER MESA_GL_VERSION_OVERRIDE`) {
		m[k] = true
	}
	return m
}()

// FilterEnv лишає тільки дозволені змінні; extra — ті, які гравець сам указав для гри.
func FilterEnv(env []string, extra map[string]bool) []string {
	var out []string
	for _, kv := range env {
		k, _, ok := strings.Cut(kv, "=")
		if ok && k != "" && (envAllowed[strings.ToUpper(k)] || extra[k]) {
			out = append(out, kv)
		}
	}
	return out
}

func existing(paths []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, p := range paths {
		if p == "" {
			continue
		}
		p = clean(p)
		if _, err := os.Stat(p); err != nil || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}
