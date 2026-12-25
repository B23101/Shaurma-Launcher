package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"shaurma-gameprocess/sandbox"
	"shaurma-launcher-backend/internal/atomicfile"
	"shaurma-launcher-backend/internal/console"
	"shaurma-launcher-backend/internal/launchlog"
	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/pathlink"
	detach "shaurma-launcher-backend/internal/sandbox"
	"shaurma-launcher-backend/internal/skinproxy"
)

var errSandboxDeclined = errors.New("пісочниці потрібен одноразовий дозвіл Windows, а його не надано. Запустіть гру ще раз або вимкніть пісочницю для цієї збірки")

// sandboxRunning — збірки, гра яких зараз працює ізольовано.
var sandboxRunning sync.Map // ID збірки -> struct{}

// sandboxWanted — чи має збірка запускатися ізольовано і чому (для консолі).
func (a *App) sandboxWanted(packID string, icfg model.InstanceConfig) (bool, string) {
	switch strOverride(a.cfg.GetSettings().SandboxMode, icfg.SandboxModeOverride) {
	case "always":
		return true, "увімкнено в налаштуваннях"
	case "unknown":
		if res := a.unknownPackMods(packID); len(res.Unknown) > 0 {
			names := []string{}
			for _, f := range res.Unknown[:min(len(res.Unknown), 3)] {
				names = append(names, f.Name)
			}
			return true, fmt.Sprintf("невідомих модів: %d (%s…)", len(res.Unknown), strings.Join(names, ", "))
		}
	}
	return false, ""
}

// sandboxPrivateDirs — теки лаунчера, які грі не відкриваються ніколи.
func (a *App) sandboxPrivateDirs() []string { return []string{a.cfg.Dir(), a.cfg.ConfigDir()} }

// sandboxFolders — додаткові теки, які дозволив гравець. Чутливі теки відкидаються з попередженням.
func (a *App) sandboxFolders(s model.Settings, icfg model.InstanceConfig, buf *console.Buffer) (ro, rw []string) {
	private := a.sandboxPrivateDirs()
	add := func(dst *[]string, dir string) {
		if dir = strings.TrimSpace(dir); dir == "" {
			return
		}
		if err := sandbox.CheckFolder(dir, private); err != nil {
			buf.AppendLevel(console.LevelWarn, fmt.Sprintf("Пісочниця: теку %s не відкрито — %v", dir, err))
			return
		}
		*dst = append(*dst, dir)
	}
	if home, err := os.UserHomeDir(); err == nil {
		if s.SandboxDownloads {
			add(&ro, filepath.Join(home, "Downloads"))
		}
		if s.SandboxDocuments {
			add(&ro, filepath.Join(home, "Documents"))
		}
	}
	for _, d := range strings.Split(s.SandboxFolders+"\n"+icfg.SandboxFoldersOverride, "\n") {
		add(&rw, strings.Trim(d, "\"\r "))
	}
	return ro, rw
}

// linkedDirs — теки, на які ведуть посилання всередині збірки (спільні світи чи ресурспаки варіантів).
func linkedDirs(gameDir string) []string {
	var out []string
	for _, dir := range []string{gameDir, filepath.Join(gameDir, "saves")} {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if p := filepath.Join(dir, e.Name()); pathlink.IsLink(p) {
				out = append(out, pathlink.Resolve(p))
			}
		}
	}
	return out
}

// prepareSandbox готує ізольований запуск. Повертає nil, якщо пісочниця не потрібна.
func (a *App) prepareSandbox(build *launchBuild, icfg model.InstanceConfig, account *model.Account, gameDir, wrapper string, jvmArgs []string, buf *console.Buffer) (*sandbox.Spec, func(), error) {
	noop := func() {}
	on, why := a.sandboxWanted(build.ID, icfg)
	if !on {
		return nil, noop, nil
	}
	if strings.TrimSpace(wrapper) != "" {
		return nil, noop, errors.New("пісочниця не працює разом із програмою-обгорткою запуску. Приберіть обгортку або вимкніть пісочницю для цієї збірки")
	}
	if err := sandbox.Available(); err != nil {
		return nil, noop, fmt.Errorf("ця збірка має запускатися в пісочниці, але %w", err)
	}
	s := a.cfg.GetSettings()
	ro, rw := a.sandboxFolders(s, icfg, buf)
	mc := filepath.Join(a.cfg.Dir(), "minecraft")
	skins := filepath.Join(mc, "assets", "skins")
	_ = os.MkdirAll(skins, 0o755)
	spec := &sandbox.Spec{
		Network:   s.SandboxNetwork,
		ReadOnly:  append(ro, mc),
		ReadWrite: append(append(rw, gameDir, skins), linkedDirs(gameDir)...),
		Home:      filepath.Join(a.cfg.Dir(), "sandbox-home", sandboxHomeName(build.ID)),
	}
	if icfg.SandboxNetworkOverride != nil {
		spec.Network = *icfg.SandboxNetworkOverride
	}
	injector := false
	for _, x := range jvmArgs {
		if p, ok := strings.CutPrefix(x, "-javaagent:"); ok {
			jar, _, _ := strings.Cut(p, "=")
			spec.ReadOnly = append(spec.ReadOnly, jar)
			injector = injector || strings.EqualFold(filepath.Base(jar), authlibInjectorJarName)
		}
	}

	a.releaseOldSandboxGrants(append([]string{spec.Home}, spec.ReadWrite...))
	var shared []string
	for _, d := range []string{"mods", "resourcepacks", "shaderpacks", "datapacks", "screenshots"} {
		shared = append(shared, filepath.Join(gameDir, d))
	}
	if _, err := detach.Detach(shared); err != nil {
		return nil, noop, fmt.Errorf("підготовка пісочниці: %w", err)
	}

	a.emitLaunchProgress(build.ID, LaunchStageStarting, "Підготовка пісочниці...")
	dirs, services, err := sandbox.Setup(*spec)
	if err != nil {
		return nil, noop, fmt.Errorf("підготовка пісочниці: %w", err)
	}
	if len(dirs) > 0 || services {
		a.emitLaunchProgress(build.ID, LaunchStageStarting, "Підтвердіть запит Windows для пісочниці")
		if err := elevateSandboxSetup(dirs); err != nil {
			return nil, noop, err
		}
	}

	release := noop
	if t := account.AccessToken; t != "" && t != "0" {
		pass, drop, err := skinproxy.Guard(t)
		if err != nil {
			return nil, noop, err
		}
		account.AccessToken, release = pass, drop
		if !injector {
			buf.AppendLevel(console.LevelWarn, "Пісочниця ховає вхід в акаунт, а сервіс скінів для цієї збірки вимкнено: на сервери з ліцензійним входом зайти не вийде")
		}
	}
	buf.AppendLevel(console.LevelSystem, "Гра запускається в пісочниці: "+why)
	launchlog.Info("Sandbox", "[%s] %s; мережа=%v", build.ID, why, spec.Network)
	sandboxRunning.Store(build.ID, struct{}{})
	return spec, func() {
		sandboxRunning.Delete(build.ID)
		release()
	}, nil
}

// sandboxHomeName — окрема домашня тека для кожної збірки.
func sandboxHomeName(id string) string {
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:8])
}

var sandboxGrantsMu sync.Mutex

func (a *App) sandboxGrantsPath() string { return filepath.Join(a.cfg.Dir(), "sandbox-access.json") }

// releaseOldSandboxGrants забирає доступ до тек збірок, що запускались у пісочниці раніше: одна збірка не має
// бачити файлів іншої. Поки працює інша гра, нічого не чіпаємо.
func (a *App) releaseOldSandboxGrants(next []string) {
	sandboxGrantsMu.Lock()
	defer sandboxGrantsMu.Unlock()
	var old []string
	if raw, err := os.ReadFile(a.sandboxGrantsPath()); err == nil {
		_ = json.Unmarshal(raw, &old)
	}
	keep := map[string]bool{}
	for _, p := range next {
		keep[strings.ToLower(filepath.Clean(p))] = true
	}
	list := append([]string{}, next...)
	var drop []string
	for _, p := range old {
		if !keep[strings.ToLower(filepath.Clean(p))] {
			drop = append(drop, p)
		}
	}
	if len(drop) > 0 {
		if a.sessionsM.AnyRunning() {
			list = append(list, drop...)
		} else if err := sandbox.Release(drop); err != nil {
			launchlog.Warn("Sandbox", "не вдалося забрати доступ: %v", err)
			list = append(list, drop...)
		}
	}
	_ = atomicfile.WriteJSONAtomic(a.sandboxGrantsPath(), list)
}
