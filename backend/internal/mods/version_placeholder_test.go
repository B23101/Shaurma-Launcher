package mods

import (
	"archive/zip"
	"bytes"
	"testing"
)

func zipFiles(t *testing.T, entries map[string]string) []*zip.File {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(body))
	}
	zw.Close()
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	return zr.File
}

func TestVersionPlaceholderFromManifest(t *testing.T) {
	toml := "modLoader=\"javafml\"\nloaderVersion=\"[47,)\"\nlicense=\"x\"\n[[mods]]\nmodId=\"parcool\"\nversion=\"${file.jarVersion}\"\ndisplayName=\"ParCool!\"\n"
	files := zipFiles(t, map[string]string{
		"META-INF/mods.toml":   toml,
		"META-INF/MANIFEST.MF": "Manifest-Version: 1.0\r\nImplementation-Version: 1.20.1-3.4.0.7\r\n\r\n",
	})
	if m := parseZipMeta(files, "ParCool-1.20.1-3.4.0.7.jar"); m == nil || m.Version != "1.20.1-3.4.0.7" {
		t.Fatalf("версія з MANIFEST: %+v", m)
	}
	noManifest := zipFiles(t, map[string]string{"META-INF/mods.toml": toml})
	if m := parseZipMeta(noManifest, "ParCool-1.20.1-3.4.0.7.jar"); m == nil || m.Version != "3.4.0.7" {
		t.Fatalf("версія з назви файлу: %+v", m)
	}
	if m := parseZipMeta(noManifest, "parcool.jar"); m == nil || m.Version != "unknown" {
		t.Fatalf("без жодних даних: %+v", m)
	}
	plain := zipFiles(t, map[string]string{"META-INF/mods.toml": "[[mods]]\nmodId=\"a\"\nversion=\"2.0\"\n"})
	if m := parseZipMeta(plain, "a-9.9.jar"); m == nil || m.Version != "2.0" {
		t.Fatalf("звичайна версія змінилась: %+v", m)
	}
}
