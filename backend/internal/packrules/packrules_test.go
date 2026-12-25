package packrules

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, p, s string) {
	t.Helper()
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestOptionsModes(t *testing.T) {
	g := t.TempDir()
	opt := filepath.Join(g, "options.txt")
	write(t, opt, "version:3465\nlang:en_us\nguiScale:2\nkey_key.chat:key.keyboard.t\n")
	r := Rules{Values: []ValueRule{
		{Key: "lang", Value: "uk_ua", Mode: ModeOnce},
		{Key: "guiScale", Value: "3", Mode: ModeDefault},
		{Key: "fov", Value: "0.5", Mode: ModeDefault},
		{Key: "renderDistance", Value: "8", Mode: ModeForce},
		{Key: "key_key.chat", Mode: ModeRemove},
	}}
	Apply(g, r)
	s := read(t, opt)
	for _, want := range []string{"lang:uk_ua", "guiScale:2", "fov:0.5", "renderDistance:8"} {
		if !strings.Contains(s, want) {
			t.Fatalf("немає %q у\n%s", want, s)
		}
	}
	if strings.Contains(s, "key_key.chat") {
		t.Fatal("рядок мав зникнути")
	}
	// Гравець змінив мову й дистанцію: once не повертає, force повертає.
	write(t, opt, strings.Replace(strings.Replace(s, "lang:uk_ua", "lang:en_us", 1), "renderDistance:8", "renderDistance:16", 1))
	Apply(g, r)
	s = read(t, opt)
	if !strings.Contains(s, "lang:en_us") || !strings.Contains(s, "renderDistance:8") {
		t.Fatalf("once/force:\n%s", s)
	}
	// Автор змінив значення once — застосовується ще раз.
	r.Values[0].Value = "pl_pl"
	Apply(g, r)
	if !strings.Contains(read(t, opt), "lang:pl_pl") {
		t.Fatal("нове значення once має застосуватися")
	}
}

func TestTOMLSectionsAndComments(t *testing.T) {
	g := t.TempDir()
	p := filepath.Join(g, "config", "embeddium-options.toml")
	src := "# head\ntop = 1\n\n[quality]\n\t# c\n\tweather_quality = \"DEFAULT\" # tail\n\tleaves = true\n\n[performance]\n\tleaves = false\n"
	write(t, p, src)
	Apply(g, Rules{Values: []ValueRule{
		{File: "config/embeddium-options.toml", Key: "quality.weather_quality", Value: "FAST", Mode: ModeForce},
		{File: "config/embeddium-options.toml", Key: "performance.leaves", Value: "true", Mode: ModeForce},
		{File: "config/embeddium-options.toml", Key: "quality.newKey", Value: "5", Mode: ModeDefault},
	}})
	s := read(t, p)
	if !strings.Contains(s, "\tweather_quality = \"FAST\" # tail") {
		t.Fatalf("лапки/коментар:\n%s", s)
	}
	if !strings.Contains(s, "[performance]\n\tleaves = true") || !strings.Contains(s, "\tleaves = true\nnewKey = 5") {
		t.Fatalf("секції:\n%s", s)
	}
}

func TestForgeCfgAndJSONAndYAML(t *testing.T) {
	g := t.TempDir()
	write(t, filepath.Join(g, "config", "a.cfg"), "general {\n    B:enabled=true\n    I:\"max count\"=4\n}\n")
	write(t, filepath.Join(g, "config", "b.json"), `{"render":{"fog":true},"x":1}`)
	write(t, filepath.Join(g, "config", "c.yml"), "root:\n  child:\n    value: 1 # c\nother: 2\n")
	Apply(g, Rules{Values: []ValueRule{
		{File: "config/a.cfg", Key: "general.enabled", Value: "false", Mode: ModeForce},
		{File: "config/a.cfg", Key: "max count", Value: "9", Mode: ModeForce},
		{File: "config/b.json", Key: "render.fog", Value: "false", Mode: ModeForce},
		{File: "config/c.yml", Key: "root.child.value", Value: "7", Mode: ModeForce},
	}})
	if s := read(t, filepath.Join(g, "config", "a.cfg")); !strings.Contains(s, "B:enabled=false") || !strings.Contains(s, `I:"max count"=9`) {
		t.Fatalf("cfg:\n%s", s)
	}
	if s := read(t, filepath.Join(g, "config", "b.json")); !strings.Contains(s, `"fog": false`) {
		t.Fatalf("json:\n%s", s)
	}
	if s := read(t, filepath.Join(g, "config", "c.yml")); !strings.Contains(s, "    value: 7 # c") {
		t.Fatalf("yaml:\n%s", s)
	}
}

func TestMissingConfigNotCreatedWithoutForce(t *testing.T) {
	g := t.TempDir()
	Apply(g, Rules{Values: []ValueRule{{File: "config/x.toml", Key: "a", Value: "1", Mode: ModeOnce}}})
	if _, err := os.Stat(filepath.Join(g, "config", "x.toml")); err == nil {
		t.Fatal("файл не мав створитися")
	}
}

func TestFolderMirror(t *testing.T) {
	g := t.TempDir()
	write(t, filepath.Join(g, "baker", "res", "old.zip"), "o")
	write(t, filepath.Join(g, "baker", "res", "new.zip"), "n")
	write(t, filepath.Join(g, "baker", "res", "note.txt"), "t")
	write(t, filepath.Join(g, "baker", "main.dat"), "m")
	r := Normalize(Rules{Folders: []FolderRule{
		{Path: "baker", Clean: CleanKeep},
		{Path: "baker/res", Clean: CleanMirror, Pattern: "*.zip"},
	}})
	removed := CleanFolders(g, r, map[string]bool{"baker/res/new.zip": true})
	if len(removed) != 1 || removed[0] != "baker/res/old.zip" {
		t.Fatalf("прибрано: %v", removed)
	}
}

func TestNormalizeRejectsEscapes(t *testing.T) {
	r := Normalize(Rules{Files: []FileRule{{File: "../evil.txt", Content: "x", Mode: ModeForce}, {File: ".shaurma/pack-rules.json", Mode: ModeForce}}})
	if len(r.Files) != 0 {
		t.Fatalf("%+v", r.Files)
	}
}

// TestRoundTripReal — розбір і запис без змін не псують справжні конфіги: SHAURMA_GAME_DIRS=<тека>;<тека>.
func TestRoundTripReal(t *testing.T) {
	dirs := os.Getenv("SHAURMA_GAME_DIRS")
	if dirs == "" {
		t.Skip()
	}
	n, bad := 0, 0
	for _, root := range strings.Split(dirs, ";") {
		_ = filepath.WalkDir(root, func(p string, e os.DirEntry, err error) error {
			if err != nil || e.IsDir() {
				return nil
			}
			f := FormatOf(p)
			if f == FormatJSON {
				return nil
			}
			ext := strings.ToLower(filepath.Ext(p))
			if ext != ".toml" && ext != ".cfg" && ext != ".yml" && ext != ".yaml" && ext != ".properties" && !strings.HasSuffix(p, "options.txt") {
				return nil
			}
			data, _ := os.ReadFile(p)
			src := string(data)
			d := Parse(f, src)
			out := d.String()
			norm := strings.TrimRight(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
			if strings.TrimRight(strings.ReplaceAll(out, "\r\n", "\n"), "\n") != norm {
				bad++
				t.Errorf("змінено при читанні: %s", p)
			}
			// Кожен знайдений ключ читається й записується тим самим значенням без змін.
			for _, k := range d.Keys() {
				v, ok := d.Get(k)
				if !ok {
					t.Errorf("%s: ключ %s не читається", p, k)
					break
				}
				d2 := Parse(f, src)
				d2.Set(k, v)
				if strings.TrimRight(strings.ReplaceAll(d2.String(), "\r\n", "\n"), "\n") != norm {
					t.Errorf("%s: запис %s=%q змінив файл", p, k, v)
					break
				}
			}
			n++
			return nil
		})
	}
	t.Logf("перевірено файлів: %d, зіпсовано: %d", n, bad)
}

// Гравець не втрачає теку-виняток через іншу велику літеру в правилі.
func TestCleanFoldersKeepsExceptionAnyCase(t *testing.T) {
	dir := t.TempDir()
	for _, rel := range []string{"config/journeymap/map.dat", "config/keep.toml", "config/pack.toml", "config/foreign.toml"} {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r := Normalize(Rules{Folders: []FolderRule{
		{Path: "config", Clean: CleanMirror},
		{Path: "config/JourneyMap", Clean: CleanKeep},
		{Path: "config/keep.toml", Clean: CleanKeep},
	}})
	removed := CleanFolders(dir, r, map[string]bool{"config/pack.toml": true})
	if len(removed) != 1 || removed[0] != "config/foreign.toml" {
		t.Fatalf("прибрано не те: %v", removed)
	}
}

// Примусовий ресурспак збірки вмикається поверх, а вибір самого гравця лишається.
func TestForcedPacksKeepPlayersOwn(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, OptionsFile)
	if err := os.WriteFile(file, []byte("resourcePacks:[\"vanilla\",\"file/Мій.zip\"]\nlang:uk_ua\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := Rules{Values: []ValueRule{{Key: "resourcePacks", Value: `["vanilla","file/Збірка"]`, Mode: ModeForce}, {Key: "lang", Mode: "omit"}}}
	if res := Apply(dir, r); len(res.Changed) != 1 || len(res.Errors) != 0 {
		t.Fatalf("%+v", res)
	}
	data, _ := os.ReadFile(file)
	for _, want := range []string{`resourcePacks:["vanilla","file/Мій.zip","file/Збірка"]`, `incompatibleResourcePacks:["file/Збірка"]`, "lang:uk_ua"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("немає %s:\n%s", want, data)
		}
	}
	if res := Apply(dir, r); len(res.Changed) != 0 {
		t.Errorf("повторне застосування щось змінило: %+v", res)
	}
}
