package main

import (
	"sync/atomic"
	"testing"
	"time"

	"shaurma-launcher-backend/internal/api"
	"shaurma-launcher-backend/internal/sync"
)

// fakeIndexProvider повертає каталог залежно від того, чи «активовано доступ».
type fakeIndexProvider struct {
	stubLike
	access atomic.Bool
	delay  time.Duration
}

func (p *fakeIndexProvider) GetPackIndex() ([]api.PackIndexEntry, error) {
	had := p.access.Load()
	time.Sleep(p.delay)
	if !had {
		return []api.PackIndexEntry{}, nil
	}
	return []api.PackIndexEntry{{ID: "maniac"}}, nil
}

type stubLike struct{}

func (stubLike) DownloadPack(string, *App)                              {}
func (stubLike) CancelDownload(string)                                  {}
func (stubLike) PauseDownload(string)                                   {}
func (stubLike) GetPackByID(string) (*api.PackIndexEntry, error)        { return nil, nil }
func (stubLike) AssetDataURL(string) (string, error)                    { return "", nil }
func (stubLike) GetPackWhitelist(string) ([]sync.WhitelistEntry, error) { return nil, nil }
func (stubLike) GetPackWiki(string) (*sync.PackWikiDoc, error)          { return nil, nil }
func (stubLike) InvalidatePackCache()                                   {}

// Після активації сертифіката збірки з'являються без перезапуску, навіть якщо запит без доступу ще летів.
func TestPackIndexResetsAfterAccessChange(t *testing.T) {
	a := &App{cfg: newTestConfig(t, t.TempDir())}
	p := &fakeIndexProvider{delay: 150 * time.Millisecond}
	a.packs = p
	packIdx.mu.Lock()
	packIdx.have, packIdx.entries, packIdx.inflight, packIdx.disk = false, nil, nil, true
	packIdx.mu.Unlock()

	// Запит без доступу стартує й ще летить…
	packIdx.mu.Lock()
	a.startPackIndexRefreshLocked(a.packIndexKey())
	packIdx.mu.Unlock()
	// …і тут активують сертифікат.
	time.Sleep(20 * time.Millisecond)
	p.access.Store(true)
	a.resetPackIndexAfterAccessChange()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if got := a.packIndexForView(); len(got) == 1 && got[0].ID == "maniac" {
			// Дочікуємось фонового запису кешу, щоб тимчасова тека прибралась.
			for i := 0; i < 100; i++ {
				packIdx.mu.Lock()
				idle := packIdx.inflight == nil
				packIdx.mu.Unlock()
				if idle {
					break
				}
				time.Sleep(20 * time.Millisecond)
			}
			time.Sleep(100 * time.Millisecond)
			return
		}
		time.Sleep(30 * time.Millisecond)
	}
	t.Fatalf("збірки не з'явились після активації: %+v", a.packIndexForView())
}
