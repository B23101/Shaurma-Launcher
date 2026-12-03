package main

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"shaurma-launcher-backend/internal/creds"
	"strings"
	"sync"

	"shaurma-launcher-backend/internal/nodes"
	"shaurma-launcher-backend/internal/update"
)

// Пул VPS-вузлів для запитів до скінів/акаунтів/друзів.
var (
	nodePoolOnce sync.Once
	nodePool     *nodes.Pool
)

func vpsPool() *nodes.Pool {
	nodePoolOnce.Do(func() {
		nodePool = &nodes.Pool{
			WorkerBase: update.CDNBaseURL(),
			Headers: func() http.Header {
				h := http.Header{}
				h.Set("User-Agent", "ShaurmaLauncher/2.0")
				creds.Apply(h, update.Token())
				return h
			},
		}
	})
	return nodePool
}

// p2pLobbyBase — база лобі P2P (/p2p/*): тепер його обслуговує вузол кластера (Postgres), а не Worker.
func p2pLobbyBase() string {
	vpsPool().Prime()
	if bases := vpsPool().GatewayBases("p2p"); len(bases) > 0 {
		return strings.TrimRight(bases[0], "/")
	}
	return update.CDNBaseURL()
}

// nodeKeyFor — ключ розподілу.
func nodeKeyFor(path, bearer string) string {
	const pfx = "/api/skin/by-nick/"
	if strings.HasPrefix(path, pfx) {
		return "nick:" + strings.ToLower(path[len(pfx):])
	}
	if bearer != "" {
		s := sha256.Sum256([]byte(bearer))
		return "acc:" + hex.EncodeToString(s[:4])
	}
	return "path:" + path
}

// socialWSURLNow — адреса WebSocket вузла з роллю social, якщо Worker її віддав; інакше вбудована (як було).
func socialWSURLNow() string {
	vpsPool().Prime()
	if u, ok := vpsPool().SocialWSURL(); ok {
		return u
	}
	return socialWSURL
}
