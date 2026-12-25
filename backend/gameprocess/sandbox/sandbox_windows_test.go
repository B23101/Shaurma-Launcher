package sandbox

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Тестова програма запускає сама себе в пісочниці й звітує, що їй вдалося.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "sandbox-probe" {
		probe(os.Args[2:])
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func probe(a []string) {
	say := func(name string, err error) { fmt.Printf("%s=%v\n", name, err == nil) }
	pack, secret, addr := a[0], a[1], a[2]
	_, err := os.ReadFile(secret)
	say("secret", err)
	home, _ := os.UserHomeDir()
	_, err = os.ReadDir(filepath.Dir(pack))
	say("listparent", err)
	_, err = os.ReadDir(filepath.Join(os.Getenv("SYSTEMDRIVE")+`\Users`, os.Getenv("USERNAME"), "Documents"))
	say("documents", err)
	say("write", os.WriteFile(filepath.Join(pack, "saves", "x.txt"), []byte("x"), 0o644))
	_, err = os.ReadFile(filepath.Join(pack, "mods", "a.jar"))
	say("modread", err)
	say("home", os.WriteFile(filepath.Join(home, "h.txt"), []byte("x"), 0o644))
	fmt.Println("token=" + os.Getenv("SECRET_TOKEN"))
	c, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err == nil {
		c.Close()
	}
	say("loopback", err)
	c, err = net.DialTimeout("tcp", "1.1.1.1:443", 4*time.Second)
	if err == nil {
		c.Close()
	}
	say("internet", err)
	say("cursor", moveCursor())
}

// moveCursor ставить курсор туди, де він є: гра робить те саме, щоб утримувати мишу у вікні.
func moveCursor() error {
	u := windows.NewLazySystemDLL("user32.dll")
	var pos struct{ x, y int32 }
	if ok, _, err := u.NewProc("GetCursorPos").Call(uintptr(unsafe.Pointer(&pos))); ok == 0 {
		return err
	}
	if ok, _, err := u.NewProc("SetCursorPos").Call(uintptr(pos.x), uintptr(pos.y)); ok == 0 {
		return err
	}
	return nil
}

// stationAccess — права віконної станції сеансу. Вона спільна для всіх програм: зміна її прав ламає
// вікна Chromium і WebView2, зокрема сам лаунчер, тому пісочниця не має її торкатися.
func stationAccess(t *testing.T) string {
	t.Helper()
	h, _, _ := windows.NewLazySystemDLL("user32.dll").NewProc("GetProcessWindowStation").Call()
	sd, err := windows.GetSecurityInfo(windows.Handle(h), windows.SE_WINDOW_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	return sd.String()
}

func TestSandboxIsolation(t *testing.T) {
	if err := Available(); err != nil {
		t.Skip(err)
	}
	station := stationAccess(t)
	t.Cleanup(func() {
		if got := stationAccess(t); got != station {
			t.Errorf("пісочниця змінила права віконної станції:\n%s\n%s", station, got)
		}
	})
	root := t.TempDir()
	pack := filepath.Join(root, "pack")
	for _, d := range []string{"mods", "saves"} {
		if err := os.MkdirAll(filepath.Join(pack, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(pack, "mods", "a.jar"), []byte("mod"), 0o644)
	secret := filepath.Join(root, "secret.txt")
	os.WriteFile(secret, []byte("password"), 0o644)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	exe, _ := os.Executable()
	folder := ""
	if sid, err := container(); err == nil {
		folder, _ = containerFolder(sid)
	}
	t.Cleanup(func() {
		_ = Release([]string{pack, filepath.Dir(exe)})
		ReleaseParents([]string{pack, filepath.Dir(exe), filepath.Join(folder, "Home")})
	})

	run := func(network bool) map[string]string {
		logPath := filepath.Join(root, fmt.Sprintf("out-%v.txt", network))
		log, err := os.Create(logPath)
		if err != nil {
			t.Fatal(err)
		}
		p, err := Start(Spec{Exe: exe, Args: []string{"sandbox-probe", pack, secret, ln.Addr().String()}, Dir: pack,
			Env:      FilterEnv(append(os.Environ(), "SECRET_TOKEN=abc"), nil),
			ReadOnly: []string{filepath.Dir(exe)}, ReadWrite: []string{pack},
			Network: network, Log: log})
		if err != nil {
			t.Fatal(err)
		}
		st, err := p.Wait()
		log.Close()
		raw, _ := os.ReadFile(logPath)
		if err != nil || !st.Success() {
			t.Fatalf("%v %v\n%s", st, err, raw)
		}
		out := map[string]string{}
		for _, l := range strings.Split(strings.ReplaceAll(string(raw), "\r", ""), "\n") {
			if k, v, ok := strings.Cut(l, "="); ok {
				out[k] = v
			}
		}
		t.Logf("network=%v %v", network, out)
		return out
	}
	got := run(true)
	for k, want := range map[string]string{"secret": "false", "documents": "false", "write": "true", "modread": "true", "home": "true", "token": ""} {
		if got[k] != want {
			t.Errorf("%s = %q, очікував %q", k, got[k], want)
		}
	}
	// Служби лаунчера на 127.0.0.1 доступні й без інтернету, якщо гравець уже дав цей дозвіл, тому тут не перевіряються.
	if off := run(false); off["internet"] != "false" {
		t.Error("без дозволу інтернет працює")
	}
}

func TestCheckFolder(t *testing.T) {
	home, _ := os.UserHomeDir()
	ok := filepath.Join(t.TempDir(), "ok")
	os.MkdirAll(ok, 0o755)
	for _, bad := range []string{`C:\`, home, filepath.Dir(home), os.Getenv("SystemRoot"), os.Getenv("APPDATA"), "relative", filepath.Join(ok, "none")} {
		if CheckFolder(bad, nil) == nil {
			t.Errorf("%s дозволено", bad)
		}
	}
	other := `C:\Users\Public`
	if err := CheckFolder(other, nil); err != nil {
		t.Errorf("%s: %v", other, err)
	}
	if CheckFolder(other, []string{other}) == nil {
		t.Error("дані лаунчера відкрито")
	}
}
