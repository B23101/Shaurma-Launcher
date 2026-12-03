package minecraft

import (
	"archive/zip"
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGradlePath(t *testing.T) {
	cases := map[string]string{
		"net.minecraftforge:forge:1.20.1-47.2.0": "net/minecraftforge/forge/1.20.1-47.2.0/forge-1.20.1-47.2.0.jar",
		"net.neoforged:neoforge:21.1.95":         "net/neoforged/neoforge/21.1.95/neoforge-21.1.95.jar",
		"net.minecraft:client:1.20.1":            "net/minecraft/client/1.20.1/client-1.20.1.jar",
		"cpw.mods:securejarhandler:2.1.44":       "cpw/mods/securejarhandler/2.1.44/securejarhandler-2.1.44.jar",
	}
	for in, want := range cases {
		if got := gradlePath(in); got != want {
			t.Errorf("gradlePath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestGradlePathClassifier(t *testing.T) {
	got := gradlePath("net.neoforged:neoforge:21.1.95:universal")
	want := "net/neoforged/neoforge/21.1.95/neoforge-21.1.95-universal.jar"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestGradlePathExtensionOverride -- регресійний тест на баг, який ламав встановлення NeoForge.
func TestGradlePathExtensionOverride(t *testing.T) {
	got := gradlePath("net.neoforged:neoform:25w14craftmine-20250401.222524@zip")
	want := "net/neoforged/neoform/25w14craftmine-20250401.222524/neoform-25w14craftmine-20250401.222524.zip"
	if got != want {
		t.Errorf("gradlePath() = %q, want %q", got, want)
	}
}

// TestGradlePathExtensionOverrideWithClassifier -- "@ext" разом з класифікатором.
func TestGradlePathExtensionOverrideWithClassifier(t *testing.T) {
	got := gradlePath("org.gradle.test.classifiers:service:1.0:jdk15@jar")
	want := "org/gradle/test/classifiers/service/1.0/service-1.0-jdk15.jar"
	if got != want {
		t.Errorf("gradlePath() = %q, want %q", got, want)
	}
}

func TestLoaderVersionID(t *testing.T) {
	cases := []struct {
		loader, mc, ver string
		want            string
	}{
		{"fabric", "1.21.1", "0.16.9", "fabric-loader-0.16.9-1.21.1"},
		{"quilt", "1.20.4", "0.26.4", "quilt-loader-0.26.4-1.20.4"},
		{"forge", "1.20.1", "47.2.0", "1.20.1-forge-47.2.0"},
		{"neoforge", "1.21.1", "21.1.95", "neoforge-21.1.95"},
		{"neoforge", "1.20.1", "47.1.106", "1.20.1-forge-47.1.106"},
		{"vanilla", "1.21.1", "", "1.21.1"},
	}
	for _, c := range cases {
		if got := LoaderVersionID(c.loader, c.mc, c.ver); got != c.want {
			t.Errorf("LoaderVersionID(%s,%s,%s) = %q, want %q", c.loader, c.mc, c.ver, got, c.want)
		}
	}
}

// TestGradlePathHasExtension -- регресійний маркер (замінює попередню протилежну поведінку).
func TestGradlePathHasExtension(t *testing.T) {
	got := gradlePath("net.minecraftforge:installertools:1.4.1")
	if !strings.HasSuffix(got, ".jar") {
		t.Errorf("gradlePath() має повертати розширення .jar за замовчуванням, отримали: %q", got)
	}
}

// TestExtractBundledJarsNonJarExtension -- регресійний тест.
func TestExtractBundledJarsNonJarExtension(t *testing.T) {
	tmpDir := t.TempDir()
	inst := NewInstaller(tmpDir)

	buf := &bytes.Buffer{}
	zw := zip.NewWriter(buf)
	files := map[string]string{
		"maven/net/minecraftforge/forge/1.20.1-47.2.0/forge-1.20.1-47.2.0.jar":                                  "jar-content",
		"maven/net/neoforged/neoform/25w14craftmine-20250401.222524/neoform-25w14craftmine-20250401.222524.zip": "zip-content",
		"maven/net/minecraft/client/1.20.1-20230612.114412/client-1.20.1-20230612.114412-mappings.txt":          "txt-content",
	}
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip writer: %v", err)
	}

	zipPath := filepath.Join(tmpDir, "fake-installer.jar")
	if err := os.WriteFile(zipPath, buf.Bytes(), 0644); err != nil {
		t.Fatalf("write test zip: %v", err)
	}
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatalf("open test zip: %v", err)
	}
	defer zr.Close()

	if err := inst.extractBundledJars(zr, "test-version"); err != nil {
		t.Fatalf("extractBundledJars: %v", err)
	}

	for name := range files {
		rel := strings.TrimPrefix(name, "maven/")
		dest := filepath.Join(tmpDir, "libraries", filepath.FromSlash(rel))
		if fi, err := os.Stat(dest); err != nil || fi.Size() == 0 {
			t.Errorf("очікував, що %s буде скопійовано в %s, але: %v", name, dest, err)
		}
	}
}

// TestResolveForgeLibraryPathURLModern -- сучасна форма (1.13+).
func TestResolveForgeLibraryPathURLModern(t *testing.T) {
	lib := forgeLibrary{Name: "net.minecraftforge:forge:1.20.1-47.2.0"}
	lib.Downloads.Artifact.Path = "custom/path/forge.jar"
	lib.Downloads.Artifact.URL = "https://example.test/custom/path/forge.jar"

	path, url, ok := resolveForgeLibraryPathURL(lib)
	if !ok {
		t.Fatal("очікував ok=true для повністю заданої бібліотеки")
	}
	if path != "custom/path/forge.jar" {
		t.Errorf("path = %q, want %q", path, "custom/path/forge.jar")
	}
	if url != "https://example.test/custom/path/forge.jar" {
		t.Errorf("url = %q, want %q", url, "https://example.test/custom/path/forge.jar")
	}
}

// TestResolveForgeLibraryPathURLLegacyWithRepo -- старіша форма install_profile.json.
func TestResolveForgeLibraryPathURLLegacyWithRepo(t *testing.T) {
	lib := forgeLibrary{Name: "com.typesafe:config:1.2.1"}
	lib.URL = "http://files.minecraftforge.net/maven/"

	path, url, ok := resolveForgeLibraryPathURL(lib)
	if !ok {
		t.Fatal("очікував ok=true для старої форми бібліотеки з repo url")
	}
	wantPath := "com/typesafe/config/1.2.1/config-1.2.1.jar"
	wantURL := "http://files.minecraftforge.net/maven/com/typesafe/config/1.2.1/config-1.2.1.jar"
	if path != wantPath {
		t.Errorf("path = %q, want %q", path, wantPath)
	}
	if url != wantURL {
		t.Errorf("url = %q, want %q", url, wantURL)
	}
}

// TestResolveForgeLibraryPathURLLegacyNoRepo -- старіша форма без жодного repo url.
func TestResolveForgeLibraryPathURLLegacyNoRepo(t *testing.T) {
	lib := forgeLibrary{Name: "net.sf.jopt-simple:jopt-simple:4.5"}

	path, url, ok := resolveForgeLibraryPathURL(lib)
	if !ok {
		t.Fatal("очікував ok=true навіть без repo url (дефолтний maven)")
	}
	wantPath := "net/sf/jopt-simple/jopt-simple/4.5/jopt-simple-4.5.jar"
	wantURLSuffix := "/net/sf/jopt-simple/jopt-simple/4.5/jopt-simple-4.5.jar"
	if path != wantPath {
		t.Errorf("path = %q, want %q", path, wantPath)
	}
	if !strings.HasSuffix(url, wantURLSuffix) {
		t.Errorf("url = %q, want suffix %q", url, wantURLSuffix)
	}
}

// TestResolveForgeLibraryPathURLInvalidName -- "name", що не є валідними maven-координатами (менше 2 двокрапок).
func TestResolveForgeLibraryPathURLInvalidName(t *testing.T) {
	lib := forgeLibrary{Name: "garbage-no-colons"}
	_, _, ok := resolveForgeLibraryPathURL(lib)
	if ok {
		t.Error("очікував ok=false для невалідного імені бібліотеки")
	}
}

// TestResolveForgeLibraryPathURLEmptyName -- порожнє ім'я бібліотеки.
func TestResolveForgeLibraryPathURLEmptyName(t *testing.T) {
	_, _, ok := resolveForgeLibraryPathURL(forgeLibrary{})
	if ok {
		t.Error("очікував ok=false для порожнього імені бібліотеки")
	}
}

func TestOldForgeProfileID(t *testing.T) {
	cases := []struct {
		name   string
		mc     string
		loader string
		isOld  bool
	}{
		{"1.8.9-forge1.8.9-11.15.1.2318-1.8.9", "1.8.9", "11.15.1.2318", true},
		{"1.8.9-forge1.8.9-11.15.0.1669", "1.8.9", "11.15.0.1669", true},
		{"1.7.10-Forge10.13.4.1614-1.7.10", "1.7.10", "10.13.4.1614", true},
		{"1.20.1-forge-47.4.10", "1.20.1", "47.4.10", false},
		{"neoforge-21.1.233", "1.21.1", "21.1.233", false},
	}
	for _, c := range cases {
		if got := isOldForgeProfileID(c.name, c.mc, c.loader); got != c.isOld {
			t.Errorf("isOldForgeProfileID(%q, %q, %q) = %v, want %v", c.name, c.mc, c.loader, got, c.isOld)
		}
	}
}

// TestNormalizeOldForgeLibraries — version.json старого Forge.
func TestNormalizeOldForgeLibraries(t *testing.T) {
	in := `{
  "id": "1.8.9-forge1.8.9-11.15.1.2318-1.8.9",
  "libraries": [
    {"name": "net.minecraftforge:forge:1.8.9-11.15.1.2318-1.8.9", "url": "https://maven.minecraftforge.net/"},
    {"name": "net.minecraft:launchwrapper:1.12"},
    {"name": "net.minecraftforge:forge:1.12.2-14.23.5.2860", "downloads": {"artifact": {"path": "net/minecraftforge/forge/1.12.2-14.23.5.2860/forge-1.12.2-14.23.5.2860.jar"}}}
  ]
}`
	out := normalizeOldForgeLibraries([]byte(in))
	s := string(out)

	if !strings.Contains(s, "net.minecraftforge:forge:1.8.9-11.15.1.2318-1.8.9:universal") {
		t.Errorf("очікував :universal classifier для старого forge-артефакту:\n%s", s)
	}
	if strings.Contains(s, "\"net.minecraftforge:forge:1.8.9-11.15.1.2318-1.8.9\"") {
		t.Errorf("безкласифікаторний forge-артефакт має бути замінений:\n%s", s)
	}
	if !strings.Contains(s, "\"url\":\"https://libraries.minecraft.net\"") &&
		!strings.Contains(s, "\"url\": \"https://libraries.minecraft.net\"") {
		t.Errorf("очікував url libraries.minecraft.net для бібліотеки без url:\n%s", s)
	}
	if !strings.Contains(s, "forge-1.12.2-14.23.5.2860.jar") {
		t.Errorf("сучасний профіль із downloads.artifact.path змінюватись не має:\n%s", s)
	}
}

// TestNormalizeOldForgeLibrariesModernUntouched — version.json сучасного Forge (1.20.1).
func TestNormalizeOldForgeLibrariesModernUntouched(t *testing.T) {
	in := `{
  "id": "1.20.1-forge-47.4.10",
  "libraries": [
    {"name": "net.minecraftforge:forge:1.20.1-47.4.10:universal", "downloads": {"artifact": {"path": "net/minecraftforge/forge/1.20.1-47.4.10/forge-1.20.1-47.4.10-universal.jar", "url": "https://maven.minecraftforge.net/"}}}
  ]
}`
	out := string(normalizeOldForgeLibraries([]byte(in)))
	if strings.Contains(out, ":universal:universal") {
		t.Errorf("класифікатор не має подвоюватись:\n%s", out)
	}
	if !strings.Contains(out, "net.minecraftforge:forge:1.20.1-47.4.10:universal") {
		t.Errorf("сучасний профіль змінено:\n%s", out)
	}
}

// TestOldForgeInstallerURLCandidates — URL інсталера старого Forge 1.8.9.
func TestOldForgeInstallerURLCandidates(t *testing.T) {
	mc, ver := "1.8.9", "11.15.1.2318"
	fullVer := mc + "-" + ver
	plain := "https://maven.minecraftforge.net/net/minecraftforge/forge/" + fullVer + "/forge-" + fullVer + "-installer.jar"
	doubled := "https://maven.minecraftforge.net/net/minecraftforge/forge/" + fullVer + "-" + mc + "/forge-" + fullVer + "-" + mc + "-installer.jar"

	plainOK, doubledOK := false, false
	for _, u := range []struct {
		url string
		dst *bool
	}{{plain, &plainOK}, {doubled, &doubledOK}} {
		resp, err := http.Get(u.url)
		if err != nil {
			t.Skipf("мережа недоступна: %v", err)
		}
		if resp.StatusCode == http.StatusOK {
			*u.dst = true
		}
		resp.Body.Close()
	}
	if plainOK {
		t.Logf("увага: plain URL %s існує (поведінка змінилась) — тест не показує баг", plain)
	}
	if !doubledOK {
		t.Fatalf("другий кандидат (з mc-суфіксом) не існує: %s — баг не відтворено", doubled)
	}
}
