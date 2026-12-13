package custompack

import (
	"archive/zip"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func sha256hex(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func TestParseTOMLPackwizSubset(t *testing.T) {
	doc, err := parseTOML(`
name = "My Pack" # comment
version = '1.2.0'
pack-format = "packwiz:1.1.0"

[index]
file = "index.toml"
hash-format = "sha256"

[versions]
minecraft = "1.20.1"
fabric = "0.15.11"

[update.curseforge]
file-id = 4_567_890
project-id = 123

[[files]]
file = "mods/a.pw.toml"
metafile = true
`)
	if err != nil {
		t.Fatal(err)
	}
	if doc.str("", "name") != "My Pack" || doc.str("", "version") != "1.2.0" || doc.str("versions", "fabric") != "0.15.11" {
		t.Fatalf("рядки: %+v", doc.tables)
	}
	if doc.num("update.curseforge", "file-id") != 4567890 {
		t.Fatalf("число: %v", doc.tables["update.curseforge"])
	}
	if f := doc.arrays["files"]; len(f) != 1 || f[0]["metafile"] != true {
		t.Fatalf("масив таблиць: %v", f)
	}
}

func TestPackwizRelPathRejectsEscapes(t *testing.T) {
	for _, bad := range []string{"../x", "/etc/passwd", "C:/Windows/x", "a/../../x", ""} {
		if _, err := packwizRelPath(bad); err == nil {
			t.Errorf("%q має бути відхилено", bad)
		}
	}
	if p, err := packwizRelPath(`config\mod.cfg`); err != nil || p != "config/mod.cfg" {
		t.Fatalf("звичайний шлях: %q %v", p, err)
	}
}

func TestConvertPackwizToMrpack(t *testing.T) {
	cfg := "setting=1\n"
	meta := `name = "Sodium"
filename = "sodium.jar"
side = "client"

[download]
url = "https://cdn.modrinth.com/data/AANobbMI/versions/x/sodium.jar"
hash-format = "sha512"
hash = "` + strings.Repeat("ab", 64) + `"
`
	serverOnly := "name = \"Srv\"\nfilename = \"srv.jar\"\nside = \"server\"\n[download]\nurl = \"https://example.com/srv.jar\"\nhash-format = \"sha1\"\nhash = \"00\"\n"
	extraJar := "jar-bytes"
	sum := sha1.Sum([]byte(extraJar))
	extraMeta := "name = \"Other\"\nfilename = \"other.jar\"\n[download]\nurl = \"/p/dl/other.jar\"\nhash-format = \"sha1\"\nhash = \"" + hex.EncodeToString(sum[:]) + "\"\n"
	index := `hash-format = "sha256"

[[files]]
file = "mods/other.pw.toml"
hash = "` + sha256hex(extraMeta) + `"
metafile = true

[[files]]
file = "config/a.cfg"
hash = "` + sha256hex(cfg) + `"

[[files]]
file = "mods/sodium.pw.toml"
hash = "` + sha256hex(meta) + `"
metafile = true

[[files]]
file = "mods/srv.pw.toml"
hash = "` + sha256hex(serverOnly) + `"
metafile = true
`
	pack := `name = "Test Pack"
version = "2.0"

[index]
file = "index.toml"
hash-format = "sha256"
hash = "` + sha256hex(index) + `"

[versions]
minecraft = "1.20.1"
fabric = "0.15.11"
`
	files := map[string]string{
		"/p/pack.toml": pack, "/p/index.toml": index, "/p/config/a.cfg": cfg,
		"/p/mods/sodium.pw.toml": meta, "/p/mods/srv.pw.toml": serverOnly,
		"/p/mods/other.pw.toml": extraMeta, "/p/dl/other.jar": extraJar,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/mr/version_files" {
			h := strings.Repeat("ab", 64)
			io.WriteString(w, `{"`+h+`":{"files":[{"hashes":{"sha512":"`+h+`","sha1":"`+strings.Repeat("cd", 20)+`"},"url":"https://cdn.modrinth.com/data/x/sodium.jar","size":1234}]}}`)
			return
		}
		if body, ok := files[r.URL.Path]; ok {
			io.WriteString(w, body)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	oldAPI := modrinthAPIBase
	modrinthAPIBase = srv.URL + "/mr"
	defer func() { modrinthAPIBase = oldAPI }()
	extraMetaAbs := strings.Replace(extraMeta, "/p/dl/other.jar", srv.URL+"/p/dl/other.jar", 1)
	files["/p/mods/other.pw.toml"] = extraMetaAbs
	index = strings.Replace(index, sha256hex(extraMeta), sha256hex(extraMetaAbs), 1)
	pack = strings.Replace(pack, sha256hex(strings.Replace(index, sha256hex(extraMetaAbs), sha256hex(extraMeta), 1)), sha256hex(index), 1)
	files["/p/index.toml"], files["/p/pack.toml"] = index, pack

	out := filepath.Join(t.TempDir(), "pack.mrpack")
	if err := ConvertPackwizToMrpack(context.Background(), srv.URL+"/p/pack.toml", out, nil, nil); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(out)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	var idx mrpackIndex
	var override, otherJar string
	for _, f := range zr.File {
		rc, _ := f.Open()
		data, _ := io.ReadAll(rc)
		rc.Close()
		switch f.Name {
		case "modrinth.index.json":
			json.Unmarshal(data, &idx)
		case "overrides/config/a.cfg":
			override = string(data)
		case "overrides/mods/other.jar":
			otherJar = string(data)
		}
	}
	if override != cfg {
		t.Fatalf("overrides/config/a.cfg: %q", override)
	}
	if idx.Name != "Test Pack" || idx.Dependencies["minecraft"] != "1.20.1" || idx.Dependencies["fabric-loader"] != "0.15.11" {
		t.Fatalf("індекс: %+v", idx)
	}
	if otherJar != extraJar {
		t.Fatalf("мод не з Modrinth має лежати в overrides: %q", otherJar)
	}
	if len(idx.Files) != 1 || idx.Files[0].Path != "mods/sodium.jar" || idx.Files[0].FileSize != 1234 || idx.Files[0].Hashes["sha1"] != strings.Repeat("cd", 20) {
		t.Fatalf("files[] (серверний мод має бути пропущений): %+v", idx.Files)
	}
	if det, err := DetectArchive(out); err != nil || det.Format != FormatMrpack {
		t.Fatalf("наявний імпорт не розпізнав архів: %+v %v", det, err)
	}

	// Підмінений файл — імпорт зупиняється.
	files["/p/config/a.cfg"] = "tampered"
	if err := ConvertPackwizToMrpack(context.Background(), srv.URL+"/p/pack.toml", out, nil, nil); err == nil || !strings.Contains(err.Error(), "хеш") {
		t.Fatalf("підміну не помічено: %v", err)
	}
}
