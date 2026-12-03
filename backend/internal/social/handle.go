package social

import (
	"regexp"
	"strings"
)

// Handle — публічний ідентифікатор для пошуку друзів (@bob_4821).
const (
	MinHandleLen = 3
	MaxHandleLen = 32
)

var handleRe = regexp.MustCompile(`^[a-z0-9_.]{3,32}$`)

// NormalizeHandle — обрізає пробіли, прибирає початкову «@», нижній регістр, перевіряє формат.
func NormalizeHandle(raw string) (string, bool) {
	h := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(raw)), "@")
	if !handleRe.MatchString(h) || strings.Contains(h, "..") || strings.Contains(h, "__") {
		return "", false
	}
	if strings.ContainsAny(h[:1], "._") || strings.ContainsAny(h[len(h)-1:], "._") {
		return "", false
	}
	return h, true
}

// SanitizeHandle — handle від сервера для відображення: валідний або "".
func SanitizeHandle(raw string) string {
	h, ok := NormalizeHandle(raw)
	if !ok || h != raw {
		return ""
	}
	return h
}
