package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"shaurma-launcher-backend/internal/java"
	"shaurma-launcher-backend/internal/minecraft"
	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/servers"
)

// HealthCheckSeverity — рівень серйозності пункту перевірки.
type HealthCheckSeverity string

const (
	HealthOK      HealthCheckSeverity = "ok"
	HealthWarning HealthCheckSeverity = "warning"
	HealthError   HealthCheckSeverity = "error"
)

// HealthCheckItem — один пункт звіту: що перевіряли, що знайшли, чи можна виправити автоматично.
type HealthCheckItem struct {
	ID            string              `json:"id"`
	Severity      HealthCheckSeverity `json:"severity"`
	Title         string              `json:"title"`
	Detail        string              `json:"detail,omitempty"`
	Fixable       bool                `json:"fixable"`
	FixActionID   string              `json:"fixActionId,omitempty"`
	AllocatedMB   int                 `json:"allocatedMb,omitempty"`
	AvailableMB   int64               `json:"availableMb,omitempty"`
	RecommendedMB int                 `json:"recommendedMb,omitempty"`
	TotalMB       int64               `json:"totalMb,omitempty"`
	SuggestedMB   int                 `json:"suggestedMb,omitempty"`
	RAMIssue      string              `json:"ramIssue,omitempty"`
}

// suggestRAM — безпечне значення пам'яті для збірки.
func suggestRAM(allocated, recommended int, available int64) int {
	want := recommended
	if want <= 0 {
		want = allocated
	}
	if available > 0 {
		limit := int(available) - 1024
		if limit < want {
			want = limit
		}
	}
	want = want / 512 * 512
	if want < 2048 {
		want = 2048
	}
	return want
}

// HealthCheckReport — повний звіт по збірці.
type HealthCheckReport struct {
	PackID  string              `json:"packId"`
	Items   []HealthCheckItem   `json:"items"`
	Overall HealthCheckSeverity `json:"overall"`
}

// RunPackHealthCheck виконує всі перевірки здоров'я збірки і повертає зведений звіт.
func (a *App) RunPackHealthCheck(packID string) HealthCheckReport {
	items := []HealthCheckItem{}

	storage := a.GetStorageUsage()
	const diskThresholdMB = 2048
	if storage.FreeDiskMB < diskThresholdMB {
		severity := HealthWarning
		if storage.FreeDiskMB < 512 {
			severity = HealthError
		}
		items = append(items, HealthCheckItem{
			ID:          "disk",
			Severity:    severity,
			Title:       fmt.Sprintf("Мало вільного місця на диску (%d МБ)", storage.FreeDiskMB),
			Detail:      "Рекомендується мінімум 2 ГБ вільного місця для стабільної роботи.",
			Fixable:     true,
			FixActionID: "cleanup_storage",
		})
	} else {
		items = append(items, HealthCheckItem{
			ID:       "disk",
			Severity: HealthOK,
			Title:    fmt.Sprintf("Місця на диску достатньо (%d МБ вільно)", storage.FreeDiskMB),
		})
	}

	issues := a.CheckPreLaunchModIssues(packID)
	if len(issues.Duplicates) > 0 {
		names := make([]string, 0, len(issues.Duplicates))
		for _, g := range issues.Duplicates {
			for i, m := range g.Mods {
				if i == 0 {
					names = append(names, m.Name)
				}
			}
		}
		items = append(items, HealthCheckItem{
			ID:          "duplicates",
			Severity:    HealthWarning,
			Title:       fmt.Sprintf("Знайдено %d дублікат(и) модів", len(issues.Duplicates)),
			Detail:      strings.Join(names, ", "),
			Fixable:     true,
			FixActionID: "remove_duplicate_mods",
		})
	} else {
		items = append(items, HealthCheckItem{
			ID:       "duplicates",
			Severity: HealthOK,
			Title:    "Дублікатів модів не знайдено",
		})
	}

	if ram := healthRAMItem(a.GetLaunchWarnings(packID)); ram != nil {
		items = append(items, *ram)
	}

	return HealthCheckReport{
		PackID:  packID,
		Items:   items,
		Overall: worstSeverity(items),
	}
}

func healthRAMItem(w model.LaunchWarnings) *HealthCheckItem {
	if !w.WarningsEnabled {
		return nil
	}

	item := &HealthCheckItem{
		ID: "ram", Severity: HealthOK, Title: fmt.Sprintf("Ліміт пам’яті гри: %d МБ", w.EffectiveRAMMB),
		AllocatedMB: w.EffectiveRAMMB, AvailableMB: w.AvailableRAMMB, RecommendedMB: w.RecommendedRAMMB, TotalMB: w.TotalRAMMB,
	}
	switch {
	case w.ShowLowRam:
		item.RAMIssue = "low"
		item.Title = "Ліміт гри перевищує доступну RAM"
	case w.ShowRecommended:
		item.RAMIssue = "recommended"
		item.Title = "Ліміт гри нижчий за рекомендований"
	default:
		return item
	}

	item.Severity = HealthWarning
	item.Fixable = true
	item.FixActionID = "set_ram"
	item.SuggestedMB = suggestRAM(w.EffectiveRAMMB, w.RecommendedRAMMB, w.AvailableRAMMB)
	if w.TotalRAMMB > 0 && int64(item.SuggestedMB) > w.AvailableRAMMB-1024 {
		item.SuggestedMB = 0
	}
	return item
}

// packJavaMajor повертає потрібний мажор Java для збірки.
func (a *App) packJavaMajor(packID string) int {
	builds := a.GetBuilds()
	mcBase := filepath.Join(a.cfg.Dir(), "minecraft")
	for _, v := range builds {
		if v.Build.ID != packID {
			continue
		}
		if j, err := loadVersionJSON(mcBase, minecraft.LoaderVersionID(v.Build.Loader, v.Build.MCVersion, v.Build.LoaderVersion)); err == nil {
			if m := minecraft.EffectiveJavaMajor(j, mcBase); m > 0 {
				return m
			}
		}
		if j, err := loadVersionJSON(mcBase, v.Build.MCVersion); err == nil {
			if m := minecraft.EffectiveJavaMajor(j, mcBase); m > 0 {
				return m
			}
		}
		return java.RecommendedMajor(v.Build.MCVersion)
	}
	return 21
}

// RunHealthCheckFix виконує одну дію, запропоновану перевіркою збірки.
func (a *App) RunHealthCheckFix(packID, actionID string) error {
	switch actionID {
	case "cleanup_storage":
		a.CleanupOrphanLibraries()
		a.CleanupOrphanAssets()
		return nil

	case "remove_duplicate_mods":
		issues := a.CheckPreLaunchModIssues(packID)
		for _, g := range issues.Duplicates {
			keepIdx := 0
			for i, m := range g.Mods {
				if m.Enabled {
					keepIdx = i
					break
				}
			}
			for i, m := range g.Mods {
				if i == keepIdx {
					continue
				}
				if err := a.DeleteMod(packID, m.FileName); err != nil {
					return fmt.Errorf("не вдалося видалити %s: %w", m.FileName, err)
				}
			}
		}
		return nil

	case "install_java":
		major := a.packJavaMajor(packID)
		_, err := a.javaInst.EnsureMajor(major)
		servers.InvalidateJavaPathCache()
		return err

	default:
		return fmt.Errorf("невідомий actionID: %s", actionID)
	}
}

func worstSeverity(items []HealthCheckItem) HealthCheckSeverity {
	result := HealthOK
	for _, it := range items {
		if it.Severity == HealthError {
			return HealthError
		}
		if it.Severity == HealthWarning {
			result = HealthWarning
		}
	}
	return result
}
