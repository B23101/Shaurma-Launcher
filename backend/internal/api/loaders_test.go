package api

import (
	"slices"
	"testing"
)

func TestLoaderFits(t *testing.T) {
	for _, c := range []struct {
		tags   []string
		loader string
		want   bool
	}{
		{[]string{"spigot"}, "purpur", true},
		{[]string{"Bukkit"}, "paper", true},
		{[]string{"purpur"}, "paper", false},
		{[]string{"paper"}, "velocity", false},
		{[]string{"bungeecord", "velocity"}, "velocity", true},
		{[]string{"fabric"}, "neoforge", false},
		{[]string{"fabric"}, "", true},
	} {
		if got := LoaderFits(c.tags, c.loader); got != c.want {
			t.Errorf("LoaderFits(%v, %q) = %v", c.tags, c.loader, got)
		}
	}
}

// Збірка для Paper, викладена поруч зі Spigot, іде першою; старіша рідна збірка новішу не обганяє.
func TestPreferNativeBuilds(t *testing.T) {
	list := []mrVersion{
		{ID: "new-spigot", Loaders: []string{"spigot"}, DatePublished: "2026-12-10T10:05:00Z", VersionType: "release"},
		{ID: "new-paper", Loaders: []string{"paper"}, DatePublished: "2026-12-10T10:00:00Z", VersionType: "release"},
		{ID: "mid-spigot", Loaders: []string{"spigot"}, DatePublished: "2026-11-01T10:00:00Z", VersionType: "release"},
		{ID: "old-paper", Loaders: []string{"paper"}, DatePublished: "2026-01-01T10:00:00Z", VersionType: "release"},
	}
	preferNativeBuilds(list, "paper")
	var ids []string
	for _, v := range list {
		ids = append(ids, v.ID)
	}
	if want := []string{"new-paper", "new-spigot", "mid-spigot", "old-paper"}; !slices.Equal(ids, want) {
		t.Errorf("порядок %v, очікували %v", ids, want)
	}
}
