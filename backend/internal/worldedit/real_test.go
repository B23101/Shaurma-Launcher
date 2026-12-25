package worldedit

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"shaurma-launcher-backend/internal/blockinfo"
)

// TestRealRender малює копії справжніх світів (SHAURMA_TEST_WORLDS) у SHAURMA_TEST_OUT.
func TestRealRender(t *testing.T) {
	root, out := os.Getenv("SHAURMA_TEST_WORLDS"), os.Getenv("SHAURMA_TEST_OUT")
	if root == "" || out == "" {
		t.Skip("немає SHAURMA_TEST_WORLDS")
	}
	cat := blockinfo.NewCatalog("", false, "", nil)
	worlds, _ := os.ReadDir(root)
	for _, e := range worlds {
		w := World{filepath.Join(root, e.Name())}
		info, err := w.ReadInfo()
		t.Logf("%s: %+v %v", e.Name(), info, err)
		for _, d := range w.Dims() {
			regs := w.Regions(d)
			start := time.Now()
			for i, pos := range regs {
				if i >= 2 {
					break
				}
				tile, err := w.Render(context.Background(), d, pos, cat, NoCut, nil)
				if err != nil {
					t.Error(err)
					continue
				}
				data, _ := EncodePNG(tile.Image)
				name := e.Name() + "_" + filepath.Base(d.ID[len(d.ID)-6:]) + "_" + filepath.Base(w.RegionPath(d, pos)) + ".png"
				_ = os.WriteFile(filepath.Join(out, name), data, 0o644)
				t.Logf("  %s %v: структур %d, пошкоджено %d, невідомих %d, %v", d.ID, pos, len(tile.Structures), tile.Broken, len(tile.Unknown), time.Since(start))
				start = time.Now()
			}
		}
	}
}
