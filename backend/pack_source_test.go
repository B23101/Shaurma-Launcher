package main

import (
	"errors"
	"path/filepath"
	"testing"

	"shaurma-launcher-backend/internal/api"
	"shaurma-launcher-backend/internal/builds"
	"shaurma-launcher-backend/internal/custompack"
	syncengine "shaurma-launcher-backend/internal/sync"
)

// fakePacks — індекс Шаурми з однією збіркою.
type fakePacks struct{ entry api.PackIndexEntry }

func (f fakePacks) GetPackIndex() ([]api.PackIndexEntry, error) {
	return []api.PackIndexEntry{f.entry}, nil
}
func (f fakePacks) DownloadPack(string, *App) {}
func (f fakePacks) CancelDownload(string)     {}
func (f fakePacks) PauseDownload(string)      {}
func (f fakePacks) GetPackByID(id string) (*api.PackIndexEntry, error) {
	if id != f.entry.ID {
		return nil, errors.New("not found")
	}
	e := f.entry
	return &e, nil
}
func (f fakePacks) AssetDataURL(string) (string, error) { return "", nil }
func (f fakePacks) GetPackWhitelist(string) ([]syncengine.WhitelistEntry, error) {
	return nil, nil
}
func (f fakePacks) GetPackWiki(string) (*syncengine.PackWikiDoc, error) { return nil, nil }
func (f fakePacks) InvalidatePackCache()                                {}

func newPackSourceTestApp(t *testing.T, kind builds.Kind) *App {
	t.Helper()
	dir := t.TempDir()
	cfg := newTestConfig(t, dir)
	reg := builds.NewRegistry(filepath.Join(dir, "builds.json"))
	reg.Load()
	reg.SetInstalled("x", kind, "1.0")
	store := custompack.NewStore(cfg.ConfigDir())
	if err := store.Save(custompack.Pack{ID: "x", Name: "Моя збірка", MCVersion: "1.20.1", Loader: "fabric"}); err != nil {
		t.Fatal(err)
	}
	return &App{
		cfg:         cfg,
		buildsReg:   reg,
		customPacks: store,
		packs:       fakePacks{entry: api.PackIndexEntry{ID: "x", Name: "Шаурма", MCVersion: "1.21.1", LoaderType: "neoforge"}},
	}
}

func TestPackSourceFollowsRegistryOnIDCollision(t *testing.T) {
	custom := newPackSourceTestApp(t, builds.KindCustom)
	b, err := custom.resolveLaunchBuild("x")
	if err != nil || b.IsShaurma || b.MCVersion != "1.20.1" {
		t.Fatalf("власну збірку підмінено Шаурма-збіркою: %+v %v", b, err)
	}
	if name, _, _ := custom.packMeta("x"); name != "Моя збірка" {
		t.Fatalf("packMeta: %q", name)
	}

	shaurma := newPackSourceTestApp(t, builds.KindShaurma)
	b, err = shaurma.resolveLaunchBuild("x")
	if err != nil || !b.IsShaurma || b.MCVersion != "1.21.1" {
		t.Fatalf("Шаурма-збірку підмінено власною: %+v %v", b, err)
	}
	if kind, _ := shaurma.packKind("x"); kind != "shaurma" {
		t.Fatalf("packKind: %q", kind)
	}
}

func TestPackSourceUnknownID(t *testing.T) {
	a := newPackSourceTestApp(t, builds.KindCustom)
	if _, err := a.resolveLaunchBuild("missing"); err == nil {
		t.Fatal("unknown pack resolved")
	}
	if a.packDisplayName("missing") != "missing" {
		t.Fatal("display name fallback")
	}
}

func TestPackSourceFileStatus(t *testing.T) {
	a := newPackSourceTestApp(t, builds.KindShaurma)
	src, info, ok := a.findPackSource("x")
	if !ok {
		t.Fatal("pack not found")
	}
	info.Shaurma.Version = "2"
	if got := src.fileStatus(info, "1"); got != builds.StatusNeedsUpdate {
		t.Fatalf("shaurma outdated: %v", got)
	}
	if got := src.fileStatus(info, "2"); got != builds.StatusReady {
		t.Fatalf("shaurma current: %v", got)
	}
	if a.sourceOf("x") != (shaurmaPackSource{a}) {
		t.Fatal("registered shaurma pack routed to custom source")
	}
	custom := newPackSourceTestApp(t, builds.KindCustom)
	if custom.sourceOf("x") != (customPackSource{custom}) {
		t.Fatal("custom pack routed to shaurma source")
	}
}
