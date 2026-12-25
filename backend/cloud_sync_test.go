package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"shaurma-launcher-backend/internal/cloud"
	"shaurma-launcher-backend/internal/custompack"
)

func waitCloudIdle(t *testing.T, ids ...string) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		busy := false
		for _, id := range ids {
			busy = busy || cloudLockErr("build", id) != nil
		}
		if !busy {
			return
		}
	}
	t.Fatal("хмара не звільнила збірку")
}

// Швидка синхронізація: один клік, фон, замок на час роботи й жодних зайвих копій.
func TestCloudSync(t *testing.T) {
	drive := &fakeDrive{}
	old := cloudDrive
	cloudDrive = func(*App, string) cloud.Drive { return drive }
	defer func() { cloudDrive = old }()
	cloudState.repos = nil

	a := newCloudTestApp(t)
	put(t, filepath.Join(a.gameDir("x"), "mods", "a.jar"), "mod a")
	id, err := a.createVariantNow(CreateVariantRequest{Parent: "x", Label: "Друзі"})
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := a.CloudSync("pack", id); ok || err != nil {
		t.Fatal("невідправлена збірка має відкривати вибір:", ok, err)
	}
	// Лише варіант, без головної.
	if err := a.CloudPushStart([]CloudPushRequest{{Kind: "pack", ID: id, Included: []string{"mods"}, Look: true}}); err != nil {
		t.Fatal(err)
	}
	waitCloudIdle(t, id)
	history := func(id string) int {
		link, err := a.loadLink("pack", id)
		if err != nil {
			t.Fatal(err)
		}
		v, err := a.CloudVersions(link.Account, link.CloudID, "pack", id)
		if err != nil {
			t.Fatal(err)
		}
		return len(v.Versions)
	}
	sync := func(id string) {
		t.Helper()
		if ok, err := a.CloudSync("pack", id); !ok || err != nil {
			t.Fatal(ok, err)
		}
		waitCloudIdle(t, id, "x")
	}
	if n := history(id); n != 1 {
		t.Fatal("копій:", n)
	}
	sync(id)
	if n := history(id); n != 1 {
		t.Fatal("без змін з'явилась зайва копія:", n)
	}
	put(t, filepath.Join(a.gameDir("x"), "mods", "b.jar"), "mod b")
	sync(id) // нове в основі їде й з варіантом
	if n := history(id); n != 2 {
		t.Fatal("зміну основи не відправлено:", n)
	}

	// Закріплену збірку не можна ні запустити, ні видалити, ні змінити; скасування звільняє її.
	_, done, err := startJob("pack/" + id)
	if err != nil {
		t.Fatal(err)
	}
	if a.shareLockErr("build", id) == nil || a.DetachVariant(id) == nil || a.DeletePack(id) == nil {
		t.Fatal("зайняту хмарою збірку не захищено")
	}
	if a.CloudPushStart([]CloudPushRequest{{Kind: "pack", ID: "x", Included: []string{"mods"}}, {Kind: "pack", ID: id}}) == nil {
		t.Fatal("черга з зайнятою збіркою")
	}
	if cloudLockErr("build", "x") != nil {
		t.Fatal("невдала черга лишила замок")
	}
	done()
	done()

	// Після розформування прив'язка лишається.
	before, err := a.CloudCheck("pack", id, false)
	if err != nil || !before.Linked {
		t.Fatal(before, err)
	}
	if err := a.DeleteVariants("x", "detach"); err != nil {
		t.Fatal(err)
	}
	after, err := a.CloudCheck("pack", id, true)
	if err != nil || !after.Linked || after.CloudID != before.CloudID || after.Update != nil {
		t.Fatalf("прив'язку втрачено: %+v %v", after, err)
	}
	put(t, filepath.Join(a.gameDir(id), "mods", "c.jar"), "mod c")
	sync(id)
	if n := history(id); n != 3 {
		t.Fatal("окрема збірка не синхронізується:", n)
	}
}

// Скасоване в черзі звільняє збірку, не чекаючи на попередню.
func TestCloudQueueCancel(t *testing.T) {
	gate := make(chan struct{})
	old := cloudDrive
	cloudDrive = func(*App, string) cloud.Drive { return &gatedDrive{gate: gate} }
	defer func() { cloudDrive = old }()
	cloudState.repos = nil
	a := newCloudTestApp(t)
	// Фонове прибирання хмари пережило б тест і заважало б прибрати його теку.
	if err := a.updateCloudAccounts(func(f *cloudAccountsFile) { f.LastGC = map[string]time.Time{"g-test": time.Now()} }); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(a.gameDir("x"), "mods", "a.jar"), "mod a")
	id, err := a.createVariantNow(CreateVariantRequest{Parent: "x", Label: "Друзі"})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.CloudPushStart([]CloudPushRequest{{Kind: "pack", ID: "x", Included: []string{"mods"}}, {Kind: "pack", ID: id, Included: []string{"mods"}}}); err != nil {
		t.Fatal(err)
	}
	a.CloudCancel("pack", id)
	waitCloudIdle(t, id)
	if cloudLockErr("build", "x") == nil {
		t.Fatal("перша робота мала ще тривати")
	}
	close(gate)
	waitCloudIdle(t, "x")
	if _, err := os.Stat(filepath.Join(a.gameDir(id), ".shaurma", "cloud.json")); err == nil {
		t.Fatal("скасований варіант усе одно відправлено")
	}
}

type gatedDrive struct {
	fakeDrive
	gate chan struct{}
}

func (d *gatedDrive) Quota(ctx context.Context) (cloud.Quota, error) {
	<-d.gate
	return d.fakeDrive.Quota(ctx)
}

// Дві збірки одного ПК з тієї самої копії: обидві прив'язані, обмінюються змінами й не плодять зайвих станів.
func TestCloudSeveralLocalCopies(t *testing.T) {
	drive := &fakeDrive{}
	old := cloudDrive
	cloudDrive = func(*App, string) cloud.Drive { return drive }
	defer func() { cloudDrive = old }()
	cloudState.repos = nil
	a := newCloudTestApp(t)
	if _, _, err := a.customPacks.Update("x", func(p *custompack.Pack) error { p.Loader, p.LoaderVersion = "vanilla", ""; return nil }); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(a.gameDir("x"), "config", "a.json"), "one")
	req := CloudPushRequest{Kind: "pack", ID: "x", Included: []string{"config"}, Look: true, Settings: true}
	if _, err := a.cloudPushNow(req); err != nil {
		t.Fatal(err)
	}
	link, _ := a.loadLink("pack", "x")
	first := link.Base
	id, err := a.CloudInstall("", link.CloudID, "")
	if err != nil {
		t.Fatal(err)
	}
	if id == "x" || text(filepath.Join(a.gameDir(id), "config", "a.json")) != "one" {
		t.Fatal("окрему збірку не створено", id)
	}
	if p, _ := a.customPacks.Get(id); p.Name != "Моя збірка (2)" {
		t.Fatal("назва другої:", p.Name)
	}
	st, err := a.CloudCheck("pack", id, true)
	if err != nil || !st.Linked || st.Unsent || st.Update != nil || st.SyncedAt == nil {
		t.Fatalf("щойно взята збірка: %+v %v", st, err)
	}
	quick := req
	quick.ID, quick.quick = id, true
	if res, err := a.cloudPushNow(quick); err != nil || !res.Same {
		t.Fatalf("без змін відправлено нову копію: %+v %v", res, err)
	}
	list, err := a.CloudList("")
	if err != nil || len(list) != 1 || list[0].Locals != 2 || list[0].LocalID != "x" {
		t.Fatalf("%+v %v", list, err)
	}

	// Зміна в другій збірці приходить у першу, а назва копії лишається.
	put(t, filepath.Join(a.gameDir(id), "config", "a.json"), "two!")
	if res, err := a.cloudPushNow(quick); err != nil || res.Same || res.NeedsUpdate {
		t.Fatalf("%+v %v", res, err)
	}
	if list, _ = a.CloudList(""); list[0].Name != "Моя збірка" {
		t.Fatal("копію перейменовано на", list[0].Name)
	}
	if st, _ = a.CloudCheck("pack", "x", true); st.Update == nil {
		t.Fatal("перша збірка не бачить оновлення")
	}
	if b := a.CloudBadges(); b["x"].State != "update" || b[id].State != "linked" || b[id].At.IsZero() {
		t.Fatalf("%+v", b)
	}
	if _, err := a.CloudApply("pack", "x", "", false, []string{"config/a.json"}, nil); err != nil {
		t.Fatal(err)
	}
	if text(filepath.Join(a.gameDir("x"), "config", "a.json")) != "two!" {
		t.Fatal("зміну не отримано")
	}
	quick.ID = "x"
	if res, err := a.cloudPushNow(quick); err != nil || !res.Same {
		t.Fatalf("після отримання відправлено зайве: %+v %v", res, err)
	}

	// Давніший стан для перевірки: окрема збірка, яка знає, що в хмарі є новіше.
	past, err := a.CloudInstall("", link.CloudID, first)
	if err != nil {
		t.Fatal(err)
	}
	if text(filepath.Join(a.gameDir(past), "config", "a.json")) != "one" {
		t.Fatal("узято не той стан")
	}
	if st, _ = a.CloudCheck("pack", past, true); st.Update == nil {
		t.Fatal("давніша збірка не бачить новішої копії")
	}
}
