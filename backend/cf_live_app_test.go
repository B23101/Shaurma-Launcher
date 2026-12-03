package main

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"

	"shaurma-launcher-backend/internal/api"
	"shaurma-launcher-backend/internal/custompack"
	"shaurma-launcher-backend/internal/sync"
)

// liveCFPacks — PackProvider без шаурма-збірок (порожній індекс).
type liveCFPacks struct{}

func (liveCFPacks) GetPackIndex() ([]api.PackIndexEntry, error) { return nil, nil }
func (liveCFPacks) GetPackByID(id string) (*api.PackIndexEntry, error) {
	return nil, fmt.Errorf("pack %s not found", id)
}
func (liveCFPacks) DownloadPack(packID string, a *App)           {}
func (liveCFPacks) PauseDownload(packID string)                  {}
func (liveCFPacks) CancelDownload(packID string)                 {}
func (liveCFPacks) AssetDataURL(assetURL string) (string, error) { return "", nil }
func (liveCFPacks) GetPackWhitelist(packID string) ([]sync.WhitelistEntry, error) {
	return nil, nil
}

// GetPackWiki — у цьому стабі немає шаурма-каталогу, тож вікі теж немає.
func (liveCFPacks) GetPackWiki(packID string) (*sync.PackWikiDoc, error) {
	return nil, nil
}

// InvalidatePackCache — частина PackProvider; у стабі кешу немає, тож no-op.
func (liveCFPacks) InvalidatePackCache() {}

// appLiveCFKey пропускає тест без ключа і ставить власний ключ користувача.
func appLiveCFKey(t *testing.T) string {
	t.Helper()
	k := os.Getenv("CF_API_KEY")
	if strings.TrimSpace(k) == "" {
		t.Skip("CF_API_KEY не задано — живий CurseForge-тест пропущено")
	}
	custompack.SetUserCurseForgeAPIKey(k)
	t.Cleanup(func() { custompack.SetUserCurseForgeAPIKey("") })
	return k
}

// newAppLiveCF будує App з чотирма кастомними збірками різних (mcVersion, loader).
func newAppLiveCF(t *testing.T) *App {
	t.Helper()
	dir := t.TempDir()
	a, cfg := newTestApp(t, dir, "fab120", "1.20.1", struct{ Loader, Version string }{"fabric", "x"})
	a.packs = liveCFPacks{}
	store := custompack.NewStore(cfg.ConfigDir())
	for _, p := range []struct{ id, mc, loader string }{
		{"fab120", "1.20.1", "fabric"},
		{"forge120", "1.20.1", "forge"},
		{"forge192", "1.19.2", "forge"},
		{"forge1211", "1.21.1", "forge"},
	} {
		if err := store.Save(custompack.Pack{
			ID: p.id, Name: p.id, MCVersion: p.mc, Loader: p.loader, LoaderVersion: "x",
		}); err != nil {
			t.Fatalf("save pack %s: %v", p.id, err)
		}
	}
	a.customPacks = store
	return a
}

func cfPackIDs(packs []BrowserCompatiblePack) []string {
	out := make([]string, 0, len(packs))
	for _, p := range packs {
		if !p.Unconfirmed && !p.Whitelisted {
			out = append(out, p.PackID)
		}
	}
	sort.Strings(out)
	return out
}

// TestAppCFLiveCompatiblePacksFilter — «фільтруємо збірки згідно мода».
func TestAppCFLiveCompatiblePacksFilter(t *testing.T) {
	appLiveCFKey(t)
	a := newAppLiveCF(t)

	tests := []struct {
		name      string
		projectID string
		want      []string
	}{
		{"Sodium (fabric-only)", "394468", []string{"fab120"}},
		{"Fabric API (fabric-only)", "306612", []string{"fab120"}},
		{"JEI (forge+fabric)", "238222", []string{"fab120", "forge120", "forge192", "forge1211"}},
	}
	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			packs := a.GetBrowserCompatiblePacks("curseforge", tc.projectID, "mod", "mods", "")
			got := cfPackIDs(packs)
			want := tc.want
			sort.Strings(want)
			if strings.Join(got, ",") != strings.Join(want, ",") {
				t.Fatalf("сумісні збірки = %v, хотіли %v (всі: %+v)", got, want, packs)
			}
		})
	}
}

func TestAppCFLiveRecommendedStableNotBeta(t *testing.T) {
	appLiveCFKey(t)
	a := newAppLiveCF(t)

	for _, mc := range []string{"1.19.2", "1.21.1"} {
		mc := mc
		t.Run("JEI forge "+mc, func(t *testing.T) {
			versions, err := a.GetBrowserProjectVersions("curseforge", "238222", "mod", mc, "forge")
			if err != nil {
				t.Fatalf("GetBrowserProjectVersions: %v", err)
			}
			if len(versions) == 0 {
				t.Fatalf("порожній список версій для JEI %s/forge", mc)
			}
			firstRelease := -1
			for i := range versions {
				if versions[i].VersionType == "release" {
					firstRelease = i
					break
				}
			}
			if firstRelease == -1 {
				t.Skipf("release для JEI %s/forge не знайдено (можливо, змінилось на CurseForge)", mc)
			}
			recommended, err := a.GetBrowserRecommendedVersion("curseforge", "238222", "mod", mc, "forge")
			if err != nil {
				t.Fatalf("GetBrowserRecommendedVersion: %v", err)
			}
			if recommended == nil {
				t.Fatalf("немає рекомендованої версії для JEI %s/forge", mc)
			}
			if recommended.VersionType != "release" {
				t.Fatalf("рекомендована версія = %s (%s), хотіли останній release; список: перший=%s(%s), перший release на idx %d (%s)",
					recommended.VersionNumber, recommended.VersionType,
					versions[0].VersionNumber, versions[0].VersionType, firstRelease, versions[firstRelease].VersionNumber)
			}
			if versions[firstRelease].ID != recommended.ID {
				t.Fatalf("рекомендована (%s, idx?) не збігається з першим release у списку (%s, idx %d)",
					recommended.VersionNumber, versions[firstRelease].VersionNumber, firstRelease)
			}
		})
	}
}
