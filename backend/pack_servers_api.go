package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/builds"
	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/minecraft"
	"shaurma-launcher-backend/internal/model"
	"shaurma-launcher-backend/internal/p2p"
	"sort"
	"strings"
	"sync"
	"time"
)

// ListInstanceWorlds повертає назви тек одиночних світів (saves/<world>) для збірки.
func (a *App) ListInstanceWorlds(packID string) []string {
	if packID == "" {
		return []string{}
	}
	savesDir := filepath.Join(a.gameDir(packID), "saves")
	entries, err := os.ReadDir(savesDir)
	if err != nil {
		return []string{}
	}
	out := []string{}
	for _, e := range entries {
		if e.IsDir() {
			out = append(out, e.Name())
		}
	}
	return out
}

// serversDatPath — шлях до servers.dat конкретної збірки.
func (a *App) serversDatPath(packID string) string {
	return filepath.Join(a.gameDir(packID), "servers.dat")
}

// ensureOfficialServer додає офіційний сервер збірки Шаурма.
func (a *App) ensureOfficialServer(packID, serverName, serverIP string, syncAlways bool) {
	serverIP = strings.TrimSpace(serverIP)
	if serverIP == "" {
		return
	}
	path := a.serversDatPath(packID)
	if !syncAlways {
		if _, err := minecraft.EnsureOfficialServer(path, serverName, serverIP); err != nil {
			log.Printf("servers.dat: додавання офіційного сервера %s у збірку %s: %v", serverIP, packID, err)
		}
		return
	}

	icfg := a.cfg.GetInstanceConfig(packID)
	changed, oldIP, err := minecraft.SyncOfficialServer(path, serverName, serverIP, icfg.OfficialServerIP)
	if err != nil {
		log.Printf("servers.dat: оновлення офіційного сервера %s у збірці %s: %v", serverIP, packID, err)
		return
	}
	if changed {
		log.Printf("servers.dat: офіційний сервер збірки %s → %s (було %q)", packID, serverIP, oldIP)
		if oldIP != "" && !strings.EqualFold(strings.TrimSpace(oldIP), serverIP) {
			a.emit("server:ip-updated", map[string]string{
				"packId":   packID,
				"packName": serverName,
				"oldIp":    oldIP,
				"newIp":    serverIP,
			})
		}
	}
	if icfg.OfficialServerIP != serverIP {
		for i, ip := range icfg.PinnedServerIPs {
			if oldIP != "" && ip == oldIP {
				icfg.PinnedServerIPs[i] = serverIP
			}
		}
		icfg.OfficialServerIP = serverIP
		_ = a.cfg.SaveInstanceConfig(icfg)
	}
}

// ListPackServers читає servers.dat збірки і повертає список у форматі фронтенду.
func (a *App) ListPackServers(packID string) []model.InstanceServer {
	if packID == "" {
		return nil
	}
	entries, err := minecraft.ReadServersDat(a.serversDatPath(packID))
	if err != nil {
		return []model.InstanceServer{}
	}
	icfg := a.cfg.GetInstanceConfig(packID)
	pinned := make(map[string]bool, len(icfg.PinnedServerIPs))
	for _, ip := range icfg.PinnedServerIPs {
		pinned[ip] = true
	}
	temp := make(map[string]bool, len(icfg.TempServerIPs))
	for _, ip := range icfg.TempServerIPs {
		temp[ip] = true
	}
	out := make([]model.InstanceServer, 0, len(entries))
	for _, e := range entries {
		if !e.Visible() {
			continue
		}
		icon := ""
		if e.Icon != "" {
			icon = "data:image/png;base64," + e.Icon
		}
		out = append(out, model.InstanceServer{
			ID: "srv-" + e.IP, Name: e.Name, Address: e.IP, Icon: icon,
			Pinned: pinned[e.IP], Temp: temp[e.IP],
		})
	}
	return out
}

// AddTempPackServer додає сервер у список збірки ЯК тимчасовий.
func (a *App) AddTempPackServer(packID, name, address string) error {
	address = strings.TrimSpace(address)
	if address == "" {
		return fmt.Errorf("порожня адреса сервера")
	}
	if err := a.AddPackServer(packID, name, address); err != nil {
		return err
	}
	a.setTempPackServer(packID, address, true)
	return nil
}

// setTempPackServer додає/прибирає адресу у списку тимчасових серверів збірки (ідемпотентно).
func (a *App) setTempPackServer(packID, address string, add bool) {
	if packID == "" || address == "" {
		return
	}
	icfg := a.cfg.GetInstanceConfig(packID)
	out := make([]string, 0, len(icfg.TempServerIPs)+1)
	already := false
	for _, ip := range icfg.TempServerIPs {
		if ip == address {
			already = true
			if !add {
				continue
			}
		}
		out = append(out, ip)
	}
	if add && !already {
		out = append(out, address)
	}
	if !add && !already {
		return
	}
	icfg.TempServerIPs = out
	_ = a.cfg.SaveInstanceConfig(icfg)
}

// TempPackServerAddresses — усі тимчасові адреси цієї збірки.
func (a *App) TempPackServerAddresses(packID string) []string {
	if packID == "" {
		return nil
	}
	icfg := a.cfg.GetInstanceConfig(packID)
	out := make([]string, 0, len(icfg.TempServerIPs))
	out = append(out, icfg.TempServerIPs...)
	return out
}

// ListPinnedServers збирає всі закріплені сервери по всіх збірках.
func (a *App) ListPinnedServers() []model.PinnedServerView {
	packMeta := make(map[string]builds.Build, 16)
	for _, v := range a.GetBuilds() {
		packMeta[v.Build.ID] = v.Build
	}

	allCfgs := a.cfg.AllInstanceConfigs()
	packIDs := make([]string, 0, len(allCfgs))
	for packID := range allCfgs {
		packIDs = append(packIDs, packID)
	}
	sort.Strings(packIDs)

	out := []model.PinnedServerView{}
	for _, packID := range packIDs {
		icfg := allCfgs[packID]
		if len(icfg.PinnedServerIPs) == 0 {
			continue
		}
		entries, err := minecraft.ReadServersDat(a.serversDatPath(packID))
		if err != nil {
			continue
		}
		byIP := make(map[string]minecraft.ServerEntry, len(entries))
		for _, e := range entries {
			if e.Visible() {
				byIP[e.IP] = e
			}
		}
		meta, ok := packMeta[packID]
		for _, ip := range icfg.PinnedServerIPs {
			e, found := byIP[ip]
			if !found {
				continue
			}
			icon := ""
			if e.Icon != "" {
				icon = "data:image/png;base64," + e.Icon
			}
			item := model.PinnedServerView{
				PackID:    packID,
				Address:   e.IP,
				Name:      e.Name,
				Icon:      icon,
				PackKind:  "custom",
				PackColor: meta.Color,
			}
			if ok {
				item.PackName = meta.Name
				item.PackColor = meta.Color
				item.PackIconURL = meta.IconURL
				item.PackIcon = meta.Icon
				if meta.Kind == builds.KindShaurma {
					item.PackKind = "shaurma"
				}
			} else {
				item.PackName = packID
			}
			out = append(out, item)
		}
	}

	if order := a.cfg.GetSettings().PinnedServerOrder; len(order) > 0 {
		keyOf := func(v model.PinnedServerView) string { return v.PackID + "|" + v.Address }
		byKey := make(map[string]model.PinnedServerView, len(out))
		used := make(map[string]bool, len(out))
		sorted := make([]model.PinnedServerView, 0, len(out))
		for _, v := range out {
			byKey[keyOf(v)] = v
		}
		for _, key := range order {
			if v, ok := byKey[key]; ok && !used[key] {
				sorted = append(sorted, v)
				used[key] = true
			}
		}
		for _, v := range out {
			if !used[keyOf(v)] {
				sorted = append(sorted, v)
			}
		}
		out = sorted
	}
	return out
}

// SavePinnedServerOrder зберігає порядок закріплених серверів у секції «Закріплені сервери».
func (a *App) SavePinnedServerOrder(keys []string) error {
	s := a.cfg.GetSettings()
	s.PinnedServerOrder = keys
	return a.cfg.UpdateSettings(s)
}

// AddPackServer додає новий сервер у кінець servers.dat збірки.
func (a *App) AddPackServer(packID, name, address string) error {
	address = strings.TrimSpace(address)
	if address == "" {
		return fmt.Errorf("порожня адреса сервера")
	}
	path := a.serversDatPath(packID)
	entries, _ := minecraft.ReadServersDat(path)

	for i, e := range entries {
		if e.IP == address {
			entries[i].Name = firstNonEmpty(name, e.Name, address)
			entries[i].Unhide()
			return a.saveServersDat(path, entries)
		}
	}
	entries = append(entries, minecraft.ServerEntry{
		Name: firstNonEmpty(name, address), IP: address,
	})
	return a.saveServersDat(path, entries)
}

// UpdatePackServer редагує назву/адресу наявного сервера (за поточною адресою — унікальний ключ у servers.dat).
func (a *App) UpdatePackServer(packID, oldAddress, newName, newAddress string) error {
	newAddress = strings.TrimSpace(newAddress)
	if newAddress == "" {
		return fmt.Errorf("порожня адреса сервера")
	}
	path := a.serversDatPath(packID)
	entries, err := minecraft.ReadServersDat(path)
	if err != nil {
		return fmt.Errorf("сервер не знайдено: %w", err)
	}
	found := false
	for i, e := range entries {
		if e.IP == oldAddress && e.Visible() {
			entries[i].Name = newName
			entries[i].IP = newAddress
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("сервер з адресою %q не знайдено", oldAddress)
	}
	if oldAddress != newAddress {
		icfg := a.cfg.GetInstanceConfig(packID)
		for i, ip := range icfg.PinnedServerIPs {
			if ip == oldAddress {
				icfg.PinnedServerIPs[i] = newAddress
				_ = a.cfg.SaveInstanceConfig(icfg)
				break
			}
		}
	}
	return a.saveServersDat(path, entries)
}

// RemovePackServer видаляє сервер зі servers.dat за адресою і прибирає закріплення для неї, якщо було.
func (a *App) RemovePackServer(packID, address string) error {
	path := a.serversDatPath(packID)
	entries, err := minecraft.ReadServersDat(path)
	if err != nil {
		return fmt.Errorf("servers.dat не знайдено: %w", err)
	}
	out := entries[:0:0]
	for _, e := range entries {
		if e.IP != address {
			out = append(out, e)
		}
	}
	if err := a.saveServersDat(path, out); err != nil {
		return err
	}
	icfg := a.cfg.GetInstanceConfig(packID)
	newPinned := icfg.PinnedServerIPs[:0:0]
	for _, ip := range icfg.PinnedServerIPs {
		if ip != address {
			newPinned = append(newPinned, ip)
		}
	}
	icfg.PinnedServerIPs = newPinned
	return a.cfg.SaveInstanceConfig(icfg)
}

// ReorderPackServers перезаписує servers.dat у порядку переданого списку адрес.
func (a *App) ReorderPackServers(packID string, addresses []string) error {
	path := a.serversDatPath(packID)
	entries, err := minecraft.ReadServersDat(path)
	if err != nil {
		return fmt.Errorf("servers.dat не знайдено: %w", err)
	}
	byIP := make(map[string]minecraft.ServerEntry, len(entries))
	for _, e := range entries {
		byIP[e.IP] = e
	}
	used := make(map[string]bool, len(addresses))
	out := make([]minecraft.ServerEntry, 0, len(entries))
	for _, addr := range addresses {
		if e, ok := byIP[addr]; ok && !used[addr] {
			out = append(out, e)
			used[addr] = true
		}
	}
	for _, e := range entries {
		if !used[e.IP] {
			out = append(out, e)
		}
	}
	return a.saveServersDat(path, out)
}

// TogglePinPackServer перемикає закріплення сервера.
func (a *App) TogglePinPackServer(packID, address string) error {
	icfg := a.cfg.GetInstanceConfig(packID)
	pinned := false
	newList := make([]string, 0, len(icfg.PinnedServerIPs)+1)
	for _, ip := range icfg.PinnedServerIPs {
		if ip == address {
			pinned = true
			continue
		}
		newList = append(newList, ip)
	}
	if !pinned {
		newList = append(newList, address)
	}
	icfg.PinnedServerIPs = newList
	return a.cfg.SaveInstanceConfig(icfg)
}

// saveServersDat — гарантує наявність теки .minecraft перед записом.
func (a *App) saveServersDat(path string, entries []minecraft.ServerEntry) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("створення теки збірки: %w", err)
	}
	return minecraft.WriteServersDat(path, entries)
}

// CopyServerToPack копіює один сервер (за адресою) з поточної збірки в іншу збірку (dstPackID).
func (a *App) CopyServerToPack(srcPackID, address, dstPackID string) error {
	entries, err := minecraft.ReadServersDat(a.serversDatPath(srcPackID))
	if err != nil {
		return fmt.Errorf("вихідна збірка: %w", err)
	}
	for _, e := range entries {
		if e.IP == address && e.Visible() {
			return a.AddPackServer(dstPackID, e.Name, e.IP)
		}
	}
	return fmt.Errorf("сервер з адресою %q не знайдено у вихідній збірці", address)
}

// ServerCopyResult — результат копіювання одного сервера в іншу збірку (батч CopyServersToPack).
type ServerCopyResult struct {
	Address string `json:"address"`
	Name    string `json:"name,omitempty"`
	Exists  bool   `json:"exists"`
	Copied  bool   `json:"copied"`
	Error   string `json:"error,omitempty"`
}

// CopyServersToPack копіює кілька серверів.
func (a *App) CopyServersToPack(srcPackID string, addresses []string, dstPackID string) []ServerCopyResult {
	results := make([]ServerCopyResult, 0, len(addresses))
	if len(addresses) == 0 {
		return results
	}

	srcPath := a.serversDatPath(srcPackID)
	srcEntries, err := minecraft.ReadServersDat(srcPath)
	if err != nil {
		for _, addr := range addresses {
			results = append(results, ServerCopyResult{Address: addr, Error: "вихідна збірка: файл серверів не знайдено"})
		}
		return results
	}
	srcByIP := make(map[string]minecraft.ServerEntry, len(srcEntries))
	for _, e := range srcEntries {
		if e.Visible() {
			srcByIP[e.IP] = e
		}
	}

	dstPath := a.serversDatPath(dstPackID)
	dstEntries, _ := minecraft.ReadServersDat(dstPath)

	changed := false
	for _, addr := range addresses {
		addr = strings.TrimSpace(addr)
		if addr == "" {
			results = append(results, ServerCopyResult{Address: addr, Error: "порожня адреса"})
			continue
		}
		src, ok := srcByIP[addr]
		if !ok {
			results = append(results, ServerCopyResult{Address: addr, Error: "сервер не знайдено у вихідній збірці"})
			continue
		}
		exists := false
		found := false
		for i := range dstEntries {
			if dstEntries[i].IP == addr {
				dstEntries[i].Name = firstNonEmpty(src.Name, dstEntries[i].Name, addr)
				dstEntries[i].Unhide()
				found = true
				exists = true
				break
			}
		}
		if !found {
			dstEntries = append(dstEntries, minecraft.ServerEntry{Name: firstNonEmpty(src.Name, addr), IP: addr})
		}
		changed = true
		results = append(results, ServerCopyResult{Address: addr, Name: src.Name, Copied: true, Exists: exists})
	}

	if changed {
		if err := a.saveServersDat(dstPath, dstEntries); err != nil {
			for i := range results {
				results[i].Copied = false
				results[i].Error = err.Error()
			}
		}
	}
	return results
}

// PingServer перевіряє доступність Minecraft-сервера (status ping).
func (a *App) PingServer(address string) minecraft.ServerPing {
	addr := strings.TrimSpace(address)
	if addr == "" {
		return minecraft.ServerPing{Online: false, Error: "порожня адреса"}
	}
	return minecraft.PingMinecraftServer(addr, 3*time.Second)
}

// PingServers пінгує кілька серверів паралельно.
func (a *App) PingServers(addresses []string) map[string]minecraft.ServerPing {
	out := make(map[string]minecraft.ServerPing, len(addresses))
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, addr := range addresses {
		addr := strings.TrimSpace(addr)
		if addr == "" {
			continue
		}
		wg.Add(1)
		go func() {
			defer crashguard.Recover("PingServers")
			defer wg.Done()
			start := time.Now()
			res := classifyServerPing(addr, minecraft.PingMinecraftServer(addr, 3*time.Second), time.Since(start))
			mu.Lock()
			out[addr] = res
			mu.Unlock()
		}()
	}
	wg.Wait()
	return out
}

// classifyServerPing додає стан і P2P-ознаку. Для P2P-адрес відповідає не хост, а гостьовий сервіс лаунчера:
// якщо хост недоступний, він шле «відмову» у вигляді звичайного статусу (0/0, червоний текст) — це не онлайн.
func classifyServerPing(addr string, res minecraft.ServerPing, took time.Duration) minecraft.ServerPing {
	res.P2P = p2p.IsPlayAddress(addr)
	if res.Online && res.Version == p2p.RejectTitle {
		key := p2p.RejectKeyFromStatus(res.Motd)
		if key == "" {
			key = "hostNoResponse"
		}
		res.Online = false
		res.State = key
		res.Error = strings.TrimSpace(strings.TrimPrefix(stripMotdCodes(res.Motd), "●"))
		res.Motd, res.Version, res.Players, res.MaxPlayers, res.Protocol = "", "", 0, 0, 0
		return res
	}
	if res.Online {
		res.State = "online"
		res.LatencyMS = int(took.Milliseconds())
	} else {
		res.State = "offline"
	}
	return res
}

// stripMotdCodes прибирає §-коди форматування.
func stripMotdCodes(s string) string {
	var b strings.Builder
	skip := false
	for _, r := range s {
		if skip {
			skip = false
			continue
		}
		if r == '§' {
			skip = true
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}
