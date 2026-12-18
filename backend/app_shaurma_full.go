//go:build shaurma

package main

import (
	"fmt"
	"log"
	"path/filepath"
	"shaurma-launcher-backend/internal/crashguard"
	"strings"

	"shaurma-launcher-backend/internal/api"
	"shaurma-launcher-backend/internal/sync"
)

func newPackProvider(a *App) PackProvider {
	client := api.NewShaurmaClient()
	client.SetAccountsProvider(func() []sync.AccountCred {
		var creds []sync.AccountCred
		for _, acc := range a.cfg.GetAccounts() {
			if _, ok := a.shaurmaCell(acc.ID); ok {
				if t := a.shaurmaACLTicket(acc.ID); t != "" {
					creds = append(creds, sync.AccountCred{Token: t})
					continue
				}
			}
			if acc.IsLicensed {
				continue
			}
			if acc.Username != "" {
				creds = append(creds, sync.AccountCred{Nick: acc.Username})
			}
		}
		return creds
	})
	return &shaurmaProvider{
		api: client,
		app: a,
	}
}

// IsShaurmaEdition — чи показувати вкладку збірок Шаурма.
func (a *App) IsShaurmaEdition() bool {
	if api.HasBuiltinToken() {
		return true
	}
	return a.accessManager().HasAccess()
}

// launcherEditionName — назва редакції для аналітики.
func launcherEditionName() string { return "shaurma" }

type shaurmaProvider struct {
	api *api.ShaurmaClient
	app *App
}

func (p *shaurmaProvider) GetPackIndex() ([]api.PackIndexEntry, error) {
	return p.api.GetPackIndex()
}

func (p *shaurmaProvider) GetPackByID(id string) (*api.PackIndexEntry, error) {
	return p.api.GetPackByID(id)
}

// AssetDataURL — data URL іконки/фону збірки.
func (p *shaurmaProvider) AssetDataURL(assetURL string) (string, error) {
	return p.api.AssetDataURL(assetURL)
}

// GetPackWhitelist — повні записи білого списку (глобальний + per-pack) для картки мода в UI.
func (p *shaurmaProvider) GetPackWhitelist(packID string) ([]sync.WhitelistEntry, error) {
	return p.api.GetEffectiveWhitelistDetailed(packID)
}

// GetPackWiki — режим вікі збірки (packs/<id>/wiki.json).
func (p *shaurmaProvider) GetPackWiki(packID string) (*sync.PackWikiDoc, error) {
	return p.api.GetPackWiki(packID)
}

// InvalidatePackCache — див. PackProvider.InvalidatePackCache.
func (p *shaurmaProvider) InvalidatePackCache() {
	p.api.InvalidatePackIndexCache()
}

// DownloadPack якає один легкий packs/<id>/manifest.json (замість цілого .mrpack).
func (p *shaurmaProvider) DownloadPack(packID string, a *App) {
	instDir := a.gameDir(packID)

	go func() {
		defer crashguard.Recover("DownloadPack")
		a.emit("installer:log", "Завантаження маніфесту збірки...")

		type wlResult struct {
			set map[string]bool
			err error
		}
		wlCh := make(chan wlResult, 1)
		go func() {
			defer crashguard.Recover("whitelist")
			set, err := p.api.GetEffectiveWhitelist(packID)
			wlCh <- wlResult{set, err}
		}()

		manifest, err := p.api.GetPackManifest(packID)
		if err != nil {
			a.markSyncFailure(packID)
			if sync.IsNoInternet(err) {
				a.emit("sync:no-internet", packID)
			} else if herr := p.api.CheckWorkerHealth(); herr != nil {
				a.emit("download:error", fmt.Sprintf("Сервер завантажень тимчасово недоступний: %s", herr.Error()))
			} else {
				a.emit("download:error", err.Error())
			}
			return
		}

		entry, _ := p.api.GetPackByID(packID)
		packName := packID
		if entry != nil {
			packName = entry.Name
		}

		a.emit("installer:log", fmt.Sprintf(
			"Збірка: %s | Minecraft %s | Моди(хеш): %d | Файли(worker): %d",
			manifest.ID, manifest.MCVersion, len(manifest.HashMods), len(manifest.WorkerFiles)))

		stateStore := a.syncStateStore()
		state := stateStore.Load(packID)
		isFirstInstall := state.Stage == sync.StageNone

		runner := sync.NewRunner(
			packID, packName, instDir,
			p.api.BaseURL(), p.api.Token(),
			p.api.HTTPClientForSync(),
			a.dl,
			state, stateStore,
			a.cfg.GetSettings().MaxRetries,
			nil,
		)

		wl := <-wlCh
		if wl.err != nil {
			runner.KeepForeignMods = true
			log.Printf("sync %s: білий список недоступний (%v) — чужі моди не видаляю", packID, wl.err)
		}
		if whitelist := wl.set; len(whitelist) > 0 {
			modsDir := filepath.Join(instDir, "mods")
			runner.IsWhitelisted = func(fileName string) bool {
				id := a.modMgr.ModIdentityOf(filepath.Join(modsDir, fileName))
				if id.ID != "" && whitelist[strings.ToLower(id.ID)] {
					return true
				}
				for _, provides := range id.Provides {
					if whitelist[strings.ToLower(provides)] {
						return true
					}
				}
				return false
			}
		}

		maxConcurrent := a.cfg.GetSettings().MaxConcurrentDownloads
		a.syncMgr.WaitFor(packID)
		done, err := a.syncMgr.Start(runner, manifest, maxConcurrent)
		if err != nil {
			a.emit("download:error", err.Error())
			return
		}
		<-done

		a.emitSyncReport(runner.Report())

		switch runner.Mode() {
		case sync.ModeComplete:
			a.storeManifestRules(packID, manifest, runner.State)
			if isFirstInstall {
				a.applyMinecraftDefaultsNow(packID)
			}
			if isFirstInstall || manifest.OfficialServerSync {
				a.ensureOfficialServer(packID, packName, manifest.ServerIP, manifest.OfficialServerSync)
			}
			a.emit("download:complete", packID)
			a.emit("installer:log", "Завантаження завершено!")
			go func() {
				defer crashguard.Recover("DownloadPack")
				a.emit("installer:log", fmt.Sprintf("Встановлення Minecraft %s...", manifest.MCVersion))
				if _, err := a.inst.EnsureVersion(manifest.MCVersion); err != nil {
					a.emit("installer:log", "Помилка: "+err.Error())
					return
				}
				a.emit("installer:log", "Minecraft встановлено!")
			}()
		case sync.ModePaused:
			a.emit("installer:log", "Завантаження зупинено — можна продовжити пізніше.")
		case sync.ModeCancelled:
			a.emit("installer:log", "Завантаження скасовано.")
		case sync.ModeError:
			a.emit("download:error", "Синхронізацію перервано через помилку")
		}
	}()
}

// PauseDownload — м'яка зупинка (прогрес зберігається, кнопка "Продовжити").
func (p *shaurmaProvider) PauseDownload(packID string) {
	p.app.syncMgr.Pause(packID)
}

// CancelDownload — повне скасування (часткові файли видаляються).
func (p *shaurmaProvider) CancelDownload(packID string) {
	p.app.syncMgr.Cancel(packID)
}
