package servers

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func newTestRouting(t *testing.T) (*API, *Server) {
	t.Helper()
	api, proxy, survival := newTestNetworkEnv(t)
	lobby := &Server{ID: "back2", Name: "Lobby", Dir: filepath.Join(filepath.Dir(survival.Dir), "lobby"), Core: CorePaper, MCVersion: "1.21.1", Port: 25567}
	if err := api.store.Save(lobby); err != nil {
		t.Fatal(err)
	}
	if err := api.NetworkSave(proxy.ID, []NetworkMemberView{
		{ServerID: "back1", InNetwork: true, Order: 1, Alias: "survival", InTry: true},
		{ServerID: "back2", InNetwork: true, Order: 2, Alias: "lobby", InTry: true},
	}); err != nil {
		t.Fatal(err)
	}
	return api, proxy
}

func readConfig(t *testing.T, proxy *Server) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(proxy.Dir, "velocity.toml"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// Порядок входу не залежить від порядку запуску, домен веде на кілька серверів.
func TestRoutingIsSeparateFromStartOrder(t *testing.T) {
	api, proxy := newTestRouting(t)
	if err := api.NetworkSaveRouting(proxy.ID, NetworkRouting{
		Try:   []string{"lobby", "survival"},
		Hosts: []NetworkHost{{Host: "Survival.Example.com.", Servers: []string{"survival", "lobby"}}},
	}); err != nil {
		t.Fatal(err)
	}
	cfg := readConfig(t, proxy)
	for _, want := range []string{`try = ["lobby", "survival"]`, `{"survival.example.com" = ["survival", "lobby"]}`} {
		if !strings.Contains(cfg, want) {
			t.Errorf("velocity.toml без %s:\n%s", want, cfg)
		}
	}
	net, _ := LoadNetwork(proxy.Dir)
	if got := net.Members()[0].Alias; got != "survival" {
		t.Errorf("порядок запуску змінився: перший %q", got)
	}
}

func TestRoutingFollowsRenameAndRemoval(t *testing.T) {
	api, proxy := newTestRouting(t)
	if err := api.NetworkSaveRouting(proxy.ID, NetworkRouting{
		Try: []string{"lobby", "survival"},
		Hosts: []NetworkHost{
			{Host: "a.example.com", Servers: []string{"survival", "lobby"}},
			{Host: "b.example.com", Servers: []string{"survival"}},
		},
	}); err != nil {
		t.Fatal(err)
	}
	edit := func(fn func(*NetworkMemberView)) {
		view, err := api.NetworkGetView(proxy.ID)
		if err != nil {
			t.Fatal(err)
		}
		for i := range view.Members {
			fn(&view.Members[i])
		}
		if err := api.NetworkSave(proxy.ID, view.Members); err != nil {
			t.Fatal(err)
		}
	}
	edit(func(m *NetworkMemberView) {
		if m.Alias == "lobby" {
			m.Alias = "hub"
		}
	})
	net, _ := LoadNetwork(proxy.Dir)
	if !reflect.DeepEqual(net.Try(), []string{"hub", "survival"}) || !reflect.DeepEqual(net.Hosts[0].Servers, []string{"survival", "hub"}) {
		t.Errorf("перейменування не дійшло до маршрутів: try=%v hosts=%v", net.Try(), net.Hosts)
	}
	edit(func(m *NetworkMemberView) {
		if m.Alias == "survival" {
			m.InNetwork = false
		}
	})
	net, _ = LoadNetwork(proxy.Dir)
	if want := []NetworkHost{{Host: "a.example.com", Servers: []string{"hub"}}}; !reflect.DeepEqual(net.Hosts, want) {
		t.Errorf("домени після вилучення: %v, очікували %v", net.Hosts, want)
	}
}

func TestRoutingRejectsBadInput(t *testing.T) {
	api, proxy := newTestRouting(t)
	for name, r := range map[string]NetworkRouting{
		"адреса сайту":     {Hosts: []NetworkHost{{Host: "https://a.example.com", Servers: []string{"lobby"}}}},
		"порт":             {Hosts: []NetworkHost{{Host: "a.example.com:25565", Servers: []string{"lobby"}}}},
		"без серверів":     {Hosts: []NetworkHost{{Host: "a.example.com"}}},
		"невідомий сервер": {Try: []string{"nope"}},
		"дубль":            {Hosts: []NetworkHost{{Host: "a.b", Servers: []string{"lobby"}}, {Host: "A.b", Servers: []string{"survival"}}}},
	} {
		if err := api.NetworkSaveRouting(proxy.ID, r); err == nil {
			t.Errorf("%s: очікували помилку", name)
		}
	}
	if got, err := normalizeHost("гра.укр"); err != nil || !strings.HasPrefix(got, "xn--") {
		t.Errorf("кириличний домен: %q, %v", got, err)
	}
}

// Мережа формату 2: домен і ключі, змінені руками у velocity.toml, не губляться.
func TestLoadNetworkMigratesV2(t *testing.T) {
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, ".shaurma"), 0755)
	old := `{"id":"p","version":2,"servers":[{"serverId":"p","isProxy":true},{"serverId":"a","order":1,"alias":"lobby","inTry":true,"forcedHost":"l.example.com"}],"proxy":{"motd":"hi","queryPort":25577}}`
	_ = os.WriteFile(filepath.Join(dir, ".shaurma", "network.json"), []byte(old), 0644)
	_ = os.WriteFile(filepath.Join(dir, "velocity.toml"), []byte("[advanced]\nannounce-proxy-commands = false\n"), 0644)
	net, err := LoadNetwork(dir)
	if err != nil {
		t.Fatal(err)
	}
	if net.HostOf("lobby") != "l.example.com" {
		t.Errorf("домен загублено: %+v", net.Hosts)
	}
	p := net.Proxy
	if p.Motd != "hi" || p.AnnounceProxyCommands || !p.BungeePluginChannel || p.CommandRateLimit != 50 || p.DecompressedBytesPerSecond != 5242880 {
		t.Errorf("налаштування після міграції: %+v", p)
	}
}

// Усе, що лаунчер пише у velocity.toml, він читає назад без змін.
func TestProxySettingsRoundTrip(t *testing.T) {
	p := DefaultProxySettings()
	p.Motd = "<red>Перший</red>\n<#00ff00>другий"
	p.SamplePlayersInPing, p.LogPlayerAddresses, p.AcceptsTransfers, p.ShowPingRequests = true, false, true, true
	p.CommandRateLimit, p.KickAfterRateLimitedCommands, p.PacketsPerSecond, p.QueryMap = 100, 40, 500, "Мережа"
	hosts := []NetworkHost{{Host: "a.example.com", Servers: []string{"x", "y"}}, {Host: "b.example.com", Servers: []string{"y"}}}
	cfg := ApplyVelocityConfig("", 25565, p, []VelocityBackend{{"x", "127.0.0.1:1"}, {"y", "127.0.0.1:2"}}, []string{"y", "x"}, hosts)
	d := parseTOMLDoc(cfg)
	if got := readProxySettings(d); got != p {
		t.Errorf("налаштування змінились:\n%+v\n%+v", got, p)
	}
	if got := readForcedHosts(d); !reflect.DeepEqual(got, hosts) {
		t.Errorf("домени змінились: %v", got)
	}
	if again := ApplyVelocityConfig(cfg, 25565, p, []VelocityBackend{{"x", "127.0.0.1:1"}, {"y", "127.0.0.1:2"}}, []string{"y", "x"}, hosts); again != cfg {
		t.Errorf("повторний запис змінює файл:\n%s\n---\n%s", cfg, again)
	}
}

func TestNetworkClone(t *testing.T) {
	api, proxy := newTestRouting(t)
	src, _ := api.store.Get("back2")
	for rel, body := range map[string]string{
		"world/level.dat": "L", "world/session.lock": "S", "world/uid.dat": "U", "logs/latest.log": "x",
		"plugins/a.jar": "J", ".shaurma/server_runtime.json": "{}",
	} {
		f := filepath.Join(src.Dir, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(f), 0755)
		if err := os.WriteFile(f, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	view, err := api.NetworkClone(proxy.ID, "back2", "Lobby 2")
	if err != nil {
		t.Fatal(err)
	}
	for rel, want := range map[string]bool{
		"world/level.dat": true, "plugins/a.jar": true, "world/session.lock": false, "world/uid.dat": false,
		"logs/latest.log": false, ".shaurma/server_runtime.json": false,
	} {
		if got := fileExists(filepath.Join(view.Dir, filepath.FromSlash(rel))); got != want {
			t.Errorf("%s: є=%v, очікували %v", rel, got, want)
		}
	}
	net, _ := LoadNetwork(proxy.Dir)
	m, ok := net.Member(view.ID)
	if !ok || m.Alias != "lobby-2" || !m.InTry || view.Port == src.Port {
		t.Errorf("копія в мережі: %+v, порт %d", m, view.Port)
	}
	if props := parsePropertiesFile(filepath.Join(view.Dir, "server.properties")); props["server-port"] == "25567" || props["server-port"] == "" {
		t.Errorf("порт копії: %q", props["server-port"])
	}
	if src.Name != "Lobby" || src.ID != "back2" {
		t.Errorf("оригінал змінено: %+v", src)
	}
}

func TestTellrawIsASCII(t *testing.T) {
	if got := tellrawAll(`Рестарт "5" 😀`); got != `tellraw @a {"text":"\u0420\u0435\u0441\u0442\u0430\u0440\u0442 \"5\" \ud83d\ude00"}` {
		t.Errorf("tellraw: %s", got)
	}
}

func TestLiveOpsNeedRunningServers(t *testing.T) {
	api, proxy := newTestRouting(t)
	if err := api.NetworkSend(proxy.ID, "Steve", "lobby"); err == nil {
		t.Error("переведення без запущеного проксі має дати помилку")
	}
	if _, err := api.NetworkMessage(proxy.ID, "hi"); err == nil {
		t.Error("повідомлення без запущених серверів має дати помилку")
	}
	if err := api.NetworkRestart(proxy.ID, ""); err == nil {
		t.Error("перезапуск без запущених серверів має дати помилку")
	}
}

// Velocity сама переписує опис із двох рядків у потрійні лапки — після цього конфіг має лишатися цілим.
func TestMultilineMotdSurvives(t *testing.T) {
	want := "<red>e2e</red>\n<green>\"два\" \\ x"
	for name, motd := range map[string]string{
		"багаторядковий": "\"\"\"\n<red>e2e</red>\n<green>\"два\" \\\\ x\"\"\"",
		"без відступу":   "\"\"\"<red>e2e</red>\n<green>\\\"два\\\" \\\\ x\"\"\"",
		"буквальний":     "'''\n<red>e2e</red>\n<green>\"два\" \\ x'''",
	} {
		src := "motd = " + motd + "\nshow-max-players = 7\n[servers]\n\ttry = []\n"
		p := readProxySettings(parseTOMLDoc(src))
		if p.Motd != want || p.ShowMaxPlayers != 7 {
			t.Errorf("%s: motd %q, місць %d", name, p.Motd, p.ShowMaxPlayers)
		}
		cfg := ApplyVelocityConfig(src, 25565, p, nil, nil, nil)
		if strings.Contains(cfg, `"""`) || strings.Count(cfg, "<green>") != 1 {
			t.Errorf("%s: залишки старого опису:\n%s", name, cfg)
		}
	}
}

// Velocity 4 тримає ping-passthrough секцією: ключ поруч із нею робить файл недійсним.
func TestPingPassthroughVelocity4(t *testing.T) {
	section := "[ping-passthrough]\n\tversion = false\n\tplayers = %P\n\tdescription = false\n\tfavicon = false\n\tmodinfo = false\n"
	broken := "config-version = \"2.9\"\nping-passthrough = \"disabled\"\n" + strings.Replace(section, "%P", "false", 1)
	p := DefaultProxySettings()
	p.PingPassthrough = "description"
	cfg := ApplyVelocityConfig(broken, 25565, p, nil, nil, nil)
	if strings.Contains(cfg, "ping-passthrough =") || !strings.Contains(cfg, `config-version = "2.9"`) {
		t.Errorf("файл лишився зламаним:\n%s", cfg)
	}
	if got := readProxySettings(parseTOMLDoc(cfg)).PingPassthrough; got != "description" {
		t.Errorf("режим %q", got)
	}
	custom := "config-version = \"2.9\"\n" + strings.Replace(section, "%P", "true", 1)
	p = readProxySettings(parseTOMLDoc(custom))
	if p.PingPassthrough != "custom" {
		t.Errorf("власне поєднання прочитано як %q", p.PingPassthrough)
	}
	if cfg := ApplyVelocityConfig(custom, 25565, p, nil, nil, nil); !strings.Contains(cfg, "players = true") {
		t.Errorf("власне поєднання загублено:\n%s", cfg)
	}
}
