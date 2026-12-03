package core

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"shrm-updater-backend/internal/manifest"
)

// isFlatpakBundle — компонент є пакетом Flatpak (увесь лаунчер для Linux).
func isFlatpakBundle(c manifest.Component) bool {
	return strings.HasSuffix(strings.ToLower(c.Path), ".flatpak")
}

// filterFlatpakBundle — у Flatpak качаємо лише пакет (решта всередині нього), поза Flatpak — усе, крім пакета.
func filterFlatpakBundle(list []manifest.Component, inFlatpak bool) []manifest.Component {
	out := make([]manifest.Component, 0, len(list))
	for _, c := range list {
		if isFlatpakBundle(c) == inFlatpak {
			out = append(out, c)
		}
	}
	return out
}

var flatpakAppIDRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*(\.[A-Za-z0-9_-]+){2,}$`)

// flatpakInfo — що з /.flatpak-info потрібно оновлювачу.
type flatpakInfo struct {
	AppID  string
	System bool
}

// parseFlatpakInfo читає ключі name= ([Application]) і app-path= ([Instance]).
func parseFlatpakInfo(text string) (flatpakInfo, error) {
	var info flatpakInfo
	section := ""
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = line
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		switch {
		case section == "[Application]" && k == "name":
			info.AppID = v
		case section == "[Instance]" && k == "app-path":
			info.System = !strings.Contains(v, "/.local/share/flatpak/")
		}
	}
	if !flatpakAppIDRe.MatchString(info.AppID) {
		return info, fmt.Errorf("невідомий app-id Flatpak %q", info.AppID)
	}
	return info, nil
}

// flatpakInstallArgs — аргументи flatpak-spawn для перевстановлення пакета.
func flatpakInstallArgs(info flatpakInfo, bundle string) []string {
	scope := "--user"
	if info.System {
		scope = "--system"
	}
	return []string{"--host", "flatpak", "install", scope, "--noninteractive", "-y", "--reinstall", "--bundle", bundle}
}

func installFlatpakBundle(ctx context.Context, bundle string) (flatpakInfo, error) {
	raw, err := os.ReadFile(flatpakInfoPath)
	if err != nil {
		return flatpakInfo{}, err
	}
	info, err := parseFlatpakInfo(string(raw))
	if err != nil {
		return info, err
	}
	if _, err := exec.LookPath("flatpak-spawn"); err != nil {
		return info, errors.New("flatpak-spawn недоступний")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, "flatpak-spawn", flatpakInstallArgs(info, bundle)...).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if len(msg) > 400 {
			msg = msg[len(msg)-400:]
		}
		return info, fmt.Errorf("flatpak install: %v: %s", err, msg)
	}
	return info, nil
}

// relaunchFlatpak — запускає нову версію через 2 с.
func relaunchFlatpak(info flatpakInfo) error {
	cmd := exec.Command("flatpak-spawn", "--host", "sh", "-c", "sleep 2; exec flatpak run "+info.AppID)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
