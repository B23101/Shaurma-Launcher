package manifest

import (
	"runtime"
	"testing"
)

func comp(path, sha string, size int64) Component {
	return Component{Path: path, SHA256: sha, Size: size, URL: "/launcher/" + path}
}

func fullRemote() *Manifest {
	return &Manifest{
		Version: "2.1.0",
		Components: []Component{
			comp("backend.dll", "aaa", 100),
			comp("updater.dll", "bbb", 200),
			comp("frontend.zip", "ccc", 300),
		},
	}
}

// TestDiffOnlyChanged — версія новіша, змінився лише backend.dll: качається тільки він.
func TestDiffOnlyChanged(t *testing.T) {
	local := &Manifest{
		Version: "2.0.0",
		Components: []Component{
			comp("backend.dll", "OLD", 100),
			comp("updater.dll", "bbb", 200),
			comp("frontend.zip", "ccc", 300),
		},
	}
	got := Diff(local, fullRemote())
	if len(got) != 1 || got[0].Path != "backend.dll" {
		t.Fatalf("очікувано лише backend.dll, отримано: %+v", got)
	}
}

// TestDiffNoChanges — бамп версії без зміни вмісту: качати нічого.
func TestDiffNoChanges(t *testing.T) {
	local := &Manifest{
		Version: "2.0.9",
		Components: []Component{
			comp("backend.dll", "aaa", 100),
			comp("updater.dll", "bbb", 200),
			comp("frontend.zip", "ccc", 300),
		},
	}
	if got := Diff(local, fullRemote()); len(got) != 0 {
		t.Fatalf("без змін вмісту качка не потрібна, отримано: %+v", got)
	}
}

// TestDiffSameOrOlderVersion — версія та сама або старіша: завжди нічого.
func TestDiffSameOrOlderVersion(t *testing.T) {
	same := &Manifest{Version: "2.1.0", Components: fullRemote().Components}
	if got := Diff(same, fullRemote()); len(got) != 0 {
		t.Fatalf("та сама версія: очікувано 0, отримано %+v", got)
	}
	older := &Manifest{Version: "2.2.0", Components: fullRemote().Components}
	if got := Diff(older, fullRemote()); len(got) != 0 {
		t.Fatalf("remote старіша: очікувано 0, отримано %+v", got)
	}
}

// TestDiffNewComponentAdded — компонент з'явився в remote: качається.
func TestDiffNewComponentAdded(t *testing.T) {
	local := &Manifest{
		Version: "2.0.0",
		Components: []Component{
			comp("backend.dll", "aaa", 100),
		},
	}
	got := Diff(local, fullRemote())
	if len(got) != 2 {
		t.Fatalf("очікувано 2 нові компоненти, отримано: %+v", got)
	}
}

// TestDiffEmptyLocal — локального маніфесту немає (перший запуск): качається все.
func TestDiffEmptyLocal(t *testing.T) {
	got := Diff(&Manifest{}, fullRemote())
	if len(got) != len(fullRemote().Components) {
		t.Fatalf("перший запуск: очікувано всі %d, отримано %d", len(fullRemote().Components), len(got))
	}
}

// TestDiffSizeChanged — розмір відрізняється (sha той самий): качається.
func TestDiffSizeChanged(t *testing.T) {
	local := &Manifest{
		Version: "2.0.0",
		Components: []Component{
			comp("backend.dll", "aaa", 999),
			comp("updater.dll", "bbb", 200),
			comp("frontend.zip", "ccc", 300),
		},
	}
	got := Diff(local, fullRemote())
	if len(got) != 1 || got[0].Path != "backend.dll" {
		t.Fatalf("очікувано backend.dll (змінений розмір), отримано: %+v", got)
	}
}

// TestDiffShaCaseInsensitive — sha256 порівнюється без урахування регістру.
func TestDiffShaCaseInsensitive(t *testing.T) {
	local := &Manifest{
		Version: "2.0.0",
		Components: []Component{
			comp("backend.dll", "AAA", 100),
			comp("updater.dll", "BBB", 200),
			comp("frontend.zip", "CCC", 300),
		},
	}
	if got := Diff(local, fullRemote()); len(got) != 0 {
		t.Fatalf("sha з іншим регістром не має тригернути качку, отримано: %+v", got)
	}
}

// TestCompareVersionsFourSegments — бета-суфікс (4-й сегмент) змушує версію бути вищою за стабільну.
func TestCompareVersionsFourSegments(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"2.1.5.1", "2.1.5", 1},
		{"2.1.5", "2.1.5.1", -1},
		{"2.1.5.0", "2.1.5", 0},
		{"2.1.5", "2.1.5.0", 0},
		{"2.1.5.1", "2.1.5.0", 1},
		{"2.1.5.10", "2.1.5.9", 1},
		{"2.1.5.1", "2.1.5.1", 0},
		{"2.1.5.1", "2.2.0", -1},
		{"2.2.0", "2.1.5.99", 1},
		{"2.1.5.1-beta.2", "2.1.5", 1},
	}
	for _, c := range cases {
		if got := CompareVersions(c.a, c.b); got != c.want {
			t.Errorf("CompareVersions(%q, %q) = %d, очікувано %d", c.a, c.b, got, c.want)
		}
	}
}

func TestPlatformSegmentAndLibraryNames(t *testing.T) {
	switch runtime.GOOS {
	case "windows":
		if PlatformSegment() != "" {
			t.Errorf("PlatformSegment() на windows = %q, очікувано порожній рядок (зворотна сумісність)", PlatformSegment())
		}
		if UpdaterLibraryName() != "updater.dll" {
			t.Errorf("UpdaterLibraryName() на windows = %q, очікувано updater.dll", UpdaterLibraryName())
		}
	default:
		if PlatformSegment() != runtime.GOOS+"/" {
			t.Errorf("PlatformSegment() на %s = %q, очікувано %q", runtime.GOOS, PlatformSegment(), runtime.GOOS+"/")
		}
		if UpdaterLibraryName() != "updater.so" {
			t.Errorf("UpdaterLibraryName() на %s = %q, очікувано updater.so", runtime.GOOS, UpdaterLibraryName())
		}
	}

	want := "launcher/" + PlatformSegment() + "launcher-version.json"
	if got := ManifestURLPath("launcher-version.json"); got != want {
		t.Errorf("ManifestURLPath() = %q, очікувано %q", got, want)
	}
}

// TestIsLockedComponentMatchesUpdaterLibraryName — назва бібліотеки оновлювача впізнається на кожній ОС.
func TestIsLockedComponentMatchesUpdaterLibraryName(t *testing.T) {
	path := "some/dir/" + UpdaterLibraryName()
	if !IsLockedComponent(path) {
		t.Errorf("IsLockedComponent(%q) = false, очікувано true (файл апдейтера для поточної ОС)", path)
	}
}

func TestValidateRejectsUnsafe(t *testing.T) {
	good := Component{
		Path: "backend.dll", URL: "/launcher/backend.dll", Size: 10,
		SHA256: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
	}
	if err := (&Manifest{Components: []Component{good}}).Validate(); err != nil {
		t.Fatalf("коректний компонент відхилено: %v", err)
	}
	bad := map[string]func(c *Component){
		"..-у шляху":        func(c *Component) { c.Path = "../evil.dll" },
		"абсолютний шлях":   func(c *Component) { c.Path = "/etc/passwd" },
		"диск у шляху":      func(c *Component) { c.Path = `C:\Windows\x.dll` },
		"зворотний слеш ..": func(c *Component) { c.Path = `a\..\..\x` },
		"userinfo-url":      func(c *Component) { c.URL = "@evil.example/x" },
		"url без слеша":     func(c *Component) { c.URL = "launcher/backend.dll" },
		"protocol-relative": func(c *Component) { c.URL = "//evil.example/x" },
		"..-в url":          func(c *Component) { c.URL = "/launcher/../../x" },
		"порожній sha":      func(c *Component) { c.SHA256 = "" },
		"не hex sha":        func(c *Component) { c.SHA256 = "zz" + good.SHA256[2:] },
		"нульовий розмір":   func(c *Component) { c.Size = 0 },
		"extractTo за межі": func(c *Component) { c.Kind = "archive"; c.ExtractTo = "../up" },
	}
	for name, mut := range bad {
		c := good
		mut(&c)
		if err := (&Manifest{Components: []Component{c}}).Validate(); err == nil {
			t.Errorf("%s: небезпечний компонент не відхилено: %+v", name, c)
		}
	}
}
