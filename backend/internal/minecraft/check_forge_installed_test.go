package minecraft

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

// TestCheckForgeInstalledFindsInstallerProfileID: Forge знаходиться за ID профілю, який створив інсталятор.
func TestCheckForgeInstalledFindsInstallerProfileID(t *testing.T) {
	baseDir := t.TempDir()
	inst := NewInstaller(baseDir)

	makeClientJar := func(t *testing.T, path string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		zw := zip.NewWriter(f)
		if _, err := zw.Create("META-INF/MANIFEST.MF"); err != nil {
			t.Fatal(err)
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
	writeVersionJSON := func(t *testing.T, profileID, inheritsFrom, libsJSON string) {
		t.Helper()
		dir := filepath.Join(baseDir, "versions", profileID)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		jsonStr := `{"id":"` + profileID + `","inheritsFrom":"` + inheritsFrom + `","libraries":` + libsJSON + `}`
		if err := os.WriteFile(filepath.Join(dir, profileID+".json"), []byte(jsonStr), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	forgeLibs := `[{"name":"net.minecraftforge:fmlloader:1.20.1-47.4.10"}]`
	neoLibs := `[{"name":"net.neoforged.fancymodloader:core:47.2.2"}]`
	neoModernLibs := `[{"name":"net.neoforged.fancymodloader:core:21.1.233"}]`
	writeVersionJSON(t, "1.20.1-forge-47.4.10", "1.20.1", forgeLibs)
	writeVersionJSON(t, "neoforge-21.1.233", "1.21.1", neoModernLibs)
	writeVersionJSON(t, "1.20.1-forge-47.1.106", "1.20.1", neoLibs)
	makeClientJar(t, filepath.Join(baseDir, "libraries", "net", "minecraftforge", "forge", "1.20.1-47.4.10", "forge-1.20.1-47.4.10-client.jar"))
	makeClientJar(t, filepath.Join(baseDir, "libraries", "net", "neoforged", "neoforge", "21.1.233", "neoforge-21.1.233-client.jar"))
	makeClientJar(t, filepath.Join(baseDir, "libraries", "net", "neoforged", "forge", "1.20.1-47.1.106", "forge-1.20.1-47.1.106-client.jar"))

	if id, ok := inst.checkForgeInstalled("1.20.1", "47.4.10", false); !ok {
		t.Fatalf("forge checkForgeInstalled = false, очікували true")
	} else if id != "1.20.1-forge-47.4.10" {
		t.Fatalf("forge profileID = %q, очікували %q", id, "1.20.1-forge-47.4.10")
	}

	if id, ok := inst.checkForgeInstalled("1.21.1", "21.1.233", true); !ok {
		t.Fatalf("neoforge checkForgeInstalled = false, очікували true")
	} else if id != "neoforge-21.1.233" {
		t.Fatalf("neoforge profileID = %q, очікували %q", id, "neoforge-21.1.233")
	}

	if id, ok := inst.checkForgeInstalled("1.20.1", "47.1.106", true); !ok {
		t.Fatalf("neoforge 1.20.1 checkForgeInstalled = false, очікували true")
	} else if id != "1.20.1-forge-47.1.106" {
		t.Fatalf("neoforge 1.20.1 profileID = %q, очікували %q", id, "1.20.1-forge-47.1.106")
	}

	if _, ok := inst.checkForgeInstalled("1.20.1", "99.0.0", false); ok {
		t.Fatalf("checkForgeInstalled для невстановленого лоадера = true, очікували false")
	}
}

func TestCheckForgeInstalledDistinguishesForgeFromNeoForge1201(t *testing.T) {
	baseDir := t.TempDir()
	inst := NewInstaller(baseDir)

	makeClientJar := func(t *testing.T, path string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		zw := zip.NewWriter(f)
		if _, err := zw.Create("META-INF/MANIFEST.MF"); err != nil {
			t.Fatal(err)
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
	writeVersionJSON := func(t *testing.T, profileID, inheritsFrom, libsJSON string) {
		t.Helper()
		dir := filepath.Join(baseDir, "versions", profileID)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		jsonStr := `{"id":"` + profileID + `","inheritsFrom":"` + inheritsFrom + `","libraries":` + libsJSON + `}`
		if err := os.WriteFile(filepath.Join(dir, profileID+".json"), []byte(jsonStr), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	forgeLibs := `[{"name":"net.minecraftforge:fmlloader:1.20.1-47.1.106"}]`
	writeVersionJSON(t, "1.20.1-forge-47.1.106", "1.20.1", forgeLibs)
	makeClientJar(t, filepath.Join(baseDir, "libraries", "net", "minecraftforge", "forge", "1.20.1-47.1.106", "forge-1.20.1-47.1.106-client.jar"))

	if id, ok := inst.checkForgeInstalled("1.20.1", "47.1.106", false); !ok || id != "1.20.1-forge-47.1.106" {
		t.Fatalf("forge 47.1.106 = %q/%v, очікували знайденим 1.20.1-forge-47.1.106", id, ok)
	}
	if _, ok := inst.checkForgeInstalled("1.20.1", "47.1.106", true); ok {
		t.Fatalf("neoforge 47.1.106 зарахував Forge-профіль як встановлений, очікували false")
	}
}

func TestCheckForgeInstalledOldForge(t *testing.T) {
	baseDir := t.TempDir()
	inst := NewInstaller(baseDir)

	makeJar := func(t *testing.T, path string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		zw := zip.NewWriter(f)
		if _, err := zw.Create("META-INF/MANIFEST.MF"); err != nil {
			t.Fatal(err)
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
	writeVersionJSON := func(t *testing.T, profileID, inheritsFrom, libsJSON string) {
		t.Helper()
		dir := filepath.Join(baseDir, "versions", profileID)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		jsonStr := `{"id":"` + profileID + `","inheritsFrom":"` + inheritsFrom + `","libraries":` + libsJSON + `}`
		if err := os.WriteFile(filepath.Join(dir, profileID+".json"), []byte(jsonStr), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	libs1710 := `[{"name":"net.minecraftforge:forge:1.7.10-10.13.4.1614-1.7.10:universal","downloads":{"artifact":{"path":"net/minecraftforge/forge/1.7.10-10.13.4.1614-1.7.10/forge-1.7.10-10.13.4.1614-1.7.10-universal.jar"}}}]`
	libs189 := `[{"name":"net.minecraftforge:forge:1.8.9-11.15.1.2318-1.8.9:universal","downloads":{"artifact":{"path":"net/minecraftforge/forge/1.8.9-11.15.1.2318-1.8.9/forge-1.8.9-11.15.1.2318-1.8.9-universal.jar"}}}]`
	writeVersionJSON(t, "1.7.10-Forge10.13.4.1614-1.7.10", "1.7.10", libs1710)
	writeVersionJSON(t, "1.8.9-forge1.8.9-11.15.1.2318-1.8.9", "1.8.9", libs189)
	makeJar(t, filepath.Join(baseDir, "libraries", "net", "minecraftforge", "forge", "1.7.10-10.13.4.1614-1.7.10", "forge-1.7.10-10.13.4.1614-1.7.10-universal.jar"))
	makeJar(t, filepath.Join(baseDir, "libraries", "net", "minecraftforge", "forge", "1.8.9-11.15.1.2318-1.8.9", "forge-1.8.9-11.15.1.2318-1.8.9-universal.jar"))

	if id, ok := inst.checkForgeInstalled("1.7.10", "10.13.4.1614", false); !ok {
		t.Fatalf("1.7.10 checkForgeInstalled = false, очікували true")
	} else if id != "1.7.10-Forge10.13.4.1614-1.7.10" {
		t.Fatalf("1.7.10 profileID = %q, очікували %q", id, "1.7.10-Forge10.13.4.1614-1.7.10")
	}
	if id, ok := inst.checkForgeInstalled("1.8.9", "11.15.1.2318", false); !ok {
		t.Fatalf("1.8.9 checkForgeInstalled = false, очікували true")
	} else if id != "1.8.9-forge1.8.9-11.15.1.2318-1.8.9" {
		t.Fatalf("1.8.9 profileID = %q, очікували %q", id, "1.8.9-forge1.8.9-11.15.1.2318-1.8.9")
	}

	if _, ok := inst.checkForgeInstalled("1.8.9", "99.99.99", false); ok {
		t.Fatalf("checkForgeInstalled для невстановленого старого Forge = true, очікували false")
	}
}

func TestCheckForgeInstalledForge1122(t *testing.T) {
	baseDir := t.TempDir()
	inst := NewInstaller(baseDir)

	makeJar := func(t *testing.T, path string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		zw := zip.NewWriter(f)
		if _, err := zw.Create("META-INF/MANIFEST.MF"); err != nil {
			t.Fatal(err)
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}

	profileID := "1.12.2-forge-14.23.5.2860"
	dir := filepath.Join(baseDir, "versions", profileID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	libs := `[{"name":"net.minecraftforge:forge:1.12.2-14.23.5.2860","downloads":{"artifact":{"path":"net/minecraftforge/forge/1.12.2-14.23.5.2860/forge-1.12.2-14.23.5.2860.jar"}}}]`
	jsonStr := `{"id":"` + profileID + `","inheritsFrom":"1.12.2","libraries":` + libs + `}`
	if err := os.WriteFile(filepath.Join(dir, profileID+".json"), []byte(jsonStr), 0o644); err != nil {
		t.Fatal(err)
	}
	makeJar(t, filepath.Join(baseDir, "libraries", "net", "minecraftforge", "forge", "1.12.2-14.23.5.2860", "forge-1.12.2-14.23.5.2860.jar"))

	if id, ok := inst.checkForgeInstalled("1.12.2", "14.23.5.2860", false); !ok {
		t.Fatalf("1.12.2 checkForgeInstalled = false, очікували true")
	} else if id != profileID {
		t.Fatalf("1.12.2 profileID = %q, очікували %q", id, profileID)
	}

	os.Remove(filepath.Join(baseDir, "libraries", "net", "minecraftforge", "forge", "1.12.2-14.23.5.2860", "forge-1.12.2-14.23.5.2860.jar"))
	if _, ok := inst.checkForgeInstalled("1.12.2", "14.23.5.2860", false); ok {
		t.Fatalf("1.12.2 checkForgeInstalled без патченого jar = true, очікували false")
	}
}

// TestCheckForgeInstalledRejectsBrokenClientJar — санітарна перевірка вмісту client.jar (zip.OpenReader).
func TestCheckForgeInstalledRejectsBrokenClientJar(t *testing.T) {
	baseDir := t.TempDir()
	inst := NewInstaller(baseDir)

	profileID := "1.20.1-forge-47.4.10"
	dir := filepath.Join(baseDir, "versions", profileID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	jsonStr := `{"id":"` + profileID + `","inheritsFrom":"1.20.1"}`
	if err := os.WriteFile(filepath.Join(dir, profileID+".json"), []byte(jsonStr), 0o644); err != nil {
		t.Fatal(err)
	}

	jarPath := filepath.Join(baseDir, "libraries", "net", "minecraftforge", "forge", "1.20.1-47.4.10", "forge-1.20.1-47.4.10-client.jar")
	if err := os.MkdirAll(filepath.Dir(jarPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(jarPath, []byte("PK\x03\x04 broken truncated archive content..."), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, ok := inst.checkForgeInstalled("1.20.1", "47.4.10", false); ok {
		t.Fatalf("checkForgeInstalled з битим client.jar = true, очікували false (має перевстановити)")
	}
}
