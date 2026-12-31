package minecraft

import (
	"net"
	"strconv"
	"strings"
)

// gameVersionOf — версія Minecraft без лоадера: останній елемент ланцюга version.json.
func gameVersionOf(cfg LaunchConfig, mcBase string) string {
	if chain := versionChain(cfg.VersionJSON, mcBase); len(chain) > 0 {
		return chain[len(chain)-1].ID
	}
	return cfg.Instance.MCVersion
}

// serverJoinArgs — аргументи входу на сервер після запуску: --quickPlayMultiplayer з 1.20, --server і --port до неї.
func serverJoinArgs(mcVersion, addr string) []string {
	if major, minor, ok := strings.Cut(mcVersion, "."); ok && major == "1" {
		minor, _, _ = strings.Cut(minor, ".")
		if n, err := strconv.Atoi(minor); err == nil && n < 20 {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				host, port = strings.Trim(addr, "[]"), "25565"
			}
			return []string{"--server", host, "--port", port}
		}
	}
	return []string{"--quickPlayMultiplayer", addr}
}
