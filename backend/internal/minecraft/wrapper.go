package minecraft

import (
	"os"
	"os/exec"
	"strings"
)

// wrappedCommand запускає Java через програму-обгортку: «gamemoderun», «"C:\Tools\wrap.exe" --flag».
func wrappedCommand(wrapper, javaPath string, args []string) *exec.Cmd {
	parts := splitWrapper(wrapper)
	full := append(append(append([]string{}, parts[1:]...), javaPath), args...)
	return exec.Command(parts[0], full...)
}

// splitWrapper ділить рядок на програму й аргументи; пробіли всередині лапок не ділять.
// Шлях до наявного файлу з пробілами без лапок лишається цілим.
func splitWrapper(raw string) []string {
	raw = strings.TrimSpace(raw)
	if fi, err := os.Stat(raw); err == nil && !fi.IsDir() {
		return []string{raw}
	}
	var (
		out    []string
		cur    strings.Builder
		quote  rune
		inWord bool
	)
	for _, r := range raw {
		switch {
		case quote != 0 && r == quote:
			quote = 0
		case quote == 0 && (r == '"' || r == '\''):
			quote, inWord = r, true
		case quote == 0 && (r == ' ' || r == '\t'):
			if inWord {
				out = append(out, cur.String())
				cur.Reset()
				inWord = false
			}
		default:
			cur.WriteRune(r)
			inWord = true
		}
	}
	if inWord {
		out = append(out, cur.String())
	}
	if len(out) == 0 {
		return []string{raw}
	}
	return out
}
