package ai

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// ForSharing очищає лог перед публікацією (mclo.gs, звіт для підтримки): ніки, UUID, токени, адреси
// та ім'я користувача ПК. На відміну від SanitizeCrashContext, ніки замінюються лише як цілі слова,
// тож нік на зразок «User» не псує решту тексту.
func ForSharing(s string, nicknames []string) string {
	if s == "" {
		return s
	}
	if home, err := os.UserHomeDir(); err == nil {
		s = hideHomeUser(s, home)
	}
	seen := map[string]bool{}
	var names []string
	for _, n := range nicknames {
		n = strings.TrimSpace(n)
		if len([]rune(n)) < 3 || seen[strings.ToLower(n)] {
			continue
		}
		seen[strings.ToLower(n)] = true
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool { return len(names[i]) > len(names[j]) })
	for _, n := range names {
		s = replaceWord(s, n, "<player>")
	}
	return Sanitize(s, nil)
}

// hideHomeUser прибирає ім'я теки користувача, навіть якщо в ньому є пробіли.
func hideHomeUser(s, home string) string {
	user := filepath.Base(filepath.Clean(home))
	if len(user) < 2 || user == "." || user == string(filepath.Separator) {
		return s
	}
	re, err := regexp.Compile(`(?i)([\\/](?:users|home|documents and settings)[\\/]+)` + regexp.QuoteMeta(user) + `([\\/"'\s:;,]|$)`)
	if err != nil {
		return s
	}
	return re.ReplaceAllString(s, "${1}<user>${2}")
}

func replaceWord(s, word, repl string) string {
	re, err := regexp.Compile(`(?i)(^|[^\p{L}\p{N}_])` + regexp.QuoteMeta(word) + `($|[^\p{L}\p{N}_])`)
	if err != nil {
		return s
	}
	// Двічі: сусідні входження ділять один роздільник, і за один прохід друге пропускається.
	for i := 0; i < 2; i++ {
		s = re.ReplaceAllString(s, "${1}"+strings.ReplaceAll(repl, "$", "$$")+"${2}")
	}
	return s
}
