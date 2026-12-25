package api

import (
	"encoding/json"
	"slices"
	"strings"
	"time"
)

// Чий іще контент запускає лоадер чи ядро, від найріднішого. Purpur — форк Paper, а Paper приймає плагіни
// Spigot і Bukkit; автори часто позначають лише одну з платформ, і точний збіг ховав би робочі плагіни.
var loaderFamily = map[string][]string{
	"purpur": {"purpur", "paper", "spigot", "bukkit"},
	"paper":  {"paper", "spigot", "bukkit"},
	"quilt":  {"quilt", "fabric"}, // Quilt запускає моди Fabric
}

// LoaderFamily — лоадери, чий контент підходить цілі з таким лоадером (перший — він сам).
func LoaderFamily(loader string) []string {
	loader = strings.ToLower(strings.TrimSpace(loader))
	if loader == "" {
		return nil
	}
	if family, ok := loaderFamily[loader]; ok {
		return slices.Clone(family)
	}
	return []string{loader}
}

// LoaderFits — чи підходить контент із такими позначками цілі з цим лоадером.
func LoaderFits(tags []string, loader string) bool {
	family := LoaderFamily(loader)
	return len(family) == 0 || slices.ContainsFunc(tags, func(tag string) bool {
		return slices.Contains(family, strings.ToLower(tag))
	})
}

func loaderFamilyJSON(loader string) string {
	raw, _ := json.Marshal(LoaderFamily(loader))
	return string(raw)
}

// preferNativeBuilds: автори викладають збірки для Spigot і Paper поруч, з різницею в хвилини.
// Серед таких сусідів першою має йти рідна для ядра; загальний порядок «новіші вгорі» не змінюється.
func preferNativeBuilds(versions []mrVersion, loader string) {
	family := LoaderFamily(loader)
	if len(family) < 2 {
		return
	}
	rank := func(v mrVersion) int {
		for i, l := range family {
			if slices.Contains(v.Loaders, l) {
				return i
			}
		}
		return len(family)
	}
	for start := 0; start < len(versions); {
		end := start + 1
		first, err := time.Parse(time.RFC3339, versions[start].DatePublished)
		for ; err == nil && end < len(versions); end++ {
			next, perr := time.Parse(time.RFC3339, versions[end].DatePublished)
			if perr != nil || first.Sub(next).Abs() > 24*time.Hour || versions[end].VersionType != versions[start].VersionType {
				break
			}
		}
		slices.SortStableFunc(versions[start:end], func(a, b mrVersion) int { return rank(a) - rank(b) })
		start = end
	}
}
