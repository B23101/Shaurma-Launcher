package modstore

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"shaurma-launcher-backend/internal/atomicfile"
)

// Group — група модів, яку створив гравець. Mods містить стійкі ключі (ID мода), тож оновлення мода її не ламає.
type Group struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Color string   `json:"color,omitempty"`
	Mods  []string `json:"mods"`
}

const (
	maxGroups     = 60
	maxGroupMods  = 5000
	maxGroupsFile = 4 << 20
)

// GroupsPath — файл груп. Він у config/, тому переходить разом зі збіркою: копія, експорт, передача другу.
func GroupsPath(gameDir string) string {
	return filepath.Join(gameDir, "config", "shaurma-mod-groups.json")
}

// ReadGroups читає групи; файл міг прийти з чужою збіркою, тому все перевіряється.
func ReadGroups(gameDir string) []Group {
	fi, err := os.Stat(GroupsPath(gameDir))
	if err != nil || fi.Size() > maxGroupsFile {
		return []Group{}
	}
	raw, err := os.ReadFile(GroupsPath(gameDir))
	var g []Group
	if err != nil || json.Unmarshal(raw, &g) != nil {
		return []Group{}
	}
	out, _ := cleanGroups(g)
	return out
}

// WriteGroups зберігає групи; порожній список прибирає файл.
func WriteGroups(gameDir string, g []Group) ([]Group, error) {
	out, err := cleanGroups(g)
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		if err := os.Remove(GroupsPath(gameDir)); err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		return out, nil
	}
	return out, atomicfile.WriteJSONAtomic(GroupsPath(gameDir), out)
}

func cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// cleanGroups: мод належить лише одній групі, назви й ID не повторюються.
func cleanGroups(in []Group) ([]Group, error) {
	out := []Group{}
	ids, names, used := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, g := range in {
		g.Name = cut(strings.Join(strings.Fields(g.Name), " "), 60)
		if g.ID == "" || len(g.ID) > 64 || g.Name == "" || ids[g.ID] || len(out) >= maxGroups {
			continue
		}
		if names[strings.ToLower(g.Name)] {
			return nil, errors.New("група з такою назвою вже є")
		}
		if len(g.Color) != 7 || g.Color[0] != '#' {
			g.Color = ""
		}
		ids[g.ID], names[strings.ToLower(g.Name)] = true, true
		mods := []string{}
		for _, m := range g.Mods {
			if m = strings.ToLower(strings.TrimSpace(m)); m != "" && len(m) <= 300 && !used[m] && len(mods) < maxGroupMods {
				used[m] = true
				mods = append(mods, m)
			}
		}
		g.Mods = mods
		out = append(out, g)
	}
	return out, nil
}
