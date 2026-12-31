package main

import (
	"fmt"
	"os"
	"path/filepath"

	"shaurma-launcher-backend/internal/java"
	"shaurma-launcher-backend/internal/minecraft"
	"shaurma-launcher-backend/internal/safedel"
)

// packKind визначає тип збірки за ID.
func (a *App) packKind(id string) (string, error) {
	if info, ok := a.findPack(id); ok {
		return info.kind(), nil
	}
	return "", fmt.Errorf("збірку не знайдено: %s", id)
}

// removeMinecraftVersionFiles видаляє версію зі спільної бази Minecraft.
func removeMinecraftVersionFiles(mcBase, versionID string) {
	if versionID == "" || mcBase == "" {
		return
	}
	versionsDir := filepath.Join(mcBase, "versions")
	safedel.RemoveAll(filepath.Join(versionsDir, versionID))
	os.Remove(filepath.Join(versionsDir, versionID+".json"))
}

// packMinecraftDir — тека .minecraft конкретної збірки.
func (a *App) packMinecraftDir(id string) string {
	return filepath.Join(a.packDir(id, ""), ".minecraft")
}

// ReinstallPack — кнопка «Переставити заново».
func (a *App) ReinstallPack(id string) error {
	if id == "" {
		return nil
	}
	kind, err := a.packKind(id)
	if err != nil {
		return err
	}

	for _, s := range a.sessionsM.Snapshot() {
		if s.BuildID == id {
			_ = a.sessionsM.Stop(s.AccountID, s.BuildID)
		}
	}
	if a.syncMgr != nil {
		a.syncMgr.Cancel(id)
	}

	mcDir := a.packMinecraftDir(id)
	if err := safedel.RemoveAll(mcDir); err != nil {
		return fmt.Errorf("не вдалося очистити файли збірки: %w", err)
	}
	if err := os.MkdirAll(mcDir, 0755); err != nil {
		return fmt.Errorf("не вдалося створити .minecraft: %w", err)
	}

	if kind == "shaurma" {
		a.buildsReg.Remove(id)
		if st := a.syncStateStore(); st != nil {
			_ = st.Delete(id)
		}
		a.dlTransientMu.Lock()
		delete(a.dlTransient, id)
		a.dlTransientMu.Unlock()
		if a.packs != nil {
			a.packs.DownloadPack(id, a)
		}
	}

	a.emit("builds:changed", id)
	return nil
}

// RepairPack — перевіряє файли збірки й докачує відсутні.
func (a *App) RepairPack(id string) error {
	kind, err := a.packKind(id)
	if err != nil {
		return err
	}

	if kind == "custom" {
		cp, _ := a.customPacks.Get(id)
		if err := os.MkdirAll(a.packMinecraftDir(id), 0755); err != nil {
			return err
		}
		mcBase := filepath.Join(a.cfg.Dir(), "minecraft")
		a.emit("installer:log", fmt.Sprintf("Полагодження збірки \"%s\": перевстановлення Minecraft %s, лоадера %s та Java...", cp.Name, cp.MCVersion, cp.Loader))

		if cp.Loader != "" && string(cp.Loader) != "vanilla" {
			profileID := minecraft.LoaderVersionID(string(cp.Loader), cp.MCVersion, cp.LoaderVersion)
			removeMinecraftVersionFiles(mcBase, profileID)
		}
		removeMinecraftVersionFiles(mcBase, cp.MCVersion)
		if major := java.RecommendedMajor(cp.MCVersion); major > 0 {
			javaDir := filepath.Join(a.cfg.JavaDir(), fmt.Sprintf("java-%d", major))
			if fi, err := os.Stat(javaDir); err == nil && fi.IsDir() {
				safedel.RemoveAll(javaDir)
				a.emit("installer:log", fmt.Sprintf("Java %d видалено — буде встановлена заново.", major))
			}
		}

		a.launchCancelReq.Delete(id)
		defer a.emit("installer:done", id)
		if _, _, err := a.inst.EnsureGame(string(cp.Loader), cp.MCVersion, cp.LoaderVersion, "", func(ip minecraft.InstallProgress) {
			a.emit("installer:progress", map[string]any{"packId": id, "message": ip.Message, "percent": ip.Percent})
		}, a.launchCancelCheck(id)); err != nil {
			return fmt.Errorf("не вдалося перевстановити %s %s: %w", cp.Loader, cp.MCVersion, err)
		}
		a.emit("installer:log", "Збірку полагоджено: Minecraft, лоадер та Java перевстановлені.")
		return nil
	}

	if a.packs != nil {
		a.packs.DownloadPack(id, a)
		return nil
	}
	return fmt.Errorf("немає провайдера завантажень")
}
