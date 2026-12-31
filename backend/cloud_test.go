package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"shaurma-launcher-backend/internal/builds"
	"shaurma-launcher-backend/internal/cloud"
	"shaurma-launcher-backend/internal/custompack"
	"shaurma-launcher-backend/internal/sessions"
	"shaurma-launcher-backend/internal/worldbackup"
)

type fakeDriveFile struct {
	cloud.Object
	parent string
	data   []byte
	gone   bool
}

type fakeDrive struct {
	mu    sync.Mutex
	files []*fakeDriveFile
}

func (d *fakeDrive) add(parent, name string, data []byte) cloud.Object {
	f := &fakeDriveFile{parent: parent, data: data, Object: cloud.Object{ID: strconv.Itoa(len(d.files)), Name: name,
		Size: int64(len(data)), Modified: time.Now().Add(time.Duration(len(d.files)) * time.Microsecond)}}
	d.files = append(d.files, f)
	return f.Object
}
func (d *fakeDrive) at(id string) *fakeDriveFile { n, _ := strconv.Atoi(id); return d.files[n] }
func (d *fakeDrive) List(_ context.Context, parent string) (out []cloud.Object, _ error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, f := range d.files {
		if f.parent == parent && !f.gone {
			out = append(out, f.Object)
		}
	}
	return out, nil
}
func (d *fakeDrive) Mkdir(_ context.Context, parent, name string) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.add(parent, name, nil).ID, nil
}
func (d *fakeDrive) Upload(_ context.Context, parent, name, id string, data io.ReaderAt, size int64) (cloud.Object, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	buf, err := io.ReadAll(io.NewSectionReader(data, 0, size))
	if err != nil {
		return cloud.Object{}, err
	}
	if id == "" {
		return d.add(parent, name, buf), nil
	}
	f := d.at(id)
	f.data, f.Size, f.Modified = buf, size, time.Now()
	return f.Object, nil
}
func (d *fakeDrive) Download(_ context.Context, id string, off, n int64) (io.ReadCloser, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	data := d.at(id).data[off:]
	if n >= 0 {
		data = data[:n]
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}
func (d *fakeDrive) Trash(_ context.Context, id string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.at(id).gone = true
	return nil
}
func (d *fakeDrive) Delete(ctx context.Context, id string) error { return d.Trash(ctx, id) }
func (d *fakeDrive) Quota(context.Context) (cloud.Quota, error) { return cloud.Quota{}, nil }

func put(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func text(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return "-"
	}
	return string(data)
}

func newCloudTestApp(t *testing.T) *App {
	t.Helper()
	dir := t.TempDir()
	cfg := newTestConfig(t, dir)
	reg := builds.NewRegistry(filepath.Join(dir, "builds.json"))
	reg.Load()
	a := &App{cfg: cfg, buildsReg: reg, customPacks: custompack.NewStore(cfg.InstancesDir()), sessionsM: sessions.NewManager()}
	if err := a.updateCloudAccounts(func(f *cloudAccountsFile) {
		f.Active = "g-test"
		f.Accounts = []storedCloudAccount{{CloudAccount: CloudAccount{ID: "g-test", Email: "player@example.test"}}}
	}); err != nil {
		t.Fatal(err)
	}
	reg.SetInstalled("x", builds.KindCustom, "")
	if err := a.customPacks.Save(custompack.Pack{ID: "x", Name: "Моя збірка", MCVersion: "1.20.1", Loader: "fabric", LoaderVersion: "1"}); err != nil {
		t.Fatal(err)
	}
	return a
}

// Два «ПК» з різними теками, один Диск: відправити, змінити, переглянути, оновити, скасувати.
func TestCloudTwoDevices(t *testing.T) {
	drive := &fakeDrive{}
	old := cloudDrive
	cloudDrive = func(*App, string) cloud.Drive { return drive }
	defer func() { cloudDrive = old }()
	cloudState.repos = nil

	pc := newCloudTestApp(t)
	game := pc.gameDir("x")
	put(t, filepath.Join(game, "config", "a.json"), "one")
	put(t, filepath.Join(game, "config", "b.json"), "keep")
	put(t, filepath.Join(game, "logs", "latest.log"), "secret log")
	put(t, filepath.Join(game, "saves", "W", "level.dat"), "world")

	req := CloudPushRequest{Kind: "pack", ID: "x", Included: []string{"config", "logs"}, Look: true, Settings: true}
	res, err := pc.cloudPushNow(req)
	if err != nil {
		t.Fatal(err)
	}
	st, err := pc.CloudCheck("pack", "x", true)
	if err != nil || !st.Linked || st.Unsent || st.Update != nil {
		t.Fatalf("після відправлення: %+v %v (%+v)", st, err, res)
	}

	// «Ноутбук» — той самий знімок у тій самій прив'язці, інша тека.
	laptop := newCloudTestApp(t)
	link, _ := pc.loadLink("pack", "x")
	cloudState.repos = nil
	copyLink := *link
	copyLink.Base, copyLink.Files = "", map[string]cloudKnown{}
	lgame := laptop.gameDir("x")
	put(t, filepath.Join(lgame, "config", "b.json"), "keep")
	if err := laptop.saveLink("pack", "x", &copyLink); err != nil {
		t.Fatal(err)
	}
	review, err := laptop.CloudReview("pack", "x", "", false)
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, c := range review.Changes {
		if strings.HasPrefix(c.Path, "logs/") || strings.HasPrefix(c.Path, "saves/") {
			t.Fatalf("у копію потрапило зайве: %s", c.Path)
		}
		paths = append(paths, c.Path)
	}
	applied, err := laptop.CloudApply("pack", "x", "", false, paths, nil)
	if err != nil {
		t.Fatal(err)
	}
	if text(filepath.Join(lgame, "config", "a.json")) != "one" {
		t.Fatal("файл не приїхав", paths)
	}

	// Зміна на першому ПК доходить до другого, а «Скасувати» повертає попередній вміст.
	put(t, filepath.Join(game, "config", "a.json"), "two!")
	if st, _ := pc.CloudCheck("pack", "x", true); !st.Unsent {
		t.Fatal("зміну не помічено")
	}
	if _, err := pc.cloudPushNow(req); err != nil {
		t.Fatal(err)
	}
	cloudState.repos = nil
	review, err = laptop.CloudReview("pack", "x", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(review.Changes) != 1 || review.Changes[0].Path != "config/a.json" || review.Changes[0].Conflict {
		t.Fatalf("зміни: %+v", review.Changes)
	}
	applied, err = laptop.CloudApply("pack", "x", "", false, []string{"config/a.json"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if text(filepath.Join(lgame, "config", "a.json")) != "two!" {
		t.Fatal("оновлення не застосовано")
	}
	if err := laptop.CloudUndo("pack", "x", applied.UndoID); err != nil {
		t.Fatal(err)
	}
	if got := text(filepath.Join(lgame, "config", "a.json")); got != "one" {
		t.Fatal("скасування дало", got)
	}
}

func TestCloudUsage(t *testing.T) {
	drive := &fakeDrive{}
	old := cloudDrive
	cloudDrive = func(*App, string) cloud.Drive { return drive }
	defer func() { cloudDrive = old }()
	cloudState.repos = nil
	defer func() { cloudState.repos = nil }()
	pc := newCloudTestApp(t)
	pc.buildsReg.SetInstalled("p1", builds.KindCustom, "")
	if err := pc.customPacks.Save(custompack.Pack{ID: "p1", Name: "Пак", MCVersion: "1.20.1", Loader: "fabric", Source: "custom"}); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(pc.gameDir("p1"), "config", "a.toml"), strings.Repeat("x", 4000))
	if _, err := pc.cloudPushNow(CloudPushRequest{Kind: "pack", ID: "p1", Included: []string{"config"}}); err != nil {
		t.Fatal(err)
	}
	u, err := pc.CloudUsage("")
	if err != nil || u.Ours <= 0 || len(u.Items) != 1 || u.Items[0].Bytes < 4000 || u.Items[0].Bytes > 4100 {
		t.Fatalf("usage: %+v %v", u, err)
	}
}

func TestCloudWorldAccountKeepsItsCopy(t *testing.T) {
	pc := newCloudTestApp(t)
	if err := pc.updateCloudAccounts(func(f *cloudAccountsFile) {
		f.Accounts = append(f.Accounts, storedCloudAccount{CloudAccount: CloudAccount{ID: "g-two", Email: "two@example.test"}})
	}); err != nil {
		t.Fatal(err)
	}
	target, err := pc.worldTargetFor(worldKindPack, "x")
	if err != nil {
		t.Fatal(err)
	}
	if err := saveCloudWorlds(target.Settings, map[string]cloudWorld{"W": {Account: "g-test", CloudID: "b-one"}}); err != nil {
		t.Fatal(err)
	}
	for _, account := range []string{"g-two", "g-test"} {
		if err := pc.CloudWorldSetAccount(worldKindPack, "x", "W", account); err != nil {
			t.Fatal(err)
		}
	}
	if w := loadCloudWorlds(target.Settings)["W"]; w.Account != "g-test" || w.CloudID != "b-one" || !w.Pinned {
		t.Fatalf("копію першого акаунта загублено: %+v", w)
	}
	if err := pc.CloudWorldSetAccount(worldKindPack, "x", "W", "g-none"); err == nil {
		t.Fatal("прийнято непідключений акаунт")
	}
}

func TestCloudDeleteSnapshot(t *testing.T) {
	drive := &fakeDrive{}
	old := cloudDrive
	cloudDrive = func(*App, string) cloud.Drive { return drive }
	defer func() { cloudDrive = old }()
	cloudState.repos = nil
	defer func() { cloudState.repos = nil }()
	pc := newCloudTestApp(t)
	ctx := context.Background()
	repo, _, err := pc.cloudRepo(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	id := cloud.NewCloudID()
	var ids []string
	for _, data := range []string{"one", "two"} {
		items := []cloud.Item{{Path: "W/level.dat", Data: []byte(data)}}
		if err := cloud.Hash(ctx, items); err != nil {
			t.Fatal(err)
		}
		s, err := repo.Push(ctx, cloud.PushRequest{CloudID: id, Kind: cloud.KindWorld, Name: "W", Device: "d",
			Selection: cloud.Selection{Included: []string{"W"}}, Items: items}, func(int64, int64) {})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, s.ID)
		time.Sleep(2 * time.Millisecond)
	}
	if newest, err := repo.DeleteSnapshot(ctx, id, ids[1]); err != nil || newest.IsZero() {
		t.Fatal(newest, err)
	}
	if h, _ := repo.History(ctx, id); len(h) != 1 || h[0].ID != ids[0] {
		t.Fatal(h)
	}
	if newest, err := repo.DeleteSnapshot(ctx, id, ids[0]); err != nil || !newest.IsZero() {
		t.Fatal(newest, err)
	}
	if list, _ := repo.Builds(ctx); len(list) != 0 {
		t.Fatal("копія лишилась", list)
	}
}

func TestCloudServerSecretsStayHome(t *testing.T) {
	in := "server-port=25565\nrcon.password=hunter2\nmanagement-server-secret=abc\nmotd=hi\n"
	path := filepath.Join(t.TempDir(), "server.properties")
	put(t, path, in)
	data, ok, err := secretFree("server", "server.properties", path)
	if err != nil || !ok || strings.Contains(string(data), "hunter2") || strings.Contains(string(data), "=abc") {
		t.Fatalf("секрет потрапив у копію: %s %v", data, err)
	}
	if got := string(restoreSecrets("server.properties", data, []byte(in))); got != in {
		t.Fatalf("локальні секрети не повернулись: %q", got)
	}
	fresh := string(restoreSecrets("server.properties", data, nil))
	if strings.Contains(fresh, secretMarker) || strings.Contains(fresh, "rcon.password=\n") {
		t.Fatalf("новий пароль не створено: %q", fresh)
	}
}

func TestPackWorldBackupWaitsForGame(t *testing.T) {
	a := newCloudTestApp(t)
	world := filepath.Join(a.gameDir("x"), "saves", "W", "level.dat")
	put(t, world, "v1")
	cfg := worldbackup.Default()
	cfg.Enabled = true
	if err := a.SetWorldBackupConfig("pack", "x", "W", cfg); err != nil {
		t.Fatal(err)
	}
	a.backupPackWorlds("x", worldbackup.TriggerExit, nil)
	view, err := a.GetWorldBackups("pack", "x")
	if err != nil || len(view.Worlds) != 1 || view.Worlds[0].Count != 1 {
		t.Fatalf("%+v %v", view, err)
	}
}

// Хмара лишає стільки копій світу, скільки задано, і завжди найновішу.
func TestCloudTrimKeepsNewest(t *testing.T) {
	drive := &fakeDrive{}
	old := cloudDrive
	cloudDrive = func(*App, string) cloud.Drive { return drive }
	defer func() { cloudDrive = old }()
	cloudState.repos = nil
	defer func() { cloudState.repos = nil }()
	pc := newCloudTestApp(t)
	ctx := context.Background()
	repo, _, err := pc.cloudRepo(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	id := cloud.NewCloudID()
	var ids []string
	for i := range 7 {
		items := []cloud.Item{{Path: "W/level.dat", Data: []byte{byte('a' + i)}}}
		if err := cloud.Hash(ctx, items); err != nil {
			t.Fatal(err)
		}
		s, err := repo.Push(ctx, cloud.PushRequest{CloudID: id, Kind: cloud.KindWorld, Name: "W", Device: "d",
			Selection: cloud.Selection{Included: []string{"W"}}, Items: items}, func(int64, int64) {})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, s.ID)
		time.Sleep(2 * time.Millisecond)
	}
	removed, err := repo.Trim(ctx, id, 5, 30, false)
	if err != nil || len(removed) != 2 {
		t.Fatal(removed, err)
	}
	h, err := repo.History(ctx, id)
	if err != nil || len(h) != 5 || h[0].ID != ids[6] || h[4].ID != ids[2] {
		t.Fatal(h, err)
	}
}
