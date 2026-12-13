package main

// Розбір і запис Desktop Entry (.desktop) — для ярликів збірок на Linux. Без прив'язки до ОС, щоб тестувалось скрізь.

import (
	"bufio"
	"os"
	"strings"
)

// readXDGUserDir читає змінну з user-dirs.dirs (формат: XDG_DESKTOP_DIR="$HOME/Desktop").
func readXDGUserDir(file, key, home string) string {
	f, err := os.Open(file)
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(k) != key {
			continue
		}
		v = strings.Trim(strings.TrimSpace(v), `"`)
		v = strings.ReplaceAll(v, "$HOME", home)
		if v == "" || v == home || v == home+"/" {
			return ""
		}
		return v
	}
	return ""
}

// desktopExecQuote екранує аргумент для ключа Exec= (Desktop Entry Specification, «The Exec key»).
func desktopExecQuote(arg string) string {
	if arg != "" && !strings.ContainsAny(arg, " \t\n\"'\\><~|&;$*?#()`=%") {
		return arg
	}
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range arg {
		switch r {
		case '"', '`', '$', '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case '%':
			b.WriteString("%%")
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// desktopEscapeValue — екранування значення рядка в .desktop (\\ → \\\\ тощо), застосовується після desktopExecQuote.
func desktopEscapeValue(v string) string {
	r := strings.NewReplacer(`\`, `\\`, "\n", `\n`, "\t", `\t`, "\r", `\r`)
	return r.Replace(v)
}

// splitDesktopExec розбирає Exec= на аргументи з урахуванням лапок і екранування.
func splitDesktopExec(v string) []string {
	v = strings.NewReplacer(`\\`, `\`, `\n`, "\n", `\t`, "\t").Replace(v)
	var out []string
	var cur strings.Builder
	inQ, has := false, false
	for i := 0; i < len(v); i++ {
		c := v[i]
		switch {
		case inQ && c == '\\' && i+1 < len(v):
			i++
			cur.WriteByte(v[i])
		case c == '"':
			inQ = !inQ
			has = true
		case !inQ && (c == ' ' || c == '\t'):
			if has || cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
				has = false
			}
		case c == '%' && i+1 < len(v) && v[i+1] == '%':
			cur.WriteByte('%')
			i++
		default:
			cur.WriteByte(c)
		}
	}
	if has || cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}
