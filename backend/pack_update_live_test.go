//go:build integration

package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/modmatch"
)

// «Оновити всі» на копії справжньої збірки (SHAURMA_LIVE_MODS): нічого не губиться, не двоїться й не відкочується.
func TestLiveUpdateAll(t *testing.T) {
	root, mc, loader := os.Getenv("SHAURMA_LIVE_MODS"), os.Getenv("SHAURMA_LIVE_MC"), os.Getenv("SHAURMA_LIVE_LOADER")
	if root == "" {
		t.Skip("SHAURMA_LIVE_MODS не задано")
	}
	a, base := livePack(t, mc, loader)
	dir := filepath.Join(base, "mods")
	_ = os.MkdirAll(dir, 0755)
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(root, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(filepath.Join(dir, e.Name()), data, 0644)
	}
	ids := func(list []model.ModEntry) (out []string) {
		for _, m := range list {
			if !strings.HasPrefix(m.FileName, m.ID) { // без метаданих ID — це назва файлу з версією
				out = append(out, m.ID)
			}
		}
		slices.Sort(out)
		return out
	}
	before := a.CheckModUpdates("pack", mc, loader)
	res := a.UpdateAllMods("pack", mc, loader, true)
	for _, f := range res.Failed {
		t.Errorf("не оновилось: %s", f)
	}
	a.invalidateModUpdateCache("pack")
	after := a.CheckModUpdates("pack", mc, loader)
	have := ids(after)
	for _, id := range ids(before) {
		if !slices.Contains(have, id) {
			t.Errorf("мод зник: %s", id)
		}
	}
	for _, g := range modmatch.DuplicateGroups(after) {
		t.Errorf("дублікат: %s (%s, %s)", g.Sha1, g.Mods[0].FileName, g.Mods[1].FileName)
	}
	was := map[string]string{}
	for _, m := range before {
		was[m.ID] = m.FileName
	}
	left := 0
	for _, m := range after {
		if m.HasUpdate {
			left++
			t.Logf("досі «є оновлення»: %s → %s", m.FileName, m.LatestVersion)
		}
		if m.Incompatible && was[m.ID] != m.FileName {
			t.Errorf("оновилось на чужий лоадер: %s (%s)", m.FileName, m.IncompatibleReason)
		}
		if was[m.ID] == "" {
			t.Logf("додано бібліотеку: %s", m.FileName)
		}
	}
	entries, _ = os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".part") {
			t.Errorf("лишився недокачаний файл %s", e.Name())
		}
	}
	t.Logf("було %d, оновлено %d, стало %d, лишилось оновлень %d", len(before), len(res.Updated), len(after), left)
}

// Невдале завантаження не чіпає встановлений мод.
func TestLiveFailedUpdateKeepsMod(t *testing.T) {
	a, base := livePack(t, "1.21.1", "fabric")
	if _, err := a.InstallBrowserContentVersion("pack", "modrinth", "gvQqBUqZ", "", "mods", false); err != nil {
		t.Fatal(err)
	}
	was := packFiles(base, "mods")
	m := a.ScanModsFull("pack")[0]
	m.Source, m.ProjectID, m.LatestVersion = "modrinth", "gvQqBUqZ", "9"
	for _, url := range []string{"https://cdn.modrinth.com/data/nope/versions/nope/a.jar", "https://api.modrinth.com/v2/tag/loader#a.jar"} {
		m.LatestURL = url
		if err := a.UpdateOneMod("pack", m, false); err == nil {
			t.Errorf("%s: очікували помилку", url)
		}
		if got := packFiles(base, "mods"); !slices.Equal(got, was) {
			t.Errorf("після невдачі: %v, було %v", got, was)
		}
	}
}
