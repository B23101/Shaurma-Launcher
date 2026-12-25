// Package worldparts знає, що сервери Bukkit, Spigot і Paper ділять один світ на три теки:
// world, world_nether (усередині DIM-1) і world_the_end (усередині DIM1).
package worldparts

import (
	"os"
	"path/filepath"
	"strings"
)

// Part — вид супутньої теки.
type Part struct {
	Suffix string
	Dim    string // тека виміру всередині
	ID     string
}

// Parts — усі можливі супутні теки.
var Parts = []Part{
	{"_nether", "DIM-1", "minecraft:the_nether"},
	{"_the_end", "DIM1", "minecraft:the_end"},
}

func isDir(p string) bool {
	st, err := os.Lstat(p)
	return err == nil && st.IsDir()
}

// matches — тека містить лише цей вимір: у справжнього окремого світу є власні регіони в корені.
func (p Part) matches(dir string) bool {
	return isDir(filepath.Join(dir, p.Dim)) && !isDir(filepath.Join(dir, "region"))
}

func isWorld(dir string) bool {
	if _, err := os.Stat(filepath.Join(dir, "level.dat")); err == nil {
		return true
	}
	return isDir(filepath.Join(dir, "region"))
}

// Companions — назви супутніх тек світу, які справді є поруч.
func Companions(root, world string) []string {
	if !isWorld(filepath.Join(root, world)) {
		return nil
	}
	var out []string
	for _, p := range Parts {
		if p.matches(filepath.Join(root, world+p.Suffix)) {
			out = append(out, world+p.Suffix)
		}
	}
	return out
}

// Owner — світ, до якого належить супутня тека; "" — це самостійний світ.
func Owner(root, name string) string {
	for _, p := range Parts {
		base, ok := strings.CutSuffix(name, p.Suffix)
		if ok && base != "" && p.matches(filepath.Join(root, name)) && isWorld(filepath.Join(root, base)) {
			return base
		}
	}
	return ""
}

// Belongs — чи може name бути супутньою текою світу world (лише за назвою).
func Belongs(world, name string) (Part, bool) {
	for _, p := range Parts {
		if name == world+p.Suffix {
			return p, true
		}
	}
	return Part{}, false
}
