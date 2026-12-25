package multibuild

import (
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, dir, rel, data string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
		t.Fatal(err)
	}
	// Як усі записи лаунчера: новий файл замість переписування на місці.
	_ = os.Remove(p)
	if err := os.WriteFile(p, []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
}

func read(dir, rel string) string {
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		return "<немає>"
	}
	return string(data)
}

func modID(path string) string {
	data, _ := os.ReadFile(path)
	id, _, _ := strings.Cut(string(data), " ")
	return id
}

func setup(t *testing.T) (Variant, string, string) {
	root := t.TempDir()
	parent, child := filepath.Join(root, "main"), filepath.Join(root, "friends")
	write(t, parent, "mods/sodium-1.jar", "sodium v1")
	write(t, parent, "mods/map-1.jar", "map v1")
	write(t, parent, "config/a.properties", "x=1\ny=1\n")
	write(t, parent, "saves/w/level.dat", "world")
	write(t, parent, "servers.dat", "s")
	write(t, child, "config/friends.json", "{}")
	if err := SaveRules(child, DefaultRules("main")); err != nil {
		t.Fatal(err)
	}
	v := Variant{Store: Store{Root: filepath.Join(root, StoreDirName)}, GameDir: child, ParentDir: parent, ParentID: "main", ModID: modID}
	return v, parent, child
}

func assemble(t *testing.T, v Variant) Report {
	t.Helper()
	rep, err := v.Assemble()
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

func TestAssembleLinksAndUpdates(t *testing.T) {
	v, parent, child := setup(t)
	if rep := assemble(t, v); rep.Added != 3 {
		t.Fatalf("очікував 3 файли: %+v", rep)
	}
	if !sameFile(filepath.Join(parent, "mods", "sodium-1.jar"), filepath.Join(child, "mods", "sodium-1.jar")) {
		t.Fatal("мод має бути жорстким посиланням")
	}
	if sameFile(filepath.Join(parent, "config", "a.properties"), filepath.Join(child, "config", "a.properties")) {
		t.Fatal("конфіг має бути копією")
	}
	if read(child, "saves/w/level.dat") != "<немає>" || read(child, "servers.dat") != "<немає>" {
		t.Fatal("світи й інші файли не успадковуються")
	}
	if rep := assemble(t, v); rep.Changed() {
		t.Fatalf("повторне збирання нічого не змінює: %+v", rep)
	}

	// Батько оновив мод, прибрав мінікарту; гравець змінив конфіг, батько теж.
	write(t, child, "config/a.properties", "x=mine\ny=1\n")
	_ = os.Remove(filepath.Join(parent, "mods", "sodium-1.jar"))
	_ = os.Remove(filepath.Join(parent, "mods", "map-1.jar"))
	write(t, parent, "mods/sodium-2.jar", "sodium v2")
	write(t, parent, "config/a.properties", "x=1\ny=2\n")
	rep := assemble(t, v)
	if rep.Added != 1 || rep.Removed != 2 || len(rep.Conflicts) != 1 {
		t.Fatalf("звіт: %+v", rep)
	}
	if read(child, "config/a.properties") != "x=mine\ny=1\n" || read(child, "config/friends.json") != "{}" {
		t.Fatal("власні файли змінено")
	}

	// Відкат повертає моди; «Взяти батьківську» не губить свою версію.
	if err := v.Rollback(); err != nil {
		t.Fatal(err)
	}
	if read(child, "mods/sodium-1.jar") != "sodium v1" || read(child, "mods/sodium-2.jar") != "<немає>" {
		t.Fatal("відкат не повернув моди")
	}
	assemble(t, v)
	if read(child, "mods/sodium-2.jar") != "<немає>" {
		t.Fatal("після відкату оновлення не повинно ставитись одразу")
	}
}

func TestOwnModWinsAndRulesOff(t *testing.T) {
	v, _, child := setup(t)
	write(t, child, "mods/my-sodium.jar", "sodium custom")
	rules := DefaultRules("main")
	rules.Mods = []ModRule{{ModID: "map", Mode: ModeOff}}
	if err := SaveRules(child, rules); err != nil {
		t.Fatal(err)
	}
	rep := assemble(t, v)
	if read(child, "mods/sodium-1.jar") != "<немає>" || read(child, "mods/map-1.jar") != "<немає>" || len(rep.Skipped) != 1 {
		t.Fatalf("два jar одного мода або вимкнений мод: %+v", rep)
	}
}

func TestManualDeleteAndModes(t *testing.T) {
	v, parent, child := setup(t)
	assemble(t, v)
	_ = os.Remove(filepath.Join(child, "mods", "map-1.jar"))
	if rep := assemble(t, v); len(rep.Missing) != 1 || read(child, "mods/map-1.jar") != "<немає>" {
		t.Fatalf("вручну видалене не повертається мовчки: %+v", rep)
	}
	if err := RestoreMissing(child); err != nil {
		t.Fatal(err)
	}
	assemble(t, v)
	if read(child, "mods/map-1.jar") != "map v1" {
		t.Fatal("не відновлено")
	}
	rules := DefaultRules("main")
	rules.Categories[CatMods] = Rule{Mode: ModeOnce}
	if err := SaveRules(child, rules); err != nil {
		t.Fatal(err)
	}
	assemble(t, v)
	if sameFile(filepath.Join(parent, "mods", "map-1.jar"), filepath.Join(child, "mods", "map-1.jar")) {
		t.Fatal("«один раз» має бути власною копією")
	}
	_ = os.Remove(filepath.Join(parent, "mods", "map-1.jar"))
	assemble(t, v)
	if read(child, "mods/map-1.jar") != "map v1" {
		t.Fatal("власну копію видалено")
	}
}

func TestDetachAllAndCollect(t *testing.T) {
	v, parent, child := setup(t)
	assemble(t, v)
	if err := DetachAll(child); err != nil {
		t.Fatal(err)
	}
	if read(child, "mods/map-1.jar") != "map v1" || sameFile(filepath.Join(parent, "mods", "map-1.jar"), filepath.Join(child, "mods", "map-1.jar")) {
		t.Fatal("відокремлення")
	}
	if n, _ := v.Store.Collect(nil); n == 0 {
		// Об'єкти, на які є посилання батька, лишаються — це нормально.
		if linkCount(filepath.Join(parent, "mods", "map-1.jar")) < 2 {
			t.Fatal("прибирання не працює")
		}
	}
	if read(parent, "mods/map-1.jar") != "map v1" {
		t.Fatal("прибирання зачепило батька")
	}
}

// Випадкові зміни батька, гравця й правил: власні файли ніколи не зникають.
func TestRandomNeverLosesOwnFiles(t *testing.T) {
	v, parent, child := setup(t)
	r := rand.New(rand.NewSource(1))
	names := []string{"mods/a.jar", "mods/b.jar", "config/c.properties", "config/d.json", "resourcepacks/e.zip"}
	for step := 0; step < 300; step++ {
		name := names[r.Intn(len(names))]
		own := "own/" + name
		switch r.Intn(6) {
		case 0:
			write(t, parent, name, "p "+strings.Repeat("x", r.Intn(5)))
		case 1:
			_ = os.Remove(filepath.Join(parent, filepath.FromSlash(name)))
		case 2:
			write(t, child, name, own)
		case 3:
			rules := DefaultRules("main")
			mode := []string{ModeSync, ModeOnce, ModeOff}[r.Intn(3)]
			rules.Categories[CatMods] = Rule{Mode: mode}
			rules.Categories[CatConfig] = Rule{Mode: mode, Edit: []string{EditKeepMine, EditMerge}[r.Intn(2)]}
			if err := SaveRules(child, rules); err != nil {
				t.Fatal(err)
			}
		default:
			before := map[string]string{}
			for _, n := range names {
				if strings.HasPrefix(read(child, n), "own/") {
					before[n] = read(child, n)
				}
			}
			assemble(t, v)
			for n, data := range before {
				if got := read(child, n); got != data && !strings.HasSuffix(n, ".properties") {
					t.Fatalf("крок %d: власний %s: %q → %q", step, n, data, got)
				}
			}
		}
	}
}

func TestTwoWay(t *testing.T) {
	root := t.TempDir()
	dirs := map[string]string{"a": filepath.Join(root, "a"), "b": filepath.Join(root, "b"), "c": filepath.Join(root, "c")}
	busy := map[string]bool{}
	g := Group{Store: Store{Root: filepath.Join(root, StoreDirName)}, Root: dirs["a"],
		Dir:  func(m string) (string, bool) { d, ok := dirs[m]; return d, ok },
		Busy: func(m string) bool { return busy[m] }}
	for _, d := range dirs {
		write(t, d, "options.txt", "fov:70\r\nmouse:0.5\r\nresourcePacks:[]\r\n")
	}
	write(t, dirs["b"], "options.txt", "fov:90\r\nmouse:0.1\r\nresourcePacks:[b]\r\n")
	if err := g.Share("options.txt", LevelParams, []string{"a", "b", "c"}, "a", nil, DefaultExclude); err != nil {
		t.Fatal(err)
	}
	if got := read(dirs["b"], "options.txt"); got != "fov:70\r\nmouse:0.5\r\nresourcePacks:[b]\r\n" {
		t.Fatalf("початкові значення: %q", got)
	}
	write(t, dirs["b"], "options.txt", "fov:80\r\nmouse:0.5\r\nresourcePacks:[b]\r\n")
	if ch, n, err := g.Sync(); err != nil || n != 0 || len(ch) != 1 {
		t.Fatal(ch, n, err)
	}
	if ParamValues("options.txt", []byte(read(dirs["c"], "options.txt")))["fov"] != "80" {
		t.Fatal("зміна не дійшла")
	}
	// Дві гри одночасно змінили той самий параметр.
	write(t, dirs["a"], "options.txt", "fov:80\r\nmouse:0.8\r\nresourcePacks:[]\r\n")
	write(t, dirs["b"], "options.txt", "fov:80\r\nmouse:0.3\r\nresourcePacks:[b]\r\n")
	if _, n, err := g.Sync(); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if !strings.Contains(read(dirs["a"], "options.txt"), "mouse:0.8") || !strings.Contains(read(dirs["b"], "options.txt"), "mouse:0.3") {
		t.Fatal("конфлікт вирішено мовчки")
	}
	rows, err := g.Diff("options.txt")
	if err != nil || len(rows) != 1 || len(rows[0].Values) != 2 {
		t.Fatal(rows, err)
	}
	if err := g.Resolve("options.txt", map[string]string{"mouse": "b"}); err != nil {
		t.Fatal(err)
	}
	for m, d := range dirs {
		if !strings.Contains(read(d, "options.txt"), "mouse:0.3") {
			t.Fatal(m, read(d, "options.txt"))
		}
	}
	if err := g.Undo("options.txt"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(read(dirs["c"], "options.txt"), "mouse:0.5") {
		t.Fatal("скасування", read(dirs["c"], "options.txt"))
	}
	// Запущеній грі файл не змінюють; зміна прийде пізніше.
	busy["c"] = true
	write(t, dirs["a"], "options.txt", "fov:100\r\nmouse:0.5\r\nresourcePacks:[]\r\n")
	if _, _, err := g.Sync(); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(read(dirs["c"], "options.txt"), "fov:100") {
		t.Fatal("змінено запущену гру")
	}
	busy["c"] = false
	g.Sync()
	if !strings.Contains(read(dirs["c"], "options.txt"), "fov:100") {
		t.Fatal("не дійшло після виходу")
	}
}

func TestPathsAndParams(t *testing.T) {
	for _, bad := range []string{"../x", "/x", "c:/x", "a/../b", "a//b", "a/b. "} {
		if _, err := CleanRel(bad); err == nil {
			t.Fatal("пропущено", bad)
		}
	}
	toml := "[general]\n  a = 1 \nlist = [\n  \"x=y\",\n]\n"
	got := string(SetParams("c.toml", []byte(toml), map[string]string{"general.a": "2", "general.new": "3"}))
	if got != "[general]\n  a = 2 \nlist = [\n  \"x=y\",\n]\n" {
		t.Fatalf("%q", got)
	}
}
