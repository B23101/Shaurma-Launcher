package main

import (
	"os"
	"path/filepath"
	"testing"

	"shaurma-launcher-backend/internal/mods"
	"shaurma-launcher-backend/internal/multibuild"
)

// Увесь шлях гравця: створити варіант, оновити основу, спробувати «дурні» дії,
// видалити основу й повернути варіант із кошика.
func TestMultiBuildLifecycle(t *testing.T) {
	a := newCloudTestApp(t)
	put(t, filepath.Join(a.gameDir("x"), "mods", "a.jar"), "mod a")
	put(t, filepath.Join(a.gameDir("x"), "config", "c.json"), "{}")
	put(t, filepath.Join(a.gameDir("x"), "saves", "Мапа", "level.dat"), "world")

	for _, bad := range []string{"", "   "} {
		if _, err := a.createVariantNow(CreateVariantRequest{Parent: "x", Label: bad}); err == nil {
			t.Fatal("порожня назва")
		}
	}
	id, err := a.createVariantNow(CreateVariantRequest{Parent: "x", Label: "../../Друзі", Worlds: []string{"Мапа"}})
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(a.cfg.InstancesDir(), "x", "variants", "Друзі", ".minecraft"); a.gameDir(id) != want {
		t.Fatal("тека варіанта:", a.gameDir(id), "замість", want)
	}
	exists := func(pack, rel string) bool {
		_, err := os.Stat(filepath.Join(a.gameDir(pack), filepath.FromSlash(rel)))
		return err == nil
	}
	if !exists(id, "mods/a.jar") || !exists(id, "saves/Мапа/level.dat") {
		t.Fatal("варіант не зібрано")
	}
	if _, err := a.createVariantNow(CreateVariantRequest{Parent: "x", Label: "../../друзі"}); err == nil {
		t.Fatal("дубль назви")
	}
	if err := a.modsLockedErr(id, "a.jar"); err == nil {
		t.Fatal("успадкований мод не заблоковано")
	}
	for _, w := range []string{"..", "../x", "a/b", "немає"} {
		if err := a.CopyWorldFrom(id, "x", w); err == nil {
			t.Fatal("прийнято світ", w)
		}
	}

	child, err := a.createVariantNow(CreateVariantRequest{Parent: id, Label: "PvP"})
	if err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(a.gameDir("x"), "mods", "b.jar"), "mod b")
	if changed, err := a.SyncVariant("x"); err != nil || changed || exists(id, "mods/b.jar") {
		t.Fatal("відкрита основа не має чіпати варіантів:", changed, err)
	}
	if changed, err := a.SyncVariant(child); err != nil || !changed {
		t.Fatal(err)
	}
	if !exists(id, "mods/b.jar") || !exists(child, "mods/b.jar") {
		t.Fatal("оновлення не дійшло по ланцюгу")
	}

	if err := a.DeletePack("x"); err == nil {
		t.Fatal("основу видалено разом із варіантами мовчки")
	}
	if err := a.DeletePack(id); err == nil {
		t.Fatal("середню ланку видалено без вибору")
	}
	if err := a.DeleteVariants(id, "reparent"); err != nil {
		t.Fatal(err)
	}
	if p, _ := a.customPacks.Get(child); p.Multi == nil || p.Multi.Parent != "x" {
		t.Fatalf("нащадка не передано вище: %+v", p.Multi)
	}
	trash := a.ListVariantTrash()
	if len(trash) != 1 {
		t.Fatal("кошик", trash)
	}
	if _, err := a.RestoreVariant("../x"); err == nil {
		t.Fatal("шлях у ключі кошика")
	}
	a.collectStore()
	if _, err := a.RestoreVariant(trash[0].Key); err != nil {
		t.Fatal(err)
	}
	if !exists(id, "mods/a.jar") {
		t.Fatal("після відновлення файлів немає")
	}

	if err := a.DeleteVariants("x", "reparent"); err == nil {
		t.Fatal("головну видалено, а варіанти лишились")
	}
	put(t, filepath.Join(a.gameDir("x"), "options.txt"), "fov:0.5\n")
	if err := a.SetSameOptions(id, true); err != nil {
		t.Fatal(err)
	}
	if !exists(child, "options.txt") {
		t.Fatal("однакові налаштування не дійшли до всіх варіантів")
	}

	// Нова назва головної: варіанти переїжджають разом із нею й не гублять зв'язків.
	if err := a.SetVariantDefault("x", "export", id); err != nil {
		t.Fatal(err)
	}
	if _, err := a.ChangeCustomPackID("x", "y"); err != nil {
		t.Fatal(err)
	}
	view := a.GetMultiBuild("y")
	if len(view.Variants) != 3 || view.ExportID != "y--Друзі" || len(view.Shared) != 1 || len(view.Shared[0].Members) != 3 {
		t.Fatalf("після зміни ID: %+v", view)
	}
	put(t, filepath.Join(a.gameDir("y"), "mods", "c.jar"), "mod c")
	for _, pack := range []string{"y--Друзі", "y--PvP"} {
		if _, err := a.SyncVariant(pack); err != nil {
			t.Fatal(err)
		}
	}
	ids := []string{"y--Друзі", "y--PvP"}
	for _, pack := range ids {
		if !exists(pack, "mods/c.jar") || !a.buildsReg.Exists(pack) {
			t.Fatal("зв'язок з основою втрачено:", pack)
		}
	}
	last, err := a.createVariantNow(CreateVariantRequest{Parent: "y--Друзі", Label: "Онук"})
	if err != nil {
		t.Fatal(err)
	}
	if !exists(last, "options.txt") || len(a.GetMultiBuild("y").Shared[0].Members) != 4 {
		t.Fatal("новий варіант не отримав однакових налаштувань")
	}

	// Відокремлений забирає своїх нащадків і виходить із теки головної.
	if err := a.DetachVariant("y--Друзі"); err != nil {
		t.Fatal(err)
	}
	if a.packDir("y--Друзі", "") != filepath.Join(a.cfg.InstancesDir(), "y--Друзі") || !exists("y--Друзі--Онук", "mods/a.jar") {
		t.Fatal("відокремлення:", a.packDir("y--Друзі", ""))
	}
	for _, root := range []string{"y", "y--Друзі"} {
		if err := a.DeleteVariants(root, "detach"); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range a.customPacks.List() {
		if p.Multi != nil {
			t.Fatalf("лишився зв'язок: %s %+v", p.ID, p.Multi)
		}
	}
	for _, pack := range []string{"y--PvP", "y--Друзі--Онук"} {
		if !exists(pack, "mods/a.jar") || !exists(pack, "mods/b.jar") {
			t.Fatal("після видалення головної втрачено файли:", pack)
		}
	}
}

// Варіанти, створені поруч із головною, переїжджають у її теку й працюють далі.
func TestVariantDirMigration(t *testing.T) {
	a := newCloudTestApp(t)
	put(t, filepath.Join(a.gameDir("x"), "mods", "a.jar"), "mod a")
	id, err := a.createVariantNow(CreateVariantRequest{Parent: "x", Label: "Друзі"})
	if err != nil {
		t.Fatal(err)
	}
	inside, beside := a.packDir(id, ""), filepath.Join(a.cfg.InstancesDir(), id)
	if err := os.Rename(inside, beside); err != nil {
		t.Fatal(err)
	}
	if a.packDir(id, "") != beside {
		t.Fatal("старе місце не розпізнано")
	}
	a.migrateVariantDirs()
	if a.packDir(id, "") != inside {
		t.Fatal("не перенесено:", a.packDir(id, ""))
	}
	put(t, filepath.Join(a.gameDir("x"), "mods", "b.jar"), "mod b")
	rep, err := a.assembleVariant(id, nil)
	if err != nil || rep.Added != 1 || rep.Removed != 0 {
		t.Fatalf("після перенесення: %+v %v", rep, err)
	}
}

// «Взяти один раз»: файл стає власним, стара версія мода не дублюється, основа не чіпається.
func TestTakeOnce(t *testing.T) {
	a := newCloudTestApp(t)
	put(t, filepath.Join(a.gameDir("x"), "config", "deep", "c.json"), "one")
	rules := multibuild.DefaultRules("x")
	for c := range rules.Categories {
		rules.Categories[c] = multibuild.Rule{Mode: multibuild.ModeOff}
	}
	rules.Categories[multibuild.CatMods] = multibuild.Rule{Mode: multibuild.ModeSync}
	id, err := a.createVariantNow(CreateVariantRequest{Parent: "x", Label: "Друзі", Rules: &rules})
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(a.gameDir(id), "config", "deep", "c.json")
	put(t, file, "mine")
	for _, bad := range []string{"../x", "/etc", ""} {
		if _, err := a.TakeOnce(id, []string{bad}); err == nil {
			t.Fatal("прийнято шлях", bad)
		}
	}
	if n, err := a.TakeOnce(id, []string{"config"}); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	put(t, filepath.Join(a.gameDir("x"), "config", "deep", "c.json"), "two")
	if _, err := a.assembleVariant(id, nil); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(file); string(data) != "one" {
		t.Fatalf("файл мав лишитись разовою копією: %q", data)
	}
	kept, _ := filepath.Glob(filepath.Join(a.gameDir(id), multibuild.ServiceDir, "replaced", "*", "config", "deep", "c.json"))
	if len(kept) != 1 {
		t.Fatal("власну версію не збережено")
	}
}

// Звичайний перемикач мода у варіанті діє лише в ньому й переживає оновлення основи.
func TestVariantToggleIsLocal(t *testing.T) {
	a := newCloudTestApp(t)
	a.modMgr = mods.NewManager()
	put(t, filepath.Join(a.gameDir("x"), "mods", "a.jar"), "mod a")
	id, err := a.createVariantNow(CreateVariantRequest{Parent: "x", Label: "Друзі"})
	if err != nil {
		t.Fatal(err)
	}
	has := func(pack, file string) bool {
		_, err := os.Stat(filepath.Join(a.gameDir(pack), "mods", file))
		return err == nil
	}
	for _, enabled := range []bool{false, true, false} {
		name := "a.jar"
		if enabled {
			name = "a.jar.disabled"
		}
		if err := a.ToggleMod(id, name, enabled); err != nil {
			t.Fatal(err)
		}
		put(t, filepath.Join(a.gameDir("x"), "mods", "b.jar"), "mod b "+name)
		rep, err := a.assembleVariant(id, nil)
		if err != nil {
			t.Fatal(err)
		}
		if has(id, "a.jar") != enabled || has(id, "a.jar.disabled") == enabled || len(rep.Missing) != 0 {
			t.Fatalf("enabled=%v: стан %v %v, missing %v", enabled, has(id, "a.jar"), has(id, "a.jar.disabled"), rep.Missing)
		}
		if !has("x", "a.jar") {
			t.Fatal("основу змінено")
		}
	}
}

// Варіант отримує власні опис, вигляд і пам'ять, а основа лишається як була.
func TestVariantForm(t *testing.T) {
	a := newCloudTestApp(t)
	put(t, filepath.Join(a.gameDir("x"), "mods", "a.jar"), "mod a")
	pic := filepath.Join(t.TempDir(), "i.png")
	put(t, pic, "png")
	id, err := a.createVariantNow(CreateVariantRequest{Parent: "x", Label: "Друзі", Form: &CustomPackFormParams{
		Name: "чуже", Description: "опис", Color: "#112233", IconSrcPath: pic, UseCustomRAM: true, MinRAMMB: 1024, MaxRAMMB: 3072,
		MCVersion: "0.0", Loader: "forge", JavaProvider: "zulu"}})
	if err != nil {
		t.Fatal(err)
	}
	p, _ := a.customPacks.Get(id)
	if p.Name != "Моя збірка · Друзі" || p.Description != "опис" || p.Color != "#112233" || p.MaxRAMMB != 3072 || p.MCVersion != "1.20.1" || p.Loader != "fabric" {
		t.Fatalf("%+v", p)
	}
	if text(filepath.Join(a.packDir(id, ""), p.IconPath)) != "png" {
		t.Fatal("іконку не збережено:", p.IconPath)
	}
	if x, _ := a.customPacks.Get("x"); x.Description != "" || x.UseCustomRAM {
		t.Fatalf("змінено основу: %+v", x)
	}
}
