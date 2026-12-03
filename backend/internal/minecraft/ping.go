package minecraft

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
)

// ServerPing — результат перевірки сервера.
type ServerPing struct {
	Online     bool   `json:"online"`
	Version    string `json:"version,omitempty"`
	Protocol   int    `json:"protocol,omitempty"`
	Players    int    `json:"players,omitempty"`
	MaxPlayers int    `json:"maxPlayers,omitempty"`
	Motd       string `json:"motd,omitempty"`
	Favicon    string `json:"favicon,omitempty"`
	Error      string `json:"error,omitempty"`
	// P2P — адреса P2P-кімнати Шаурми (через лаунчер, IP хоста ніде не видно).
	P2P bool `json:"p2p,omitempty"`
	// State — зрозумілий стан для списку серверів: "online", "offline" (сервер не відповів) або причина
	// відмови P2P ("hostOffline", "networkDown", "notAllowed", …; тексти — p2p.rej.<ключ>).
	State string `json:"state,omitempty"`
	// LatencyMS — час відповіді на пінг (мс), якщо сервер відповів.
	LatencyMS int `json:"latencyMs,omitempty"`
}

// PingMinecraftServer перевіряє сервер за адресою.
func PingMinecraftServer(address string, timeout time.Duration) ServerPing {
	host, port := splitAddress(address)
	if _, err := strconv.Atoi(port); err != nil {
		return ServerPing{Online: false, Error: "невірний порт"}
	}
	if host == "" {
		return ServerPing{Online: false, Error: "порожня адреса"}
	}

	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, port), timeout)
	if err != nil {
		return ServerPing{Online: false, Error: "сервер недоступний"}
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))

	p := int64(0)
	payload := appendVarint(nil, -1)
	payload = appendVarint(payload, int64(len(host)))
	payload = append(payload, host...)
	pp, _ := strconv.Atoi(port)
	payload = binary.BigEndian.AppendUint16(payload, uint16(pp))
	payload = appendVarint(payload, 1)

	pkt := appendVarint(nil, p)
	pkt = append(pkt, payload...)
	frame := appendVarint(nil, int64(len(pkt)))
	frame = append(frame, pkt...)
	if _, err := conn.Write(frame); err != nil {
		return ServerPing{Online: false, Error: "помилка запиту"}
	}
	if _, err := conn.Write([]byte{0x01, 0x00}); err != nil {
		return ServerPing{Online: false, Error: "помилка запиту"}
	}

	reader := bufio.NewReader(conn)
	if _, err := readVarint(reader); err != nil {
		return ServerPing{Online: false, Error: "некоректна відповідь"}
	}
	if _, err := readVarint(reader); err != nil {
		return ServerPing{Online: false, Error: "некоректна відповідь"}
	}
	jsonLen, err := readVarint(reader)
	if err != nil || jsonLen <= 0 || jsonLen > 1<<20 {
		return ServerPing{Online: false, Error: "некоректна відповідь"}
	}
	buf := make([]byte, jsonLen)
	if _, err := io.ReadFull(reader, buf); err != nil {
		return ServerPing{Online: false, Error: "некоректна відповідь"}
	}

	var resp struct {
		Version struct {
			Name     string `json:"name"`
			Protocol int    `json:"protocol"`
		} `json:"version"`
		Players struct {
			Max    int `json:"max"`
			Online int `json:"online"`
		} `json:"players"`
		Description json.RawMessage `json:"description"`
		Favicon     string          `json:"favicon"`
	}
	if err := json.Unmarshal(buf, &resp); err != nil {
		return ServerPing{Online: false, Error: "некоректна відповідь"}
	}
	return ServerPing{
		Online:     true,
		Version:    resp.Version.Name,
		Protocol:   resp.Version.Protocol,
		Players:    resp.Players.Online,
		MaxPlayers: resp.Players.Max,
		Motd:       parseMotd(resp.Description),
		Favicon:    resp.Favicon,
	}
}

// splitAddress розбирає "host:port" / "host" / IPv6 у (host, port).
func splitAddress(address string) (string, string) {
	address = strings.TrimSpace(address)
	if h, p, err := net.SplitHostPort(address); err == nil {
		return h, p
	}
	if strings.Count(address, ":") == 1 {
		if i := strings.LastIndex(address, ":"); i > 0 {
			return address[:i], address[i+1:]
		}
	}
	return address, "25565"
}

// appendVarint кодує int64 у varint (протокол Minecraft).
func appendVarint(b []byte, v int64) []byte {
	u := uint32(v)
	for u >= 0x80 {
		b = append(b, byte(u)|0x80)
		u >>= 7
	}
	return append(b, byte(u))
}

func readVarint(r *bufio.Reader) (int64, error) {
	var val uint32
	for i := 0; i < 5; i++ {
		b, err := r.ReadByte()
		if err != nil {
			return 0, err
		}
		val |= uint32(b&0x7F) << (7 * i)
		if b&0x80 == 0 {
			return int64(int32(val)), nil
		}
	}
	return 0, fmt.Errorf("varint завеликий")
}

// motdColorCodes — офіційні § -коди Minecraft для іменованих кольорів у JSON chat-компонентах.
var motdColorCodes = map[string]string{
	"black": "§0", "dark_blue": "§1", "dark_green": "§2", "dark_aqua": "§3",
	"dark_red": "§4", "dark_purple": "§5", "gold": "§6", "gray": "§7",
	"dark_gray": "§8", "blue": "§9", "green": "§a", "aqua": "§b",
	"red": "§c", "light_purple": "§d", "yellow": "§e", "white": "§f",
}

type motdChatComponent struct {
	Text          string            `json:"text"`
	Color         string            `json:"color"`
	Bold          bool              `json:"bold"`
	Italic        bool              `json:"italic"`
	Underlined    bool              `json:"underlined"`
	Strikethrough bool              `json:"strikethrough"`
	Obfuscated    bool              `json:"obfuscated"`
	Extra         []json.RawMessage `json:"extra"`
}

// parseMotd розбирає JSON description сервера.
func parseMotd(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return strings.TrimRight(s, " \t\r\n")
	}
	var comp motdChatComponent
	if err := json.Unmarshal(raw, &comp); err != nil {
		return ""
	}
	var b strings.Builder
	writeMotdComponent(&b, comp)
	return strings.TrimRight(b.String(), " \t\r\n")
}

// writeMotdComponent серіалізує один chat-компонент (і рекурсивно його extra) у §-кодований текст.
func writeMotdComponent(b *strings.Builder, c motdChatComponent) {
	if c.Color != "" {
		if code, ok := motdColorCodes[c.Color]; ok {
			b.WriteString(code)
		} else if strings.HasPrefix(c.Color, "#") {
			b.WriteString("§" + c.Color)
		}
	}
	if c.Bold {
		b.WriteString("§l")
	}
	if c.Italic {
		b.WriteString("§o")
	}
	if c.Underlined {
		b.WriteString("§n")
	}
	if c.Strikethrough {
		b.WriteString("§m")
	}
	if c.Obfuscated {
		b.WriteString("§k")
	}
	b.WriteString(c.Text)
	for _, e := range c.Extra {
		var es string
		if json.Unmarshal(e, &es) == nil {
			b.WriteString(es)
			continue
		}
		var ec motdChatComponent
		if json.Unmarshal(e, &ec) == nil {
			writeMotdComponent(b, ec)
		}
	}
}
