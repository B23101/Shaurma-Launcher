package main

import (
	"path/filepath"
	"strings"
)

// quoteShortcutArg бере значення в лапки, якщо в ньому є пробіли: ID збірки може складатися з кількох слів.
func quoteShortcutArg(v string) string {
	if strings.ContainsAny(v, " \t") && !strings.Contains(v, `"`) {
		return `"` + v + `"`
	}
	return v
}

// shortcutArgs ділить рядок аргументів ярлика на прапорці й значення. Старі ярлики писали ID без лапок,
// тому слова після прапорця збираються разом до наступного прапорця.
func shortcutArgs(line string) map[string]string {
	out := map[string]string{}
	flag := ""
	for i := 0; i < len(line); {
		if line[i] == ' ' || line[i] == '\t' {
			i++
			continue
		}
		word := ""
		quoted := line[i] == '"'
		if quoted {
			end := strings.IndexByte(line[i+1:], '"')
			if end < 0 {
				end = len(line) - i - 1
			}
			word = line[i+1 : i+1+end]
			i += end + 2
		} else {
			end := strings.IndexAny(line[i:], " \t")
			if end < 0 {
				end = len(line) - i
			}
			word = line[i : i+end]
			i += end
		}
		if !quoted && strings.HasPrefix(word, "--") {
			flag = word
			continue
		}
		if flag != "" {
			out[flag] = strings.TrimSpace(out[flag] + " " + word)
		}
	}
	return out
}

// healShortcutKeys виправляє записи, у яких ID збірки обрізався на першому пробілі: повертає їх справжній
// збірці. Результат — ключі, чиї ярлики треба переписати.
func healShortcutKeys(reg shortcutRegistry, pathOf func(string) string, known func(string) bool, packIDs []string) map[string]bool {
	rewrite := map[string]bool{}
	for key, val := range reg {
		owner, world := splitShortcutKey(key)
		if known(owner) {
			continue
		}
		path := filepath.Clean(pathOf(val))
		target := ""
		for other, ov := range reg {
			if o, _ := splitShortcutKey(other); other != key && known(o) && strings.EqualFold(filepath.Clean(pathOf(ov)), path) {
				target = other
				break
			}
		}
		if target == "" {
			for _, id := range packIDs {
				if strings.HasPrefix(id, owner+" ") {
					if target != "" { // кілька збірок починаються однаково — не вгадуємо
						target = ""
						break
					}
					target = shortcutKey(id, world)
				}
			}
			if _, taken := reg[target]; target == "" || taken {
				continue
			}
			reg[target] = val
		}
		delete(reg, key)
		rewrite[target] = true
	}
	return rewrite
}
