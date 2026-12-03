package main

import (
	"strings"
	"sync"

	"shaurma-launcher-backend/internal/api"
	"shaurma-launcher-backend/internal/model"
)

// Дані мода з самого jar бувають неповні: контейнери з вкладеними jar (напр. kotlinforforge-…-all.jar) не мають
// mods.toml у корені, а частина модів не вказує автора. Коли мод уже впізнано на Modrinth за хешем файлу,
// такі прогалини заповнюються звідти: назва проєкту, версія саме цього файлу, власник проєкту.

// modVersionWeak — версії немає або це заглушка збірки.
func modVersionWeak(v string) bool {
	v = strings.TrimSpace(v)
	return v == "" || v == "unknown" || strings.Contains(v, "${")
}

// modNameWeak — назва не прочитана з jar (дорівнює назві файлу).
func modNameWeak(m *model.ModEntry) bool {
	base := strings.TrimSuffix(strings.TrimSuffix(m.FileName, ".disabled"), ".jar")
	return strings.TrimSpace(m.Name) == "" || m.Name == base
}

// modMetaWeak — чи є що заповнювати з Modrinth.
func modMetaWeak(m *model.ModEntry) bool {
	return modVersionWeak(m.Version) || strings.TrimSpace(m.Author) == "" || modNameWeak(m)
}

// applyRemoteMeta заповнює лише прогалини: прочитане з jar ніколи не перезаписується.
func applyRemoteMeta(m *model.ModEntry, name, author, version string) {
	if name = strings.TrimSpace(name); name != "" && modNameWeak(m) {
		m.Name = name
	}
	if author = strings.TrimSpace(author); author != "" && strings.TrimSpace(m.Author) == "" {
		m.Author = author
	}
	if version = strings.TrimSpace(version); !modVersionWeak(version) && modVersionWeak(m.Version) {
		m.Version = version
	}
}

// modrinthExactVersions — версії саме цих файлів (не останні) для модів без версії. Один пакетний запит.
func (a *App) modrinthExactVersions(mods []*model.ModEntry) map[string]*api.FullVersion {
	var hashes []string
	seen := map[string]bool{}
	for _, m := range mods {
		if m.Sha1 != "" && modVersionWeak(m.Version) && !seen[m.Sha1] {
			seen[m.Sha1] = true
			hashes = append(hashes, m.Sha1)
		}
	}
	if len(hashes) == 0 || a.modrinth == nil {
		return nil
	}
	res, err := a.modrinth.GetVersionsByHashes(hashes)
	if err != nil {
		return nil
	}
	return res
}

// modrinthAuthors — власники проєктів (кеш на час роботи лаунчера; порожній рядок теж кешується).
var (
	modrinthAuthorMu    sync.Mutex
	modrinthAuthorCache = map[string]string{}
)

func (a *App) modrinthProjectAuthor(projectID string) string {
	if projectID == "" || a.modrinth == nil {
		return ""
	}
	modrinthAuthorMu.Lock()
	if v, ok := modrinthAuthorCache[projectID]; ok {
		modrinthAuthorMu.Unlock()
		return v
	}
	modrinthAuthorMu.Unlock()
	name := ""
	if au, err := a.modrinth.GetProjectAuthorFull(projectID); err == nil && au != nil {
		name = au.Username
	} else if err != nil {
		return "" // мережева помилка — не кешуємо, спробуємо наступного разу
	}
	modrinthAuthorMu.Lock()
	modrinthAuthorCache[projectID] = name
	modrinthAuthorMu.Unlock()
	return name
}
