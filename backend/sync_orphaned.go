package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/custompack"
	"shaurma-launcher-backend/internal/packdir"
	"time"
)

// syncOrphanedToCustomPacks сканує buildsRegistry і реєструє в customPacks всі збірки, яких там ще немає.
func (a *App) syncOrphanedToCustomPacks() {
	if a.customPacks == nil || a.buildsReg == nil {
		return
	}

	settings := a.cfg.GetSettings()
	if settings.InstanceDir == "" {
		return
	}

	registered := 0
	for _, id := range a.buildsReg.AllIDs() {
		if _, exists := a.customPacks.Get(id); exists {
			continue
		}
		if a.isShaurmaRegistered(id) {
			continue
		}
		if _, err := os.Stat(filepath.Join(a.cfg.ShaurmaPacksDir(), id)); err == nil {
			continue
		}

		instDir := packdir.Dir(a.cfg.InstancesDir(), id)
		cfgPath := filepath.Join(instDir, "instance.json")
		raw, err := os.ReadFile(cfgPath)
		if err != nil {
			continue
		}

		var pack custompack.Pack
		if json.Unmarshal(raw, &pack) != nil {
			continue
		}
		if pack.ID == "" {
			pack.ID = id
		}
		if pack.Name == "" {
			pack.Name = id
		}
		if pack.Loader == "" {
			pack.Loader = "vanilla"
		}
		if pack.CreatedAt.IsZero() {
			pack.CreatedAt = time.Now()
		}
		pack.UpdatedAt = time.Now()
		if err := a.customPacks.Save(pack); err != nil {
			log.Printf("sync: помилка реєстрації %s в customPacks: %v", id, err)
			continue
		}
		registered++
	}

	if registered > 0 {
		log.Printf("sync: зареєстровано %d orphaned збірок в customPacks", registered)
	}
}
