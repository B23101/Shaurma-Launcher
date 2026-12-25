package cloud

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func pushFrom(t *testing.T, r *Repo, device, parent string, merged []string, files map[string]string) *Snapshot {
	t.Helper()
	time.Sleep(2 * time.Millisecond) // час версії записано в її ID з точністю до мілісекунди
	s, err := r.Push(context.Background(), PushRequest{CloudID: "b-1", Kind: KindBuild, Name: "Pack", Device: device, DeviceName: device,
		Parent: parent, Merged: merged, Selection: Selection{Included: []string{"config"}}, Items: items(t, files)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// Дві гілки розходяться від спільної версії, а після злиття друга гілка вже входить у першу.
func TestRelateBranches(t *testing.T) {
	ctx := context.Background()
	r := openRepo(t, newMem())
	root := pushFrom(t, r, "pc", "", nil, map[string]string{"config/a": "0"})
	a := pushFrom(t, r, "pc", root.ID, nil, map[string]string{"config/a": "1"})
	b := pushFrom(t, r, "laptop", root.ID, nil, map[string]string{"config/a": "2"})
	line := func(s *Snapshot) []string { return r.Lineage(ctx, "b-1", s) }
	if rel, _ := Relate(root.ID, nil, a.ID, line(a)); rel != RelAhead {
		t.Fatal("продовження не впізнано:", rel)
	}
	if rel, anc := Relate(a.ID, line(a), b.ID, line(b)); rel != RelDiverged || anc != root.ID {
		t.Fatal("розгалуження:", rel, anc)
	}
	m := pushFrom(t, r, "pc", a.ID, []string{b.ID}, map[string]string{"config/a": "3"})
	if rel, _ := Relate(m.ID, line(m), b.ID, line(b)); rel != RelBehind {
		t.Fatal("злита гілка:", rel)
	}
	if rel, _ := Relate(b.ID, line(b), m.ID, line(m)); rel != RelAhead {
		t.Fatal("для другого ПК злита версія — продовження:", rel)
	}
	if rel, anc := Relate("s-x-1", nil, m.ID, line(m)); rel != RelDiverged || anc != "" {
		t.Fatal("невідомий предок:", rel, anc)
	}
	heads, err := r.Heads(ctx, "b-1")
	if err != nil || len(heads) != 2 || heads[0].Snapshot != m.ID || heads[1].Snapshot != b.ID {
		t.Fatal(heads, err)
	}
}

// Прибирання старих версій не чіпає спільного предка гілок: без нього злиття вважало б конфліктом усе.
func TestGCKeepsCommonAncestor(t *testing.T) {
	ctx := context.Background()
	r := openRepo(t, newMem())
	root := pushFrom(t, r, "pc", "", nil, map[string]string{"config/a": "0"})
	pushFrom(t, r, "laptop", root.ID, nil, map[string]string{"config/a": "x"})
	last := root
	for i := range 12 {
		last = pushFrom(t, r, "pc", last.ID, nil, map[string]string{"config/a": fmt.Sprint(i + 1)})
	}
	if err := r.GC(ctx, time.Now().Add(100*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Snapshot(ctx, "b-1", root.ID); err != nil {
		t.Fatal("спільного предка прибрано:", err)
	}
	if h, _ := r.History(ctx, "b-1"); len(h) != 12 {
		t.Fatal("версій", len(h))
	}
}

// Родовід відновлюється за батьками, коли в знімку його не записано.
func TestLineageWalksParents(t *testing.T) {
	r := openRepo(t, newMem())
	r.snaps = map[string]*Snapshot{"b-1/s-3-c": {ID: "s-3-c", Parent: "s-2-b"}, "b-1/s-2-b": {ID: "s-2-b", Parent: "s-1-a"}, "b-1/s-1-a": {ID: "s-1-a"}}
	got := r.Lineage(context.Background(), "b-1", r.snaps["b-1/s-3-c"])
	if fmt.Sprint(got) != "[s-2-b s-1-a]" {
		t.Fatal(got)
	}
}

func mod(path, id, hash string) File { return File{Path: path, Mod: id, Hash: hash} }

// Оновлений мод замінює стару версію, прибраний без питання не повертається, власна версія не губиться.
func TestMarkMods(t *testing.T) {
	add := func(path, id string) Change {
		return Change{Path: path, Action: ActionAdd, Remote: mod(path, id, "r")}
	}
	base := []File{mod("mods/a-1.jar", "a", "1"), mod("mods/b-1.jar", "b", "1"), mod("mods/c-1.jar", "c", "1")}
	have := []File{mod("mods/a-1.jar", "a", "1"), mod("mods/b-3.jar", "b", "3")}
	got := MarkMods([]Change{
		{Path: "mods/a-1.jar", Action: ActionDelete}, add("mods/a-2.jar", "a"), add("mods/b-2.jar", "b"), add("mods/c-2.jar", "c"), add("mods/new.jar", "new"),
	}, have, base)
	want := "mods/a-2.jar:update:false:mods/a-1.jar:false mods/b-2.jar:update:true:mods/b-3.jar:false mods/c-2.jar:add:true::true mods/new.jar:add:false::false"
	var s []string
	for _, c := range got {
		s = append(s, fmt.Sprintf("%s:%s:%v:%s:%v", c.Path, c.Action, c.Conflict, c.Replaces, c.Removed))
	}
	if strings.Join(s, " ") != want {
		t.Fatalf("\n%s\n%s", strings.Join(s, " "), want)
	}
}

func TestDiffVersions(t *testing.T) {
	old := &Snapshot{Files: []File{mod("mods/a-1.jar", "a", "1"), {Path: "config/x", Hash: "1", Size: 3}, {Path: "config/gone", Hash: "2"}}}
	next := &Snapshot{Files: []File{mod("mods/a-2.jar", "a", "2"), {Path: "config/x", Hash: "9", Size: 5}, {Path: "config/y", Hash: "4"}}}
	want := "[{config/gone delete 0 0 } {config/x update 5 3 } {config/y add 0 0 } {mods/a-2.jar update 0 0 mods/a-1.jar}]"
	if got := fmt.Sprint(Diff(old, next)); got != want {
		t.Fatalf("\n%s\n%s", got, want)
	}
	if got := Diff(nil, next); len(got) != 3 || got[0].Action != ActionAdd {
		t.Fatal("перша версія:", got)
	}
}

func TestDiffText(t *testing.T) {
	var a, b []string
	for i := range 20 {
		a = append(a, fmt.Sprint("line", i))
	}
	b = append(b, a...)
	b[10] = "changed"
	b = append(b, "last")
	var got []string
	for _, l := range DiffText([]byte(strings.Join(a, "\r\n")), []byte(strings.Join(b, "\n")+"\n")) {
		got = append(got, fmt.Sprint(l.Op, l.Text, l.Skip))
	}
	want := "@7|line70|line80|line90|-line100|+changed0|line110|line120|line130|@3|line170|line180|line190|+last0"
	if s := strings.ReplaceAll(strings.Join(got, "|"), " ", ""); s != want {
		t.Fatalf("\n%s\n%s", s, want)
	}
	if len(DiffText([]byte("same"), []byte("same\n"))) != 0 {
		t.Fatal("однакові тексти мають відмінності")
	}
	if IsText([]byte("PK\x03\x00")) {
		t.Fatal("двійковий файл прийнято за текст")
	}
}

// Сотні дрібних файлів беруться кількома запитами, а повторна спроба не качає вже отримане.
func TestFetchAllBatches(t *testing.T) {
	ctx, mem := context.Background(), newMem()
	files := map[string]string{"config/empty": ""}
	for i := range 300 {
		files[fmt.Sprintf("config/%03d.json", i)] = strings.Repeat(fmt.Sprint(i, ","), 20)
	}
	s := push(t, openRepo(t, mem), "b-1", "pc", "", files)
	mem.downloads = 0
	r := openRepo(t, mem)
	dir := t.TempDir()
	var list []Want
	for _, f := range s.Files {
		list = append(list, Want{f, filepath.Join(dir, f.Path)})
	}
	var got int64
	if lost, err := r.FetchAll(ctx, list, func(n int64) { got += n }); err != nil || len(lost) != 0 {
		t.Fatal(lost, err)
	}
	if got != s.Size() {
		t.Fatal("прогрес", got, "із", s.Size())
	}
	for p, want := range files {
		if data, err := os.ReadFile(filepath.Join(dir, p)); err != nil || string(data) != want {
			t.Fatal(p, err)
		}
	}
	if mem.downloads > 10 {
		t.Fatal("запитів:", mem.downloads)
	}
	before := mem.downloads
	if _, err := r.FetchAll(ctx, list, nil); err != nil || mem.downloads != before {
		t.Fatal("скачане запитано ще раз", err)
	}
	cancelled, stop := context.WithCancel(ctx)
	stop()
	if _, err := r.FetchAll(cancelled, []Want{{s.Files[0], filepath.Join(dir, "again")}}, nil); err == nil {
		t.Fatal("скасоване завантаження завершилось успіхом")
	}
}
