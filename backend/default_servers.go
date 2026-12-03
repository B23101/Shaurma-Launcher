package main

import (
	"fmt"
	"log"
	"strings"
	"time"

	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/verrange"
)

// applyDefaultServers додає в нову збірку сервери за замовчуванням, чий діапазон версій підходить під mcVersion.
// Помилки не зупиняють створення збірки — лише пишуться в лог.
func (a *App) applyDefaultServers(packID, mcVersion string) {
	if a.cfg == nil || packID == "" {
		return
	}
	for _, s := range a.cfg.GetSettings().DefaultServers {
		addr := strings.TrimSpace(s.Address)
		if !s.Enabled || addr == "" || !verrange.Match(s.Versions, mcVersion) {
			continue
		}
		if err := a.AddPackServer(packID, strings.TrimSpace(s.Name), addr); err != nil {
			log.Printf("сервери за замовчуванням: %s → %s: %v", addr, packID, err)
		}
	}
}

// ValidateVersionRange — перевірка виразу діапазону версій для поля в налаштуваннях ("" — усе гаразд).
func (a *App) ValidateVersionRange(expr string) string {
	if _, err := verrange.Parse(expr); err != nil {
		return err.Error()
	}
	return ""
}

// VersionRangeMatches — чи підходить версія під діапазон (підказка «з'явиться у …» в налаштуваннях).
func (a *App) VersionRangeMatches(expr, version string) bool {
	return verrange.Match(expr, version)
}

// GetDefaultServers — сервери за замовчуванням для нових збірок.
func (a *App) GetDefaultServers() []model.DefaultServer {
	list := a.cfg.GetSettings().DefaultServers
	if list == nil {
		return []model.DefaultServer{}
	}
	return list
}

// SetDefaultServers зберігає список (некоректний діапазон версій — помилка, нічого не зберігається).
func (a *App) SetDefaultServers(list []model.DefaultServer) error {
	clean := make([]model.DefaultServer, 0, len(list))
	for i, s := range list {
		s.Name, s.Address, s.Versions = strings.TrimSpace(s.Name), strings.TrimSpace(s.Address), strings.TrimSpace(s.Versions)
		if s.Address == "" {
			continue
		}
		if _, err := verrange.Parse(s.Versions); err != nil {
			return fmt.Errorf("сервер %d (%s): %w", i+1, firstNonEmpty(s.Name, s.Address), err)
		}
		if s.ID == "" {
			s.ID = fmt.Sprintf("ds%d-%d", time.Now().UnixNano(), i)
		}
		clean = append(clean, s)
	}
	st := a.cfg.GetSettings()
	st.DefaultServers = clean
	return a.cfg.UpdateSettings(st)
}
