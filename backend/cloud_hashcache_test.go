package main

import (
	"testing"
	"time"
)

// Перевіряє, що хеш віддається лише для того самого розміру й часу зміни та переживає перезапуск.
func TestCloudHashCache(t *testing.T) {
	root := t.TempDir()
	old := time.Now().Add(-time.Hour).UnixNano()
	c := loadCloudHashes(root)
	c.put("mods/a.jar", 3, old, "abc")
	c.put("mods/fresh.jar", 3, time.Now().UnixNano(), "def")
	c.save()
	c = loadCloudHashes(root)
	if c.get("mods/a.jar", 3, old) != "abc" || c.get("mods/a.jar", 4, old) != "" || c.get("mods/a.jar", 3, old+1) != "" {
		t.Fatalf("cache: %+v", c.files)
	}
	if _, ok := c.files["mods/fresh.jar"]; ok {
		t.Fatal("щойно змінений файл не кешується")
	}
}
