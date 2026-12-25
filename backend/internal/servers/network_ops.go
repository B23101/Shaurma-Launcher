// network_ops.go — керування запущеною мережею: гравці, повідомлення, команди, перезапуск без вибивання, копії серверів.
package servers

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Скільки чекаємо, поки гравці перейдуть на інший сервер і поки сервер підніметься.
var (
	netMoveTimeout  = 15 * time.Second
	netReadyTimeout = 5 * time.Minute
)

// runningProxy — запущений проксі та його мережа.
func (a *API) runningProxy(proxyServerID string) (*Server, *Network, error) {
	proxy, err := a.proxyServer(proxyServerID)
	if err != nil {
		return nil, nil, err
	}
	if a.manager.GetStatus(proxy.ID).Status != "running" {
		return nil, nil, fmt.Errorf("проксі «%s» не запущено", proxy.Name)
	}
	net, _ := a.loadNetwork(proxy)
	return proxy, net, nil
}

// NetworkSend переводить гравця (або всіх — player "all") на сервер мережі.
func (a *API) NetworkSend(proxyServerID, player, alias string) error {
	proxy, net, err := a.runningProxy(proxyServerID)
	if err != nil {
		return err
	}
	if !reNick.MatchString(player) {
		return fmt.Errorf("некоректний нік: %q", player)
	}
	known := false
	for _, m := range net.Members() {
		if m.Alias == alias {
			known = true
			if a.manager.GetStatus(m.ServerID).Status != "running" {
				return fmt.Errorf("сервер «%s» не запущено", alias)
			}
		}
	}
	for _, ex := range net.External {
		known = known || ex.Alias == alias
	}
	if !known {
		return fmt.Errorf("у мережі немає сервера «%s»", alias)
	}
	return a.manager.SendCommand(proxy.ID, "send "+player+" "+alias)
}

// tellrawAll — команда, що показує текст усім гравцям. Лише ASCII: кодування stdin у Java залежить від системи.
func tellrawAll(text string) string {
	var sb strings.Builder
	raw, _ := json.Marshal(text)
	for _, r := range string(raw) {
		switch {
		case r < 0x80:
			sb.WriteRune(r)
		case r > 0xFFFF:
			r -= 0x10000
			fmt.Fprintf(&sb, `\u%04x\u%04x`, 0xD800+(r>>10), 0xDC00+(r&0x3FF))
		default:
			fmt.Fprintf(&sb, `\u%04x`, r)
		}
	}
	return `tellraw @a {"text":` + sb.String() + `}`
}

// NetworkMessage показує повідомлення гравцям усіх запущених серверів мережі. Повертає кількість серверів.
func (a *API) NetworkMessage(proxyServerID, text string) (int, error) {
	text = strings.TrimSpace(strings.NewReplacer("\r", "", "\n", " ").Replace(text))
	if text == "" {
		return 0, fmt.Errorf("повідомлення порожнє")
	}
	if len([]rune(text)) > 256 {
		return 0, fmt.Errorf("повідомлення: до 256 символів")
	}
	return a.sendToMembers(proxyServerID, tellrawAll(text))
}

// NetworkCommand виконує команду на всіх запущених серверах мережі. Повертає кількість серверів.
func (a *API) NetworkCommand(proxyServerID, cmd string) (int, error) {
	cmd = strings.TrimPrefix(strings.TrimSpace(cmd), "/")
	if cmd == "" || strings.ContainsAny(cmd, "\r\n") {
		return 0, fmt.Errorf("команда має бути одним рядком")
	}
	return a.sendToMembers(proxyServerID, cmd)
}

func (a *API) sendToMembers(proxyServerID, cmd string) (int, error) {
	proxy, err := a.proxyServer(proxyServerID)
	if err != nil {
		return 0, err
	}
	net, _ := a.loadNetwork(proxy)
	sent := 0
	var errs []error
	for _, m := range net.Members() {
		if a.manager.GetStatus(m.ServerID).Status != "running" {
			continue
		}
		if err := a.manager.SendCommand(m.ServerID, cmd); err != nil {
			errs = append(errs, err)
			continue
		}
		sent++
	}
	if sent == 0 && len(errs) == 0 {
		return 0, fmt.Errorf("жоден сервер мережі не запущено")
	}
	return sent, errors.Join(errs...)
}

// refugeFor — запущений сервер, де гравці перечекають перезапуск: спершу сервери входу, потім решта.
func (a *API) refugeFor(net *Network, serverID string) (NetworkServer, bool) {
	members := net.Members()
	order := map[string]int{}
	for i, alias := range net.Try() {
		order[alias] = i + 1
	}
	best, bestRank := NetworkServer{}, 0
	for i, m := range members {
		if m.ServerID == serverID || a.manager.GetStatus(m.ServerID).Status != "running" {
			continue
		}
		rank := order[m.Alias]
		if rank == 0 {
			rank = 1000 + i
		}
		if bestRank == 0 || rank < bestRank {
			best, bestRank = m, rank
		}
	}
	return best, bestRank > 0
}

// waitUntil опитує умову, поки вона не справдиться або не вийде час.
func waitUntil(timeout time.Duration, cond func() bool) bool {
	deadline := time.Now().Add(timeout)
	for !cond() {
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(250 * time.Millisecond)
	}
	return true
}

// NetworkRestart перезапускає сервери мережі по одному (serverID "" — усі запущені): гравці перечікують на іншому сервері й повертаються.
func (a *API) NetworkRestart(proxyServerID, serverID string) error {
	proxy, err := a.proxyServer(proxyServerID)
	if err != nil {
		return err
	}
	lock := netLock(proxy.ID)
	if !lock.TryLock() {
		return fmt.Errorf("мережа вже запускається або перезапускається")
	}
	defer lock.Unlock()

	net, _ := a.loadNetwork(proxy)
	done := 0
	for _, m := range net.Members() {
		if serverID != "" && m.ServerID != serverID {
			continue
		}
		srv, ok := a.store.GetNoErr(m.ServerID)
		if !ok || a.manager.GetStatus(m.ServerID).Status != "running" {
			continue
		}
		// Якщо один сервер не піднявся, решту не чіпаємо — інакше мережа ляже повністю.
		if err := a.restartMember(proxy, net, m, srv); err != nil {
			return fmt.Errorf("«%s»: %w", srv.Name, err)
		}
		done++
	}
	if done == 0 {
		return fmt.Errorf("немає запущених серверів для перезапуску")
	}
	return nil
}

func (a *API) restartMember(proxy *Server, net *Network, m NetworkServer, srv *Server) error {
	players := OnlinePlayerNames(srv.ID)
	refuge, hasRefuge := a.refugeFor(net, srv.ID)
	proxyUp := a.manager.GetStatus(proxy.ID).Status == "running"
	moved := len(players) > 0 && hasRefuge && proxyUp
	if moved {
		for _, name := range players {
			if err := a.manager.SendCommand(proxy.ID, "send "+name+" "+refuge.Alias); err != nil {
				log.Printf("[network] %s → %s: %v", name, refuge.Alias, err)
			}
		}
		waitUntil(netMoveTimeout, func() bool { return len(OnlinePlayerNames(srv.ID)) == 0 })
	}
	if err := a.manager.Stop(srv.ID, true); err != nil {
		return err
	}
	if !waitUntil(netMoveTimeout, func() bool { return !a.manager.IsRunning(srv.ID) }) {
		return fmt.Errorf("не зупинився")
	}
	if a.preStart != nil {
		a.preStart(srv.ID)
	}
	if err := a.prepareAndStart(srv); err != nil {
		return err
	}
	ready := waitUntil(netReadyTimeout, func() bool {
		st := a.manager.GetStatus(srv.ID).Status
		return st == "running" || st == "crashed" || st == "error" || st == "stopped"
	})
	if st := a.manager.GetStatus(srv.ID); !ready || st.Status != "running" {
		return fmt.Errorf("не запустився після перезапуску (%s)", st.Status)
	}
	if moved {
		waiting := OnlinePlayerNames(refuge.ServerID)
		for _, name := range players {
			if slices.Contains(waiting, name) {
				_ = a.manager.SendCommand(proxy.ID, "send "+name+" "+m.Alias)
			}
		}
	}
	return nil
}

// Що не переноситься в копію сервера: журнали, записи про запуск і ідентичність оригіналу.
var cloneSkipDirs = []string{"logs", "crash-reports", "debug", ".shaurma/backups"}
var cloneSkipFiles = []string{".shaurma/server.json", ".shaurma/server_runtime.json", ".shaurma/network.json"}

func copyServerFiles(from, to string) error {
	return filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		slash := filepath.ToSlash(rel)
		dst := filepath.Join(to, rel)
		if d.IsDir() {
			if slices.Contains(cloneSkipDirs, slash) {
				return filepath.SkipDir
			}
			return os.MkdirAll(dst, 0755)
		}
		// uid.dat — унікальний номер світу Bukkit: у двох серверів він не має збігатися.
		if !d.Type().IsRegular() || d.Name() == "session.lock" || d.Name() == "uid.dat" || slices.Contains(cloneSkipFiles, slash) {
			return nil
		}
		return copyServerFile(path, dst)
	})
}

func copyServerFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// NetworkClone створює копію сервера мережі (друге лобі, ще одна арена) на вільному порту й додає її в мережу.
func (a *API) NetworkClone(proxyServerID, serverID, name string) (ServerView, error) {
	proxy, err := a.proxyServer(proxyServerID)
	if err != nil {
		return ServerView{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" || hasControlChars(name) {
		return ServerView{}, fmt.Errorf("назва сервера обов'язкова")
	}
	net, _ := a.loadNetwork(proxy)
	src, ok := net.Member(serverID)
	if !ok {
		return ServerView{}, fmt.Errorf("сервера немає в мережі")
	}
	orig, err := a.store.Get(serverID)
	if err != nil {
		return ServerView{}, err
	}
	if a.manager.IsRunning(orig.ID) {
		return ServerView{}, fmt.Errorf("спершу зупиніть «%s»: світ працюючого сервера скопіюється пошкодженим", orig.Name)
	}

	a.createMu.Lock()
	defer a.createMu.Unlock()
	port := ScanFreePort(a.effectiveServerPort(orig)+1, a.store.LoadAll(), "", a.manager.IsRunning)
	if port == 0 {
		return ServerView{}, fmt.Errorf("не знайдено вільного порту для сервера")
	}
	dir := a.NewServerDir(name)
	fail := func(err error) (ServerView, error) {
		_ = os.RemoveAll(dir)
		return ServerView{}, fmt.Errorf("копіювання «%s»: %w", orig.Name, err)
	}
	if err := copyServerFiles(orig.Dir, dir); err != nil {
		return fail(err)
	}
	props := []PropUpdate{{Key: "server-port", Value: strconv.Itoa(port)}}
	was := parsePropertiesFile(filepath.Join(dir, "server.properties"))
	if _, ok := was["query.port"]; ok {
		props = append(props, PropUpdate{Key: "query.port", Value: strconv.Itoa(port)})
	}
	// Два сервери не можуть слухати один порт RCON.
	if was["enable-rcon"] == "true" {
		props = append(props, PropUpdate{Key: "enable-rcon", Value: "false"})
	}
	if err := WriteServerProperties(dir, props); err != nil {
		return fail(err)
	}

	srv := *orig
	srv.ID, srv.Name, srv.Dir, srv.Port, srv.CreatedAt = generateID(), name, dir, port, NowMs()
	srv.AutoStartP2P = false
	if err := a.store.Save(&srv); err != nil {
		return fail(err)
	}
	taken := map[string]bool{}
	for _, m := range net.Members() {
		taken[m.Alias] = true
	}
	for _, ex := range net.External {
		taken[ex.Alias] = true
	}
	net.Servers = append(net.Servers, NetworkServer{
		ServerID: srv.ID, Order: len(net.Members()) + 1, DelaySec: src.DelaySec,
		Alias: uniqueAlias(AliasFromName(name), taken), AutoStart: src.AutoStart, InTry: src.InTry,
	})
	if err := SaveNetwork(proxy.Dir, net); err != nil {
		return a.toView(&srv), err
	}
	return a.toView(&srv), a.applyNetwork(proxy, net)
}
