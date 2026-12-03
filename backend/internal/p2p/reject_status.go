package p2p

import (
	"regexp"
	"strings"
)

// RejectTitle — назва «версії» у відповіді-відмові на пінг P2P-адреси. За нею список серверів лаунчера відрізняє
// відмову гостьового сервісу (хост не в мережі тощо) від справжнього сервера.
const RejectTitle = rejectTitle

var motdCodes = regexp.MustCompile(`§.`)

// RejectKeyFromStatus — ключ причини (hostOffline, …) за текстом MOTD відповіді-відмови; "" якщо не впізнано.
func RejectKeyFromStatus(motd string) string {
	text := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(motdCodes.ReplaceAllString(motd, "")), "●"))
	if text == "" {
		return ""
	}
	for r := RejectReason(1); r < rejMax; r++ {
		full := RejectText(r)
		if full == "" {
			continue
		}
		// Відповідь-відмова обрізає текст до 120 символів із «…».
		if text == full || (strings.HasSuffix(text, "…") && strings.HasPrefix(full, strings.TrimSuffix(text, "…"))) {
			return RejectKey(r)
		}
	}
	return ""
}

// IsPlayAddress — адреса P2P-кімнати Шаурми (<назва>.play.shaurma-launcher.org[:порт]).
func IsPlayAddress(address string) bool {
	host := strings.ToLower(strings.TrimSpace(address))
	if i := strings.LastIndex(host, ":"); i > 0 && !strings.Contains(host[i:], "]") {
		host = host[:i]
	}
	host = strings.TrimSuffix(host, ".")
	return strings.HasSuffix(host, "."+PlaySuffix)
}
