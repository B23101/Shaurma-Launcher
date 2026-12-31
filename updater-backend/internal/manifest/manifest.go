// Package manifest описує launcher-version.json.
package manifest

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// Component — один компонент поставки лаунчера.
type Component struct {
	Path      string `json:"path"`
	SHA256    string `json:"sha256"`
	Size      int64  `json:"size"`
	URL       string `json:"url"`
	Kind      string `json:"kind,omitempty"`
	ExtractTo string `json:"extractTo,omitempty"`
}

// CacheName — ім'я файлу компонента в теці завантажень: за хешем, тож різні версії не плутаються.
func (c Component) CacheName() string {
	return strings.ToLower(c.SHA256) + "-" + filepath.Base(filepath.FromSlash(c.Path))
}

type UpdateProof struct {
	Format    int    `json:"format,omitempty"`
	Payload   []byte `json:"payload"`
	Signature string `json:"signature"`
	Keyset    []byte `json:"keyset,omitempty"`
	KeysetSig string `json:"keysetSig,omitempty"`
}

// Manifest — launcher-version.json, і локальний, і віддалений (CDN).
type Manifest struct {
	Proof        *UpdateProof `json:"-"`
	Version      string       `json:"version"`
	ReleaseNotes string       `json:"releaseNotes"`
	Components   []Component  `json:"components"`
}

// Load читає локальний launcher-version.json.
func Load(path string) (*Manifest, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return &Manifest{}, nil
	}
	if err != nil {
		return nil, err
	}
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return &Manifest{}, nil
	}
	return &m, nil
}

// Save атомарно перезаписує launcher-version.json.
func Save(path string, m *Manifest) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Diff повертає компоненти, які треба завантажити, щоб оновитись до remote-версії.
func Diff(local, remote *Manifest) []Component {
	if CompareVersions(remote.Version, local.Version) <= 0 {
		return nil
	}
	localByPath := make(map[string]Component, len(local.Components))
	for _, c := range local.Components {
		localByPath[filepath.ToSlash(c.Path)] = c
	}
	var out []Component
	for _, rc := range remote.Components {
		lc, ok := localByPath[filepath.ToSlash(rc.Path)]
		if !ok || !strings.EqualFold(lc.SHA256, rc.SHA256) || lc.Size != rc.Size {
			out = append(out, rc)
		}
	}
	return out
}

// SafeRelPath перевіряє, що p — відносний шлях всередині installDir.
func SafeRelPath(p string) bool {
	if p == "" || strings.ContainsAny(p, ":\x00") || strings.HasPrefix(p, "/") || strings.HasPrefix(p, `\`) {
		return false
	}
	for _, seg := range strings.FieldsFunc(p, func(r rune) bool { return r == '/' || r == '\\' }) {
		if seg == ".." || seg == "." {
			return false
		}
	}
	return true
}

// SafeComponentURL перевіряє відносну адресу компонента.
func SafeComponentURL(u string) bool {
	if !strings.HasPrefix(u, "/") || strings.HasPrefix(u, "//") {
		return false
	}
	if strings.ContainsAny(u, "@\\\x00 \t\r\n#?") {
		return false
	}
	for _, seg := range strings.Split(u, "/") {
		if seg == ".." {
			return false
		}
	}
	return true
}

// Validate відхиляє маніфест з неправильними шляхами, адресами чи хешами.
func (m *Manifest) Validate() error {
	seen := make(map[string]bool)
	for _, c := range m.Components {
		key := strings.ToLower(strings.ReplaceAll(c.Path, `\`, "/"))
		if seen[key] {
			return fmt.Errorf("duplicate component path %q", c.Path)
		}
		seen[key] = true
		if c.Kind != "" && c.Kind != "file" && c.Kind != "archive" {
			return fmt.Errorf("unknown component kind %q", c.Kind)
		}
		if !SafeRelPath(c.Path) {
			return fmt.Errorf("небезпечний шлях компонента %q", c.Path)
		}
		if !SafeComponentURL(c.URL) {
			return fmt.Errorf("небезпечна адреса компонента %q", c.URL)
		}
		if c.Kind == "archive" && !SafeRelPath(c.ExtractTo) {
			return fmt.Errorf("небезпечна тека розпакування %q", c.ExtractTo)
		}
		if len(c.SHA256) != 64 {
			return fmt.Errorf("компонент %q: sha256 має бути 64 hex-символи", c.Path)
		}
		if _, err := hex.DecodeString(c.SHA256); err != nil {
			return fmt.Errorf("компонент %q: sha256 не hex", c.Path)
		}
		if c.Size <= 0 {
			return fmt.Errorf("компонент %q: розмір має бути додатнім", c.Path)
		}
	}
	return nil
}

func IsLockedComponent(path string) bool {
	base := filepath.Base(path)
	if base == UpdaterLibraryName() {
		return true
	}
	if exe, err := os.Executable(); err == nil {
		if base == filepath.Base(exe) {
			return true
		}
	}
	return false
}

// UpdaterLibraryName — ім'я файлу апдейтера для поточної ОС.
func UpdaterLibraryName() string {
	if runtime.GOOS == "windows" {
		return "updater.dll"
	}
	return "updater.so"
}

// PlatformSegment — сегмент шляху URL-запиту маніфесту для поточної ОС.
func PlatformSegment() string {
	if runtime.GOOS == "windows" {
		return ""
	}
	return runtime.GOOS + "/"
}

// ManifestURLPath будує відносний (від CDNBaseURL) шлях запиту одного файлу маніфесту, з урахуванням платформи.
func ManifestURLPath(fileName string) string {
	return "launcher/" + PlatformSegment() + fileName
}

// CompareVersions — семверне порівняння "a.b.c[.d...]" рядків (без префікса v і pre-release суфіксів).
func CompareVersions(v1, v2 string) int {
	p1, p2 := splitVersion(v1), splitVersion(v2)
	n := len(p1)
	if len(p2) > n {
		n = len(p2)
	}
	for i := 0; i < n; i++ {
		a, b := 0, 0
		if i < len(p1) {
			a = p1[i]
		}
		if i < len(p2) {
			b = p2[i]
		}
		if a != b {
			if a > b {
				return 1
			}
			return -1
		}
	}
	return 0
}

func splitVersion(v string) []int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	parts := strings.SplitN(v, "-", 2)[0]
	segs := strings.Split(parts, ".")
	out := make([]int, 0, len(segs))
	for _, s := range segs {
		n, err := strconv.Atoi(s)
		if err != nil {
			n = 0
		}
		out = append(out, n)
	}
	return out
}
