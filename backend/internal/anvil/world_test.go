package anvil

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"shaurma-launcher-backend/internal/nbt"
)

// TestRealWorlds — SHAURMA_TEST_WORLDS=<тека з копіями світів>: кожен чанк і .dat має перекодуватись байт у байт.
func TestRealWorlds(t *testing.T) {
	root := os.Getenv("SHAURMA_TEST_WORLDS")
	if root == "" {
		t.Skip("немає SHAURMA_TEST_WORLDS")
	}
	worlds, _ := os.ReadDir(root)
	for _, w := range worlds {
		t.Run(w.Name(), func(t *testing.T) {
			t.Parallel()
			chunks, dats, broken := 0, 0, 0
			_ = filepath.WalkDir(filepath.Join(root, w.Name()), func(p string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return err
				}
				if strings.HasSuffix(p, ".dat") {
					b, _ := os.ReadFile(p)
					raw, _, err := nbt.Inflate(b)
					if err != nil || len(raw) == 0 || raw[0] != nbt.TagCompound {
						return nil
					}
					r, err := nbt.Decode(raw)
					if err != nil {
						t.Logf("%s: %v", p, err)
						return nil
					}
					if back, err := nbt.Encode(r); err != nil || !bytes.Equal(back, raw) {
						t.Errorf("%s: не збігається (%v)", p, err)
					}
					dats++
					return nil
				}
				pos, ok := ParseName(d.Name())
				if !ok {
					return nil
				}
				reg, err := Open(filepath.Dir(p), pos)
				if err != nil {
					t.Logf("%s: %v", p, err)
					return nil
				}
				broken += len(reg.Broken)
				for _, c := range reg.Chunks {
					if c == nil {
						continue
					}
					raw, err := c.Raw()
					if err != nil {
						broken++
						continue
					}
					r, err := nbt.Decode(raw)
					if err != nil {
						t.Errorf("%s: %v", p, err)
						return nil
					}
					if back, err := nbt.Encode(r); err != nil || !bytes.Equal(back, raw) {
						t.Errorf("%s: чанк не збігається (%v)", p, err)
						return nil
					}
					chunks++
				}
				if len(reg.Broken) > 0 || reg.Empty() {
					return nil
				}
				files, err := reg.Files()
				if err != nil {
					t.Error(err)
					return nil
				}
				dir := t.TempDir()
				for n, b := range files {
					if b != nil {
						_ = os.WriteFile(filepath.Join(dir, n), b, 0o644)
					}
				}
				again, err := Open(dir, pos)
				if err != nil {
					t.Error(err)
					return nil
				}
				for i, c := range reg.Chunks {
					a := again.Chunks[i]
					if (a == nil) != (c == nil) || c != nil && (!bytes.Equal(a.Data, c.Data) || a.Time != c.Time || a.Comp != c.Comp) {
						t.Errorf("%s: чанк %d змінився після перезбирання", p, i)
					}
				}
				return nil
			})
			t.Logf("чанків %d, .dat %d, пошкоджених %d", chunks, dats, broken)
		})
	}
}
