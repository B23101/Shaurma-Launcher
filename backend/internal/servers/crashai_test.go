package servers

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAnalyzeServerFromLatestLog(t *testing.T) {
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "logs"), 0o755)
	log := "[12:00:00] [main/INFO]: Loading\n" +
		"[12:00:01] [main/ERROR]: Incompatible mods found!\n" +
		"net.fabricmc.loader.impl.FormattedException: Some of your mods are incompatible with the game or each other!\n" +
		"\t - Mod 'Sodium Extra' (sodium-extra) 0.5.4 requires any version of mod 'Sodium' (sodium), which is missing!\n" +
		"[12:00:02] [main/ERROR]: Attempted to load class net/minecraft/client/Minecraft for invalid dist DEDICATED_SERVER\n"
	_ = os.WriteFile(filepath.Join(dir, "logs", "latest.log"), []byte(log), 0o644)

	res := AnalyzeServer(&Server{Dir: dir, Core: CoreFabric, MCVersion: "1.20.1"}, nil)
	if !res.HasCrash || !res.Found {
		t.Fatalf("очікували знахідку: %+v", res)
	}
	if !strings.Contains(res.Analysis, "клієнтський мод") {
		t.Errorf("немає клієнтського мода: %s", res.Analysis)
	}
	if !strings.Contains(strings.ToLower(res.Analysis), "sodium") {
		t.Errorf("немає відсутньої залежності: %s", res.Analysis)
	}
	if res.FileName != "logs/latest.log" {
		t.Errorf("джерело: %s", res.FileName)
	}
}

func TestAnalyzeServerNothing(t *testing.T) {
	res := AnalyzeServer(&Server{Dir: t.TempDir()}, nil)
	if res.HasCrash || res.Error == "" {
		t.Fatalf("%+v", res)
	}
}

// TestAnalyzeRealServers — ручний прогін по справжніх серверах: SHAURMA_SERVERS_DIR=<тека servers>.
func TestAnalyzeRealServers(t *testing.T) {
	root := os.Getenv("SHAURMA_SERVERS_DIR")
	if root == "" {
		t.Skip("SHAURMA_SERVERS_DIR не задано")
	}
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		res := AnalyzeServer(&Server{Dir: filepath.Join(root, e.Name()), Core: os.Getenv("SHAURMA_CORE")}, nil)
		t.Logf("=== %s [%s] found=%v\n%s%s", e.Name(), res.FileName, res.Found, res.Analysis, res.Error)
	}
}
