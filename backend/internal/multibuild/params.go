package multibuild

import (
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// Params — чи можна порівнювати файл за окремими параметрами.
func Params(rel string) bool {
	low := strings.ToLower(rel)
	if low == "options.txt" || (strings.HasPrefix(low, "options") && strings.HasSuffix(low, ".txt") && !strings.Contains(low, "/")) {
		return true
	}
	switch path.Ext(low) {
	case ".properties", ".toml", ".cfg":
		return true
	}
	return false
}

type paramLine struct {
	key        string
	start, end int // межі значення в рядку
}

// parseParams — рядки файлу та позиції значень. Ключі TOML доповнюються секцією.
// Багаторядкові значення пропускаються: їх не переписуємо.
func parseParams(rel string, data []byte) ([]string, map[int]paramLine, map[string]string) {
	lines := strings.Split(string(data), "\n")
	pos := map[int]paramLine{}
	values := map[string]string{}
	sep := "="
	if strings.HasSuffix(strings.ToLower(rel), ".txt") {
		sep = ":"
	}
	section, depth := "", 0
	seen := map[string]int{}
	for i, line := range lines {
		text := strings.TrimRight(line, "\r")
		trim := strings.TrimSpace(text)
		if depth > 0 {
			depth += strings.Count(trim, "[") - strings.Count(trim, "]")
			continue
		}
		if trim == "" || strings.HasPrefix(trim, "#") || strings.HasPrefix(trim, "//") || strings.HasPrefix(trim, "!") {
			continue
		}
		if strings.HasSuffix(strings.ToLower(rel), ".toml") && strings.HasPrefix(trim, "[") {
			section = strings.Trim(trim, "[] ") + "."
			continue
		}
		// Forge .cfg: «категорія {» … «}», значення виду B:name=true.
		if strings.HasSuffix(strings.ToLower(rel), ".cfg") {
			if strings.HasSuffix(trim, "{") {
				section += strings.Trim(strings.TrimSuffix(trim, "{"), ` "`) + "."
				continue
			}
			if trim == "}" {
				if j := strings.LastIndex(strings.TrimSuffix(section, "."), "."); j >= 0 {
					section = section[:j+1]
				} else {
					section = ""
				}
				continue
			}
		}
		at := strings.Index(text, sep)
		if at <= 0 {
			continue
		}
		start := at + 1
		for start < len(text) && (text[start] == ' ' || text[start] == '\t') {
			start++
		}
		value := strings.TrimRight(text[start:], " \t")
		if strings.HasSuffix(strings.ToLower(rel), ".toml") {
			if n := strings.Count(value, "[") - strings.Count(value, "]"); n > 0 {
				depth = n
				continue
			}
		}
		key := section + strings.TrimSpace(text[:at])
		seen[key]++
		if seen[key] > 1 {
			delete(values, key) // неоднозначний ключ не чіпаємо
			continue
		}
		pos[i] = paramLine{key: key, start: start, end: start + len(value)}
		values[key] = value
	}
	for i, p := range pos {
		if seen[p.key] > 1 {
			delete(pos, i)
		}
	}
	return lines, pos, values
}

// ParamValues — ключі та значення файлу.
func ParamValues(rel string, data []byte) map[string]string {
	_, _, v := parseParams(rel, data)
	return v
}

// SetParams змінює значення ключів, не чіпаючи решту файлу. Нові ключі дописуються
// лише там, де це однозначно (options.txt і .properties).
func SetParams(rel string, data []byte, set map[string]string) []byte {
	if len(set) == 0 {
		return data
	}
	lines, pos, values := parseParams(rel, data)
	for i, p := range pos {
		if v, ok := set[p.key]; ok {
			lines[i] = lines[i][:p.start] + v + lines[i][p.end:]
		}
	}
	var missing []string
	for k := range set {
		if _, ok := values[k]; !ok {
			missing = append(missing, k)
		}
	}
	sort.Strings(missing)
	out := strings.Join(lines, "\n")
	sep := ""
	switch strings.ToLower(filepath.Ext(rel)) {
	case ".txt":
		sep = ":"
	case ".properties":
		sep = "="
	}
	if sep != "" && len(missing) > 0 {
		eol := "\n"
		if strings.Contains(out, "\r\n") {
			eol = "\r\n"
		}
		if out != "" && !strings.HasSuffix(out, "\n") {
			out += eol
		}
		for _, k := range missing {
			out += k + sep + set[k] + eol
		}
	}
	return []byte(out)
}

// mergeParams: беремо нову версію батька й накладаємо на неї власні зміни варіанта.
func mergeParams(v Variant, rel, baseSHA, localSHA string) ([]byte, string, bool) {
	if !Params(rel) {
		return nil, "", false
	}
	base, err := v.Store.Read(baseSHA)
	if err != nil {
		return nil, "", false
	}
	local, err := readRel(v.GameDir, rel)
	if err != nil || HashBytes(local) != localSHA {
		return nil, "", false
	}
	parent, err := readRel(v.ParentDir, rel)
	if err != nil {
		return nil, "", false
	}
	data := MergeParams(rel, base, parent, local)
	// Свій параметр, якого в новому файлі основи немає, дописати нікуди: тоді вирішує гравець.
	was, got := ParamValues(rel, base), ParamValues(rel, data)
	for k, val := range ParamValues(rel, local) {
		if was[k] != val && got[k] != val {
			return nil, "", false
		}
	}
	return data, HashBytes(data), true
}

// MergeParams бере файл other і переносить у нього параметри, які в mine змінились відносно base.
func MergeParams(rel string, base, other, mine []byte) []byte {
	was := ParamValues(rel, base)
	changed := map[string]string{}
	for k, val := range ParamValues(rel, mine) {
		if was[k] != val {
			changed[k] = val
		}
	}
	return SetParams(rel, other, changed)
}
