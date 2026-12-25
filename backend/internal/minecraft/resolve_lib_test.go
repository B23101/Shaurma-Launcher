package minecraft

import (
	"archive/zip"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestResolveLibraryArtifactFabricFormat(t *testing.T) {
	cases := []struct {
		name     string
		url      string
		wantPath string
		wantURL  string
	}{
		{
			name:     "net.fabricmc:fabric-loader:0.16.9",
			url:      "https://maven.fabricmc.net/",
			wantPath: "net/fabricmc/fabric-loader/0.16.9/fabric-loader-0.16.9.jar",
			wantURL:  "https://maven.fabricmc.net/net/fabricmc/fabric-loader/0.16.9/fabric-loader-0.16.9.jar",
		},
		{
			name:     "org.ow2.asm:asm:9.7.1",
			url:      "https://maven.fabricmc.net/",
			wantPath: "org/ow2/asm/asm/9.7.1/asm-9.7.1.jar",
			wantURL:  "https://maven.fabricmc.net/org/ow2/asm/asm/9.7.1/asm-9.7.1.jar",
		},
		{
			name:     "net.fabricmc:sponge-mixin:0.15.4+mixin.0.8.7",
			url:      "https://maven.fabricmc.net/",
			wantPath: "net/fabricmc/sponge-mixin/0.15.4+mixin.0.8.7/sponge-mixin-0.15.4+mixin.0.8.7.jar",
		},
		{
			name:     "org.slf4j:slf4j-api:2.0.9",
			url:      "",
			wantPath: "org/slf4j/slf4j-api/2.0.9/slf4j-api-2.0.9.jar",
			wantURL:  "https://repo1.maven.org/maven2/org/slf4j/slf4j-api/2.0.9/slf4j-api-2.0.9.jar",
		},
	}
	for _, c := range cases {
		lib := LibraryJSON{Name: c.name, URL: c.url}
		if !resolveLibraryArtifact(&lib) {
			t.Fatalf("%s: resolveLibraryArtifact = false (очікували true)", c.name)
		}
		if lib.Downloads.Artifact.Path != c.wantPath {
			t.Errorf("%s: Path = %q, очікували %q", c.name, lib.Downloads.Artifact.Path, c.wantPath)
		}
		if c.wantURL != "" && lib.Downloads.Artifact.URL != c.wantURL {
			t.Errorf("%s: URL = %q, очікували %q", c.name, lib.Downloads.Artifact.URL, c.wantURL)
		}
	}
}

func TestResolveLibraryArtifactAlreadyHasDownloads(t *testing.T) {
	lib := LibraryJSON{
		Name: "net.minecraft:client:1.20.5",
		Downloads: struct {
			Artifact    Artifact            `json:"artifact"`
			Classifiers map[string]Artifact `json:"classifiers"`
		}{
			Artifact: Artifact{Path: "net/minecraft/client/1.20.5/client-1.20.5.jar", URL: "https://piston-data.mojang.com/x"},
		},
	}
	if !resolveLibraryArtifact(&lib) {
		t.Fatal("resolveLibraryArtifact = false для бібліотеки з downloads")
	}
	if lib.Downloads.Artifact.Path != "net/minecraft/client/1.20.5/client-1.20.5.jar" {
		t.Errorf("Path змінився: %q", lib.Downloads.Artifact.Path)
	}
	if lib.Downloads.Artifact.URL != "https://piston-data.mojang.com/x" {
		t.Errorf("URL змінився: %q", lib.Downloads.Artifact.URL)
	}
}

func writeJSON(t *testing.T, path string, v any) {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0755)
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func loadTestVersion(t *testing.T, path string) *VersionJSON {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var v VersionJSON
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	return &v
}

func containsPath(cp, want string) bool {
	for _, p := range strings.Split(cp, string(os.PathListSeparator)) {
		if p == want {
			return true
		}
	}
	return false
}

func TestBuildClassPathIncludesResolvedLoaderJar(t *testing.T) {
	baseDir := t.TempDir()
	parentDir := filepath.Join(baseDir, "versions", "1.20.5")
	writeJSON(t, filepath.Join(parentDir, "1.20.5.json"), VersionJSON{
		ID:           "1.20.5",
		MainClass:    "net.minecraft.client.main.Main",
		InheritsFrom: "",
		Libraries: []LibraryJSON{{
			Name: "com.mojang:logging:1.0.0",
			Downloads: struct {
				Artifact    Artifact            `json:"artifact"`
				Classifiers map[string]Artifact `json:"classifiers"`
			}{
				Artifact: Artifact{Path: "com/mojang/logging/1.0.0/logging-1.0.0.jar", URL: "https://x"},
			},
		}},
	})
	loaderDir := filepath.Join(baseDir, "versions", "fabric-loader-0.16.9-1.20.5")
	writeJSON(t, filepath.Join(loaderDir, "fabric-loader-0.16.9-1.20.5.json"), VersionJSON{
		ID:           "fabric-loader-0.16.9-1.20.5",
		MainClass:    "net.fabricmc.loader.impl.launch.knot.KnotClient",
		InheritsFrom: "1.20.5",
		Libraries: []LibraryJSON{{
			Name: "net.fabricmc:fabric-loader:0.16.9",
			URL:  "https://maven.fabricmc.net/",
		}},
	})

	vjson := loadTestVersion(t, filepath.Join(loaderDir, "fabric-loader-0.16.9-1.20.5.json"))
	for i := range vjson.Libraries {
		resolveLibraryArtifact(&vjson.Libraries[i])
	}

	cp := BuildClassPath(baseDir, vjson, "fabric-loader-0.16.9-1.20.5")
	want := filepath.Join(baseDir, "libraries", "net", "fabricmc", "fabric-loader", "0.16.9", "fabric-loader-0.16.9.jar")
	if !containsPath(cp, want) {
		t.Errorf("класшлях не містить loader jar %q\nкласшлях: %s", want, cp)
	}
	parentLib := filepath.Join(baseDir, "libraries", "com", "mojang", "logging", "1.0.0", "logging-1.0.0.jar")
	if !containsPath(cp, parentLib) {
		t.Errorf("класшлях не містить батьківську бібліотеку %q", parentLib)
	}
}

// TestBuildClassPathDedupesLibraryAcrossChain -- бібліотека з кількох профілів ланцюжка потрапляє в classpath один раз.
func TestBuildClassPathDedupesLibraryAcrossChain(t *testing.T) {
	baseDir := t.TempDir()
	gsonArtifact := Artifact{Path: "com/google/code/gson/gson/2.10.1/gson-2.10.1.jar", URL: "https://x"}

	parentDir := filepath.Join(baseDir, "versions", "1.21.1")
	writeJSON(t, filepath.Join(parentDir, "1.21.1.json"), VersionJSON{
		ID:        "1.21.1",
		MainClass: "net.minecraft.client.main.Main",
		Libraries: []LibraryJSON{{
			Name: "com.google.code.gson:gson:2.10.1",
			Downloads: struct {
				Artifact    Artifact            `json:"artifact"`
				Classifiers map[string]Artifact `json:"classifiers"`
			}{Artifact: gsonArtifact},
		}},
	})

	loaderDir := filepath.Join(baseDir, "versions", "neoforge-21.1.100")
	writeJSON(t, filepath.Join(loaderDir, "neoforge-21.1.100.json"), VersionJSON{
		ID:           "neoforge-21.1.100",
		MainClass:    "cpw.mods.bootstraplauncher.BootstrapLauncher",
		InheritsFrom: "1.21.1",
		Libraries: []LibraryJSON{{
			Name: "com.google.code.gson:gson:2.10.1",
			Downloads: struct {
				Artifact    Artifact            `json:"artifact"`
				Classifiers map[string]Artifact `json:"classifiers"`
			}{Artifact: gsonArtifact},
		}, {
			Name: "cpw.mods:bootstraplauncher:2.0.2",
			Downloads: struct {
				Artifact    Artifact            `json:"artifact"`
				Classifiers map[string]Artifact `json:"classifiers"`
			}{Artifact: Artifact{Path: "cpw/mods/bootstraplauncher/2.0.2/bootstraplauncher-2.0.2.jar", URL: "https://x"}},
		}},
	})

	vjson := loadTestVersion(t, filepath.Join(loaderDir, "neoforge-21.1.100.json"))
	cp := BuildClassPath(baseDir, vjson, "neoforge-21.1.100")

	gsonPath := filepath.Join(baseDir, "libraries", "com", "google", "code", "gson", "gson", "2.10.1", "gson-2.10.1.jar")
	count := 0
	for _, p := range strings.Split(cp, string(os.PathListSeparator)) {
		if p == gsonPath {
			count++
		}
	}
	if count != 1 {
		t.Errorf("gson.jar зустрічається в classpath %d раз(и), очікували 1\nкласшлях: %s", count, cp)
	}

	bootstrapPath := filepath.Join(baseDir, "libraries", "cpw", "mods", "bootstraplauncher", "2.0.2", "bootstraplauncher-2.0.2.jar")
	if !containsPath(cp, bootstrapPath) {
		t.Errorf("класшлях не містить bootstraplauncher jar %q", bootstrapPath)
	}
}

// TestBuildClassPathKeepsNewerLibraryVersion -- якщо батько й нащадок вказують різні версії однієї бібліотеки.
func TestBuildClassPathKeepsNewerLibraryVersion(t *testing.T) {
	baseDir := t.TempDir()

	parentDir := filepath.Join(baseDir, "versions", "1.21.1")
	writeJSON(t, filepath.Join(parentDir, "1.21.1.json"), VersionJSON{
		ID:        "1.21.1",
		MainClass: "net.minecraft.client.main.Main",
		Libraries: []LibraryJSON{{
			Name: "org.ow2.asm:asm:9.6",
			Downloads: struct {
				Artifact    Artifact            `json:"artifact"`
				Classifiers map[string]Artifact `json:"classifiers"`
			}{Artifact: Artifact{Path: "org/ow2/asm/asm/9.6/asm-9.6.jar", URL: "https://x"}},
		}},
	})

	loaderDir := filepath.Join(baseDir, "versions", "forge-1.21.1-52.0.0")
	writeJSON(t, filepath.Join(loaderDir, "forge-1.21.1-52.0.0.json"), VersionJSON{
		ID:           "forge-1.21.1-52.0.0",
		MainClass:    "cpw.mods.bootstraplauncher.BootstrapLauncher",
		InheritsFrom: "1.21.1",
		Libraries: []LibraryJSON{{
			Name: "org.ow2.asm:asm:9.7.1",
			Downloads: struct {
				Artifact    Artifact            `json:"artifact"`
				Classifiers map[string]Artifact `json:"classifiers"`
			}{Artifact: Artifact{Path: "org/ow2/asm/asm/9.7.1/asm-9.7.1.jar", URL: "https://x"}},
		}},
	})

	vjson := loadTestVersion(t, filepath.Join(loaderDir, "forge-1.21.1-52.0.0.json"))
	cp := BuildClassPath(baseDir, vjson, "forge-1.21.1-52.0.0")

	newer := filepath.Join(baseDir, "libraries", "org", "ow2", "asm", "asm", "9.7.1", "asm-9.7.1.jar")
	older := filepath.Join(baseDir, "libraries", "org", "ow2", "asm", "asm", "9.6", "asm-9.6.jar")
	if !containsPath(cp, newer) {
		t.Errorf("класшлях не містить новішу asm 9.7.1: %s", cp)
	}
	if containsPath(cp, older) {
		t.Errorf("класшлях містить застарілу asm 9.6, хоча мала лишитись лише новіша: %s", cp)
	}
}

// TestBuildClassPathOldFormatNatives -- natives у старому форматі (Forge/NeoForge 1.20.1).
func TestBuildClassPathOldFormatNatives(t *testing.T) {
	baseDir := t.TempDir()

	lib := func(name, path string) LibraryJSON {
		return LibraryJSON{
			Name: name,
			Downloads: struct {
				Artifact    Artifact            `json:"artifact"`
				Classifiers map[string]Artifact `json:"classifiers"`
			}{Artifact: Artifact{Path: path, URL: "https://x"}},
		}
	}

	parentDir := filepath.Join(baseDir, "versions", "1.20.1")
	writeJSON(t, filepath.Join(parentDir, "1.20.1.json"), VersionJSON{
		ID:        "1.20.1",
		MainClass: "net.minecraft.client.main.Main",
		Libraries: []LibraryJSON{
			lib("org.lwjgl:lwjgl:3.3.1", "org/lwjgl/lwjgl/3.3.1/lwjgl-3.3.1.jar"),
			lib("org.lwjgl:lwjgl:3.3.1:natives-linux", "org/lwjgl/lwjgl/3.3.1/lwjgl-3.3.1-natives-linux.jar"),
			lib("org.lwjgl:lwjgl:3.3.1:natives-osx", "org/lwjgl/lwjgl/3.3.1/lwjgl-3.3.1-natives-osx.jar"),
			lib("org.lwjgl:lwjgl:3.3.1:natives-windows", "org/lwjgl/lwjgl/3.3.1/lwjgl-3.3.1-natives-windows.jar"),
			lib("org.lwjgl:lwjgl:3.3.1:natives-windows-arm64", "org/lwjgl/lwjgl/3.3.1/lwjgl-3.3.1-natives-windows-arm64.jar"),
			lib("org.lwjgl:lwjgl:3.3.1:natives-windows-x86", "org/lwjgl/lwjgl/3.3.1/lwjgl-3.3.1-natives-windows-x86.jar"),
		},
	})

	loaderDir := filepath.Join(baseDir, "versions", "1.20.1-forge-47.4.10")
	writeJSON(t, filepath.Join(loaderDir, "1.20.1-forge-47.4.10.json"), VersionJSON{
		ID:           "1.20.1-forge-47.4.10",
		MainClass:    "cpw.mods.bootstraplauncher.BootstrapLauncher",
		InheritsFrom: "1.20.1",
	})

	vjson := loadTestVersion(t, filepath.Join(loaderDir, "1.20.1-forge-47.4.10.json"))
	cp := BuildClassPath(baseDir, vjson, "1.20.1-forge-47.4.10")

	mainJar := filepath.Join(baseDir, "libraries", "org", "lwjgl", "lwjgl", "3.3.1", "lwjgl-3.3.1.jar")
	if !containsPath(cp, mainJar) {
		t.Errorf("класшлях не містить основний lwjgl-3.3.1.jar (module org.lwjgl): %s", cp)
	}

	for _, other := range []string{"natives-linux", "natives-osx"} {
		bad := filepath.Join(baseDir, "libraries", "org", "lwjgl", "lwjgl", "3.3.1", "lwjgl-3.3.1-"+other+".jar")
		if containsPath(cp, bad) {
			t.Errorf("класшлях містить чужий natives %s: %s", other, cp)
		}
	}

	var nativeJars int
	for _, p := range strings.Split(cp, string(os.PathListSeparator)) {
		if strings.Contains(p, "lwjgl-3.3.1-natives-") {
			nativeJars++
		}
	}
	if nativeJars != 1 {
		t.Errorf("на класшляху %d natives-джарів (очікували рівно 1), класшлях: %s", nativeJars, cp)
	}
}

// TestLibraryKeyIncludesClassifier -- дедуп-ключ бібліотеки має розрізняти основний jar і його classifier-варіанти олд-формату.
func TestLibraryKeyIncludesClassifier(t *testing.T) {
	cases := map[string]string{
		"org.lwjgl:lwjgl:3.3.1":                     "org.lwjgl:lwjgl",
		"org.lwjgl:lwjgl:3.3.1:natives-windows":     "org.lwjgl:lwjgl:natives-windows",
		"org.lwjgl:lwjgl:3.3.1:natives-windows-x86": "org.lwjgl:lwjgl:natives-windows-x86",
		"com.google.code.gson:gson:2.10.1":          "com.google.code.gson:gson",
		"org.ow2.asm:asm:9.7.1:fatjar":              "org.ow2.asm:asm:fatjar",
	}
	for name, want := range cases {
		if got := libraryKey(name); got != want {
			t.Errorf("libraryKey(%q) = %q, want %q", name, got, want)
		}
	}
}

// TestBuildClassPathKeepsNonNativesClassifier -- бібліотеки з іншим classifier лишаються в classpath.
func TestBuildClassPathKeepsNonNativesClassifier(t *testing.T) {
	baseDir := t.TempDir()

	lib := func(name, path string) LibraryJSON {
		return LibraryJSON{
			Name: name,
			Downloads: struct {
				Artifact    Artifact            `json:"artifact"`
				Classifiers map[string]Artifact `json:"classifiers"`
			}{Artifact: Artifact{Path: path, URL: "https://x"}},
		}
	}

	parentDir := filepath.Join(baseDir, "versions", "1.20.1")
	writeJSON(t, filepath.Join(parentDir, "1.20.1.json"), VersionJSON{
		ID:        "1.20.1",
		MainClass: "net.minecraft.client.main.Main",
		Libraries: []LibraryJSON{
			lib("org.lwjgl:lwjgl:3.3.1", "org/lwjgl/lwjgl/3.3.1/lwjgl-3.3.1.jar"),
			lib("org.lwjgl:lwjgl:3.3.1:natives-linux", "org/lwjgl/lwjgl/3.3.1/lwjgl-3.3.1-natives-linux.jar"),
			lib("org.lwjgl:lwjgl:3.3.1:natives-windows", "org/lwjgl/lwjgl/3.3.1/lwjgl-3.3.1-natives-windows.jar"),
		},
	})

	loaderDir := filepath.Join(baseDir, "versions", "1.20.1-forge-47.4.10")
	writeJSON(t, filepath.Join(loaderDir, "1.20.1-forge-47.4.10.json"), VersionJSON{
		ID:           "1.20.1-forge-47.4.10",
		MainClass:    "cpw.mods.bootstraplauncher.BootstrapLauncher",
		InheritsFrom: "1.20.1",
		Libraries: []LibraryJSON{
			lib("net.minecraftforge:mergetool:1.1.5:api", "net/minecraftforge/mergetool/1.1.5/mergetool-1.1.5-api.jar"),
			lib("net.minecraftforge:fmlloader:1.20.1-47.4.10", "net/minecraftforge/fmlloader/1.20.1-47.4.10/fmlloader-1.20.1-47.4.10.jar"),
		},
	})

	vjson := loadTestVersion(t, filepath.Join(loaderDir, "1.20.1-forge-47.4.10.json"))
	cp := BuildClassPath(baseDir, vjson, "1.20.1-forge-47.4.10")

	apiJar := filepath.Join(baseDir, "libraries", "net", "minecraftforge", "mergetool", "1.1.5", "mergetool-1.1.5-api.jar")
	if !containsPath(cp, apiJar) {
		t.Errorf("класшлях не містить mergetool-1.1.5-api.jar (net.minecraftforge.api.distmarker.OnlyIn): %s", cp)
	}

	bad := filepath.Join(baseDir, "libraries", "org", "lwjgl", "lwjgl", "3.3.1", "lwjgl-3.3.1-natives-linux.jar")
	if containsPath(cp, bad) {
		t.Errorf("класшлях містить чужий natives-linux: %s", cp)
	}
}

// TestNativesClassifierMatches -- natives-classifier поточної платформи має збігатись, а всі решта.
func TestNativesClassifierMatches(t *testing.T) {
	base := nativesBaseKey()
	if base == "" {
		t.Skip("непідтримувана ОС для natives")
	}
	if !nativesClassifierMatches(base) {
		t.Errorf("основний natives %q має збігатись з поточною платформою", base)
	}
	others := map[string]bool{"natives-linux": true, "natives-osx": true, "natives-windows": true, "natives-windows-x86": true, "natives-windows-arm64": true}
	delete(others, base)
	switch runtime.GOARCH {
	case "386":
		delete(others, base+"-x86")
	case "arm64":
		delete(others, base+"-arm64")
	}
	for cl := range others {
		if nativesClassifierMatches(cl) {
			t.Errorf("чужий natives %q не має збігатись з поточною платформою", cl)
		}
	}
}

// writeZipJar створює мінімальний валідний zip (як справжній клиєнтський jar Minecraft) з одним файлом-маркером.
func writeZipJar(t *testing.T, path, marker string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("META-INF/MANIFEST.MF")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(marker)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
}

// readZipMarker читає вміст META-INF/MANIFEST.MF із zip-архіву.
func readZipMarker(t *testing.T, path string) string {
	t.Helper()
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatalf("відкрити zip %s: %v", path, err)
	}
	defer zr.Close()
	for _, f := range zr.File {
		if f.Name == "META-INF/MANIFEST.MF" {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			b := make([]byte, 128)
			n, _ := rc.Read(b)
			rc.Close()
			return string(b[:n])
		}
	}
	return ""
}

// writeForgeChain створює тестовий ланцюг Forge 1.20.1.
func writeForgeChain(t *testing.T, baseDir string) *VersionJSON {
	t.Helper()
	parentDir := filepath.Join(baseDir, "versions", "1.20.1")
	writeJSON(t, filepath.Join(parentDir, "1.20.1.json"), VersionJSON{
		ID:        "1.20.1",
		MainClass: "net.minecraft.client.main.Main",
	})
	vanillaJar := filepath.Join(parentDir, "1.20.1.jar")
	writeZipJar(t, vanillaJar, "vanilla-client-content")
	loaderDir := filepath.Join(baseDir, "versions", "1.20.1-forge-47.4.10")
	writeJSON(t, filepath.Join(loaderDir, "1.20.1-forge-47.4.10.json"), VersionJSON{
		ID:           "1.20.1-forge-47.4.10",
		MainClass:    "cpw.mods.bootstraplauncher.BootstrapLauncher",
		InheritsFrom: "1.20.1",
	})
	return loadTestVersion(t, filepath.Join(loaderDir, "1.20.1-forge-47.4.10.json"))
}

// TestEnsureLoaderClientJarCopiesVanillaJar -- для профілю лоадера копіюється jar ванільного клієнта.
func TestEnsureLoaderClientJarCopiesVanillaJar(t *testing.T) {
	baseDir := t.TempDir()
	vjson := writeForgeChain(t, baseDir)

	ensureLoaderClientJar(baseDir, vjson)

	loaderJar := filepath.Join(baseDir, "versions", "1.20.1-forge-47.4.10", "1.20.1-forge-47.4.10.jar")
	if marker := readZipMarker(t, loaderJar); marker != "vanilla-client-content" {
		t.Errorf("лоадер-jar не є копією ванилла: %q", marker)
	}
}

// TestEnsureLoaderClientJarKeepsExistingJar -- якщо jar версії-лоадера вже існує, не перезаписуємо.
func TestEnsureLoaderClientJarKeepsExistingJar(t *testing.T) {
	baseDir := t.TempDir()
	vjson := writeForgeChain(t, baseDir)
	loaderJar := filepath.Join(baseDir, "versions", "1.20.1-forge-47.4.10", "1.20.1-forge-47.4.10.jar")
	writeZipJar(t, loaderJar, "existing")

	ensureLoaderClientJar(baseDir, vjson)

	if marker := readZipMarker(t, loaderJar); marker != "existing" {
		t.Errorf("існуючий лоадер-jar перезаписано: %q", marker)
	}
}

// TestEnsureLoaderClientJarSkipsVanilla -- для ванилла-версії (без InheritsFrom) ensureLoaderClientJar — no-op.
func TestEnsureLoaderClientJarSkipsVanilla(t *testing.T) {
	baseDir := t.TempDir()
	vjson := &VersionJSON{ID: "1.20.1", MainClass: "net.minecraft.client.main.Main"}

	ensureLoaderClientJar(baseDir, vjson)

	if _, err := os.Stat(filepath.Join(baseDir, "versions", "1.20.1", "1.20.1.jar")); !os.IsNotExist(err) {
		t.Errorf("ванилла-jar не мав створюватись ensureLoaderClientJar")
	}
}

// TestBuildClassPathUsesLoaderJarForForge -- коли лоадер-jar існує (після ensureLoaderClientJar).
func TestBuildClassPathUsesLoaderJarForForge(t *testing.T) {
	baseDir := t.TempDir()
	vjson := writeForgeChain(t, baseDir)

	ensureLoaderClientJar(baseDir, vjson)
	cp := BuildClassPath(baseDir, vjson, "1.20.1-forge-47.4.10")

	loaderJar := filepath.Join(baseDir, "versions", "1.20.1-forge-47.4.10", "1.20.1-forge-47.4.10.jar")
	vanillaJar := filepath.Join(baseDir, "versions", "1.20.1", "1.20.1.jar")
	if !containsPath(cp, loaderJar) {
		t.Errorf("класшлях не містить лоадер-jar %q: %s", loaderJar, cp)
	}
	if containsPath(cp, vanillaJar) {
		t.Errorf("класшлях містить ванилла-jar %q (він стає модулем _1._20._1): %s", vanillaJar, cp)
	}
}
