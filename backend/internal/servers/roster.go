// roster.go — оператори, бани й відомі гравці сервера (ops.json, banned-players.json, usercache.json).
package servers

import (
	"crypto/md5"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"shaurma-launcher-backend/internal/atomicfile"
)

// RosterPlayer — гравець у списках сервера.
type RosterPlayer struct {
	Name    string `json:"name"`
	UUID    string `json:"uuid,omitempty"`
	Online  bool   `json:"online"`
	Op      bool   `json:"op"`
	Banned  bool   `json:"banned"`
	Reason  string `json:"reason,omitempty"`
	OpLevel int    `json:"opLevel,omitempty"`
}

// Roster — усі гравці, яких знає сервер.
type Roster struct {
	Players []RosterPlayer `json:"players"`
	Running bool           `json:"running"`
}

type opEntry struct {
	UUID                string `json:"uuid"`
	Name                string `json:"name"`
	Level               int    `json:"level"`
	BypassesPlayerLimit bool   `json:"bypassesPlayerLimit"`
}

type banEntry struct {
	UUID    string `json:"uuid"`
	Name    string `json:"name"`
	Created string `json:"created"`
	Source  string `json:"source"`
	Expires string `json:"expires"`
	Reason  string `json:"reason"`
}

type cacheEntry struct {
	Name string `json:"name"`
	UUID string `json:"uuid"`
}

func readJSONList[T any](path string) []T {
	var out []T
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	_ = json.Unmarshal(data, &out)
	return out
}

// ServerRoster збирає онлайн, операторів, бани та відомих гравців.
func (a *API) ServerRoster(serverID string) (Roster, error) {
	srv, err := a.store.Get(serverID)
	if err != nil {
		return Roster{}, err
	}
	byName := map[string]*RosterPlayer{}
	get := func(name, uuid string) *RosterPlayer {
		k := strings.ToLower(name)
		p, ok := byName[k]
		if !ok {
			p = &RosterPlayer{Name: name}
			byName[k] = p
		}
		if p.UUID == "" {
			p.UUID = uuid
		}
		return p
	}
	for _, c := range readJSONList[cacheEntry](filepath.Join(srv.Dir, "usercache.json")) {
		if c.Name != "" {
			get(c.Name, c.UUID)
		}
	}
	for _, o := range readJSONList[opEntry](filepath.Join(srv.Dir, "ops.json")) {
		if o.Name != "" {
			p := get(o.Name, o.UUID)
			p.Op, p.OpLevel = true, o.Level
		}
	}
	for _, b := range readJSONList[banEntry](filepath.Join(srv.Dir, "banned-players.json")) {
		if b.Name != "" {
			p := get(b.Name, b.UUID)
			p.Banned, p.Reason = true, b.Reason
		}
	}
	for _, n := range OnlinePlayerNames(serverID) {
		get(n, "").Online = true
	}
	r := Roster{Running: a.manager.IsRunning(serverID), Players: make([]RosterPlayer, 0, len(byName))}
	for _, p := range byName {
		r.Players = append(r.Players, *p)
	}
	sort.Slice(r.Players, func(i, j int) bool {
		x, y := r.Players[i], r.Players[j]
		if x.Online != y.Online {
			return x.Online
		}
		return strings.ToLower(x.Name) < strings.ToLower(y.Name)
	})
	return r, nil
}

var reNick = regexp.MustCompile(`^[A-Za-z0-9_.]{1,16}$`)

// ServerPlayerAction — op | deop | ban | pardon | kick. Працюючому серверу йде команда, зупиненому — правка JSON.
func (a *API) ServerPlayerAction(serverID, action, name, reason string) error {
	if !reNick.MatchString(name) {
		return fmt.Errorf("некоректний нік: %q", name)
	}
	reason = strings.TrimSpace(strings.NewReplacer("\n", " ", "\r", " ").Replace(reason))
	srv, err := a.store.Get(serverID)
	if err != nil {
		return err
	}
	if a.manager.IsRunning(serverID) {
		cmd := action + " " + name
		switch action {
		case "op", "deop", "pardon":
		case "ban", "kick":
			if reason != "" {
				cmd += " " + reason
			}
		default:
			return fmt.Errorf("невідома дія: %s", action)
		}
		return a.manager.SendCommand(serverID, cmd)
	}
	if action == "kick" {
		return fmt.Errorf("сервер зупинено — нікого вигнати")
	}
	uuid := a.uuidFor(srv, name)
	switch action {
	case "op":
		list := readJSONList[opEntry](filepath.Join(srv.Dir, "ops.json"))
		for _, o := range list {
			if strings.EqualFold(o.Name, name) {
				return nil
			}
		}
		list = append(list, opEntry{UUID: uuid, Name: name, Level: 4})
		return atomicfile.WriteJSONAtomic(filepath.Join(srv.Dir, "ops.json"), list)
	case "deop":
		return removeByName[opEntry](filepath.Join(srv.Dir, "ops.json"), name, func(e opEntry) string { return e.Name })
	case "ban":
		list := readJSONList[banEntry](filepath.Join(srv.Dir, "banned-players.json"))
		for _, b := range list {
			if strings.EqualFold(b.Name, name) {
				return nil
			}
		}
		if reason == "" {
			reason = "Banned by an operator."
		}
		list = append(list, banEntry{UUID: uuid, Name: name, Created: time.Now().Format("2006-01-02 15:04:05 -0700"),
			Source: "Server", Expires: "forever", Reason: reason})
		return atomicfile.WriteJSONAtomic(filepath.Join(srv.Dir, "banned-players.json"), list)
	case "pardon":
		return removeByName[banEntry](filepath.Join(srv.Dir, "banned-players.json"), name, func(e banEntry) string { return e.Name })
	}
	return fmt.Errorf("невідома дія: %s", action)
}

func removeByName[T any](path, name string, nameOf func(T) string) error {
	list := readJSONList[T](path)
	out := list[:0]
	for _, e := range list {
		if !strings.EqualFold(nameOf(e), name) {
			out = append(out, e)
		}
	}
	if len(out) == len(list) {
		return nil
	}
	if out == nil {
		out = []T{}
	}
	return atomicfile.WriteJSONAtomic(path, out)
}

// uuidFor — UUID з usercache.json; для offline-mode — офлайн-UUID як у самому сервері.
func (a *API) uuidFor(srv *Server, name string) string {
	for _, c := range readJSONList[cacheEntry](filepath.Join(srv.Dir, "usercache.json")) {
		if strings.EqualFold(c.Name, name) && c.UUID != "" {
			return c.UUID
		}
	}
	return offlineUUID(name)
}

func offlineUUID(name string) string {
	h := md5.Sum([]byte("OfflinePlayer:" + name))
	h[6] = (h[6] & 0x0f) | 0x30
	h[8] = (h[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", h[0:4], h[4:6], h[6:8], h[8:10], h[10:16])
}
