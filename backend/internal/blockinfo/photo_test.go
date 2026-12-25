package blockinfo

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestStructurePhotos — SHAURMA_GEN_JARS=<клієнтські jar через ;>: мініатюра є для кожної структури.
func TestStructurePhotos(t *testing.T) {
	jars := os.Getenv("SHAURMA_GEN_JARS")
	if jars == "" {
		t.Skip("немає SHAURMA_GEN_JARS")
	}
	start := time.Now()
	list := StructurePhotos(strings.Split(jars, ";"))
	t.Logf("%d за %v", len(list), time.Since(start))
	for set := range structurePhotos {
		if list[set] == "" {
			t.Errorf("немає мініатюри: %s", set)
		}
	}
	if dir := os.Getenv("SHAURMA_TEST_OUT"); dir != "" {
		for set, url := range list {
			raw, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(url, "data:image/png;base64,"))
			_ = os.WriteFile(filepath.Join(dir, set+".png"), raw, 0o644)
		}
	}
}
