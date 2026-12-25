package main

import (
	"path/filepath"
	"testing"

	"shaurma-launcher-backend/internal/custompack"
	"shaurma-launcher-backend/internal/multibuild"
)

// Успадкування переживає хмару, навіть якщо моди вибрано не для всіх: правила йдуть разом із варіантом завжди.
func TestCloudInheritanceSurvivesSelection(t *testing.T) {
	for _, c := range []struct {
		name      string
		root, own []string
	}{
		{"усе", []string{"mods", "config"}, []string{"mods", "config"}},
		{"варіант без модів", []string{"mods", "config"}, []string{"config"}},
		{"головна без модів", []string{"config"}, []string{"mods", "config"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			pc, _, _ := twoPCs(t, map[string]string{"config/a": "1"})
			game := func(a *App, id, rel string) string { return text(filepath.Join(a.gameDir(id), filepath.FromSlash(rel))) }
			put(t, filepath.Join(pc.gameDir("x"), "mods", "base.jar"), "base 1")
			id, err := pc.createVariantNow(CreateVariantRequest{Parent: "x", Label: "Друзі"})
			if err != nil {
				t.Fatal(err)
			}
			put(t, filepath.Join(pc.gameDir(id), "mods", "own.jar"), "own")
			for _, q := range []CloudPushRequest{{Kind: "pack", ID: "x", Included: c.root}, {Kind: "pack", ID: id, Included: c.own, Together: true}} {
				if _, err := pc.cloudPushNow(q); err != nil {
					t.Fatal(err)
				}
			}
			link, _ := pc.loadLink("pack", "x")
			vlink, _ := pc.loadLink("pack", id)
			cloudState.repos = nil
			third := newCloudTestApp(t)
			if _, _, err := third.customPacks.Update("x", func(p *custompack.Pack) error { p.Loader, p.LoaderVersion = "vanilla", ""; return nil }); err != nil {
				t.Fatal(err)
			}
			root, err := third.CloudInstall("", link.CloudID, "")
			if err != nil {
				t.Fatal(err)
			}
			v := third.cloudLocal(vlink.Account, vlink.CloudID)
			p, _ := third.customPacks.Get(v)
			rules, ok := multibuild.LoadRules(third.gameDir(v))
			if p.Multi.Parent != root || !ok || !rules.Inherits() || game(third, v, "mods/base.jar") != "base 1" {
				t.Fatal("успадкування втрачено")
			}
			// Основа отримує нову версію файлу: варіант має взяти її.
			put(t, filepath.Join(third.gameDir(root), "mods", "base.jar"), "base 2 new")
			put(t, filepath.Join(third.gameDir(root), "mods", "later.jar"), "later")
			if _, err := third.SyncVariant(v); err != nil {
				t.Fatal(err)
			}
			// Без модів у головній варіант зберігає свою копію й питає про новішу; нове він бере, як і раніше.
			want := "base 2 new"
			if c.root[0] != "mods" {
				want = "base 1"
				if conflicts, _ := multibuild.LoadLock(third.gameDir(v)).Problems(); len(conflicts) != 1 {
					t.Fatal("гравець не дізнається про новішу версію в основі:", conflicts)
				}
			}
			if game(third, v, "mods/base.jar") != want || game(third, v, "mods/later.jar") != "later" {
				t.Fatal("варіант не оновлюється від основи")
			}
		})
	}
}
