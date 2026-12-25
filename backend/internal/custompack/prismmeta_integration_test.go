package custompack

import (
	"strings"
	"testing"
)

// TestNeoForgeLoaderVersions1201 — версії NeoForge для Minecraft 1.20.1.
func TestNeoForgeLoaderVersions1201(t *testing.T) {
	p := NewVersionsProvider()

	list, err := p.GetNeoForgeLoaderVersions("1.20.1")
	if err != nil {
		t.Fatalf("NeoForge 1.20.1 має повернути список, отримали помилку: %v", err)
	}
	if len(list) == 0 {
		t.Fatal("NeoForge 1.20.1 має мати версії (47.1.x) — список порожній")
	}

	for _, v := range list {
		if !strings.HasPrefix(v.Version, "47.") {
			t.Errorf("NeoForge 1.20.1 версія %q неочікувана — очікували 47.x", v.Version)
		}
	}

	recCount := 0
	for _, v := range list {
		if v.Recommended {
			recCount++
		}
	}
	if recCount == 0 {
		t.Error("хоча б одна версія NeoForge 1.20.1 має бути позначена як рекомендована")
	}
	t.Logf("NeoForge 1.20.1: %d версій, найновіша (перша) = %s, рекомендована = %s",
		len(list), list[0].Version, recName(list))
}

// TestForgeLoaderVersions1201 — Forge 1.20.1 через мета-сервер.
func TestForgeLoaderVersions1201(t *testing.T) {
	p := NewVersionsProvider()

	list, err := p.GetForgeLoaderVersions("1.20.1")
	if err != nil {
		t.Fatalf("Forge 1.20.1 має повернути список, отримали помилку: %v", err)
	}
	if len(list) == 0 {
		t.Fatal("Forge 1.20.1 має мати версії — список порожній")
	}

	recommended := recName(list)
	if recommended == "" {
		t.Error("хоча б одна версія Forge 1.20.1 має бути позначена як рекомендована")
	}
	if recommended != "47.4.10" {
		t.Logf("зауваження: Forge 1.20.1 рекомендує %s (раніше було 47.4.10)", recommended)
	}

	if len(list) > 1 && list[0].Version == list[1].Version {
		t.Error("список не має містити дублікатів версій")
	}
	t.Logf("Forge 1.20.1: %d версій, найновіша (перша) = %s, рекомендована = %s",
		len(list), list[0].Version, recommended)
}

// recName повертає версію з Recommended=true, або "" якщо такої немає.
func recName(list []LoaderVersionEntry) string {
	for _, v := range list {
		if v.Recommended {
			return v.Version
		}
	}
	return ""
}

// TestGetAvailableLoaders1201 — для 1.20.1 мають бути доступні і Forge, і NeoForge.
func TestGetAvailableLoaders1201(t *testing.T) {
	p := NewVersionsProvider()

	loaders := p.GetAvailableLoaders("1.20.1")
	hasNeo, hasForge, hasFabric, hasQuilt := false, false, false, false
	for _, l := range loaders {
		switch l {
		case LoaderNeoForge:
			hasNeo = true
		case LoaderForge:
			hasForge = true
		case LoaderFabric:
			hasFabric = true
		case LoaderQuilt:
			hasQuilt = true
		}
	}
	if !hasNeo {
		t.Error("NeoForge має бути доступний для 1.20.1 (47.1.x на мета-сервері)")
	}
	if !hasForge {
		t.Error("Forge має бути доступний для 1.20.1")
	}
	if !hasFabric {
		t.Error("Fabric має бути доступний для 1.20.1")
	}
	if !hasQuilt {
		t.Error("Quilt має бути доступний для 1.20.1")
	}
}

func TestNeoForgeUnsupportedMC(t *testing.T) {
	p := NewVersionsProvider()

	list, err := p.GetNeoForgeLoaderVersions("99.99.99")
	if err == nil {
		if len(list) > 0 {
			t.Fatalf("NeoForge не підтримує 99.99.99, отримали %d версій", len(list))
		}
		t.Skip("Мета-сервер не віддав помилку для 99.99.99, але список порожній")
	}
	if !strings.Contains(err.Error(), "не підтримує") {
		t.Errorf("помилка має містити 'не підтримує', отримали: %v", err)
	}
}
