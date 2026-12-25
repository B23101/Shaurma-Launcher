package main

import (
	"os"
	"path/filepath"
	"testing"

	"shaurma-launcher-backend/internal/cloud"
	"shaurma-launcher-backend/internal/custompack"
	"shaurma-launcher-backend/internal/multibuild"
)

// Збірка з варіантами їде на інший ПК разом із деревом, правилами й далі оновлюється від основи.
func TestCloudVariants(t *testing.T) {
	drive := &fakeDrive{}
	old := cloudDrive
	cloudDrive = func(*App, string) cloud.Drive { return drive }
	defer func() { cloudDrive = old }()
	cloudState.repos = nil

	pc := newCloudTestApp(t)
	if _, _, err := pc.customPacks.Update("x", func(p *custompack.Pack) error { p.Loader, p.LoaderVersion = "vanilla", ""; return nil }); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(pc.gameDir("x"), "mods", "a.jar"), "mod a")
	put(t, filepath.Join(pc.gameDir("x"), "mods", "b.jar"), "mod b")
	rules := multibuild.DefaultRules("x")
	rules.Paths = []multibuild.PathRule{{Path: "mods/b.jar", Mode: multibuild.ModeOff}}
	id, err := pc.createVariantNow(CreateVariantRequest{Parent: "x", Label: "Друзі", Rules: &rules})
	if err != nil {
		t.Fatal(err)
	}
	child, err := pc.createVariantNow(CreateVariantRequest{Parent: id, Label: "Онук"})
	if err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(pc.gameDir(id), "mods", "own.jar"), "own")
	for _, pack := range []string{"x", id, child} {
		if _, err := pc.cloudPushNow(CloudPushRequest{Kind: "pack", ID: pack, Included: []string{"mods"}, Look: true, Settings: true, Together: pack != "x"}); err != nil {
			t.Fatal(pack, err)
		}
	}
	list, err := pc.CloudList("")
	if err != nil || len(list) != 3 {
		t.Fatal(list, err)
	}
	account := pc.loadCloudAccounts().Accounts[0].ID
	cloudID := map[string]string{}
	for _, e := range list {
		cloudID[e.LocalID] = e.ID
	}

	cloudState.repos = nil
	laptop := newCloudTestApp(t)
	// Без головної варіант стає самостійною повною збіркою без прив'язки.
	alone, err := laptop.CloudInstall("", cloudID[id], "")
	if err != nil {
		t.Fatal(err)
	}
	if p, _ := laptop.customPacks.Get(alone); p.Multi != nil || p.OriginName == "" || p.OriginVariant != "Друзі" ||
		text(filepath.Join(laptop.gameDir(alone), "mods", "own.jar")) != "own" || text(filepath.Join(laptop.gameDir(alone), "mods", "a.jar")) != "mod a" {
		t.Fatalf("самостійний варіант: %+v", p)
	}
	if l, err := laptop.loadLink(worldKindPack, alone); err != nil || l != nil {
		t.Fatal("самостійна збірка прив'язана до хмари:", l, err)
	}

	root, err := laptop.CloudInstall("", cloudID["x"], "")
	if err != nil {
		t.Fatal(err)
	}
	// Варіанти приходять разом із головною.
	v, g := laptop.cloudLocal(account, cloudID[id]), laptop.cloudLocal(account, cloudID[child])
	pv, _ := laptop.customPacks.Get(v)
	pg, _ := laptop.customPacks.Get(g)
	if pv.Multi == nil || pv.Multi.Parent != root || pg.Multi == nil || pg.Multi.Parent != v || pg.Multi.Group != root {
		t.Fatalf("дерево: %+v %+v", pv.Multi, pg.Multi)
	}
	if want := filepath.Join(laptop.packDir(root, ""), "variants", "Друзі"); laptop.packDir(v, "") != want {
		t.Fatal(laptop.packDir(v, ""), want)
	}
	put(t, filepath.Join(laptop.gameDir(root), "mods", "new.jar"), "new")
	if _, err := laptop.SyncVariant(g); err != nil {
		t.Fatal(err)
	}
	for _, pack := range []string{v, g} {
		dir := filepath.Join(laptop.gameDir(pack), "mods")
		if text(filepath.Join(dir, "new.jar")) != "new" || text(filepath.Join(dir, "a.jar")) != "mod a" {
			t.Fatal("варіант не оновлюється від основи:", pack)
		}
		if _, err := os.Stat(filepath.Join(dir, "b.jar")); err == nil {
			t.Fatal("виключений мод повернувся:", pack)
		}
	}

	// На першому ПК прибрали ще один успадкований мод — після оновлення він не повертається й не дратує питанням.
	rules, _ = multibuild.LoadRules(pc.gameDir(id))
	rules.Paths = append(rules.Paths, multibuild.PathRule{Path: "mods/a.jar", Mode: multibuild.ModeOff})
	if err := pc.UpdateVariantRules(id, rules); err != nil {
		t.Fatal(err)
	}
	cloudState.repos = nil
	if _, err := pc.cloudPushNow(CloudPushRequest{Kind: "pack", ID: id, Included: []string{"mods"}, Look: true, Settings: true}); err != nil {
		t.Fatal(err)
	}
	cloudState.repos = nil
	review, err := laptop.CloudReview("pack", v, "", false)
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, c := range review.Changes {
		paths = append(paths, c.Path)
	}
	if _, err := laptop.CloudApply("pack", v, "", false, paths, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := laptop.SyncVariant(v); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(laptop.gameDir(v), "mods", "a.jar")); err == nil {
		t.Fatal("прибраний на іншому ПК мод повернувся")
	}
	if text(filepath.Join(laptop.gameDir(root), "mods", "a.jar")) != "mod a" {
		t.Fatal("зачеплено головну збірку")
	}
	if _, missing := multibuild.LoadLock(laptop.gameDir(v)).Problems(); len(missing) != 0 {
		t.Fatal("лишились питання:", missing)
	}
}

// Варіант, відправлений окремо, — самостійна копія з позначкою; разом із головною — частина мультизбірки.
func TestCloudVariantAlone(t *testing.T) {
	drive := &fakeDrive{}
	old := cloudDrive
	cloudDrive = func(*App, string) cloud.Drive { return drive }
	defer func() { cloudDrive = old }()
	cloudState.repos = nil

	pc := newCloudTestApp(t)
	if _, _, err := pc.customPacks.Update("x", func(p *custompack.Pack) error { p.Loader, p.LoaderVersion = "vanilla", ""; return nil }); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(pc.gameDir("x"), "mods", "a.jar"), "mod a")
	id, err := pc.createVariantNow(CreateVariantRequest{Parent: "x", Label: "Друзі"})
	if err != nil {
		t.Fatal(err)
	}
	send := func(pack string, together bool) {
		t.Helper()
		if _, err := pc.cloudPushNow(CloudPushRequest{Kind: "pack", ID: pack, Included: []string{"mods"}, Look: true, Together: together}); err != nil {
			t.Fatal(pack, err)
		}
	}
	entry := func() CloudEntry {
		t.Helper()
		cloudState.repos = nil
		list, err := pc.CloudList("")
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range list {
			if e.LocalID == id {
				return e
			}
		}
		t.Fatal("варіанта немає в хмарі")
		return CloudEntry{}
	}
	send("x", false)
	send(id, false)
	alone := entry()
	if alone.Meta[metaVariantOf] != "" || alone.Meta[metaOrigin] == "" || alone.Meta[metaOriginVariant] != "Друзі" {
		t.Fatalf("окремо відправлений варіант: %v", alone.Meta)
	}
	cloudState.repos = nil
	laptop := newCloudTestApp(t)
	got, err := laptop.CloudInstall("", alone.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if p, _ := laptop.customPacks.Get(got); p.Multi != nil || p.OriginVariant != "Друзі" {
		t.Fatalf("самостійна збірка: %+v", p)
	}

	send(id, true)
	if m := entry().Meta; m[metaVariantOf] == "" || m[metaOrigin] != "" {
		t.Fatalf("варіант мультизбірки: %v", m)
	}
	// Наступне самостійне відправлення не виводить варіант із мультизбірки.
	send(id, false)
	if entry().Meta[metaVariantOf] == "" {
		t.Fatal("варіант випав із мультизбірки")
	}
}
