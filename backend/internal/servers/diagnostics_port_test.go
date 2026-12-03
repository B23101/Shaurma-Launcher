package servers

import (
	"net"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Рядки netstat -ano, зняті з реального Windows.
const netstatSample = `Активні з'єднання

  Ім'я    Локальна адреса      Зовнішня адреса          Стан            PID
  TCP    0.0.0.0:25565        0.0.0.0:0                LISTENING       4711
  TCP    192.168.0.218:65017  184.35.10.149:443        ESTABLISHED     12568
  TCP    192.168.0.218:49999  140.82.1.1:443           TIME_WAIT       0
  UDP    0.0.0.0:65017        *:*                                      2222
`

func TestScanWindowsPortRows(t *testing.T) {
	lines := strings.Split(netstatSample, "\n")

	if busy, holder := scanWindowsPortRows(lines, 25565); !busy || holder != "PID 4711" {
		t.Fatalf("слухач 25565 не розпізнано: busy=%v holder=%q", busy, holder)
	}
	if busy, holder := scanWindowsPortRows(lines, 65017); !busy || !strings.Contains(holder, "12568") {
		t.Fatalf("вихідне з'єднання на 65017 не розпізнано: busy=%v holder=%q", busy, holder)
	}
	if busy, holder := scanWindowsPortRows(lines, 49999); busy {
		t.Fatalf("TIME_WAIT хибно вважається зайнятістю: %q", holder)
	}
	if busy, _ := scanWindowsPortRows(lines, 25566); busy {
		t.Fatal("вільний 25566 вважається зайнятим")
	}
}

func TestScanFreePortSkipsEphemeral(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("ефемерний діапазон обмежуємо лише на Windows")
	}
	for i := 0; i < 10; i++ {
		if p := ScanFreePort(25600+i, nil, "", nil); inEphemeralPortRange(p) {
			t.Fatalf("автопідбір віддав ефемерний порт %d — його може зайняти будь-яке вихідне з'єднання", p)
		}
	}
	if p := ScanFreePort(65017, nil, "", nil); inEphemeralPortRange(p) {
		t.Fatalf("запит ефемерного 65017 дав ефемерний %d замість порту з безпечного діапазону", p)
	}
}

func TestCreateServerAssignsDistinctPorts(t *testing.T) {
	api := NewAPI(t.TempDir(), nil, nil)
	used := map[int]bool{25565: true}
	for _, name := range []string{"First", "Second"} {
		view, err := api.CreateServer(NewServerRequest{
			Name: name, Core: CoreVanilla, MCVersion: "1.20.1", AcceptEULA: true,
			Port: 25565,
		})
		if err != nil {
			t.Fatal(err)
		}
		if view.Port <= 0 || used[view.Port] {
			t.Fatalf("invalid or already assigned port %d", view.Port)
		}
		used[view.Port] = true
		if got := parsePropertiesFile(filepath.Join(view.Dir, "server.properties"))["server-port"]; got != strconv.Itoa(view.Port) {
			t.Fatalf("server.properties port = %q, want %d", got, view.Port)
		}
	}
}

func TestCreateServerSavesInitialProperties(t *testing.T) {
	const javaMajor = 17
	previous, hadPrevious := javaPathCache.Swap(javaMajor, javaPathCacheEntry{at: time.Now()})
	t.Cleanup(func() {
		if hadPrevious {
			javaPathCache.Store(javaMajor, previous)
		} else {
			javaPathCache.Delete(javaMajor)
		}
	})
	api := NewAPI(t.TempDir(), nil, nil)
	listener, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	onlineMode, commandBlocks := false, true
	maxPlayers, motd := 42, "Shaurma test server"
	req := NewServerRequest{
		Name: "Custom settings", Core: CoreVanilla, MCVersion: "1.20.1", AcceptEULA: true,
		Port: port, RequirePort: true, JavaMajor: javaMajor, OnlineMode: &onlineMode, CommandBlocks: &commandBlocks,
		MaxPlayers: &maxPlayers, MOTD: &motd,
	}
	view, err := api.CreateServer(req)
	if err != nil {
		t.Fatal(err)
	}
	if view.Port != port {
		t.Fatalf("server port = %d, want %d", view.Port, port)
	}
	got := parsePropertiesFile(filepath.Join(view.Dir, "server.properties"))
	want := map[string]string{
		"server-port": strconv.Itoa(port), "allow-flight": "true", "online-mode": "false",
		"enable-command-block": "true", "max-players": "42", "motd": motd,
	}
	for key, value := range want {
		if got[key] != value {
			t.Errorf("%s = %q, want %q", key, got[key], value)
		}
	}
	req.Name = "Conflicting settings"
	if _, err := api.CreateServer(req); err == nil {
		t.Fatalf("explicit port %d was already reserved by another server", port)
	}
}
