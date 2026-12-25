package worldedit

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"shaurma-launcher-backend/internal/nbt"
)

const testUUID = "4312ce0d-f775-42ac-aea7-c5ae875d87cb"

func itemOf(id string, slot int, extra ...any) *nbt.Compound {
	c := comp("Slot", int8(slot), "id", nbt.String(id), "Count", int8(3))
	c.Entries = append(c.Entries, comp(extra...).Entries...)
	return c
}

// playerWorld — світ з одним гравцем; host — він же власник і записаний у level.dat.
func playerWorld(t *testing.T, ver int, host bool, dir string, extra ...any) (World, string) {
	t.Helper()
	w := World{t.TempDir()}
	make := func() *nbt.Compound {
		c := comp("DataVersion", int32(ver), "UUID", []int32{1125305869, -143310164, -1364736594, -2023913525}, "Dimension", nbt.String("minecraft:overworld"),
			"Pos", list(nbt.TagDouble, 10.5, 64.0, -3.5), "Rotation", list(nbt.TagFloat, float32(450), float32(10)), "Health", float32(20),
			"Inventory", list(nbt.TagCompound, itemOf("minecraft:dirt", 0), itemOf("mod:gear", 9, "tag", comp("secret", int32(7))), itemOf("mod:pouch", 60)),
			"EnderItems", list(nbt.TagCompound, itemOf("minecraft:diamond", 26)))
		c.Entries = append(c.Entries, comp(extra...).Entries...)
		return c
	}
	put := func(rel string, c *nbt.Compound) {
		b, err := nbt.WriteFile(&nbt.Root{Compound: c}, nbt.GzipFile)
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(w.Dir, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	data := comp("LevelName", nbt.String("x"))
	if host {
		data.Set("Player", make())
	}
	put("level.dat", comp("Data", data))
	rel := dir + "/" + testUUID + ".dat"
	put(rel, make())
	_ = os.MkdirAll(filepath.Join(w.Dir, "region"), 0o755)
	return w, rel
}

func slots(inv Inventory) map[string]string {
	out := map[string]string{}
	for _, i := range inv.Items {
		out[i.Slot] = i.ID
	}
	return out
}

func TestInventoryMoves(t *testing.T) {
	for _, c := range []struct {
		name string
		ver  int
		old  bool
	}{{"1.20.1", 3465, true}, {"26.4", 5125, false}} {
		t.Run(c.name, func(t *testing.T) {
			w, rel := playerWorld(t, c.ver, true, "playerdata")
			inv, err := w.Inventory(rel)
			if err != nil || len(inv.Items) != 3 || inv.Other != 1 || inv.Ender != 27 {
				t.Fatalf("%+v %v", inv, err)
			}
			// Модовий предмет — на голову, земля — у скриню Краю, алмаз видаляється.
			s := &Stage{Dir: t.TempDir()}
			if err := w.SaveInventory(s, rel, inv.Rev, map[string]string{"head": "9", "e0": "0"}); err != nil {
				t.Fatal(err)
			}
			apply(t, w, s)
			next, err := w.Inventory(rel)
			if got := slots(next); err != nil || len(got) != 2 || got["head"] != "mod:gear" || got["e0"] != "minecraft:dirt" || next.Other != 1 {
				t.Fatalf("%+v %v", next, err)
			}
			docs, _ := w.playerDocs(rel)
			if len(docs) != 2 {
				t.Fatal("власника світу не змінено в обох файлах")
			}
			for _, d := range docs {
				if (d.data.Compound("equipment") == nil) != c.old {
					t.Fatal("одягнене записано не у форматі цієї версії")
				}
				it := storedItems(d.data).items["head"]
				if n, _ := it.Compound("tag").Int("secret"); n != 7 {
					t.Fatal("дані предмета втрачено")
				}
				if it.Has("Slot") != c.old {
					t.Fatal("номер місця записано не так")
				}
			}
			if err := w.SaveInventory(&Stage{Dir: t.TempDir()}, rel, inv.Rev, nil); !errors.Is(err, errStale) {
				t.Fatal("застарілий вигляд прийнято", err)
			}
			for _, bad := range []map[string]string{{"99": "head"}, {"e999": "head"}, {"x": "head"}, {"1": "head", "2": "head"}, {"1": "5"}} {
				if w.SaveInventory(&Stage{Dir: t.TempDir()}, rel, next.Rev, bad) == nil {
					t.Error("прийнято", bad)
				}
			}
		})
	}
}

func TestDescribeItem(t *testing.T) {
	old := describe("0", comp("id", nbt.String("minecraft:bow"), "Count", int8(1), "tag", comp("Damage", int32(5), "display", comp("Name", nbt.FromUTF8(`{"text":"Лук","extra":[{"text":"!"}]}`)),
		"Enchantments", list(nbt.TagCompound, comp("id", nbt.String("minecraft:power"), "lvl", int16(4))))))
	fresh := describe("0", comp("id", nbt.String("minecraft:bow"), "components", comp("minecraft:damage", int32(5), "minecraft:custom_name", nbt.FromUTF8(`"Лук!"`),
		"minecraft:enchantments", comp("levels", comp("minecraft:power", int32(4))))))
	for _, i := range []Item{old, fresh} {
		if i.Custom != "Лук!" || i.Damage != 5 || i.Enchants["minecraft:power"] != 4 || i.Count != 1 {
			t.Errorf("%+v", i)
		}
	}
}

func fieldsOf(t *testing.T, w World, rel string) map[string]string {
	t.Helper()
	list, err := w.PlayerSettings(rel)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range list {
		out[f.Key] = f.Value
	}
	return out
}

func TestPlayerPlaceAndRespawn(t *testing.T) {
	for ver, key := range map[int]string{3465: "SpawnAngle", 4440: "angle", 5125: "yaw"} {
		w, rel := playerWorld(t, ver, false, "playerdata")
		f := fieldsOf(t, w, rel)
		if f["pos.yaw"] != "90" || f["spawn.on"] != "false" || f["spawn.x"] != "10" || f["spawn.z"] != "-4" {
			t.Fatalf("%d: %v", ver, f)
		}
		s := &Stage{Dir: t.TempDir()}
		if err := w.SavePlayer(s, rel, map[string]string{"pos.x": "5.25", "pos.pitch": "-30", "spawn.on": "true", "spawn.y": "70", "spawn.yaw": "45.5"}); err != nil {
			t.Fatal(err)
		}
		apply(t, w, s)
		f = fieldsOf(t, w, rel)
		if f["pos.x"] != "5.25" || f["pos.z"] != "-3.5" || f["pos.pitch"] != "-30" || f["spawn.on"] != "true" || f["spawn.y"] != "70" || f["spawn.yaw"] != "45.5" || f["spawn.forced"] != "true" {
			t.Fatalf("%d: %v", ver, f)
		}
		docs, _ := w.playerDocs(rel)
		c := docs[0].data
		if key != "SpawnAngle" {
			c = c.Compound("respawn")
		}
		if v, _ := c.Get(key).(float32); v != 45.5 {
			t.Fatalf("%d: поворот не в полі %s", ver, key)
		}
		s = &Stage{Dir: t.TempDir()}
		if err := w.SavePlayer(s, rel, map[string]string{"spawn.on": "false"}); err != nil {
			t.Fatal(err)
		}
		apply(t, w, s)
		if docs, _ = w.playerDocs(rel); docs[0].data.Has("respawn") || docs[0].data.Has("SpawnX") {
			t.Fatal("точка лишилась")
		}
		for _, bad := range []map[string]string{{"pos.x": "NaN"}, {"pos.pitch": "91"}, {"spawn.x": "1.5"}, {"pos.dim": "minecraft:nowhere"}, {"spawn.on": "так"}} {
			if w.SavePlayer(&Stage{Dir: t.TempDir()}, rel, bad) == nil {
				t.Error("прийнято", bad)
			}
		}
	}
}

func TestDeletePlayer(t *testing.T) {
	for _, dir := range []string{"playerdata", "players/data"} {
		w, rel := playerWorld(t, 3465, true, dir)
		root := filepath.Join(w.Dir, filepath.FromSlash(filepath.Dir(dir)))
		for _, d := range []string{"advancements", "stats"} {
			_ = os.MkdirAll(filepath.Join(root, d), 0o755)
			_ = os.WriteFile(filepath.Join(root, d, testUUID+".json"), []byte("{}"), 0o644)
		}
		paths := func(stats bool) (gone []string) {
			s := &Stage{Dir: t.TempDir()}
			if err := w.DeletePlayer(s, rel, stats); err != nil {
				t.Fatal(err)
			}
			for _, x := range s.Writes {
				if x.From == "" {
					gone = append(gone, x.Path)
				} else if x.Path != "level.dat" {
					t.Fatal(x)
				}
			}
			return gone
		}
		if a, b := paths(false), paths(true); len(a) != 1 || a[0] != rel || len(b) != 3 {
			t.Fatal(a, b)
		}
		if w.DeletePlayer(&Stage{Dir: t.TempDir()}, "level.dat_old", true) == nil || w.DeletePlayer(&Stage{Dir: t.TempDir()}, "data/raids.dat", true) == nil {
			t.Fatal("видалено не гравця")
		}
	}
}
