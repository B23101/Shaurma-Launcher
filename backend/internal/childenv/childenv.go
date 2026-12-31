// Package childenv готує змінні середовища для програм, які запускає лаунчер: без тих, що стосуються лише його самого.
package childenv

import (
	"os"
	"strings"
)

// CompatEnvMarker — ім'я змінної, у якій shell перелічує compat-змінні, що він виставив сам.
const CompatEnvMarker = "SHAURMA_COMPAT_ENV"

// bundleVars — змінні, які повністю належать AppImage/Flatpak-бандлу і не мають сенсу поза ним.
var bundleVars = []string{
	"LD_LIBRARY_PATH",
	"LD_PRELOAD",
	"GTK_PATH",
	"GTK_EXE_PREFIX",
	"GTK_DATA_PREFIX",
	"GTK_IM_MODULE_FILE",
	"GDK_PIXBUF_MODULE_FILE",
	"GDK_PIXBUF_MODULEDIR",
	"GIO_MODULE_DIR",
	"GSETTINGS_SCHEMA_DIR",
	"GST_PLUGIN_SYSTEM_PATH",
	"GST_PLUGIN_SYSTEM_PATH_1_0",
	"GCONV_PATH",
	"LIBGL_DRIVERS_PATH",
	"QT_PLUGIN_PATH",
	"FONTCONFIG_FILE",
	"FONTCONFIG_PATH",
	"PYTHONHOME",
	"PYTHONPATH",
	"PERLLIB",
}

// pathListVars — змінні-списки шляхів.
var pathListVars = []string{"PATH", "XDG_DATA_DIRS", "XDG_CONFIG_DIRS"}

// Clean повертає санітизовану копію поточного середовища процесу — зручний скорочений виклик для exec.Cmd.Env.
func Clean() []string {
	return Sanitized(os.Environ())
}

// Sanitized прибирає з переданого середовища compat-змінні лаунчера і сліди AppImage-бандла.
func Sanitized(environ []string) []string {
	drop := map[string]bool{}

	for _, name := range strings.Split(getenvFrom(environ, CompatEnvMarker), ",") {
		if name = strings.TrimSpace(name); name != "" {
			drop[name] = true
		}
	}
	if len(drop) > 0 {
		drop[CompatEnvMarker] = true
	}

	appDir := getenvFrom(environ, "APPDIR")
	restore := map[string]string{}
	if appDir != "" {
		for _, name := range bundleVars {
			if orig := getenvFrom(environ, "APPIMAGE_ORIGINAL_"+name); orig != "" {
				restore[name] = orig
				continue
			}
			drop[name] = true
		}
	}

	out := make([]string, 0, len(environ)+len(restore))
	for _, e := range environ {
		idx := strings.IndexByte(e, '=')
		if idx < 0 {
			out = append(out, e)
			continue
		}
		name, value := e[:idx], e[idx+1:]
		if drop[name] {
			continue
		}
		if strings.HasPrefix(name, "APPIMAGE_ORIGINAL_") {
			continue
		}
		if v, ok := restore[name]; ok {
			out = append(out, name+"="+v)
			delete(restore, name)
			continue
		}
		if appDir != "" && isPathListVar(name) {
			if cleaned := stripPrefixPaths(value, appDir); cleaned != "" {
				out = append(out, name+"="+cleaned)
			}
			continue
		}
		out = append(out, e)
	}
	for name, value := range restore {
		out = append(out, name+"="+value)
	}
	return out
}

func isPathListVar(name string) bool {
	for _, v := range pathListVars {
		if v == name {
			return true
		}
	}
	return false
}

// stripPrefixPaths прибирає зі списку шляхів (розділених ':') усі компоненти.
func stripPrefixPaths(value, prefix string) string {
	parts := strings.Split(value, ":")
	kept := make([]string, 0, len(parts))
	for _, p := range parts {
		if p == "" {
			continue
		}
		if p == prefix || strings.HasPrefix(p, prefix+"/") {
			continue
		}
		kept = append(kept, p)
	}
	return strings.Join(kept, ":")
}

func getenvFrom(environ []string, name string) string {
	prefix := name + "="
	for _, e := range environ {
		if strings.HasPrefix(e, prefix) {
			return e[len(prefix):]
		}
	}
	return ""
}
