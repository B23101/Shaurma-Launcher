package packrules

import (
	"encoding/json"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Формати файлів, які вміє правити рушій.
const (
	FormatOptions    = "options"    // key:value (options.txt)
	FormatProperties = "properties" // key=value (.properties, .ini, .txt)
	FormatTOML       = "toml"       // [section] key = value
	FormatForgeCfg   = "cfg"        // category { B:key=value }
	FormatYAML       = "yaml"       // key: value з відступами
	FormatJSON       = "json"
)

// FormatOf визначає формат за іменем файлу.
func FormatOf(rel string) string {
	base := strings.ToLower(path.Base(rel))
	switch {
	case base == "options.txt" || base == "optionsof.txt" || base == "optionsshaders.txt":
		if base == "options.txt" {
			return FormatOptions
		}
		return FormatProperties
	case strings.HasSuffix(base, ".toml"):
		return FormatTOML
	case strings.HasSuffix(base, ".cfg"):
		return FormatForgeCfg
	case strings.HasSuffix(base, ".yml") || strings.HasSuffix(base, ".yaml"):
		return FormatYAML
	case strings.HasSuffix(base, ".json"):
		return FormatJSON
	}
	return FormatProperties
}

// Doc — файл налаштувань, у якому можна читати й змінювати параметри за ключем.
type Doc interface {
	Get(key string) (string, bool)
	Set(key, value string)
	Delete(key string)
	String() string
	Keys() []string
}

// Parse розбирає текст у Doc потрібного формату.
func Parse(format, text string) Doc {
	if format == FormatJSON {
		if d := parseJSON(text); d != nil {
			return d
		}
		format = FormatProperties
	}
	return parseLines(format, text)
}

// ── Рядкові формати ─────────────────────────────────────────────────

type lineEntry struct {
	idx     int    // номер рядка
	section string // шлях секції (через крапку)
	name    string // ім'я параметра в рядку
	prefix  string // усе до значення (включно з роздільником)
	value   string
	suffix  string // коментар у кінці рядка (TOML)
}

type lineDoc struct {
	format  string
	lines   []string
	entries []lineEntry
	crlf    bool
}

var (
	reTOMLSection = regexp.MustCompile(`^\s*\[\[?\s*([^\]]+?)\s*\]\]?\s*(#.*)?$`)
	reTOMLKV      = regexp.MustCompile(`^(\s*("[^"]+"|[A-Za-z0-9_.\-]+)\s*=\s*)(.*)$`)
	reCfgOpen     = regexp.MustCompile(`^\s*("?[^"{]+?"?)\s*\{\s*$`)
	reCfgClose    = regexp.MustCompile(`^\s*\}\s*$`)
	reCfgKV       = regexp.MustCompile(`^(\s*(?:[A-Z]:)?("[^"]+"|[^=<>\s]+)\s*=\s*)(.*)$`)
	reYAMLKV      = regexp.MustCompile(`^(\s*)("[^"]+"|'[^']+'|[^:#\-\s][^:#]*?)\s*:(\s*)(.*)$`)
)

func unq(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && (s[0] == '"' && s[len(s)-1] == '"' || s[0] == '\'' && s[len(s)-1] == '\'') {
		return s[1 : len(s)-1]
	}
	return s
}

func parseLines(format, text string) *lineDoc {
	d := &lineDoc{format: format, crlf: strings.Contains(text, "\r\n")}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if text != "" {
		d.lines = strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	}
	d.index()
	return d
}

func (d *lineDoc) index() {
	d.entries = d.entries[:0]
	section := ""
	var cfgStack []string
	type yl struct {
		indent int
		name   string
	}
	var yStack []yl
	for i, l := range d.lines {
		t := strings.TrimSpace(l)
		if t == "" {
			continue
		}
		switch d.format {
		case FormatOptions:
			if j := strings.IndexByte(l, ':'); j > 0 {
				d.entries = append(d.entries, lineEntry{idx: i, name: strings.TrimSpace(l[:j]), prefix: l[:j+1], value: l[j+1:]})
			}
		case FormatProperties:
			if strings.HasPrefix(t, "#") || strings.HasPrefix(t, ";") || strings.HasPrefix(t, "!") {
				continue
			}
			if strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]") {
				section = strings.TrimSpace(t[1 : len(t)-1])
				continue
			}
			j := strings.IndexAny(l, "=:")
			if j > 0 {
				name := strings.TrimSpace(l[:j])
				k := j + 1
				for k < len(l) && (l[k] == ' ' || l[k] == '\t') {
					k++
				}
				d.entries = append(d.entries, lineEntry{idx: i, section: section, name: name, prefix: l[:k], value: strings.TrimRight(l[k:], " \t")})
			}
		case FormatTOML:
			if strings.HasPrefix(t, "#") {
				continue
			}
			if m := reTOMLSection.FindStringSubmatch(l); m != nil {
				parts := strings.Split(m[1], ".")
				for k := range parts {
					parts[k] = unq(parts[k])
				}
				section = strings.Join(parts, ".")
				continue
			}
			if m := reTOMLKV.FindStringSubmatch(l); m != nil {
				val, suf := splitTOMLComment(m[3])
				d.entries = append(d.entries, lineEntry{idx: i, section: section, name: unq(m[2]), prefix: m[1], value: val, suffix: suf})
			}
		case FormatForgeCfg:
			if strings.HasPrefix(t, "#") {
				continue
			}
			if m := reCfgOpen.FindStringSubmatch(l); m != nil {
				cfgStack = append(cfgStack, unq(m[1]))
				continue
			}
			if reCfgClose.MatchString(l) {
				if len(cfgStack) > 0 {
					cfgStack = cfgStack[:len(cfgStack)-1]
				}
				continue
			}
			if m := reCfgKV.FindStringSubmatch(l); m != nil {
				d.entries = append(d.entries, lineEntry{idx: i, section: strings.Join(cfgStack, "."), name: unq(m[2]), prefix: m[1], value: m[3]})
			}
		case FormatYAML:
			if strings.HasPrefix(t, "#") {
				continue
			}
			if m := reYAMLKV.FindStringSubmatch(l); m != nil {
				ind := len(m[1])
				for len(yStack) > 0 && yStack[len(yStack)-1].indent >= ind {
					yStack = yStack[:len(yStack)-1]
				}
				names := make([]string, 0, len(yStack))
				for _, y := range yStack {
					names = append(names, y.name)
				}
				name := unq(m[2])
				if strings.TrimSpace(m[4]) == "" {
					yStack = append(yStack, yl{ind, name})
					continue
				}
				val, suf := splitTOMLComment(m[4])
				d.entries = append(d.entries, lineEntry{idx: i, section: strings.Join(names, "."), name: name, prefix: m[1] + m[2] + ":" + m[3], value: val, suffix: suf})
			}
		}
	}
}

// splitTOMLComment відокремлює « # коментар» поза лапками.
func splitTOMLComment(v string) (string, string) {
	inQ := byte(0)
	for i := 0; i < len(v); i++ {
		c := v[i]
		if inQ != 0 {
			if c == inQ {
				inQ = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			inQ = c
			continue
		}
		if c == '#' && i > 0 && (v[i-1] == ' ' || v[i-1] == '\t') {
			j := i
			for j > 0 && (v[j-1] == ' ' || v[j-1] == '\t') {
				j--
			}
			return v[:j], v[j:]
		}
	}
	return strings.TrimRight(v, " \t"), ""
}

func fullKey(e lineEntry) string {
	if e.section == "" {
		return e.name
	}
	return e.section + "." + e.name
}

// find: спершу повний шлях «секція.ключ», далі — перше входження за самим іменем.
func (d *lineDoc) find(key string) int {
	for i, e := range d.entries {
		if fullKey(e) == key {
			return i
		}
	}
	for i, e := range d.entries {
		if e.name == key {
			return i
		}
	}
	return -1
}

func (d *lineDoc) Get(key string) (string, bool) {
	i := d.find(key)
	if i < 0 {
		return "", false
	}
	v := d.entries[i].value
	if d.format == FormatOptions {
		return v, true
	}
	return strings.TrimSpace(v), true
}

func (d *lineDoc) Set(key, value string) {
	if i := d.find(key); i >= 0 {
		e := d.entries[i]
		value = d.formatValue(e.value, value)
		d.lines[e.idx] = e.prefix + value + e.suffix
		d.index()
		return
	}
	d.appendKey(key, value)
	d.index()
}

// formatValue зберігає лапки, якщо старе значення було в лапках, а нове — ні.
func (d *lineDoc) formatValue(old, v string) string {
	o := strings.TrimSpace(old)
	if (d.format == FormatTOML || d.format == FormatYAML) && len(o) >= 2 && o[0] == '"' && o[len(o)-1] == '"' && !strings.HasPrefix(v, `"`) {
		return strconv.Quote(v)
	}
	return v
}

func (d *lineDoc) appendKey(key, value string) {
	switch d.format {
	case FormatOptions:
		d.lines = append(d.lines, key+":"+value)
	case FormatTOML:
		sec, name := "", key
		if j := strings.LastIndexByte(key, '.'); j > 0 {
			sec, name = key[:j], key[j+1:]
		}
		line := name + " = " + value
		if sec == "" {
			// Ключі верхнього рівня мають іти до першої секції.
			first := len(d.lines)
			for i, l := range d.lines {
				if reTOMLSection.MatchString(l) {
					first = i
					break
				}
			}
			d.lines = append(d.lines[:first], append([]string{line}, d.lines[first:]...)...)
			return
		}
		last := -1
		for i, e := range d.entries {
			if e.section == sec {
				last = d.entries[i].idx
			}
		}
		if last >= 0 {
			d.lines = append(d.lines[:last+1], append([]string{line}, d.lines[last+1:]...)...)
			return
		}
		d.lines = append(d.lines, "", "["+sec+"]", line)
	case FormatYAML:
		d.lines = append(d.lines, key+": "+value)
	default:
		d.lines = append(d.lines, key+"="+value)
	}
}

func (d *lineDoc) Delete(key string) {
	i := d.find(key)
	if i < 0 {
		return
	}
	idx := d.entries[i].idx
	d.lines = append(d.lines[:idx], d.lines[idx+1:]...)
	d.index()
}

func (d *lineDoc) String() string {
	nl := "\n"
	if d.crlf {
		nl = "\r\n"
	}
	if len(d.lines) == 0 {
		return ""
	}
	return strings.Join(d.lines, nl) + nl
}

func (d *lineDoc) Keys() []string {
	out := make([]string, 0, len(d.entries))
	for _, e := range d.entries {
		out = append(out, fullKey(e))
	}
	return out
}

// ── JSON ────────────────────────────────────────────────────────────

type jsonDoc struct{ root map[string]any }

func parseJSON(text string) *jsonDoc {
	if strings.TrimSpace(text) == "" {
		return &jsonDoc{root: map[string]any{}}
	}
	var m map[string]any
	if json.Unmarshal([]byte(text), &m) != nil {
		return nil
	}
	return &jsonDoc{root: m}
}

func (d *jsonDoc) walk(key string, create bool) (map[string]any, string) {
	parts := strings.Split(key, ".")
	cur := d.root
	for _, p := range parts[:len(parts)-1] {
		next, ok := cur[p].(map[string]any)
		if !ok {
			if !create {
				return nil, ""
			}
			next = map[string]any{}
			cur[p] = next
		}
		cur = next
	}
	return cur, parts[len(parts)-1]
}

func (d *jsonDoc) Get(key string) (string, bool) {
	m, k := d.walk(key, false)
	if m == nil {
		return "", false
	}
	v, ok := m[k]
	if !ok {
		return "", false
	}
	if s, isStr := v.(string); isStr {
		return s, true
	}
	b, _ := json.Marshal(v)
	return string(b), true
}

func (d *jsonDoc) Set(key, value string) {
	m, k := d.walk(key, true)
	var v any
	if json.Unmarshal([]byte(value), &v) != nil {
		v = value
	}
	m[k] = v
}

func (d *jsonDoc) Delete(key string) {
	if m, k := d.walk(key, false); m != nil {
		delete(m, k)
	}
}

func (d *jsonDoc) String() string {
	b, _ := json.MarshalIndent(d.root, "", "  ")
	return string(b) + "\n"
}

func (d *jsonDoc) Keys() []string {
	var out []string
	var rec func(prefix string, m map[string]any)
	rec = func(prefix string, m map[string]any) {
		for k, v := range m {
			full := k
			if prefix != "" {
				full = prefix + "." + k
			}
			if sub, ok := v.(map[string]any); ok {
				rec(full, sub)
				continue
			}
			out = append(out, full)
		}
	}
	rec("", d.root)
	sort.Strings(out)
	return out
}
