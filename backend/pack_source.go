package main

import (
	"path/filepath"
	"shaurma-launcher-backend/internal/api"
	"shaurma-launcher-backend/internal/builds"
	"shaurma-launcher-backend/internal/custompack"
	"shaurma-launcher-backend/internal/safedel"
)

// packInfo — спільний опис збірки, незалежно від того, власна вона чи Шаурма.
type packInfo struct {
	ID            string
	Name          string
	MCVersion     string
	Loader        string
	LoaderVersion string
	IconURL       string
	Icon          string
	Color         string
	// Custom заповнене для власної збірки, Shaurma — для збірки з індексу сервера.
	Custom  *custompack.Pack
	Shaurma *api.PackIndexEntry
}

// kind повертає "custom" для власної збірки і "shaurma" для збірки з індексу.
func (p packInfo) kind() string {
	if p.Shaurma != nil {
		return "shaurma"
	}
	return "custom"
}

// packSource — джерело збірок одного виду: як знайти збірку, завантажити, призупинити, скасувати й оцінити її файли.
type packSource interface {
	lookup(id string) (packInfo, bool)
	download(id string)
	pause(id string)
	cancel(id string)
	fileStatus(info packInfo, installedVersion string) builds.Status
}

// customPackSource — власні збірки гравця (custompack.Store).
type customPackSource struct{ a *App }

func (s customPackSource) lookup(id string) (packInfo, bool) {
	if s.a.customPacks == nil {
		return packInfo{}, false
	}
	cp, ok := s.a.customPacks.Get(id)
	if !ok {
		return packInfo{}, false
	}
	info := packInfo{
		ID: cp.ID, Name: cp.Name, MCVersion: cp.MCVersion, Loader: string(cp.Loader), LoaderVersion: cp.LoaderVersion,
		Icon: cp.Icon, Color: cp.Color, Custom: &cp,
	}
	if cp.IconPath != "" {
		info.IconURL = s.a.packAssetURL(cp, cp.IconPath)
	}
	return info, true
}

// shaurmaPackSource — збірки з індексу серверів Шаурми.
type shaurmaPackSource struct{ a *App }

func (s shaurmaPackSource) lookup(id string) (packInfo, bool) {
	if s.a.packs == nil {
		return packInfo{}, false
	}
	e, err := s.a.packs.GetPackByID(id)
	if err != nil || e == nil {
		return packInfo{}, false
	}
	return packInfo{
		ID: e.ID, Name: e.Name, MCVersion: e.MCVersion, Loader: e.LoaderType, LoaderVersion: e.LoaderVersion,
		IconURL: e.IconURL, Color: e.Color, Shaurma: e,
	}, true
}

// packSourcesFor повертає джерела в порядку пошуку: першим — те, чий вид записано в реєстрі збірок,
// тож власна збірка з тим самим ID, що й Шаурма-збірка, не підміняється нею (і навпаки).
func (a *App) packSourcesFor(id string) []packSource {
	custom, shaurma := customPackSource{a}, shaurmaPackSource{a}
	if a.isShaurmaRegistered(id) {
		return []packSource{shaurma, custom}
	}
	return []packSource{custom, shaurma}
}

// isShaurmaRegistered — чи реєстр збірок записав цей ID як Шаурма-збірку.
func (a *App) isShaurmaRegistered(id string) bool {
	if a.buildsReg == nil {
		return false
	}
	entry, ok := a.buildsReg.Get(id)
	return ok && entry.Kind == builds.KindShaurma
}

// sourceOf повертає джерело, якому належить збірка: власну, якщо вона є в сховищі власних, інакше Шаурму.
func (a *App) sourceOf(id string) packSource {
	if a.isCustomPack(id) {
		return customPackSource{a}
	}
	return shaurmaPackSource{a}
}

// findPackSource знаходить збірку за ID і повертає її разом із джерелом.
func (a *App) findPackSource(id string) (packSource, packInfo, bool) {
	if id == "" {
		return nil, packInfo{}, false
	}
	for _, src := range a.packSourcesFor(id) {
		if info, ok := src.lookup(id); ok {
			return src, info, true
		}
	}
	return nil, packInfo{}, false
}

// findPack знаходить збірку за ID у будь-якому джерелі.
func (a *App) findPack(id string) (packInfo, bool) {
	_, info, ok := a.findPackSource(id)
	return info, ok
}

// packDisplayName — назва збірки для ярликів і повідомлень; якщо збірки немає, повертає її ID.
func (a *App) packDisplayName(id string) string {
	if info, ok := a.findPack(id); ok && info.Name != "" {
		return info.Name
	}
	return id
}

// shaurmaPackIDs — ID встановлених Шаурма-збірок; власна збірка не може отримати такий самий ID.
func (a *App) shaurmaPackIDs() []string {
	if a.buildsReg == nil {
		return nil
	}
	var ids []string
	for _, id := range a.buildsReg.AllIDs() {
		if a.isShaurmaRegistered(id) {
			ids = append(ids, id)
		}
	}
	return ids
}

func (s customPackSource) download(id string) {
	if _, err := s.a.resumeModpackImport(id); err != nil {
		s.a.emit("download:error", map[string]string{"packId": id, "message": err.Error()})
	}
}

func (s customPackSource) pause(id string) { s.a.pauseModpackImport(id) }

func (s customPackSource) cancel(id string) {
	s.a.CancelModpackImport(id)
	_ = safedel.RemoveAll(filepath.Join(s.a.packDir(id, ""), ".download"))
}

// fileStatus власної збірки: файли актуальні, якщо встановлена версія збігається з потрібною.
func (s customPackSource) fileStatus(info packInfo, installedVersion string) builds.Status {
	return builds.ComputeFileStatus(true, installedVersion, s.a.autoFileTarget(*info.Custom))
}

func (s shaurmaPackSource) download(id string) { s.a.packs.DownloadPack(id, s.a) }

func (s shaurmaPackSource) pause(id string) { s.a.packs.PauseDownload(id) }

func (s shaurmaPackSource) cancel(id string) { s.a.packs.CancelDownload(id) }

// fileStatus Шаурма-збірки: потрібне оновлення, якщо на сервері нова версія.
func (s shaurmaPackSource) fileStatus(info packInfo, installedVersion string) builds.Status {
	return builds.ComputeFileStatus(true, installedVersion, firstNonEmpty(info.Shaurma.Version, info.Shaurma.UpdatedAt))
}
