package multibuild

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Щойно зібраний варіант не перечитує свої моди: їхній вміст відомий з основи.
func TestReassembleDoesNotRehash(t *testing.T) {
	for _, storage := range []string{StorageShared, StorageCopy} {
		t.Run(storage, func(t *testing.T) {
			root := t.TempDir()
			v := Variant{Store: Store{Root: filepath.Join(root, "store")}, GameDir: filepath.Join(root, "child"), ParentDir: filepath.Join(root, "base"), ParentID: "base"}
			r := rand.New(rand.NewSource(1))
			buf := make([]byte, 256<<10)
			for i := range 20 {
				r.Read(buf)
				p := filepath.Join(v.ParentDir, "mods", fmt.Sprintf("m%d.jar", i))
				_ = os.MkdirAll(filepath.Dir(p), 0755)
				if err := os.WriteFile(p, buf, 0644); err != nil {
					t.Fatal(err)
				}
			}
			rules := DefaultRules("base")
			rules.Storage = storage
			if err := SaveRules(v.GameDir, rules); err != nil {
				t.Fatal(err)
			}
			if rep, err := v.Assemble(); err != nil || rep.Added != 20 {
				t.Fatalf("%+v %v", rep, err)
			}
			cache := map[string]hashEntry{}
			_ = readJSON(service(v.GameDir, hashesName), &cache)
			files, err := list(v.GameDir)
			if err != nil {
				t.Fatal(err)
			}
			for rel, f := range files {
				if Category(rel) != CatMods {
					continue
				}
				h, ok := cache[rel]
				if !ok || h.Size != f.size || h.Mtime != f.mtime {
					t.Fatalf("%s: хеш не запам'ятався", rel)
				}
				if sha, _ := HashFile(f.abs); sha != h.SHA {
					t.Fatalf("%s: у кеші чужий хеш", rel)
				}
			}
			// Зміна одного мода не зачіпає решту.
			p := filepath.Join(v.ParentDir, "mods", "m0.jar")
			_ = os.Remove(p)
			r.Read(buf)
			_ = os.WriteFile(p, buf, 0644)
			later := time.Now().Add(time.Minute)
			_ = os.Chtimes(p, later, later)
			if rep, err := v.Assemble(); err != nil || rep.Updated != 1 || rep.Added != 0 {
				t.Fatalf("%+v %v", rep, err)
			}
			if a, _ := HashFile(p); true {
				if b, _ := HashFile(filepath.Join(v.GameDir, "mods", "m0.jar")); a != b {
					t.Fatal("оновлений мод не дійшов")
				}
			}
		})
	}
}
