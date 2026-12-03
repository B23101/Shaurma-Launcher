//go:build linux

package main

import (
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// openExternalURL відкриває URL у системному браузері користувача.
func openExternalURL(url string) {
	if url == "" {
		return
	}
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return
	}

	env := sanitizedChildEnv()
	for _, c := range urlOpenerCandidates(url) {
		if runOpener(c.name, c.args, env) {
			return
		}
	}
}

type openerCandidate struct {
	name string
	args []string
}

// urlOpenerCandidates — порядок спроб відкрити URL.
func urlOpenerCandidates(url string) []openerCandidate {
	var out []openerCandidate

	if b := strings.TrimSpace(os.Getenv("BROWSER")); b != "" {
		fields := strings.Fields(b)
		if len(fields) > 0 {
			args := make([]string, 0, len(fields))
			replaced := false
			for _, f := range fields[1:] {
				if strings.Contains(f, "%s") {
					args = append(args, strings.ReplaceAll(f, "%s", url))
					replaced = true
					continue
				}
				args = append(args, f)
			}
			if !replaced {
				args = append(args, url)
			}
			out = append(out, openerCandidate{fields[0], args})
		}
	}

	out = append(out,
		openerCandidate{"xdg-open", []string{url}},
		openerCandidate{"gio", []string{"open", url}},
		openerCandidate{"gvfs-open", []string{url}},
		openerCandidate{"x-www-browser", []string{url}},
		openerCandidate{"sensible-browser", []string{url}},
	)

	out = append(out,
		openerCandidate{"firefox", []string{url}},
		openerCandidate{"chromium", []string{url}},
		openerCandidate{"chromium-browser", []string{url}},
		openerCandidate{"google-chrome", []string{url}},
		openerCandidate{"google-chrome-stable", []string{url}},
		openerCandidate{"brave-browser", []string{url}},
		openerCandidate{"microsoft-edge", []string{url}},
	)
	return out
}

// runOpener запускає одного кандидата і повідомляє, чи вийшло.
func runOpener(name string, args []string, env []string) bool {
	path, err := exec.LookPath(name)
	if err != nil {
		return false
	}
	cmd := exec.Command(path, args...)
	cmd.Env = env
	if home, err := os.UserHomeDir(); err == nil {
		cmd.Dir = home
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return false
	}

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		return err == nil
	case <-time.After(openerSettleDelay):
		return true
	}
}

const openerSettleDelay = 2 * time.Second

// sanitizedChildEnv — середовище для дочірніх процесів shell'а.
func sanitizedChildEnv() []string {
	drop := map[string]bool{}
	for _, name := range strings.Split(os.Getenv(compatEnvMarker), ",") {
		if name = strings.TrimSpace(name); name != "" {
			drop[name] = true
		}
	}
	if len(drop) > 0 {
		drop[compatEnvMarker] = true
	}

	appDir := os.Getenv("APPDIR")
	restore := map[string]string{}
	if appDir != "" {
		for _, name := range appImageBundleVars {
			if orig := os.Getenv("APPIMAGE_ORIGINAL_" + name); orig != "" {
				restore[name] = orig
				continue
			}
			drop[name] = true
		}
	}

	environ := os.Environ()
	out := make([]string, 0, len(environ)+len(restore))
	for _, e := range environ {
		idx := strings.IndexByte(e, '=')
		if idx < 0 {
			out = append(out, e)
			continue
		}
		name, value := e[:idx], e[idx+1:]
		if drop[name] || strings.HasPrefix(name, "APPIMAGE_ORIGINAL_") {
			continue
		}
		if v, ok := restore[name]; ok {
			out = append(out, name+"="+v)
			delete(restore, name)
			continue
		}
		if appDir != "" && (name == "PATH" || name == "XDG_DATA_DIRS" || name == "XDG_CONFIG_DIRS") {
			if cleaned := stripBundlePaths(value, appDir); cleaned != "" {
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

var appImageBundleVars = []string{
	"LD_LIBRARY_PATH", "LD_PRELOAD",
	"GTK_PATH", "GTK_EXE_PREFIX", "GTK_DATA_PREFIX", "GTK_IM_MODULE_FILE",
	"GDK_PIXBUF_MODULE_FILE", "GDK_PIXBUF_MODULEDIR",
	"GIO_MODULE_DIR", "GSETTINGS_SCHEMA_DIR",
	"GST_PLUGIN_SYSTEM_PATH", "GST_PLUGIN_SYSTEM_PATH_1_0",
	"GCONV_PATH", "LIBGL_DRIVERS_PATH", "QT_PLUGIN_PATH",
	"FONTCONFIG_FILE", "FONTCONFIG_PATH",
	"PYTHONHOME", "PYTHONPATH", "PERLLIB",
}

func stripBundlePaths(value, prefix string) string {
	parts := strings.Split(value, ":")
	kept := make([]string, 0, len(parts))
	for _, p := range parts {
		if p == "" || p == prefix || strings.HasPrefix(p, prefix+"/") {
			continue
		}
		kept = append(kept, p)
	}
	return strings.Join(kept, ":")
}
