// network.go — модель мережі Velocity і генерація velocity.toml.
package servers

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// networkVersion — версія формату network.json.
const networkVersion = 3

// velocityConfigVersion — версія формату velocity.toml, який ми пишемо.
const velocityConfigVersion = "2.8"

// NetworkServer — сервер у мережі Velocity.
type NetworkServer struct {
	ServerID      string `json:"serverId"`
	Order         int    `json:"order"`
	DelaySec      int    `json:"delaySec"`
	IsProxy       bool   `json:"isProxy"`
	Alias         string `json:"alias,omitempty"`
	AutoStart     bool   `json:"autoStart"`
	StartsNetwork bool   `json:"startsNetwork"`
	InTry         bool   `json:"inTry"`
	// ForcedHost — лише у форматі до версії 3; домени живуть у Network.Hosts.
	ForcedHost string `json:"forcedHost,omitempty"`
}

// NetworkHost — домен, який веде на сервери мережі (перший доступний зі списку).
type NetworkHost struct {
	Host    string   `json:"host"`
	Servers []string `json:"servers"`
}

// ProxySettings — налаштування самого проксі (velocity.toml).
type ProxySettings struct {
	Motd                           string `json:"motd"`
	ShowMaxPlayers                 int    `json:"showMaxPlayers"`
	OnlineMode                     bool   `json:"onlineMode"`
	ForceKeyAuthentication         bool   `json:"forceKeyAuthentication"`
	PreventClientProxyConnections  bool   `json:"preventClientProxyConnections"`
	ForwardingMode                 string `json:"forwardingMode"`
	AnnounceForge                  bool   `json:"announceForge"`
	KickExistingPlayers            bool   `json:"kickExistingPlayers"`
	PingPassthrough                string `json:"pingPassthrough"`
	FailoverOnUnexpectedDisconnect bool   `json:"failoverOnUnexpectedDisconnect"`
	CompressionThreshold           int    `json:"compressionThreshold"`
	CompressionLevel               int    `json:"compressionLevel"`
	LoginRatelimit                 int    `json:"loginRatelimit"`
	ConnectionTimeout              int    `json:"connectionTimeout"`
	ReadTimeout                    int    `json:"readTimeout"`
	HAProxyProtocol                bool   `json:"haproxyProtocol"`
	TCPFastOpen                    bool   `json:"tcpFastOpen"`
	LogCommandExecutions           bool   `json:"logCommandExecutions"`
	LogPlayerConnections           bool   `json:"logPlayerConnections"`
	QueryEnabled                   bool   `json:"queryEnabled"`
	QueryPort                      int    `json:"queryPort"`
	QueryMap                       string `json:"queryMap"`
	QueryShowPlugins               bool   `json:"queryShowPlugins"`

	SamplePlayersInPing              bool `json:"samplePlayersInPing"`
	LogPlayerAddresses               bool `json:"logPlayerAddresses"`
	BungeePluginChannel              bool `json:"bungeePluginChannel"`
	ShowPingRequests                 bool `json:"showPingRequests"`
	AnnounceProxyCommands            bool `json:"announceProxyCommands"`
	AcceptsTransfers                 bool `json:"acceptsTransfers"`
	EnableReusePort                  bool `json:"enableReusePort"`
	CommandRateLimit                 int  `json:"commandRateLimit"`
	ForwardCommandsIfRateLimited     bool `json:"forwardCommandsIfRateLimited"`
	KickAfterRateLimitedCommands     int  `json:"kickAfterRateLimitedCommands"`
	TabCompleteRateLimit             int  `json:"tabCompleteRateLimit"`
	KickAfterRateLimitedTabCompletes int  `json:"kickAfterRateLimitedTabCompletes"`
	PacketLimitInterval              int  `json:"packetLimitInterval"`
	PacketsPerSecond                 int  `json:"packetsPerSecond"`
	BytesPerSecond                   int  `json:"bytesPerSecond"`
	DecompressedBytesPerSecond       int  `json:"decompressedBytesPerSecond"`
}

// DefaultProxySettings — значення за замовчуванням Velocity 3.x.
func DefaultProxySettings() ProxySettings {
	return ProxySettings{
		Motd:                           "<#09add3>A Velocity Server",
		ShowMaxPlayers:                 500,
		OnlineMode:                     true,
		ForceKeyAuthentication:         true,
		ForwardingMode:                 "modern",
		PingPassthrough:                "disabled",
		FailoverOnUnexpectedDisconnect: true,
		CompressionThreshold:           256,
		CompressionLevel:               -1,
		LoginRatelimit:                 3000,
		ConnectionTimeout:              5000,
		ReadTimeout:                    30000,
		LogPlayerConnections:           true,
		QueryPort:                      25577,
		QueryMap:                       "Velocity",

		LogPlayerAddresses:           true,
		BungeePluginChannel:          true,
		AnnounceProxyCommands:        true,
		CommandRateLimit:             50,
		ForwardCommandsIfRateLimited: true,
		TabCompleteRateLimit:         10,
		PacketLimitInterval:          7,
		PacketsPerSecond:             -1,
		BytesPerSecond:               -1,
		DecompressedBytesPerSecond:   5242880,
	}
}

// Network — проксі та його backend-сервери.
type Network struct {
	ID                   string           `json:"id"`
	Name                 string           `json:"name"`
	Servers              []NetworkServer  `json:"servers"`
	Version              int              `json:"version"`
	Proxy                ProxySettings    `json:"proxy"`
	StopMembersWithProxy bool             `json:"stopMembersWithProxy"`
	LockBackends         bool             `json:"lockBackends"`
	External             []ExternalServer `json:"external,omitempty"`
	// TryOrder — порядок входу (імена в мережі); хто саме приймає вхід, каже InTry.
	TryOrder []string      `json:"tryOrder,omitempty"`
	Hosts    []NetworkHost `json:"hosts,omitempty"`
	// IgnoredIssues — ключі попереджень діагностики, які власник мережі приховав.
	IgnoredIssues []string `json:"ignoredIssues,omitempty"`
}

// ExternalServer — запис [servers] поза лаунчером.
type ExternalServer struct {
	Alias      string `json:"alias"`
	Address    string `json:"address"`
	InTry      bool   `json:"inTry"`
	ForcedHost string `json:"forcedHost,omitempty"`
}

// NewNetwork — порожня мережа проксі з налаштуваннями за замовчуванням.
func NewNetwork(proxy *Server) *Network {
	return &Network{
		ID: proxy.ID, Name: proxy.Name, Version: networkVersion,
		Servers:              []NetworkServer{{ServerID: proxy.ID, IsProxy: true}},
		Proxy:                DefaultProxySettings(),
		StopMembersWithProxy: true,
		LockBackends:         true,
	}
}

// Members — backend-сервери мережі в порядку Order.
func (n *Network) Members() []NetworkServer {
	out := make([]NetworkServer, 0, len(n.Servers))
	for _, s := range n.Servers {
		if !s.IsProxy {
			out = append(out, s)
		}
	}
	sortByOrder(out)
	return out
}

// Member повертає запис backend-а мережі.
func (n *Network) Member(serverID string) (NetworkServer, bool) {
	for _, s := range n.Servers {
		if !s.IsProxy && s.ServerID == serverID {
			return s, true
		}
	}
	return NetworkServer{}, false
}

// Try — сервери входу в порядку, у якому проксі їх пробує.
func (n *Network) Try() []string {
	var open []string
	for _, m := range n.Members() {
		if m.InTry {
			open = append(open, m.Alias)
		}
	}
	for _, ex := range n.External {
		if ex.InTry {
			open = append(open, ex.Alias)
		}
	}
	out := make([]string, 0, len(open))
	for _, a := range n.TryOrder {
		if slices.Contains(open, a) && !slices.Contains(out, a) {
			out = append(out, a)
		}
	}
	for _, a := range open {
		if !slices.Contains(out, a) {
			out = append(out, a)
		}
	}
	return out
}

// HostOf — домен, що веде насамперед на цей сервер.
func (n *Network) HostOf(alias string) string {
	for _, h := range n.Hosts {
		if len(h.Servers) > 0 && h.Servers[0] == alias {
			return h.Host
		}
	}
	return ""
}

// setHostOf міняє домен, що веде насамперед на сервер ("" — прибрати).
func (n *Network) setHostOf(alias, host string) {
	old := n.HostOf(alias)
	if old == host {
		return
	}
	hosts := make([]NetworkHost, 0, len(n.Hosts)+1)
	replaced := false
	for _, h := range n.Hosts {
		if h.Host == old && old != "" {
			if host != "" {
				h.Host, replaced = host, true
				hosts = append(hosts, h)
			}
			continue
		}
		if h.Host != host {
			hosts = append(hosts, h)
		}
	}
	if host != "" && !replaced {
		hosts = append(hosts, NetworkHost{Host: host, Servers: []string{alias}})
	}
	n.Hosts = hosts
}

// renameAliases переносить порядок входу й домени на нові імена; "" — сервера в мережі більше нема.
func (n *Network) renameAliases(to map[string]string) {
	remap := func(list []string) []string {
		out := make([]string, 0, len(list))
		for _, a := range list {
			if next, ok := to[a]; ok {
				a = next
			}
			if a != "" && !slices.Contains(out, a) {
				out = append(out, a)
			}
		}
		return out
	}
	n.TryOrder = remap(n.TryOrder)
	hosts := make([]NetworkHost, 0, len(n.Hosts))
	for _, h := range n.Hosts {
		if h.Servers = remap(h.Servers); len(h.Servers) > 0 {
			hosts = append(hosts, h)
		}
	}
	n.Hosts = hosts
}

// SaveNetwork зберігає конфіг мережі у теці проксі.
func SaveNetwork(dir string, net *Network) error {
	net.Version = networkVersion
	return saveJSON(filepath.Join(dir, ".shaurma", "network.json"), net)
}

// LoadNetwork завантажує конфіг мережі.
func LoadNetwork(dir string) (*Network, error) {
	var net Network
	if err := loadJSON(filepath.Join(dir, ".shaurma", "network.json"), &net); err != nil {
		return nil, err
	}
	if net.Version < 2 {
		for i := range net.Servers {
			net.Servers[i].AutoStart = true
			net.Servers[i].InTry = true
		}
		net.Proxy = DefaultProxySettings()
		net.StopMembersWithProxy = true
	}
	if net.Version < 3 {
		// Ключі, яких немає в наших налаштуваннях, могли бути змінені в самому velocity.toml — беремо їх звідти.
		data, _ := os.ReadFile(filepath.Join(dir, "velocity.toml"))
		d := parseTOMLDoc(string(data))
		net.Proxy = withNewProxyKeys(net.Proxy, readProxySettings(d))
		// Є і ключ, і секція — тоді діє network.json.
		if mode, ok := pingPassthroughSection(d); ok && d.keyIndex("", "ping-passthrough") < 0 {
			net.Proxy.PingPassthrough = mode
		}
		for i := range net.Servers {
			if s := &net.Servers[i]; s.ForcedHost != "" {
				if !s.IsProxy {
					net.setHostOf(s.Alias, s.ForcedHost)
				}
				s.ForcedHost = ""
			}
		}
		for i := range net.External {
			if ex := &net.External[i]; ex.ForcedHost != "" {
				net.setHostOf(ex.Alias, ex.ForcedHost)
				ex.ForcedHost = ""
			}
		}
		net.Version = networkVersion
	}
	return &net, nil
}

// withNewProxyKeys бере з file лише ключі, які з'явились у форматі 3.
func withNewProxyKeys(p, file ProxySettings) ProxySettings {
	p.QueryMap, p.QueryShowPlugins = file.QueryMap, file.QueryShowPlugins
	p.SamplePlayersInPing, p.LogPlayerAddresses = file.SamplePlayersInPing, file.LogPlayerAddresses
	p.BungeePluginChannel, p.ShowPingRequests = file.BungeePluginChannel, file.ShowPingRequests
	p.AnnounceProxyCommands, p.AcceptsTransfers = file.AnnounceProxyCommands, file.AcceptsTransfers
	p.EnableReusePort = file.EnableReusePort
	p.CommandRateLimit, p.ForwardCommandsIfRateLimited = file.CommandRateLimit, file.ForwardCommandsIfRateLimited
	p.KickAfterRateLimitedCommands = file.KickAfterRateLimitedCommands
	p.TabCompleteRateLimit, p.KickAfterRateLimitedTabCompletes = file.TabCompleteRateLimit, file.KickAfterRateLimitedTabCompletes
	p.PacketLimitInterval, p.PacketsPerSecond = file.PacketLimitInterval, file.PacketsPerSecond
	p.BytesPerSecond, p.DecompressedBytesPerSecond = file.BytesPerSecond, file.DecompressedBytesPerSecond
	return p
}

var aliasTranslit = map[rune]string{
	'а': "a", 'б': "b", 'в': "v", 'г': "h", 'ґ': "g", 'д': "d", 'е': "e", 'є': "ie", 'ж': "zh",
	'з': "z", 'и': "y", 'і': "i", 'ї': "i", 'й': "i", 'к': "k", 'л': "l", 'м': "m", 'н': "n",
	'о': "o", 'п': "p", 'р': "r", 'с': "s", 'т': "t", 'у': "u", 'ф': "f", 'х': "kh", 'ц': "ts",
	'ч': "ch", 'ш': "sh", 'щ': "shch", 'ь': "", 'ю': "iu", 'я': "ia", 'ы': "y", 'э': "e", 'ё': "e", 'ъ': "",
}

var trailingMCVersion = regexp.MustCompile(`[\s_-]+v?\d+\.\d+(\.\d+)?$`)

// AliasFromName — ім'я сервера в мережі з його назви.
func AliasFromName(name string) string {
	if short := trailingMCVersion.ReplaceAllString(strings.TrimSpace(name), ""); short != "" {
		name = short
	}
	var sb strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' {
			sb.WriteRune(r)
			dash = false
		} else if tr, ok := aliasTranslit[r]; ok {
			sb.WriteString(tr)
			dash = false
		} else if !dash && sb.Len() > 0 {
			sb.WriteByte('-')
			dash = true
		}
	}
	out := strings.Trim(sb.String(), "-")
	if len(out) > 32 {
		out = strings.Trim(out[:32], "-")
	}
	return out
}

// ValidAlias — чи ім'я придатне для мережі.
func ValidAlias(a string) bool {
	if a == "" || len(a) > 32 {
		return false
	}
	for _, r := range a {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

// uniqueAlias додає -2, -3… якщо ім'я вже зайняте.
func uniqueAlias(base string, taken map[string]bool) string {
	if base == "" {
		base = "server"
	}
	a := base
	for n := 2; taken[a]; n++ {
		a = fmt.Sprintf("%s-%d", base, n)
	}
	taken[a] = true
	return a
}

// VelocityBackend — сервер у [servers] velocity.toml.
type VelocityBackend struct {
	Alias   string
	Address string
}

func tomlString(s string) string { return strconv.Quote(s) }

// Приклади, які Velocity сам пише в новий velocity.toml, — не сервери мережі.
var velocityDefaultExamples = map[string]string{
	"lobby": "127.0.0.1:30066", "factions": "127.0.0.1:30067", "minigames": "127.0.0.1:30068",
}

// ApplyVelocityConfig переносить мережу в velocity.toml.
func ApplyVelocityConfig(existing string, port int, p ProxySettings, backends []VelocityBackend, try []string, hosts []NetworkHost) string {
	if port <= 0 {
		port = 25577
	}
	if strings.TrimSpace(existing) == "" {
		existing = "# Velocity: ключі мережі керуються з Shaurma Launcher, решту можна змінювати вручну.\n"
	}
	d := parseTOMLDoc(existing)
	q, b, n := tomlString, strconv.FormatBool, strconv.Itoa

	d.RemoveSection("player-info-forwarding")

	// 2.8 відрізняється від 2.7 лише секцією packet-limiter, яку ми пишемо самі; інакше Velocity при старті скинула б її.
	if v, ok := d.GetString("", "config-version"); !ok || v == "2.7" {
		d.Set("", "config-version", q(velocityConfigVersion))
	}
	host := "0.0.0.0"
	if cur, ok := d.GetString("", "bind"); ok {
		if i := strings.LastIndex(cur, ":"); i > 0 {
			host = cur[:i]
		}
	}
	d.Set("", "bind", q(fmt.Sprintf("%s:%d", host, port)))
	d.Set("", "motd", q(p.Motd))
	d.Set("", "show-max-players", n(p.ShowMaxPlayers))
	d.Set("", "online-mode", b(p.OnlineMode))
	d.Set("", "force-key-authentication", b(p.ForceKeyAuthentication))
	d.Set("", "prevent-client-proxy-connections", b(p.PreventClientProxyConnections))
	d.Set("", "player-info-forwarding-mode", q(p.ForwardingMode))
	d.Set("", "forwarding-secret-file", q("forwarding.secret"))
	d.Set("", "announce-forge", b(p.AnnounceForge))
	d.Set("", "kick-existing-players", b(p.KickExistingPlayers))
	setPingPassthrough(d, p.PingPassthrough)
	d.Set("", "sample-players-in-ping", b(p.SamplePlayersInPing))
	d.Set("", "enable-player-address-logging", b(p.LogPlayerAddresses))

	known := map[string]bool{}
	var body []string
	for _, be := range backends {
		known[be.Alias] = true
		body = append(body, q(be.Alias)+" = "+q(be.Address))
	}
	list := func(aliases []string) string {
		var out []string
		for _, a := range aliases {
			if known[a] {
				out = append(out, q(a))
			}
		}
		return "[" + strings.Join(out, ", ") + "]"
	}
	tryList := list(try)
	if tryList == "[]" && len(backends) > 0 {
		tryList = list([]string{backends[0].Alias})
	}
	body = append(body, "try = "+tryList)
	d.ReplaceSectionBody("servers", body)
	var forced []string
	for _, h := range hosts {
		if to := list(h.Servers); h.Host != "" && to != "[]" {
			forced = append(forced, q(h.Host)+" = "+to)
		}
	}
	d.RemoveSection("forced-hosts")
	d.Set("", "forced-hosts", "{"+strings.Join(forced, ", ")+"}")

	d.Set("advanced", "compression-threshold", n(p.CompressionThreshold))
	d.Set("advanced", "compression-level", n(p.CompressionLevel))
	d.Set("advanced", "login-ratelimit", n(p.LoginRatelimit))
	d.Set("advanced", "connection-timeout", n(p.ConnectionTimeout))
	d.Set("advanced", "read-timeout", n(p.ReadTimeout))
	d.Set("advanced", "haproxy-protocol", b(p.HAProxyProtocol))
	d.Set("advanced", "tcp-fast-open", b(p.TCPFastOpen))
	d.Set("advanced", "failover-on-unexpected-server-disconnect", b(p.FailoverOnUnexpectedDisconnect))
	d.Set("advanced", "log-command-executions", b(p.LogCommandExecutions))
	d.Set("advanced", "log-player-connections", b(p.LogPlayerConnections))
	d.Set("advanced", "bungee-plugin-message-channel", b(p.BungeePluginChannel))
	d.Set("advanced", "show-ping-requests", b(p.ShowPingRequests))
	d.Set("advanced", "announce-proxy-commands", b(p.AnnounceProxyCommands))
	d.Set("advanced", "accepts-transfers", b(p.AcceptsTransfers))
	d.Set("advanced", "enable-reuse-port", b(p.EnableReusePort))
	d.Set("advanced", "command-rate-limit", n(p.CommandRateLimit))
	d.Set("advanced", "forward-commands-if-rate-limited", b(p.ForwardCommandsIfRateLimited))
	d.Set("advanced", "kick-after-rate-limited-commands", n(p.KickAfterRateLimitedCommands))
	d.Set("advanced", "tab-complete-rate-limit", n(p.TabCompleteRateLimit))
	d.Set("advanced", "kick-after-rate-limited-tab-completes", n(p.KickAfterRateLimitedTabCompletes))
	d.Set("packet-limiter", "interval", n(p.PacketLimitInterval))
	d.Set("packet-limiter", "packets-per-second", n(p.PacketsPerSecond))
	d.Set("packet-limiter", "bytes-per-second", n(p.BytesPerSecond))
	d.Set("packet-limiter", "decompressed-bytes-per-second", n(p.DecompressedBytesPerSecond))
	d.Set("query", "enabled", b(p.QueryEnabled))
	d.Set("query", "port", n(p.QueryPort))
	d.Set("query", "map", q(p.QueryMap))
	d.Set("query", "show-plugins", b(p.QueryShowPlugins))
	return d.String()
}

// pingPassthroughKeys — секція [ping-passthrough] Velocity 4 (config-version 2.9); у Velocity 3 це один ключ-режим.
var pingPassthroughKeys = []string{"version", "players", "description", "favicon", "modinfo"}

var pingPassthroughModes = map[string][]string{
	"disabled": nil, "mods": {"modinfo"}, "description": {"description", "modinfo"}, "all": pingPassthroughKeys,
}

// pingPassthroughSection — режим із секції Velocity 4; поєднання, якого немає серед режимів, — "custom".
func pingPassthroughSection(d *tomlDoc) (string, bool) {
	if _, _, ok := d.sectionRange("ping-passthrough"); !ok {
		return "", false
	}
	var on []string
	for _, k := range pingPassthroughKeys {
		if v, _ := d.Get("ping-passthrough", k); v == "true" {
			on = append(on, k)
		}
	}
	for mode, keys := range pingPassthroughModes {
		if slices.Equal(on, keys) {
			return mode, true
		}
	}
	return "custom", true
}

func setPingPassthrough(d *tomlDoc, mode string) {
	if _, _, ok := d.sectionRange("ping-passthrough"); !ok {
		if mode == "custom" {
			mode = "disabled"
		}
		d.Set("", "ping-passthrough", tomlString(mode))
		return
	}
	// Ключ поруч із секцією робить файл недійсним.
	if i := d.keyIndex("", "ping-passthrough"); i >= 0 {
		d.lines = slices.Delete(d.lines, i, i+1)
	}
	if mode == "custom" {
		return
	}
	for _, k := range pingPassthroughKeys {
		d.Set("ping-passthrough", k, strconv.FormatBool(slices.Contains(pingPassthroughModes[mode], k)))
	}
}

func readProxySettings(d *tomlDoc) ProxySettings {
	p := DefaultProxySettings()
	str := func(sec, key string, dst *string) {
		if v, ok := d.GetString(sec, key); ok {
			*dst = v
		}
	}
	boolean := func(sec, key string, dst *bool) {
		if v, ok := d.Get(sec, key); ok {
			*dst = v == "true"
		}
	}
	num := func(sec, key string, dst *int) {
		if v, ok := d.Get(sec, key); ok {
			if i, err := strconv.Atoi(v); err == nil {
				*dst = i
			}
		}
	}
	str("", "motd", &p.Motd)
	num("", "show-max-players", &p.ShowMaxPlayers)
	boolean("", "online-mode", &p.OnlineMode)
	boolean("", "force-key-authentication", &p.ForceKeyAuthentication)
	boolean("", "prevent-client-proxy-connections", &p.PreventClientProxyConnections)
	str("", "player-info-forwarding-mode", &p.ForwardingMode)
	boolean("", "announce-forge", &p.AnnounceForge)
	boolean("", "kick-existing-players", &p.KickExistingPlayers)
	str("", "ping-passthrough", &p.PingPassthrough)
	if mode, ok := pingPassthroughSection(d); ok {
		p.PingPassthrough = mode
	}
	num("advanced", "compression-threshold", &p.CompressionThreshold)
	num("advanced", "compression-level", &p.CompressionLevel)
	num("advanced", "login-ratelimit", &p.LoginRatelimit)
	num("advanced", "connection-timeout", &p.ConnectionTimeout)
	num("advanced", "read-timeout", &p.ReadTimeout)
	boolean("advanced", "haproxy-protocol", &p.HAProxyProtocol)
	boolean("advanced", "tcp-fast-open", &p.TCPFastOpen)
	boolean("advanced", "failover-on-unexpected-server-disconnect", &p.FailoverOnUnexpectedDisconnect)
	boolean("advanced", "log-command-executions", &p.LogCommandExecutions)
	boolean("advanced", "log-player-connections", &p.LogPlayerConnections)
	boolean("query", "enabled", &p.QueryEnabled)
	num("query", "port", &p.QueryPort)
	str("query", "map", &p.QueryMap)
	boolean("query", "show-plugins", &p.QueryShowPlugins)
	boolean("", "sample-players-in-ping", &p.SamplePlayersInPing)
	boolean("", "enable-player-address-logging", &p.LogPlayerAddresses)
	boolean("advanced", "bungee-plugin-message-channel", &p.BungeePluginChannel)
	boolean("advanced", "show-ping-requests", &p.ShowPingRequests)
	boolean("advanced", "announce-proxy-commands", &p.AnnounceProxyCommands)
	boolean("advanced", "accepts-transfers", &p.AcceptsTransfers)
	boolean("advanced", "enable-reuse-port", &p.EnableReusePort)
	num("advanced", "command-rate-limit", &p.CommandRateLimit)
	boolean("advanced", "forward-commands-if-rate-limited", &p.ForwardCommandsIfRateLimited)
	num("advanced", "kick-after-rate-limited-commands", &p.KickAfterRateLimitedCommands)
	num("advanced", "tab-complete-rate-limit", &p.TabCompleteRateLimit)
	num("advanced", "kick-after-rate-limited-tab-completes", &p.KickAfterRateLimitedTabCompletes)
	num("packet-limiter", "interval", &p.PacketLimitInterval)
	num("packet-limiter", "packets-per-second", &p.PacketsPerSecond)
	num("packet-limiter", "bytes-per-second", &p.BytesPerSecond)
	num("packet-limiter", "decompressed-bytes-per-second", &p.DecompressedBytesPerSecond)
	p.ForwardingMode = strings.ToLower(p.ForwardingMode)
	p.PingPassthrough = strings.ToLower(p.PingPassthrough)
	return p
}

var forcedHostRe = regexp.MustCompile(`"([^"]+)"\s*=\s*\[([^\]]*)\]`)

// readForcedHosts — домени та їхні сервери (інлайн-таблиця або секція).
func readForcedHosts(d *tomlDoc) []NetworkHost {
	var out []NetworkHost
	src := ""
	if v, ok := d.Get("", "forced-hosts"); ok {
		src = v
	}
	if s, e, ok := d.sectionRange("forced-hosts"); ok {
		for _, l := range d.lines[s:e] {
			if !strings.HasPrefix(strings.TrimSpace(l), "#") {
				src += "\n" + l
			}
		}
	}
	for _, m := range forcedHostRe.FindAllStringSubmatch(src, -1) {
		if to := parseTOMLStringArray(m[2]); len(to) > 0 {
			out = append(out, NetworkHost{Host: strings.ToLower(m[1]), Servers: to})
		}
	}
	return out
}

// sortByOrder сортує сервери за порядком (стабільно).
func sortByOrder(servers []NetworkServer) {
	for i := 1; i < len(servers); i++ {
		for j := i; j > 0 && servers[j].Order < servers[j-1].Order; j-- {
			servers[j], servers[j-1] = servers[j-1], servers[j]
		}
	}
}

// saveJSON / loadJSON — JSON серіалізація.
func saveJSON(path string, v interface{}) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

func loadJSON(path string, v interface{}) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}
