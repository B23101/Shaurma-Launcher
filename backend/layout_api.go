package main

import (
	"fmt"
	"log"
	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/store"
	"strings"
)

// GetPackLayout повертає збережений порядок і закріплення збірок з <instancesDir>/.build-layout.json.
func (a *App) GetPackLayout() map[string]interface{} {
	layout := a.migrateLayoutFromSettingsOnce()
	order := layout.PackOrder
	pinned := layout.PackPinned
	if order == nil {
		order = []string{}
	}
	if pinned == nil {
		pinned = []string{}
	}
	return map[string]interface{}{"order": order, "pinned": pinned}
}

// SavePackLayout зберігає порядок і закріплення збірок у .build-layout.json.
func (a *App) SavePackLayout(order []string, pinned []string) error {
	return a.updateBuildLayout(func(l *store.BuildLayout) {
		l.PackOrder = order
		l.PackPinned = pinned
	})
}

// GetOpenFolders повертає ID папок, розгорнутих у sidebar.
func (a *App) GetOpenFolders() []string {
	layout := a.migrateLayoutFromSettingsOnce()
	if layout.OpenFolders == nil {
		return []string{}
	}
	return layout.OpenFolders
}

// SaveOpenFolders зберігає, які папки розгорнуті в sidebar (.build-layout.json).
func (a *App) SaveOpenFolders(ids []string) error {
	seen := map[string]bool{}
	clean := make([]string, 0, len(ids))
	for _, id := range ids {
		if id == "" || seen[id] || len(id) > 200 {
			continue
		}
		seen[id] = true
		clean = append(clean, id)
	}
	return a.updateBuildLayout(func(l *store.BuildLayout) { l.OpenFolders = clean })
}

// GetPackFolders повертає папки кастомних збірок з .build-layout.json (порожній масив, якщо ще не створювались).
func (a *App) GetPackFolders() []model.PackFolder {
	layout := a.migrateLayoutFromSettingsOnce()
	if layout.PackFolders == nil {
		return []model.PackFolder{}
	}
	return layout.PackFolders
}

// SavePackFolders зберігає папки кастомних збірок у .build-layout.json.
func (a *App) SavePackFolders(folders []model.PackFolder) error {
	clean := cleanFolders(folders)
	return a.updateBuildLayout(func(l *store.BuildLayout) { l.PackFolders = clean })
}

// GetServerFolders повертає папки серверів з .build-layout.json.
func (a *App) GetServerFolders() []model.ServerFolder {
	st := a.cfg.Store()
	if st == nil {
		return []model.ServerFolder{}
	}
	layout := st.GetBuildLayout()
	if layout.ServerFolders == nil {
		return []model.ServerFolder{}
	}
	return layout.ServerFolders
}

// SaveServerFolders зберігає папки серверів.
func (a *App) SaveServerFolders(folders []model.ServerFolder) error {
	clean := cleanFolders(folders)
	return a.updateBuildLayout(func(l *store.BuildLayout) { l.ServerFolders = clean })
}

// updateBuildLayout змінює .build-layout.json через fn і зберігає його.
func (a *App) updateBuildLayout(fn func(*store.BuildLayout)) error {
	st := a.cfg.Store()
	if st == nil {
		return fmt.Errorf("сховище не ініціалізовано")
	}
	layout := st.GetBuildLayout()
	fn(&layout)
	return st.SaveBuildLayout(layout)
}

// folderPtr — папка збірок або серверів, що віддає свої ID, назву та елементи.
type folderPtr[F any] interface {
	*F
	Parts() (id, name *string, items *[]string)
}

// cleanFolders прибирає папки без назви чи з повторним ID і елементи, що вже лежать в іншій папці.
func cleanFolders[F any, P folderPtr[F]](folders []F) []F {
	seen := map[string]bool{}
	seenItem := map[string]bool{}
	clean := make([]F, 0, len(folders))
	for _, f := range folders {
		id, name, items := P(&f).Parts()
		trimmed := strings.TrimSpace(*name)
		if trimmed == "" || *id == "" || seen[*id] {
			continue
		}
		seen[*id] = true
		kept := make([]string, 0, len(*items))
		for _, it := range *items {
			if it == "" || seenItem[it] {
				continue
			}
			seenItem[it] = true
			kept = append(kept, it)
		}
		*name, *items = trimmed, kept
		clean = append(clean, f)
	}
	return clean
}

// Зберігається в .ui-state.json (instancesDir), НЕ в localStorage — див. store.UIState.
func (a *App) GetUIState() store.UIState {
	st := a.cfg.Store()
	if st == nil {
		return store.UIState{}
	}
	return st.GetUIState()
}

func (a *App) SaveUIState(s store.UIState) error {
	st := a.cfg.Store()
	if st == nil {
		return fmt.Errorf("сховище не ініціалізовано")
	}
	return st.SaveUIState(s)
}

// migrateLayoutFromSettingsOnce один раз переносить порядок збірок і теки з налаштувань у сховище.
func (a *App) migrateLayoutFromSettingsOnce() store.BuildLayout {
	st := a.cfg.Store()
	if st == nil {
		s := a.cfg.GetSettings()
		return store.BuildLayout{PackOrder: s.PackOrder, PackPinned: s.PackPinned, PackFolders: s.PackFolders}
	}
	layout := st.GetBuildLayout()
	if len(layout.PackOrder) > 0 || len(layout.PackPinned) > 0 || len(layout.PackFolders) > 0 {
		return layout
	}
	s := a.cfg.GetSettings()
	if len(s.PackOrder) == 0 && len(s.PackPinned) == 0 && len(s.PackFolders) == 0 {
		return layout
	}
	layout = store.BuildLayout{
		PackOrder:     s.PackOrder,
		PackPinned:    s.PackPinned,
		PackFolders:   s.PackFolders,
		ServerFolders: layout.ServerFolders,
	}
	if err := st.SaveBuildLayout(layout); err != nil {
		log.Printf("migrateLayoutFromSettingsOnce: не вдалось зберегти .build-layout.json: %v", err)
		return store.BuildLayout{PackOrder: s.PackOrder, PackPinned: s.PackPinned, PackFolders: s.PackFolders}
	}
	s.PackOrder = nil
	s.PackPinned = nil
	s.PackFolders = nil
	if err := a.cfg.UpdateSettings(s); err != nil {
		log.Printf("migrateLayoutFromSettingsOnce: не вдалось очистити settings.json: %v", err)
	}
	return layout
}
