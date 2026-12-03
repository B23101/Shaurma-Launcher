// properties.go — парсер/редактор server.properties зі збереженням коментарів та порядку ключів.
package servers

import (
	"bufio"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"shaurma-launcher-backend/internal/atomicfile"
	"strconv"
	"strings"
)

// PropEntry — один ключ server.properties разом з метаданими зі схеми.
type PropEntry struct {
	Key     string   `json:"key"`
	Value   string   `json:"value"`
	Comment string   `json:"comment,omitempty"`
	Type    string   `json:"type"`
	Enum    []string `json:"enum,omitempty"`
	Min     *int64   `json:"min,omitempty"`
	Max     *int64   `json:"max,omitempty"`
	Hint    string   `json:"hint,omitempty"`
	Default string   `json:"default,omitempty"`

	Group        string `json:"group,omitempty"`
	Known        bool   `json:"known"`
	Unit         string `json:"unit,omitempty"`
	Slider       bool   `json:"slider,omitempty"`
	Step         int    `json:"step,omitempty"`
	Secret       bool   `json:"secret,omitempty"`
	NewWorldOnly bool   `json:"newWorldOnly,omitempty"`
	Open         bool   `json:"open,omitempty"`
	Since        string `json:"since,omitempty"`
	Until        string `json:"until,omitempty"`
	Status       string `json:"status,omitempty"`
	Order        int    `json:"order,omitempty"`
}

// PropertiesDoc — документ server.properties.
type PropertiesDoc struct {
	Entries   []PropEntry `json:"entries"`
	Raw       string      `json:"raw"`
	McVersion string      `json:"mcVersion,omitempty"`
}

// ReadServerProperties читає server.properties і повертає структурований документ.
func ReadServerProperties(serverDir string) (PropertiesDoc, error) {
	return ReadServerPropertiesForVersion(serverDir, "")
}

func ReadServerPropertiesForVersion(serverDir, mcVersion string) (PropertiesDoc, error) {
	path := filepath.Join(serverDir, "server.properties")
	data, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			return PropertiesDoc{}, fmt.Errorf("читання server.properties: %w", err)
		}
		if genErr := writeDefaultServerProperties(serverDir, mcVersion); genErr != nil {
			return PropertiesDoc{}, fmt.Errorf("створення server.properties: %w", genErr)
		}
		data, err = os.ReadFile(path)
		if err != nil {
			return PropertiesDoc{}, fmt.Errorf("читання server.properties: %w", err)
		}
	}

	entries := parsePropEntries(string(data), mcVersion)

	return PropertiesDoc{
		Entries:   entries,
		Raw:       string(data),
		McVersion: mcVersion,
	}, nil
}

var plainIntRe = regexp.MustCompile(`^-?[1-9][0-9]{0,14}$|^0$`)

// parsePropEntries розбирає вміст файлу в записи, збагачені схемою.
func parsePropEntries(content, mcVersion string) []PropEntry {
	var entries []PropEntry
	index := map[string]int{}
	scanner := bufio.NewScanner(strings.NewReader(content))
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	var pendingComment string

	for scanner.Scan() {
		trimmed := strings.TrimSpace(scanner.Text())

		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "!") {
			if trimmed != "" {
				pendingComment = trimmed
			}
			continue
		}

		idx := strings.IndexByte(trimmed, '=')
		if idx < 0 {
			continue
		}
		key := strings.TrimSpace(trimmed[:idx])
		val := strings.TrimSpace(trimmed[idx+1:])
		if key == "" {
			continue
		}

		if i, dup := index[key]; dup {
			entries[i].Value = val
			continue
		}

		entry := PropEntry{Key: key, Value: val, Comment: pendingComment}
		if schema, ok := PropertiesSchema[key]; ok {
			entry = schema
			entry.Value = val
			entry.Comment = pendingComment
			entry.Default = defaultFor(schema, mcVersion)
			entry.Status = PropStatus(schema, mcVersion)
		} else {
			entry.Group = PropGroupOther
			switch {
			case val == "true" || val == "false":
				entry.Type = "bool"
			case plainIntRe.MatchString(val):
				entry.Type = "int"
			default:
				entry.Type = "string"
			}
		}
		index[key] = len(entries)
		entries = append(entries, entry)
		pendingComment = ""
	}
	return entries
}

// isPre114 повідомляє, чи випускова версія MC нижча за 1.14.
func isPre114(mcVersion string) bool {
	parts := strings.SplitN(mcVersion, ".", 3)
	if len(parts) < 2 {
		return false
	}
	major, errMajor := strconv.Atoi(parts[0])
	minor, errMinor := strconv.Atoi(parts[1])
	if errMajor != nil || errMinor != nil {
		return false
	}
	return major == 1 && minor < 14
}

// writeDefaultServerProperties генерує server.properties з дефолтних значень PropertiesSchema.
func writeDefaultServerProperties(serverDir, mcVersion string) error {
	if err := os.MkdirAll(serverDir, 0755); err != nil {
		return err
	}
	disableWatchdog := isPre114(mcVersion)

	var b strings.Builder
	b.WriteString("#Minecraft server properties\n")
	b.WriteString("#Згенеровано лаунчером — буде доповнено/оновлено сервером при першому запуску\n")
	for _, e := range schemaList {
		if PropStatus(e, mcVersion) != "" {
			continue
		}
		if e.Key == "management-server-secret" {
			continue
		}
		val := e.Default
		if e.Key == "generator-settings" {
			val = ""
		}
		if e.Key == "max-tick-time" && disableWatchdog {
			val = "-1"
		}
		b.WriteString(e.Key)
		b.WriteString("=")
		b.WriteString(val)
		b.WriteString("\n")
	}
	return atomicfile.WriteFile(filepath.Join(serverDir, "server.properties"), []byte(b.String()), 0644)
}

// hasControlChars повідомляє, чи рядок містить сирий '\n' або '\r'.
func hasControlChars(s string) bool {
	return strings.ContainsAny(s, "\n\r")
}

// WriteServerProperties оновлює вказані ключі.
func WriteServerProperties(serverDir string, updates []PropUpdate) error {
	path := filepath.Join(serverDir, "server.properties")
	data, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			return fmt.Errorf("читання server.properties: %w", err)
		}
		if genErr := writeDefaultServerProperties(serverDir, ""); genErr != nil {
			return fmt.Errorf("створення server.properties: %w", genErr)
		}
		data, err = os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("читання server.properties: %w", err)
		}
	}

	for _, u := range updates {
		if err := ValidateProperty(u.Key, u.Value); err != nil {
			return fmt.Errorf("невалідне значення %s: %w", u.Key, err)
		}
	}

	updateMap := make(map[string]string, len(updates))
	for _, u := range updates {
		if hasControlChars(u.Key) || hasControlChars(u.Value) {
			log.Printf("[servers] відкинуто server.properties ключ %q: значення або ключ містить newline (можлива інʼєкція)", u.Key)
			continue
		}
		updateMap[u.Key] = u.Value
	}

	lines := strings.Split(string(data), "\n")
	updatedKeys := make(map[string]bool, len(updateMap))
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "!") {
			continue
		}
		idx := strings.IndexByte(trimmed, '=')
		if idx < 0 {
			continue
		}
		key := strings.TrimSpace(trimmed[:idx])
		if newVal, ok := updateMap[key]; ok {
			lines[i] = key + "=" + newVal
			updatedKeys[key] = true
		}
	}

	for _, u := range updates {
		if updatedKeys[u.Key] {
			continue
		}
		newVal, ok := updateMap[u.Key]
		if !ok {
			continue
		}
		lines = append(lines, u.Key+"="+newVal)
	}

	return atomicfile.WriteFile(path, []byte(strings.Join(lines, "\n")), 0644)
}

func WriteServerPropertiesForVersion(serverDir, mcVersion string, updates []PropUpdate) error {
	path := filepath.Join(serverDir, "server.properties")
	if !fileExists(path) {
		if genErr := writeDefaultServerProperties(serverDir, mcVersion); genErr != nil {
			return fmt.Errorf("створення server.properties: %w", genErr)
		}
	}
	return WriteServerProperties(serverDir, updates)
}

// PropUpdate — оновлення одного ключа.
type PropUpdate struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// UnmarshalJSON приймає value як рядок, число, bool або null.
func (u *PropUpdate) UnmarshalJSON(data []byte) error {
	var raw struct {
		Key   string          `json:"key"`
		Value json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	u.Key = raw.Key
	if len(raw.Value) == 0 || string(raw.Value) == "null" {
		u.Value = ""
		return nil
	}
	var s string
	if err := json.Unmarshal(raw.Value, &s); err == nil {
		u.Value = s
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(raw.Value, &n); err == nil {
		u.Value = n.String()
		return nil
	}
	var b bool
	if err := json.Unmarshal(raw.Value, &b); err == nil {
		u.Value = strconv.FormatBool(b)
		return nil
	}
	return fmt.Errorf("значення властивості %q має бути рядком або числом", raw.Key)
}

// ValidateProperty валідує значення ключа server.properties.
func ValidateProperty(key, value string) error {
	schema, ok := PropertiesSchema[key]
	if !ok {
		return nil
	}

	switch schema.Type {
	case "int":
		n, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
		if err != nil {
			return fmt.Errorf("очікується число: %s", key)
		}
		if schema.Min != nil && n < *schema.Min {
			return fmt.Errorf("мінімум: %d", *schema.Min)
		}
		if schema.Max != nil && n > *schema.Max {
			return fmt.Errorf("максимум: %d", *schema.Max)
		}
	case "bool":
		if value != "true" && value != "false" {
			return fmt.Errorf("очікується true або false")
		}
	case "enum":
		if schema.Open || len(schema.Enum) == 0 {
			return nil
		}
		for _, e := range schema.Enum {
			if e == value {
				return nil
			}
		}
		return fmt.Errorf("допустимі значення: %v", schema.Enum)
	}
	return nil
}
