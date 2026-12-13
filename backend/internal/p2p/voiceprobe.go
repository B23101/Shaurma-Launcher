// voiceprobe.go — чи реально голосовий мод слухає UDP-порт, а не лише «тунель піднято».
package p2p

import (
	"net"
	"strings"
	"time"
)

// voiceProbeTTL — як довго тримаємо результат локальної перевірки UDP-порту.
const voiceProbeTTL = 15 * time.Second

// VoiceProbe — активна перевірка, що на 127.0.0.1:порт справді є UDP-слухач.
type VoiceProbe struct {
	Checked   bool   `json:"checked"`
	At        int64  `json:"at"`
	Listening bool   `json:"listening"`
	Port      string `json:"port,omitempty"`
	Detail    string `json:"detail,omitempty"`
	ClosedSec int64  `json:"closedSec,omitempty"` // скільки секунд порт уже закритий (щоб не лякати в перші секунди старту)
}

// probeVoicePort перевіряє зайнятість UDP-порту: якщо порт вільний — голосовий мод його не слухає.
// Сама перевірка нічого не шле моду: пробуємо зайняти той самий порт і одразу відпускаємо.
func probeVoicePort(port string) VoiceProbe {
	res := VoiceProbe{At: time.Now().UnixMilli(), Port: port}
	if port == "" {
		return res
	}
	pc, err := net.ListenPacket("udp", net.JoinHostPort("127.0.0.1", port))
	if err != nil {
		if addrInUse(err) {
			res.Checked = true
			res.Listening = true
			return res
		}
		// Причина не в зайнятості (наприклад, порт у зарезервованому діапазоні) —
		// стан невідомий, тож не лякаємо гравця помилкою.
		res.Detail = "не вдалося перевірити UDP-порт " + port + ": " + err.Error()
		return res
	}
	_ = pc.Close()
	res.Checked = true
	res.Detail = "UDP-порт " + port + " вільний — голосовий мод його не слухає"
	return res
}

// addrInUse — порт уже зайнятий (означає, що там хтось слухає).
func addrInUse(err error) bool {
	m := strings.ToLower(err.Error())
	for _, s := range []string{"address already in use", "only one usage", "вже використовується", "10048"} {
		if strings.Contains(m, s) {
			return true
		}
	}
	return false
}
