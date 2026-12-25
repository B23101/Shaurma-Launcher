package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"shaurma-launcher-backend/internal/anvil"
	"shaurma-launcher-backend/internal/cloud"
	"shaurma-launcher-backend/internal/java"
	"shaurma-launcher-backend/internal/mods"
	"shaurma-launcher-backend/internal/nbt"
	"shaurma-launcher-backend/internal/servers"
	"shaurma-launcher-backend/internal/worldedit"
)

func nbtC(kv ...any) *nbt.Compound {
	c := &nbt.Compound{}
	for i := 0; i < len(kv); i += 2 {
		c.Set(kv[i].(string), kv[i+1])
	}
	return c
}

func newWorldTestApp(t *testing.T) *App {
	a := newCloudTestApp(t)
	a.modMgr = mods.NewManager()
	a.srvAPI = servers.NewAPI(a.cfg.Dir(), java.NewInstaller(t.TempDir()), nil)
	return a
}

// testWorld — світ 1.20.1 з одним чанком: камінь і скриня.
func testWorld(t *testing.T, dir string) {
	t.Helper()
	level, err := nbt.WriteFile(&nbt.Root{Compound: nbtC("Data", nbtC("LevelName", nbt.String("Дім"), "allowCommands", int8(0), "DataVersion", int32(3465),
		"Version", nbtC("Name", nbt.String("1.20.1"))))}, nbt.GzipFile)
	if err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(dir, "level.dat"), string(level))
	put(t, filepath.Join(dir, "session.lock"), "☃")
	data := make([]int64, 256)
	data[0] = 0x21
	pal := &nbt.List{Elem: nbt.TagCompound, Items: []any{nbtC("Name", nbt.String("minecraft:air")), nbtC("Name", nbt.String("minecraft:chest")), nbtC("Name", nbt.String("minecraft:stone"))}}
	raw, err := nbt.Encode(&nbt.Root{Compound: nbtC("DataVersion", int32(3465), "xPos", int32(0), "zPos", int32(0), "Status", nbt.String("minecraft:full"),
		"sections", &nbt.List{Elem: nbt.TagCompound, Items: []any{nbtC("Y", int8(0), "block_states", nbtC("palette", pal, "data", data))}},
		"block_entities", &nbt.List{Elem: nbt.TagCompound, Items: []any{nbtC("id", nbt.String("minecraft:chest"), "x", int32(0), "y", int32(0), "z", int32(0))}})})
	if err != nil {
		t.Fatal(err)
	}
	r := &anvil.Region{}
	if r.Chunks[0], err = anvil.Pack(raw, 1); err != nil {
		t.Fatal(err)
	}
	files, err := r.Files()
	if err != nil {
		t.Fatal(err)
	}
	for n, b := range files {
		put(t, filepath.Join(dir, "region", n), string(b))
	}
}

func TestWorldEditUndo(t *testing.T) {
	a := newWorldTestApp(t)
	dir := filepath.Join(a.gameDir("x"), "saves", "W")
	testWorld(t, dir)
	region := filepath.Join(dir, "region", "r.0.0.mca")
	before := text(region)

	view, err := a.ScanWorldBlocks("pack", "x", "W", "uk")
	if err != nil || len(view.Blocks) != 3 || view.Total != 4096 || !view.CanReplace {
		t.Fatalf("%+v %v", view, err)
	}
	res, err := a.ReplaceWorldBlocks(WorldReplaceRequest{Kind: "pack", ID: "x", World: "W", From: []string{"minecraft:chest"}, To: "minecraft:air", Backup: true})
	if err != nil || res.Blocks != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	if list, _ := a.ListWorldCopies("pack", "x", "W"); len(list) != 1 {
		t.Fatal("копію перед правкою не зроблено")
	}
	if view, _ = a.ScanWorldBlocks("pack", "x", "W", "uk"); len(view.Blocks) != 2 {
		t.Fatalf("після заміни: %+v", view.Blocks)
	}
	del, err := a.WorldEditChunks(WorldChunkEdit{Kind: "pack", ID: "x", World: "W", Dim: "minecraft:overworld", Op: "delete", Unit: "region", Items: [][2]int{{0, 0}}})
	if err != nil || del.Chunks != 1 || text(region) != "-" {
		t.Fatalf("%+v %v", del, err)
	}
	if err := a.WorldUndo("pack", "x", "W", res.UndoID, false); err == nil {
		t.Fatal("старішу правку не можна скасувати раніше за новішу")
	}
	if list, _ := a.WorldUndoList("pack", "x", "W"); len(list) != 2 || list[0].Played || list[1].Played {
		t.Fatalf("новіша правка лаунчера — не гра: %+v", list)
	}
	if err := a.WorldUndo("pack", "x", "W", del.UndoID, false); err != nil {
		t.Fatal(err)
	}
	if list, _ := a.WorldUndoList("pack", "x", "W"); len(list) != 1 || list[0].Played {
		t.Fatalf("скасування правки — не гра: %+v", list)
	}
	// Гра зберегла світ після правки: мовчки відкочувати не можна.
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(region, later, later); err != nil {
		t.Fatal(err)
	}
	if list, _ := a.WorldUndoList("pack", "x", "W"); len(list) != 1 || !list[0].Played {
		t.Fatalf("%+v", list)
	}
	if err := a.WorldUndo("pack", "x", "W", res.UndoID, false); err == nil {
		t.Fatal("потрібне підтвердження")
	}
	if err := a.WorldUndo("pack", "x", "W", res.UndoID, true); err != nil || text(region) != before {
		t.Fatal("світ не повернувся байт у байт", err)
	}
}

func TestWorldEditFailureLeavesWorld(t *testing.T) {
	a := newWorldTestApp(t)
	dir := filepath.Join(a.gameDir("x"), "saves", "W")
	testWorld(t, dir)
	region := filepath.Join(dir, "region", "r.0.0.mca")
	raw := []byte(text(region))
	raw[2*4096+4] = 99 // невідоме стиснення чанка
	put(t, region, string(raw))
	if _, err := a.WorldEditChunks(WorldChunkEdit{Kind: "pack", ID: "x", World: "W", Dim: "minecraft:overworld", Op: "clear", Unit: "chunk", Items: [][2]int{{0, 0}}}); err == nil {
		t.Fatal("пошкоджений чанк не можна переписувати")
	}
	if text(region) != string(raw) {
		t.Fatal("світ змінено попри помилку")
	}
	left, _ := filepath.Glob(filepath.Join(a.gameDir("x"), ".shaurma", "world-undo", ".stage-*"))
	if len(left) != 0 {
		t.Fatal("лишились тимчасові файли", left)
	}
	if _, err := a.ReplaceWorldBlocks(WorldReplaceRequest{Kind: "pack", ID: "x", World: "..", From: []string{"minecraft:stone"}, To: "minecraft:air"}); err == nil {
		t.Fatal("шлях поза світами")
	}
}

func TestDeleteWorldKeepsCopies(t *testing.T) {
	drive := &fakeDrive{}
	old := cloudDrive
	cloudDrive = func(*App, string) cloud.Drive { return drive }
	defer func() { cloudDrive = old }()
	cloudState.repos = nil
	a := newWorldTestApp(t)
	dir := filepath.Join(a.gameDir("x"), "saves", "W")
	testWorld(t, dir)
	if err := a.DeleteWorld(WorldDeleteRequest{Kind: "pack", ID: "x", World: "W", KeepLocal: true, Account: "немає"}); err == nil || text(filepath.Join(dir, "level.dat")) == "-" {
		t.Fatal("без хмарної копії світ мав лишитись", err)
	}
	if err := a.DeleteWorld(WorldDeleteRequest{Kind: "pack", ID: "x", World: "W", KeepLocal: true, Account: "g-test"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("світ не видалено")
	}
	gone, err := a.ListDeletedWorlds("pack", "x")
	if err != nil || len(gone) != 1 || gone[0].Title != "Дім" {
		t.Fatalf("%+v %v", gone, err)
	}
	v, err := a.GetCloudOverview("")
	if err != nil || len(v.Items) != 1 {
		t.Fatalf("%+v %v", v, err)
	}
	it := v.Items[0]
	if it.Meta["levelName"] != "Дім" || it.Meta["ownerName"] != "Моя збірка" || it.Meta["gameVersion"] != "1.20.1" || it.Meta["launcher"] == "" || it.DeviceName == "" || it.OwnerID != "x" {
		t.Fatalf("паспорт копії неповний: %+v", it)
	}
	c, err := a.CheckCloudWorld("", it.ID, "", "pack", "x")
	if err != nil || c.Name != "Dim" || c.Version != "" {
		t.Fatalf("%+v %v", c, err)
	}
	if _, err := a.ImportCloudWorld("", it.ID, "", "pack", "x", c.Name); err != nil {
		t.Fatal(err)
	}
	if text(filepath.Join(a.gameDir("x"), "saves", "Dim", "level.dat")) == "-" {
		t.Fatal("світ із хмари не з'явився")
	}
	src := a.ListWorldSources("", "")
	_ = src
	if _, err := a.CopyWorldTo("pack", "x", "Dim", "pack", "x", "Dim-2"); err != nil {
		t.Fatal(err)
	}
	if text(filepath.Join(a.gameDir("x"), "saves", "Dim-2", "region", "r.0.0.mca")) != text(filepath.Join(a.gameDir("x"), "saves", "Dim", "region", "r.0.0.mca")) {
		t.Fatal("копія відрізняється")
	}
}

func TestCompareMC(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{{"1.9", "1.20.1", -1}, {"1.21", "1.21.0", 0}, {"26.3", "1.21.8", 1}, {"1.20.1", "1.20.1", 0}} {
		if n, ok := compareMC(c.a, c.b); !ok || n != c.want {
			t.Errorf("%s і %s: %d", c.a, c.b, n)
		}
	}
	if _, ok := compareMC("26.4-snapshot-5", "26.4"); ok {
		t.Error("снапшот порівнювати не можна")
	}
}

func TestParseSeed(t *testing.T) {
	a := &App{}
	// Значення String.hashCode() з Java.
	if a.ParseSeed("hello") != "99162322" || a.ParseSeed(" -42 ") != "-42" {
		t.Fatal(a.ParseSeed("hello"))
	}
}

// Paper ділить світ на три теки: копія, карта, видалення виміру й самого світу мають бачити їх разом.
func TestPaperWorldIsOne(t *testing.T) {
	a := newWorldTestApp(t)
	saves := filepath.Join(a.gameDir("x"), "saves")
	testWorld(t, filepath.Join(saves, "W"))
	for part, dim := range map[string]string{"W_nether": "DIM-1", "W_the_end": "DIM1"} {
		testWorld(t, filepath.Join(saves, part, dim))
		level, err := nbt.WriteFile(&nbt.Root{Compound: nbtC("Data", nbtC("LevelName", nbt.String(part), "DragonFight", nbtC("DragonKilled", int8(1))))}, nbt.GzipFile)
		if err != nil {
			t.Fatal(err)
		}
		put(t, filepath.Join(saves, part, "level.dat"), string(level))
	}
	testWorld(t, filepath.Join(saves, "Solo_nether")) // звичайний світ зі схожою назвою
	view, err := a.GetWorldBackups("pack", "x")
	if err != nil || len(view.Worlds) != 2 {
		t.Fatalf("%+v %v", view.Worlds, err)
	}
	m, err := a.OpenWorldMap("pack", "x", "W", "minecraft:the_end")
	if err != nil || len(m.Dims) != 3 || m.Dim != "minecraft:the_end" || len(m.Regions) != 1 {
		t.Fatalf("%+v %v", m, err)
	}

	end := filepath.Join(saves, "W_the_end")
	res, err := a.WorldEditChunks(WorldChunkEdit{Kind: "pack", ID: "x", World: "W", Dim: "minecraft:the_end", Op: "delete", Unit: "dim", Backup: true})
	if err != nil || text(filepath.Join(end, "DIM1", "region", "r.0.0.mca")) != "-" || text(filepath.Join(saves, "W_nether", "DIM-1", "region", "r.0.0.mca")) == "-" {
		t.Fatalf("%+v %v", res, err)
	}
	doc, err := (worldedit.World{Dir: end}).OpenDoc("level.dat")
	if err != nil || doc.Root.Compound.Compound("Data").Has("DragonFight") {
		t.Fatal("дракон не повернеться", err)
	}
	if err := a.WorldUndo("pack", "x", "W", res.UndoID, false); err != nil {
		t.Fatal(err)
	}
	if text(filepath.Join(end, "DIM1", "region", "r.0.0.mca")) == "-" {
		t.Fatal("вимір не повернуто")
	}

	// В іншу збірку світ їде одним: з теками DIM-1 і DIM1 усередині.
	t1, _ := a.packWorldTarget("x")
	if _, err := servers.ImportWorld(t1.Root, filepath.Join(saves, "W"), "Copy", nil); err != nil {
		t.Fatal(err)
	}
	for _, dim := range []string{"DIM-1", "DIM1"} {
		if text(filepath.Join(saves, "Copy", dim, "region", "r.0.0.mca")) == "-" {
			t.Fatal("не перенесено", dim)
		}
	}

	if err := a.DeleteWorld(WorldDeleteRequest{Kind: "pack", ID: "x", World: "W", KeepLocal: true}); err != nil {
		t.Fatal(err)
	}
	if pathExists(end) || pathExists(filepath.Join(saves, "W_nether")) || !pathExists(filepath.Join(saves, "Solo_nether")) {
		t.Fatal("видалено не те")
	}
	gone, err := a.ListDeletedWorlds("pack", "x")
	if err != nil || len(gone) != 1 || gone[0].Title != "Дім" {
		t.Fatalf("%+v %v", gone, err)
	}
	// Архів із трьома теками — теж один світ.
	copies, _ := a.ListWorldCopies("pack", "x", "W")
	if p, err := servers.PreviewWorldImport(t1.Root, copies[0].Path); err != nil || p.Name != "W" {
		t.Fatalf("%+v %v", p, err)
	}
	if _, err := servers.ImportWorld(t1.Root, copies[0].Path, "Zip", nil); err != nil || text(filepath.Join(saves, "Zip", "DIM1", "region", "r.0.0.mca")) == "-" {
		t.Fatal(err)
	}
	if _, err := a.RestoreWorldCopy("pack", "x", "W", gone[0].CopyID, ""); err != nil {
		t.Fatal(err)
	}
	if text(filepath.Join(end, "DIM1", "region", "r.0.0.mca")) == "-" || text(filepath.Join(saves, "W_nether", "level.dat")) == "-" {
		t.Fatal("Незер і Край не повернулись")
	}
	r, err := a.RestoreWorldCopy("pack", "x", "W", gone[0].CopyID, "Друга")
	if err != nil || !pathExists(filepath.Join(saves, r.NewName+"_the_end")) {
		t.Fatalf("%+v %v", r, err)
	}
}
