package main

import (
	"archive/zip"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"shaurma-launcher-backend/internal/cloud"
	"shaurma-launcher-backend/internal/custompack"
)

// twoPCs — дві збірки з однієї копії на різних «ПК» зі спільним Диском. files — початковий вміст.
func twoPCs(t *testing.T, files map[string]string) (pc, laptop *App, id string) {
	t.Helper()
	drive := &fakeDrive{}
	old := cloudDrive
	cloudDrive = func(*App, string) cloud.Drive { return drive }
	t.Cleanup(func() { cloudDrive = old; cloudState.repos = nil })
	cloudState.repos = nil
	mk := func() *App {
		a := newCloudTestApp(t)
		if _, _, err := a.customPacks.Update("x", func(p *custompack.Pack) error { p.Loader, p.LoaderVersion = "vanilla", ""; return nil }); err != nil {
			t.Fatal(err)
		}
		if err := a.updateCloudAccounts(func(f *cloudAccountsFile) { f.LastGC = map[string]time.Time{"g-test": time.Now()} }); err != nil {
			t.Fatal(err)
		}
		return a
	}
	pc, laptop = mk(), mk()
	for p, s := range files {
		put(t, filepath.Join(pc.gameDir("x"), filepath.FromSlash(p)), s)
	}
	send(t, pc, "x", false)
	link, _ := pc.loadLink("pack", "x")
	id, err := laptop.CloudInstall("", link.CloudID, "")
	if err != nil {
		t.Fatal(err)
	}
	return pc, laptop, id
}

func send(t *testing.T, a *App, id string, force bool) CloudPushResult {
	t.Helper()
	time.Sleep(2 * time.Millisecond)
	cloudState.repos = nil
	res, err := a.cloudPushNow(CloudPushRequest{Kind: "pack", ID: id, Included: []string{"mods", "config", "options.txt"}, Look: true, Settings: true, Force: force})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func review(t *testing.T, a *App, id string) (CloudReviewView, map[string]cloud.Change) {
	t.Helper()
	cloudState.repos = nil
	v, err := a.CloudReview("pack", id, "", false)
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]cloud.Change{}
	for _, c := range v.Changes {
		m[c.Path] = c
	}
	return v, m
}

func modJar(t *testing.T, a *App, id, name, modID, version string) {
	t.Helper()
	path := filepath.Join(a.gameDir(id), "mods", name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z := zip.NewWriter(f)
	w, _ := z.Create("fabric.mod.json")
	fmt.Fprintf(w, `{"schemaVersion":1,"id":%q,"version":%q}`, modID, version)
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
}

// Обидва ПК змінили різне й обидва відправили: злиття бере чуже, лишає своє й не вважає чужу гілку скасуванням.
func TestCloudMergeBranches(t *testing.T) {
	pc, laptop, id := twoPCs(t, map[string]string{"config/a": "1", "config/b": "1", "config/c": "1", "config/same": "1"})
	put(t, filepath.Join(pc.gameDir("x"), "config", "a"), "pc")
	put(t, filepath.Join(pc.gameDir("x"), "config", "c"), "pc")
	send(t, pc, "x", false)
	put(t, filepath.Join(laptop.gameDir(id), "config", "b"), "laptop")
	put(t, filepath.Join(laptop.gameDir(id), "config", "c"), "laptop")
	if res := send(t, laptop, id, false); !res.NeedsUpdate {
		t.Fatal("чужу новішу версію перезаписано мовчки")
	}
	send(t, laptop, id, true) // власною гілкою

	link, _ := pc.loadLink("pack", "x")
	versions, err := pc.CloudVersions("", link.CloudID, "pack", "x")
	if err != nil || len(versions.Branches) != 2 || len(versions.Versions) != 3 {
		t.Fatalf("%+v %v", versions, err)
	}
	for _, b := range versions.Branches {
		if want := map[bool]cloud.Relation{true: cloud.RelSame, false: cloud.RelDiverged}[b.Mine]; b.State != want {
			t.Fatalf("гілка %+v", b)
		}
	}

	view, got := review(t, pc, "x")
	if !view.Merge || len(got) != 2 || got["config/b"].Conflict || !got["config/c"].Conflict {
		t.Fatalf("злиття: %+v", view)
	}
	res, err := pc.CloudApply("pack", "x", "", false, []string{"config/b"}, nil)
	if err != nil || !res.Merge {
		t.Fatal(res, err)
	}
	dir := filepath.Join(pc.gameDir("x"), "config")
	if a, b, c := text(filepath.Join(dir, "a")), text(filepath.Join(dir, "b")), text(filepath.Join(dir, "c")); a != "pc" || b != "laptop" || c != "pc" {
		t.Fatal(a, b, c)
	}
	if st, _ := pc.CloudCheck("pack", "x", true); st.Update != nil || !st.Unsent {
		t.Fatalf("після злиття: %+v", st)
	}
	if res := send(t, pc, "x", false); res.NeedsUpdate {
		t.Fatal("результат злиття не відправляється")
	}

	// Другий ПК отримує результат як звичайне продовження.
	view, got = review(t, laptop, id)
	if view.Merge || len(got) != 2 || got["config/a"].Conflict || got["config/c"].Conflict {
		t.Fatalf("після злиття на другому ПК: %+v", view)
	}
	if versions, err = pc.CloudVersions("", link.CloudID, "pack", "x"); err != nil {
		t.Fatal(err)
	}
	for _, b := range versions.Branches {
		if !b.Mine && b.State != cloud.RelBehind {
			t.Fatalf("злита гілка: %+v", b)
		}
	}
}

// Видалене на цьому ПК не повертається, а невзяте лишається власним рішенням і не блокує відправлення.
func TestCloudDeletedStaysDeleted(t *testing.T) {
	pc, laptop, id := twoPCs(t, map[string]string{"config/a": "1", "config/b": "1"})
	if err := os.Remove(filepath.Join(laptop.gameDir(id), "config", "a")); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(pc.gameDir("x"), "config", "b"), "2")
	put(t, filepath.Join(pc.gameDir("x"), "config", "new"), "1")
	send(t, pc, "x", false)
	_, got := review(t, laptop, id)
	if _, back := got["config/a"]; back || len(got) != 2 {
		t.Fatalf("видалений файл повертається: %+v", got)
	}
	if _, err := laptop.CloudApply("pack", id, "", false, []string{"config/b"}, nil); err != nil {
		t.Fatal(err)
	}
	st, err := laptop.CloudCheck("pack", id, true)
	if err != nil || st.Update != nil {
		t.Fatalf("невзяте далі показується новішою версією: %+v %v", st, err)
	}
	var changed []string
	for _, c := range st.Changes {
		changed = append(changed, c.Path+":"+c.Action)
	}
	if strings.Join(changed, " ") != "config/a:delete config/new:delete" {
		t.Fatal(changed)
	}
	if res := send(t, laptop, id, false); res.NeedsUpdate {
		t.Fatal("відправлення заблоковано")
	}
	if _, got = review(t, pc, "x"); got["config/a"].Action != cloud.ActionDelete || got["config/new"].Action != cloud.ActionDelete {
		t.Fatalf("видалення не дійшло: %+v", got)
	}
}

// Оновлений мод замінює старий файл; власна версія та прибраний мод — питання до гравця, а не дубль.
func TestCloudModUpdatesDoNotDuplicate(t *testing.T) {
	pc, laptop, id := twoPCs(t, map[string]string{"config/a": "1"})
	for _, m := range []string{"alpha", "beta", "gamma"} {
		modJar(t, pc, "x", m+"-1.jar", m, "1")
	}
	send(t, pc, "x", false)
	_, got := review(t, laptop, id)
	if _, err := laptop.CloudApply("pack", id, "", false, slices.Collect(keysOf(got)), nil); err != nil {
		t.Fatal(err)
	}
	mods := func(a *App, id string) string {
		entries, _ := os.ReadDir(filepath.Join(a.gameDir(id), "mods"))
		var out []string
		for _, e := range entries {
			out = append(out, e.Name())
		}
		return strings.Join(out, " ")
	}
	for _, m := range []string{"alpha", "beta", "gamma"} {
		if err := os.Remove(filepath.Join(pc.gameDir("x"), "mods", m+"-1.jar")); err != nil {
			t.Fatal(err)
		}
		modJar(t, pc, "x", m+"-2.jar", m, "2")
	}
	send(t, pc, "x", false)
	os.Remove(filepath.Join(laptop.gameDir(id), "mods", "beta-1.jar"))
	modJar(t, laptop, id, "beta-3.jar", "beta", "3")
	os.Remove(filepath.Join(laptop.gameDir(id), "mods", "gamma-1.jar"))

	_, got = review(t, laptop, id)
	if c := got["mods/alpha-2.jar"]; c.Conflict || c.Replaces != "mods/alpha-1.jar" || c.Action != cloud.ActionUpdate {
		t.Fatalf("звичайне оновлення мода: %+v", c)
	}
	if c := got["mods/beta-2.jar"]; !c.Conflict || c.Replaces != "mods/beta-3.jar" {
		t.Fatalf("різні версії на двох ПК: %+v", c)
	}
	if c := got["mods/gamma-2.jar"]; !c.Conflict || !c.Removed {
		t.Fatalf("прибраний мод: %+v", c)
	}
	if _, err := laptop.CloudApply("pack", id, "", false, []string{"mods/alpha-2.jar"}, nil); err != nil {
		t.Fatal(err)
	}
	if m := mods(laptop, id); m != "alpha-2.jar beta-3.jar" {
		t.Fatal("моди:", m)
	}
	link, _ := laptop.loadLink("pack", id)
	v, err := laptop.CloudVersions("", link.CloudID, "pack", id)
	if err != nil || v.Versions[0].Updated != 3 || v.Versions[0].Added != 0 || v.Versions[0].Deleted != 0 {
		t.Fatalf("історія: %+v %v", v.Versions[0], err)
	}
}

func keysOf(m map[string]cloud.Change) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// Налаштування гри зливаються по параметрах: зміни обох ПК лишаються.
func TestCloudMergeOptions(t *testing.T) {
	pc, laptop, id := twoPCs(t, map[string]string{"options.txt": "fov:0.0\ngamma:0.5\nlang:en_us\n"})
	put(t, filepath.Join(pc.gameDir("x"), "options.txt"), "fov:0.9\ngamma:0.5\nlang:en_us\n")
	send(t, pc, "x", false)
	put(t, filepath.Join(laptop.gameDir(id), "options.txt"), "fov:0.0\ngamma:0.5\nlang:uk_ua\n")
	_, got := review(t, laptop, id)
	if c := got["options.txt"]; !c.Conflict || !c.Mergeable {
		t.Fatalf("%+v", c)
	}
	if _, err := laptop.CloudApply("pack", id, "", false, nil, []string{"options.txt"}); err != nil {
		t.Fatal(err)
	}
	if s := text(filepath.Join(laptop.gameDir(id), "options.txt")); s != "fov:0.9\ngamma:0.5\nlang:uk_ua\n" {
		t.Fatalf("%q", s)
	}
	if st, _ := laptop.CloudCheck("pack", id, true); st.Update != nil || !st.Unsent {
		t.Fatalf("злитий файл має піти в хмару: %+v", st)
	}
}

// Нова версія гри приходить разом із модами, а «Скасувати» повертає і її, і місце збірки в історії.
func TestCloudGameVersionAndUndo(t *testing.T) {
	pc, laptop, id := twoPCs(t, map[string]string{"config/a": "1"})
	if _, _, err := pc.customPacks.Update("x", func(p *custompack.Pack) error { p.MCVersion = "1.21.1"; return nil }); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(pc.gameDir("x"), "config", "a"), "2")
	send(t, pc, "x", false)
	before, _ := laptop.loadLink("pack", id)
	_, got := review(t, laptop, id)
	if got[itemGame].Action != cloud.ActionUpdate || got[itemGame].Conflict {
		t.Fatalf("версію гри не видно у змінах: %+v", got)
	}
	res, err := laptop.CloudApply("pack", id, "", false, slices.Collect(keysOf(got)), nil)
	if err != nil {
		t.Fatal(err)
	}
	if p, _ := laptop.customPacks.Get(id); p.MCVersion != "1.21.1" {
		t.Fatal("версія гри:", p.MCVersion)
	}
	if st, _ := laptop.CloudCheck("pack", id, true); st.Unsent || st.Update != nil {
		t.Fatalf("після отримання: %+v", st.Changes)
	}
	if err := laptop.CloudUndo("pack", id, res.UndoID); err != nil {
		t.Fatal(err)
	}
	after, _ := laptop.loadLink("pack", id)
	if p, _ := laptop.customPacks.Get(id); p.MCVersion != "1.20.1" || after.Base != before.Base {
		t.Fatal("скасовано не все:", p.MCVersion, after.Base, before.Base)
	}
	if st, _ := laptop.CloudCheck("pack", id, true); st.Unsent || st.Update == nil {
		t.Fatalf("скасоване отримання вважається власною зміною: %+v", st)
	}
}

// Порівняння версій і вмісту текстового файлу.
func TestCloudVersionDiff(t *testing.T) {
	pc, _, _ := twoPCs(t, map[string]string{"config/a.toml": "x = 1\ny = 2\n", "config/gone": "1"})
	link, _ := pc.loadLink("pack", "x")
	first := link.Base
	put(t, filepath.Join(pc.gameDir("x"), "config", "a.toml"), "x = 1\ny = 3\n")
	os.Remove(filepath.Join(pc.gameDir("x"), "config", "gone"))
	send(t, pc, "x", false)
	link, _ = pc.loadLink("pack", "x")
	v, err := pc.CloudVersionDiff("", link.CloudID, link.Base, "")
	if err != nil || v.Against != first || len(v.Changes) != 2 || v.Changes[0].Path != "config/a.toml" || v.Changes[1].Action != cloud.ActionDelete {
		t.Fatalf("%+v %v", v, err)
	}
	if v, err := pc.CloudVersionDiff("", link.CloudID, first, ""); err != nil || v.Against != "" {
		t.Fatalf("перша версія: %+v %v", v, err)
	}
	put(t, filepath.Join(pc.gameDir("x"), "config", "a.toml"), "x = 1\ny = 4\n")
	for _, c := range []struct{ old, next, want string }{{first, link.Base, " x = 1 -y = 2 +y = 3"}, {link.Base, localSide, " x = 1 -y = 3 +y = 4"}} {
		d, err := pc.CloudFileDiff(CloudFileDiffRequest{CloudID: link.CloudID, Kind: "pack", ID: "x", Path: "config/a.toml", Old: c.old, New: c.next})
		var got []string
		for _, l := range d.Lines {
			got = append(got, l.Op+l.Text)
		}
		if err != nil || strings.Join(got, " ") != c.want {
			t.Fatal(got, err)
		}
	}
	for _, p := range []string{"../../secret", ".shaurma/cloud.json"} {
		d, err := pc.CloudFileDiff(CloudFileDiffRequest{CloudID: link.CloudID, Kind: "pack", ID: "x", Path: p, Old: "", New: localSide})
		if err == nil && !d.Binary {
			t.Fatal("показано файл поза копією:", p)
		}
	}
}

// Дві збірки одного ПК з тієї самої копії відправляють у різні гілки.
func TestCloudLocalPacksHaveOwnBranches(t *testing.T) {
	pc, _, _ := twoPCs(t, map[string]string{"config/a": "1"})
	link, _ := pc.loadLink("pack", "x")
	second, err := pc.CloudInstall("", link.CloudID, "")
	if err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(pc.gameDir(second), "config", "a"), "2")
	send(t, pc, second, false)
	v, err := pc.CloudVersions("", link.CloudID, "pack", "x")
	if err != nil || len(v.Branches) != 2 {
		t.Fatalf("%+v %v", v.Branches, err)
	}
	for _, b := range v.Branches {
		if b.Mine == (b.State == cloud.RelAhead) {
			t.Fatalf("гілка: %+v", b)
		}
	}
}

type goneCDN struct{}

func (goneCDN) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusNotFound, Body: http.NoBody, Request: r}, nil
}

// Мод, який автор прибрав із каталогу, не зриває встановлення решти збірки.
func TestCloudInstallSurvivesUnpublishedMod(t *testing.T) {
	_, laptop, _ := twoPCs(t, map[string]string{"config/a": "1"})
	client := cloud.CDNClient
	cloud.CDNClient = &http.Client{Transport: goneCDN{}}
	t.Cleanup(func() { cloud.CDNClient = client })
	repo, _, err := laptop.cloudRepo(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	items := []cloud.Item{{Path: "config/b", Data: []byte("b")}, {Path: "mods/gone.jar", Data: []byte("jar")}}
	if err := cloud.Hash(t.Context(), items); err != nil {
		t.Fatal(err)
	}
	items[1].Src = &cloud.Source{Modrinth: "p", URL: "https://cdn.modrinth.com/data/p/versions/v/gone.jar"}
	s, err := repo.Push(t.Context(), cloud.PushRequest{CloudID: "b-gone", Kind: cloud.KindBuild, Name: "Без мода", Device: "d",
		Meta: map[string]string{"mc": "1.20.1", "loader": "vanilla"}, Selection: cloud.Selection{Included: []string{"mods", "config"}}, Items: items}, nil)
	if err != nil {
		t.Fatal(err)
	}
	id, err := laptop.CloudInstall("", "b-gone", s.ID)
	if err != nil {
		t.Fatal(err)
	}
	if text(filepath.Join(laptop.gameDir(id), "config", "b")) != "b" {
		t.Fatal("решту не встановлено")
	}
}
