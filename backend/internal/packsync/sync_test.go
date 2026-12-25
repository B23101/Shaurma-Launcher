package packsync

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"shaurma-launcher-backend/internal/mcoptions"
	"shaurma-launcher-backend/internal/minecraft"
)

type rig struct {
	t *testing.T
	s *Store
}

func newRig(t *testing.T, kinds []string, configs []string, packs ...Pack) rig {
	t.Helper()
	s := New(t.TempDir())
	g := Group{ID: "g1", Name: "G", Kinds: kinds, Configs: configs}
	for _, p := range packs {
		g.Packs = append(g.Packs, p.ID)
	}
	if _, err := s.SaveGroups([]Group{g}); err != nil {
		t.Fatal(err)
	}
	return rig{t, s}
}

func pack(t *testing.T, id, mc string) Pack {
	return Pack{ID: id, Name: id, MC: mc, GameDir: filepath.Join(t.TempDir(), id)}
}

func (r rig) sync(p Pack) Result {
	r.t.Helper()
	res, err := r.s.Sync(p)
	if err != nil {
		r.t.Fatal(err)
	}
	return res
}

func (r rig) capture(p Pack) {
	r.t.Helper()
	if _, err := r.s.Capture(p); err != nil {
		r.t.Fatal(err)
	}
}

func put(t *testing.T, p Pack, rel, body string) {
	t.Helper()
	f := filepath.Join(p.GameDir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func body(p Pack, rel string) string {
	b, err := os.ReadFile(filepath.Join(p.GameDir, filepath.FromSlash(rel)))
	if err != nil {
		return "<немає>"
	}
	return string(b)
}

func opt(t *testing.T, p Pack, k string) string {
	t.Helper()
	m, err := mcoptions.ParseFile(optionsPath(p))
	if err != nil {
		t.Fatal(err)
	}
	return m[k]
}

func TestOptionsAndKeysAcrossVersions(t *testing.T) {
	a, b := pack(t, "a", "1.21.1"), pack(t, "b", "1.12.2")
	r := newRig(t, []string{KindOptions, KindKeys}, nil, a, b)
	put(t, a, "options.txt", "version:3953\nfov:0.5\ngraphicsMode:1\nlang:uk_ua\nresourcePacks:[\"x\"]\nkey_key.forward:key.keyboard.w\nkey_key.sprint:key.keyboard.left.control\n")
	put(t, b, "options.txt", "version:1343\nfov:0.0\nfancyGraphics:true\nlang:en_us\nresourcePacks:[]\nkey_key.forward:17\nkey_key.sprint:29\n")
	r.sync(a)
	r.sync(b)
	if opt(t, b, "fov") != "0.5" || opt(t, b, "lang") != "uk_ua" || opt(t, b, "fancyGraphics") != "true" || opt(t, b, "resourcePacks") != "[]" {
		t.Fatalf("перенесено неправильно: %s", body(b, "options.txt"))
	}
	// Гравець змінив клавішу у старій збірці.
	put(t, b, "options.txt", strings.Replace(body(b, "options.txt"), "key_key.sprint:29", "key_key.sprint:19", 1))
	r.capture(b)
	r.sync(a)
	if got := opt(t, a, "key_key.sprint"); got != "key.keyboard.r" {
		t.Fatalf("клавіша: %s", got)
	}
	if opt(t, a, "graphicsMode") != "1" || opt(t, a, "version") != "3953" {
		t.Fatal("зіпсовано налаштування нової версії")
	}
}

func TestJoiningPackDoesNotOverrideShared(t *testing.T) {
	a, b := pack(t, "a", "1.21"), pack(t, "b", "1.21")
	r := newRig(t, []string{KindOptions}, nil, a, b)
	put(t, a, "options.txt", "gamma:1.0\n")
	put(t, b, "options.txt", "gamma:0.2\n")
	r.sync(a)
	r.capture(b) // вихід з гри ще до першого запуску в групі
	r.sync(b)
	if opt(t, b, "gamma") != "1.0" {
		t.Fatal("нова збірка перебила спільне")
	}
}

func TestServersAddRemoveKeepsOwn(t *testing.T) {
	a, b := pack(t, "a", "1.21"), pack(t, "b", "1.21")
	r := newRig(t, []string{KindServers}, nil, a, b)
	write := func(p Pack, ips ...string) {
		var l []minecraft.ServerEntry
		for _, ip := range ips {
			l = append(l, minecraft.ServerEntry{Name: ip, IP: ip, Icon: "icon-" + ip})
		}
		os.MkdirAll(p.GameDir, 0o755)
		if err := minecraft.WriteServersDat(filepath.Join(p.GameDir, "servers.dat"), l); err != nil {
			t.Fatal(err)
		}
	}
	read := func(p Pack) string {
		l, _ := minecraft.ReadServersDat(filepath.Join(p.GameDir, "servers.dat"))
		var ips []string
		for _, e := range l {
			ips = append(ips, e.IP)
		}
		return strings.Join(ips, ",")
	}
	write(a, "one.net", "two.net")
	write(b, "three.net", "ONE.net:25565")
	r.sync(a)
	r.sync(b)
	if got := read(b); got != "one.net,two.net,three.net" {
		t.Fatal(got)
	}
	r.sync(a)
	write(a, "one.net", "three.net") // two видалено
	r.capture(a)
	r.sync(b)
	if got := read(b); got != "one.net,three.net" {
		t.Fatal(got)
	}
}

func TestFilesDeletionHistoryAndUndo(t *testing.T) {
	a, b := pack(t, "a", "1.21"), pack(t, "b", "1.12.2")
	r := newRig(t, []string{KindResourcePacks}, nil, a, b)
	put(t, a, "resourcepacks/x.zip", "xx")
	put(t, a, "resourcepacks/y.zip", "yy")
	put(t, b, "resourcepacks/own.zip", "own")
	r.sync(a)
	r.sync(b)
	r.sync(a)
	if body(b, "resourcepacks/x.zip") != "xx" || body(a, "resourcepacks/own.zip") != "own" {
		t.Fatal("файли не розійшлися")
	}
	os.Remove(filepath.Join(a.GameDir, "resourcepacks", "x.zip"))
	r.capture(a)
	r.sync(b)
	if body(b, "resourcepacks/x.zip") != "<немає>" || body(b, "resourcepacks/y.zip") != "yy" {
		t.Fatal("видалення не перенеслося")
	}
	h := r.s.History("g1")
	if h[0].PackID != "a" || h[0].Changes[0].Action != "remove" {
		t.Fatalf("%+v", h[0])
	}
	r.s.Collect()
	if err := r.s.Undo("g1", h[0].Rev); err != nil {
		t.Fatal(err)
	}
	r.sync(b)
	r.sync(a)
	if body(b, "resourcepacks/x.zip") != "xx" || body(a, "resourcepacks/x.zip") != "xx" {
		t.Fatal("відкат не повернув файл")
	}
}

func TestWipedFolderIsNotMassDeletion(t *testing.T) {
	a, b := pack(t, "a", "1.21"), pack(t, "b", "1.21")
	r := newRig(t, []string{KindResourcePacks}, nil, a, b)
	for _, n := range []string{"1", "2", "3", "4"} {
		put(t, a, "resourcepacks/"+n+".zip", n)
	}
	r.sync(a)
	r.sync(b)
	os.RemoveAll(filepath.Join(a.GameDir, "resourcepacks"))
	os.MkdirAll(filepath.Join(a.GameDir, "resourcepacks"), 0o755)
	r.sync(a)
	r.sync(b)
	if body(b, "resourcepacks/3.zip") != "3" || body(a, "resourcepacks/3.zip") != "3" {
		t.Fatal("очищення однієї збірки стерло файли")
	}
}

func TestCommandsHotbarsConfigs(t *testing.T) {
	a, b, old := pack(t, "a", "1.21"), pack(t, "b", "1.21"), pack(t, "old", "1.19.4")
	cfg := "config/sodium-options.json"
	r := newRig(t, []string{KindCommands, KindHotbars, KindConfigs}, []string{cfg, "../evil.json", "mods/x.json"}, a, b, old)
	if g := r.s.Groups()[0]; len(g.Configs) != 1 {
		t.Fatalf("небезпечні шляхи прийнято: %v", g.Configs)
	}
	put(t, a, "command_history.txt", "/home\n/tp 1\n")
	put(t, a, "hotbar.nbt", "new-format")
	put(t, a, cfg, "A")
	put(t, b, "command_history.txt", "/spawn\n/home\n")
	put(t, b, cfg, "B")
	put(t, old, "hotbar.nbt", "old-format")
	r.sync(a)
	r.sync(b)
	r.sync(old)
	if body(b, "hotbar.nbt") != "new-format" || body(old, "hotbar.nbt") != "old-format" {
		t.Fatal("панелі різних форматів змішалися")
	}
	if body(b, cfg) != "A" || body(old, cfg) != "<немає>" {
		t.Fatal("налаштування мода")
	}
	if got := body(b, "command_history.txt"); got != "/tp 1\n/spawn\n/home\n" {
		t.Fatalf("%q", got)
	}
	// Гра переписує налаштування мода на місці — інші збірки не мають змінитися самі.
	put(t, b, cfg, "B2")
	if body(a, cfg) != "A" {
		t.Fatal("файли зв'язані між собою")
	}
	r.capture(b)
	r.sync(a)
	if body(a, cfg) != "B2" {
		t.Fatal("зміна не перенеслася")
	}
}

func TestShaurmaPackSyncsOnlySettings(t *testing.T) {
	a, s := pack(t, "a", "1.21"), pack(t, "s", "1.21")
	s.SettingsOnly = true
	r := newRig(t, []string{KindOptions, KindResourcePacks}, nil, a, s)
	put(t, a, "options.txt", "gamma:1.0\n")
	put(t, a, "resourcepacks/x.zip", "x")
	put(t, s, "options.txt", "gamma:0.0\n")
	r.sync(a)
	r.sync(s)
	if opt(t, s, "gamma") != "1.0" || body(s, "resourcepacks/x.zip") != "<немає>" {
		t.Fatal("офіційна збірка отримала файли")
	}
	r.sync(a)
	if body(a, "resourcepacks/x.zip") != "x" {
		t.Fatal("відсутність файлів в офіційній збірці сприйнято як видалення")
	}
}
