package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"shaurma-launcher-backend/internal/builds"
	"shaurma-launcher-backend/internal/modsource"
	"shaurma-launcher-backend/internal/multibuild"
)

func readGame(t *testing.T, a *App, id, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(a.gameDir(id), filepath.FromSlash(rel)))
	if err != nil {
		return ""
	}
	return string(b)
}

// Варіант у фоні: одразу видимий і зайнятий; скасований не лишає слідів, обірваний прибирається під час запуску.
func TestVariantCreatedInBackground(t *testing.T) {
	a := newCloudTestApp(t)
	a.dlTransient = map[string]*builds.Progress{}
	put(t, filepath.Join(a.gameDir("x"), "mods", "a.jar"), "mod a")
	multiMu.Lock() // тримаємо збирання на місці
	id, err := a.CreateVariant(CreateVariantRequest{Parent: "x", Label: "Фон"})
	if err != nil {
		t.Fatal(err)
	}
	if a.shareLockErr("build", id) == nil || a.memberBusyErr(id) == nil {
		t.Fatal("недороблений варіант можна запустити чи змінити")
	}
	if _, p := a.packStatus(id); p == nil || p.Mode != variantMode {
		t.Fatal("прогресу не видно", p)
	}
	if changed, err := a.SyncVariant("x"); err != nil || changed {
		t.Fatal("сторінка чекає на створення", err)
	}
	gone := make(chan error)
	go func() { gone <- a.DeletePack(id) }()
	time.Sleep(20 * time.Millisecond)
	multiMu.Unlock()
	if err := <-gone; err != nil {
		t.Fatal(err)
	}
	if _, ok := a.customPacks.Get(id); ok || pathExists(filepath.Join(a.cfg.InstancesDir(), "x", "variants")) || a.buildsReg.Exists(id) {
		t.Fatal("після скасування лишилися сліди")
	}

	id, err = a.CreateVariant(CreateVariantRequest{Parent: "x", Label: "Фон"})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; variantJobErr(id) != nil; i++ {
		if i > 500 {
			t.Fatal("створення не завершилось")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !a.buildsReg.Exists(id) || readGame(t, a, id, "mods/a.jar") != "mod a" {
		t.Fatal("варіант не створено")
	}

	// Вимкнення ПК посеред створення.
	half, _, err := a.createVariant(t.Context(), CreateVariantRequest{Parent: "x", Label: "Половина"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	a.dropUnfinishedVariants()
	if _, ok := a.customPacks.Get(half); ok {
		t.Fatal("недороблений варіант лишився")
	}
	if _, ok := a.customPacks.Get(id); !ok {
		t.Fatal("разом із недоробленим зник готовий")
	}
}

// Джерело модів основи оновилось, а сама основа запущена: варіант бере свіже, файли основи й джерела цілі.
func TestVariantTakesFreshSourceOfBusyBase(t *testing.T) {
	a := newCloudTestApp(t)
	src := filepath.Join(t.TempDir(), "dev.jar")
	put(t, src, "v1")
	put(t, filepath.Join(a.gameDir("x"), "mods", "dev.jar"), "v1")
	if _, err := a.packSourceStore("x").Add(modsource.KindFile, src, a.instanceModsDir("x")); err != nil {
		t.Fatal(err)
	}
	id, err := a.createVariantNow(CreateVariantRequest{Parent: "x", Label: "Тест"})
	if err != nil {
		t.Fatal(err)
	}
	put(t, src, "v2 довша")
	if _, err := a.assembleVariant(id, nil); err != nil {
		t.Fatal(err)
	}
	if got := readGame(t, a, id, "mods/dev.jar"); got != "v2 довша" {
		t.Fatal("варіант має", got)
	}
	if got := readGame(t, a, "x", "mods/dev.jar"); got != "v1" {
		t.Fatal("зачеплено основу:", got)
	}
	// Перезапис джерела на місці не повинен псувати ні сховище, ні варіант.
	put(t, src, "v3")
	if got := readGame(t, a, id, "mods/dev.jar"); got != "v2 довша" {
		t.Fatal("варіант пов'язаний із файлом джерела:", got)
	}
	a.syncPackSources("x", nil)
	if _, err := a.assembleVariant(id, nil); err != nil {
		t.Fatal(err)
	}
	if x, v := readGame(t, a, "x", "mods/dev.jar"), readGame(t, a, id, "mods/dev.jar"); x != "v3" || v != "v3" {
		t.Fatal(x, v)
	}
}

// Частина файлів — один раз, частина — постійно; варіант без зв'язку може почати успадковувати.
func TestVariantMixedRules(t *testing.T) {
	a := newCloudTestApp(t)
	for name, text := range map[string]string{"config/a.json": "a1", "config/b.json": "b1", "config/c.json": "c1"} {
		put(t, filepath.Join(a.gameDir("x"), filepath.FromSlash(name)), text)
	}
	off := func() multibuild.Rules {
		r := multibuild.DefaultRules("x")
		for c := range r.Categories {
			r.Categories[c] = multibuild.Rule{Mode: multibuild.ModeOff}
		}
		return r
	}
	rules := off()
	id, err := a.createVariantNow(CreateVariantRequest{Parent: "x", Label: "Мікс", Rules: &rules})
	if err != nil {
		t.Fatal(err)
	}
	if p, _ := a.customPacks.Get(id); p.Multi.Parent != "" {
		t.Fatal("зв'язок без правил")
	}
	put(t, filepath.Join(a.gameDir(id), "config", "b.json"), "моє")
	rules = off()
	rules.Paths = []multibuild.PathRule{{Path: "config/a.json", Mode: multibuild.ModeSync}, {Path: "config/b.json", Mode: multibuild.ModeOnce}}
	if err := a.UpdateVariantRules(id, rules); err != nil {
		t.Fatal(err)
	}
	if p, _ := a.customPacks.Get(id); p.Multi.Parent != "x" || p.Multi.CopiedFrom != "" {
		t.Fatal("зв'язок не з'явився")
	}
	put(t, filepath.Join(a.gameDir("x"), "config", "a.json"), "a2 нове")
	put(t, filepath.Join(a.gameDir("x"), "config", "b.json"), "b2 нове")
	if _, err := a.SyncVariant(id); err != nil {
		t.Fatal(err)
	}
	if x, y, z := readGame(t, a, id, "config/a.json"), readGame(t, a, id, "config/b.json"), readGame(t, a, id, "config/c.json"); x != "a2 нове" || y != "b1" || z != "" {
		t.Fatal(x, y, z)
	}
}
