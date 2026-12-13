package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"shaurma-launcher-backend/internal/crashguard"
)

// Профілювання запущеної гри зовнішніми інструментами (як «Зовнішні інструменти» в Prism):
// VisualVM (--openpid) і JProfiler (bin/jpenable під'єднує агента до процесу гри).

const jprofilerPort = 8849

// ProfilerTools — які інструменти профілювання знайдено.
type ProfilerTools struct {
	VisualVM  bool `json:"visualVM"`
	JProfiler bool `json:"jprofiler"`
}

func exeSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}

// resolveToolExe: файл — як є; тека — <тека>/bin/<ім'я>. Перше знайдене з names.
func resolveToolExe(p string, names ...string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if st, err := os.Stat(p); err == nil && !st.IsDir() {
		return p
	}
	for _, n := range names {
		for _, c := range []string{filepath.Join(p, "bin", n+exeSuffix()), filepath.Join(p, n+exeSuffix())} {
			if st, err := os.Stat(c); err == nil && !st.IsDir() {
				return c
			}
		}
	}
	return ""
}

// visualVMExe — шлях з налаштувань або visualvm/jvisualvm з PATH.
func (a *App) visualVMExe() string {
	if exe := resolveToolExe(a.cfg.GetSettings().VisualVMPath, "visualvm", "jvisualvm"); exe != "" {
		return exe
	}
	for _, n := range []string{"visualvm", "jvisualvm"} {
		if p, err := exec.LookPath(n); err == nil {
			return p
		}
	}
	return ""
}

func (a *App) jprofilerEnableExe() string {
	return resolveToolExe(a.cfg.GetSettings().JProfilerPath, "jpenable")
}

// GetProfilerTools повертає, які інструменти профілювання доступні.
func (a *App) GetProfilerTools() ProfilerTools {
	return ProfilerTools{VisualVM: a.visualVMExe() != "", JProfiler: a.jprofilerEnableExe() != ""}
}

// ProfileGame під'єднує інструмент профілювання до запущеної гри збірки packID. tool: "visualvm" або "jprofiler".
func (a *App) ProfileGame(packID, tool string) error {
	s := a.sessionsM.RunningOnBuild(packID)
	if s == nil {
		return errors.New("гра цієї збірки не запущена")
	}
	pl, ok := s.Launcher.(interface{ PID() int })
	if !ok || pl.PID() <= 0 {
		return errors.New("не вдалося визначити процес гри")
	}
	pid := strconv.Itoa(pl.PID())
	var cmd *exec.Cmd
	switch tool {
	case "visualvm":
		exe := a.visualVMExe()
		if exe == "" {
			return errors.New("VisualVM не знайдено: вкажіть шлях у налаштуваннях")
		}
		cmd = exec.Command(exe, "--openpid", pid)
	case "jprofiler":
		exe := a.jprofilerEnableExe()
		if exe == "" {
			return errors.New("JProfiler не знайдено: вкажіть теку JProfiler у налаштуваннях")
		}
		cmd = exec.Command(exe, "-d", pid, "--gui", "-p", strconv.Itoa(jprofilerPort))
	default:
		return fmt.Errorf("невідомий інструмент: %s", tool)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("не вдалося запустити %s: %w", tool, err)
	}
	go func() {
		defer crashguard.Recover("ProfileGame")
		_ = cmd.Wait()
	}()
	return nil
}
