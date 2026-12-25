package main

import (
	"path/filepath"
	"testing"
)

func TestParseLaunchLink(t *testing.T) {
	l, err := parseLaunchLink("shaurma://launch/my-pack?world=%D0%9C%D1%96%D0%B9+%D1%81%D0%B2%D1%96%D1%82")
	if err != nil || l.PackID != "my-pack" || l.World != "Мій світ" {
		t.Fatalf("%+v %v", l, err)
	}
	if l, err = parseLaunchLink("SHAURMA://launch/p/?server=play.example.net:25565"); err != nil || l.PackID != "p" || l.Server != "play.example.net:25565" {
		t.Fatalf("%+v %v", l, err)
	}
	for _, bad := range []string{
		"shaurma://friend/x", "shaurma://launch/", "shaurma://launch/..%2Fx", "shaurma://launch/a%20--server",
		"shaurma://launch/p?world=..", "shaurma://launch/p?world=a%2Fb", "shaurma://launch/p?world=a&server=b",
		"shaurma://launch/p?server=-x", "shaurma://launch/p?server=a%20--demo", "shaurma://launch/--x",
	} {
		if l, err := parseLaunchLink(bad); err == nil {
			t.Errorf("%s прийнято: %+v", bad, l)
		}
	}
}

func TestShortcutKeyRoundTrip(t *testing.T) {
	for _, w := range []string{"", "New World (2)", "Світ 100% \"" + "x"} {
		p, got := splitShortcutKey(shortcutKey("pack", w))
		want := w
		if !validWorldName(w) {
			want = ""
		}
		if p != "pack" || got != want {
			t.Errorf("%q → %q %q", w, p, got)
		}
	}
	pid, opts, ok := parseShortcutLaunchArgs("--launch pack --world " + encodeWorldArg("Мій світ"))
	if !ok || pid != "pack" || opts.World != "Мій світ" {
		t.Fatalf("%s %+v", pid, opts)
	}
}

func TestSupportsWorldJoin(t *testing.T) {
	for v, want := range map[string]bool{"1.19.4": false, "1.20": true, "1.21.4": true, "26.1": true, "24w14a": true, "1.7.10": false} {
		if supportsWorldJoin(v) != want {
			t.Errorf("%s", v)
		}
	}
}

// Світи часто мають однакові назви: ярлик одного не повинен затерти чужий файл, а свій переписує на місці.
func TestFreeShortcutPath(t *testing.T) {
	a := newCloudTestApp(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "Новий світ"+shortcutFileExt)
	key := shortcutKey("x", "W")
	if got := a.freeShortcutPath(shortcutRegistry{}, key, path); got != path {
		t.Fatal(got)
	}
	put(t, path, "чужий")
	second := filepath.Join(dir, "Новий світ (2)"+shortcutFileExt)
	if got := a.freeShortcutPath(shortcutRegistry{}, key, path); got != second {
		t.Fatal(got)
	}
	reg := shortcutRegistry{key: encodeShortcutEntry(shortcutEntry{Path: path})}
	if got := a.freeShortcutPath(reg, key, path); got != path {
		t.Fatal(got)
	}
}

func TestCountContent(t *testing.T) {
	a := newWorldTestApp(t)
	for _, f := range []string{"a.jar", "b.JAR.disabled", "readme.txt", ".index"} {
		put(t, filepath.Join(a.instanceModsDir("x"), f), "x")
	}
	put(t, filepath.Join(a.instanceContentDir("x", "resourcepacks"), "p.zip"), "x")
	if n, m, z := a.CountContent("x", "mods"), a.CountContent("x", "resourcepacks"), a.CountContent("x", "../.."); n != 2 || m != 1 || z != 0 {
		t.Fatal(n, m, z)
	}
}
