//go:build integration

package servers

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Справжні Velocity і два Paper: проксі приймає весь наш velocity.toml, маршрути діють, перезапуск по черзі не кладе мережу.
func TestNetworkOpsE2E(t *testing.T) {
	javaPath, err := FindJavaPath(25)
	if err != nil {
		if javaPath, err = FindJavaPath(0); err != nil {
			t.Skipf("Java не знайдена: %v", err)
		}
	}
	dataDir := t.TempDir()
	api := NewAPI(dataDir, nil, nil)
	add := func(id, core, mc string, java, ram, port int) *Server {
		s := &Server{ID: id, Name: id, Dir: filepath.Join(dataDir, "servers", id), Core: core, MCVersion: mc, JavaMajor: java, RAMMB: ram,
			JvmArgs: "-Xmx768M", Port: port}
		_ = os.MkdirAll(s.Dir, 0755)
		_ = os.WriteFile(filepath.Join(s.Dir, "eula.txt"), []byte("eula=true\n"), 0644)
		if core != CoreVelocity {
			_ = WriteServerProperties(s.Dir, []PropUpdate{{"server-port", strconv.Itoa(port)}, {"level-type", "minecraft\\:flat"}, {"view-distance", "2"}, {"spawn-protection", "0"}})
		}
		if err := api.store.Save(s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	proxy := add("e2eproxy", CoreVelocity, "", 25, 512, 25877)
	lobby := add("lobby", CorePaper, "1.21.4", 21, 768, 25878)
	if err := api.NetworkSave(proxy.ID, []NetworkMemberView{{ServerID: lobby.ID, InNetwork: true, Order: 1, InTry: true, AutoStart: true}}); err != nil {
		t.Fatal(err)
	}
	view, _ := api.NetworkGetView(proxy.ID)
	view.Settings.Proxy.SamplePlayersInPing = true
	view.Settings.Proxy.PacketsPerSecond = 500
	view.Settings.Proxy.Motd = "<red>e2e</red>\n<green>два"
	if err := api.NetworkSaveSettings(proxy.ID, view.Settings); err != nil {
		t.Fatal(err)
	}
	defer api.NetworkStop(proxy.ID)
	t.Logf("java %s", javaPath)

	// Копію робимо з уже встановленого, але зупиненого сервера.
	if err := api.NetworkStart(proxy.ID); err != nil {
		t.Fatalf("старт: %v\n%s", err, consoleTail(api, proxy.ID, 40))
	}
	up := func(id string) bool { return api.manager.GetStatus(id).Status == "running" }
	if !waitUntil(3*time.Minute, func() bool { return up(proxy.ID) && up(lobby.ID) }) {
		t.Fatalf("не піднялись:\n%s\n---\n%s", consoleTail(api, proxy.ID, 30), consoleTail(api, lobby.ID, 30))
	}
	if err := api.manager.Stop(lobby.ID, true); err != nil {
		t.Fatal(err)
	}
	waitUntil(20*time.Second, func() bool { return !api.manager.IsRunning(lobby.ID) })
	clone, err := api.NetworkClone(proxy.ID, lobby.ID, "arena")
	if err != nil {
		t.Fatal(err)
	}
	if err := api.NetworkSaveRouting(proxy.ID, NetworkRouting{
		Try: []string{"arena", "lobby"}, Hosts: []NetworkHost{{Host: "arena.example.com", Servers: []string{"arena", "lobby"}}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := api.NetworkStart(proxy.ID); err != nil {
		t.Fatal(err)
	}
	if !waitUntil(2*time.Minute, func() bool { return up(clone.ID) && up(lobby.ID) }) {
		t.Fatalf("копія не піднялась:\n%s", consoleTail(api, clone.ID, 40))
	}
	time.Sleep(time.Second)
	if log := consoleTail(api, proxy.ID, 200); strings.Contains(log, "ERROR") || strings.Contains(log, "Exception") {
		t.Errorf("консоль проксі:\n%s", log)
	}
	data, _ := os.ReadFile(filepath.Join(proxy.Dir, "velocity.toml"))
	if got := readProxySettings(parseTOMLDoc(string(data))); got.PacketsPerSecond != 500 || !got.SamplePlayersInPing {
		t.Errorf("Velocity змінив наші ключі:\n%s", data)
	}
	if n, err := api.NetworkMessage(proxy.ID, "Перезапуск 😀"); err != nil || n != 2 {
		t.Errorf("повідомлення: %d, %v", n, err)
	}
	if n, err := api.NetworkCommand(proxy.ID, "/say hello-all"); err != nil || n != 2 {
		t.Errorf("команда: %d, %v", n, err)
	}
	if err := api.NetworkSend(proxy.ID, "Nobody", "arena"); err != nil {
		t.Error(err)
	}
	time.Sleep(2 * time.Second)
	for _, id := range []string{lobby.ID, clone.ID} {
		log := consoleTail(api, id, 60)
		if !strings.Contains(log, "hello-all") || strings.Contains(log, "Unknown or incomplete") || strings.Contains(log, "Malformed") {
			t.Errorf("%s: команди:\n%s", id, log)
		}
	}
	pid := func(id string) int { return api.manager.GetStatus(id).PID }
	before := []int{pid(lobby.ID), pid(clone.ID), pid(proxy.ID)}
	if err := api.NetworkRestart(proxy.ID, ""); err != nil {
		t.Fatalf("перезапуск: %v", err)
	}
	after := []int{pid(lobby.ID), pid(clone.ID), pid(proxy.ID)}
	if !up(lobby.ID) || !up(clone.ID) || before[0] == after[0] || before[1] == after[1] || before[2] != after[2] {
		t.Errorf("перезапуск: pid %v → %v", before, after)
	}
	issues, _ := api.NetworkDiagnose(proxy.ID)
	for _, i := range issues {
		if i.Level == "error" || i.Level == "warn" {
			t.Errorf("діагностика: %+v", i)
		}
	}
}
