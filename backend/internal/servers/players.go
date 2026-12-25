// players.go — хто з гравців зараз на сервері + події «приєднався/вийшов».
package servers

import (
	"regexp"
	"strings"
	"sync"
	"time"
)

// PlayerPresence — один гравець онлайн.
type PlayerPresence struct {
	Name     string `json:"name"`
	JoinedAt int64  `json:"joinedAt,omitempty"`
	Source   string `json:"source,omitempty"`
}

// PlayerEvent — подія входу/виходу (їде фронтенду в server:player).
type PlayerEvent struct {
	Name   string   `json:"name"`
	Action string   `json:"action"`
	At     int64    `json:"at"`
	Count  int      `json:"count"`
	Reason string   `json:"reason,omitempty"`
	List   []string `json:"list"`
}

const nickPat = `([A-Za-z0-9_.]{1,16})`

var (
	reJoinedGame     = regexp.MustCompile(`\b` + nickPat + ` joined the game\b`)
	reLeftGame       = regexp.MustCompile(`\b` + nickPat + ` left the game\b`)
	reLostConn       = regexp.MustCompile(`\b` + nickPat + ` lost connection: (.*)$`)
	reVelocityPlayer = regexp.MustCompile(`\[connected player\] ` + nickPat + ` `)
	reListNames      = regexp.MustCompile(`players online:?\s*(.*)$`)
)

type playerRegistry struct {
	mu       sync.RWMutex
	byServer map[string]map[string]*PlayerPresence
	order    map[string][]string
}

var globalPlayers = &playerRegistry{
	byServer: make(map[string]map[string]*PlayerPresence),
	order:    make(map[string][]string),
}

// ClearOnlinePlayers скидає реєстр сервера.
func ClearOnlinePlayers(serverID string) {
	globalPlayers.mu.Lock()
	delete(globalPlayers.byServer, serverID)
	delete(globalPlayers.order, serverID)
	globalPlayers.mu.Unlock()
}

// ListOnlinePlayers повертає онлайн-гравців у порядку входу.
func ListOnlinePlayers(serverID string) []PlayerPresence {
	globalPlayers.mu.RLock()
	defer globalPlayers.mu.RUnlock()
	names := globalPlayers.order[serverID]
	out := make([]PlayerPresence, 0, len(names))
	for _, n := range names {
		if p, ok := globalPlayers.byServer[serverID][n]; ok && p != nil {
			out = append(out, *p)
		}
	}
	return out
}

// OnlinePlayerNames — те саме, але лише ніки.
func OnlinePlayerNames(serverID string) []string {
	globalPlayers.mu.RLock()
	defer globalPlayers.mu.RUnlock()
	names := globalPlayers.order[serverID]
	out := make([]string, len(names))
	copy(out, names)
	return out
}

func addPlayer(serverID, name string, source string) int {
	globalPlayers.mu.Lock()
	defer globalPlayers.mu.Unlock()
	if globalPlayers.byServer[serverID] == nil {
		globalPlayers.byServer[serverID] = make(map[string]*PlayerPresence)
	}
	joined := int64(0)
	if source == "log" {
		joined = time.Now().UnixMilli()
	}
	if _, exists := globalPlayers.byServer[serverID][name]; !exists {
		globalPlayers.order[serverID] = append(globalPlayers.order[serverID], name)
	} else if joined == 0 {
		joined = globalPlayers.byServer[serverID][name].JoinedAt
	}
	globalPlayers.byServer[serverID][name] = &PlayerPresence{Name: name, JoinedAt: joined, Source: source}
	return len(globalPlayers.order[serverID])
}

func removePlayer(serverID, name string) (bool, int) {
	globalPlayers.mu.Lock()
	defer globalPlayers.mu.Unlock()
	set := globalPlayers.byServer[serverID]
	if set == nil {
		return false, 0
	}
	if _, ok := set[name]; !ok {
		return false, len(globalPlayers.order[serverID])
	}
	delete(set, name)
	names := globalPlayers.order[serverID]
	for i, n := range names {
		if n == name {
			globalPlayers.order[serverID] = append(names[:i:i], names[i+1:]...)
			break
		}
	}
	return true, len(globalPlayers.order[serverID])
}

// resyncPlayers приводить реєстр до списку з /list.
func resyncPlayers(serverID string, names []string) {
	want := make(map[string]bool, len(names))
	for _, n := range names {
		want[n] = true
	}
	globalPlayers.mu.Lock()
	existing := make(map[string]bool, len(globalPlayers.order[serverID]))
	for _, n := range globalPlayers.order[serverID] {
		existing[n] = true
	}
	globalPlayers.mu.Unlock()

	for _, n := range names {
		if !existing[n] {
			addPlayer(serverID, n, "list")
		}
	}
	for n := range existing {
		if !want[n] {
			removePlayer(serverID, n)
		}
	}
}

// parsePlayerNames розбирає хвіст рядка /list («Steve, Alex») у ніки.
func parsePlayerNames(raw string) []string {
	raw = strings.TrimSpace(raw)
	raw = strings.Trim(raw, "[]")
	if raw == "" || raw == "[]" {
		return nil
	}
	out := make([]string, 0, 4)
	for _, part := range strings.Split(raw, ",") {
		name := strings.TrimSpace(part)
		if i := strings.IndexAny(name, " ([("); i > 0 {
			name = name[:i]
		}
		if name != "" {
			out = append(out, name)
		}
	}
	return out
}

// UpdatePlayersFromLog знаходить у рядку логу вхід чи вихід гравця й оновлює список тих, хто онлайн.
func UpdatePlayersFromLog(serverID, line string) (PlayerEvent, bool) {
	if serverID == "" || line == "" {
		return PlayerEvent{}, false
	}

	if m := reJoinedGame.FindStringSubmatch(line); m != nil {
		n := addPlayer(serverID, m[1], "log")
		return PlayerEvent{Name: m[1], Action: "join", At: time.Now().UnixMilli(), Count: n, List: OnlinePlayerNames(serverID)}, true
	}
	if strings.Contains(line, "[connected player]") {
		if m := reVelocityPlayer.FindStringSubmatch(line); m != nil {
			if strings.Contains(line, "has disconnected") {
				if ok, n := removePlayer(serverID, m[1]); ok {
					return PlayerEvent{Name: m[1], Action: "leave", At: time.Now().UnixMilli(), Count: n, List: OnlinePlayerNames(serverID)}, true
				}
				return PlayerEvent{}, false
			}
			if strings.Contains(line, "has connected") {
				n := addPlayer(serverID, m[1], "log")
				return PlayerEvent{Name: m[1], Action: "join", At: time.Now().UnixMilli(), Count: n, List: OnlinePlayerNames(serverID)}, true
			}
		}
	}

	if m := reLeftGame.FindStringSubmatch(line); m != nil {
		if ok, n := removePlayer(serverID, m[1]); ok {
			return PlayerEvent{Name: m[1], Action: "leave", At: time.Now().UnixMilli(), Count: n, List: OnlinePlayerNames(serverID)}, true
		}
		return PlayerEvent{}, false
	}
	if m := reLostConn.FindStringSubmatch(line); m != nil {
		reason := strings.TrimSpace(m[2])
		if strings.EqualFold(reason, "Disconnected") {
			reason = ""
		}
		if ok, n := removePlayer(serverID, m[1]); ok {
			return PlayerEvent{Name: m[1], Action: "leave", At: time.Now().UnixMilli(), Count: n, Reason: reason, List: OnlinePlayerNames(serverID)}, true
		}
		return PlayerEvent{}, false
	}

	if m := reListNames.FindStringSubmatch(line); m != nil {
		names := parsePlayerNames(m[1])
		resyncPlayers(serverID, names)
		return PlayerEvent{}, false
	}

	return PlayerEvent{}, false
}
