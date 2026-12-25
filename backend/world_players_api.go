package main

import (
	"archive/zip"
	"crypto/md5"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"shaurma-launcher-backend/internal/blockinfo"
	"shaurma-launcher-backend/internal/worldedit"
)

// Гравці й біоми світу: ніки, основні параметри, переміщення.

func normUUID(s string) string { return strings.ToLower(strings.ReplaceAll(s, "-", "")) }

// offlineUUID — той самий UUID, який гра дає неліцензійному гравцеві.
func offlineUUID(name string) string {
	h := md5.Sum([]byte("OfflinePlayer:" + name))
	h[6] = h[6]&0x0f | 0x30
	h[8] = h[8]&0x3f | 0x80
	return fmt.Sprintf("%x", h)
}

// playerNames — UUID -> нік: акаунти лаунчера та кеші гри чи сервера.
func (a *App) playerNames(kind, id string) map[string]string {
	out := map[string]string{}
	var dir string
	if kind == worldKindServer {
		if srv, err := a.srvAPI.Store().Get(id); err == nil {
			dir = srv.Dir
		}
	} else {
		dir = a.gameDir(id)
	}
	if dir != "" {
		// Forge: {uuid: нік}
		var forge map[string]string
		if raw, err := os.ReadFile(filepath.Join(dir, "usernamecache.json")); err == nil && json.Unmarshal(raw, &forge) == nil {
			for u, n := range forge {
				out[normUUID(u)] = n
			}
		}
		for _, file := range []string{"whitelist.json", "ops.json", "usercache.json"} {
			var list []struct {
				UUID string `json:"uuid"`
				Name string `json:"name"`
			}
			if raw, err := os.ReadFile(filepath.Join(dir, file)); err == nil && json.Unmarshal(raw, &list) == nil {
				for _, p := range list {
					if p.Name != "" {
						out[normUUID(p.UUID)] = p.Name
					}
				}
			}
		}
	}
	// Світ могли перенести з іншої збірки чи сервера: їхні кеші ніків теж підходять.
	var others []string
	for _, p := range a.customPacks.List() {
		others = append(others, a.gameDir(p.ID))
	}
	for _, s := range a.srvAPI.Store().LoadAll() {
		others = append(others, s.Dir)
	}
	for _, d := range others {
		var forge map[string]string
		if raw, err := os.ReadFile(filepath.Join(d, "usernamecache.json")); err == nil && json.Unmarshal(raw, &forge) == nil {
			for u, n := range forge {
				if out[normUUID(u)] == "" {
					out[normUUID(u)] = n
				}
			}
		}
		var list []struct {
			UUID string `json:"uuid"`
			Name string `json:"name"`
		}
		if raw, err := os.ReadFile(filepath.Join(d, "usercache.json")); err == nil && json.Unmarshal(raw, &list) == nil {
			for _, p := range list {
				if out[normUUID(p.UUID)] == "" {
					out[normUUID(p.UUID)] = p.Name
				}
			}
		}
	}
	for _, acc := range a.cfg.GetAccounts() {
		out[normUUID(acc.UUID)] = acc.Username
		out[offlineUUID(acc.Username)] = acc.Username
	}
	return out
}

func (a *App) worldPlayers(kind, id string, w worldedit.World) []WorldMapPlayer {
	names := a.playerNames(kind, id)
	out := []WorldMapPlayer{}
	for _, p := range w.Players() {
		name := names[normUUID(p.UUID)]
		if name == "" {
			name = p.Known
		}
		out = append(out, WorldMapPlayer{Name: name, UUID: p.UUID, File: p.File, Dim: p.Dim, X: p.X, Y: p.Y, Z: p.Z})
	}
	return out
}

// WorldPlayers — гравці світу з ніками.
func (a *App) WorldPlayers(kind, id, world string) ([]WorldMapPlayer, error) {
	_, w, err := a.worldFor(kind, id, world)
	if err != nil {
		return nil, err
	}
	return a.worldPlayers(kind, id, w), nil
}

// GetWorldPlayer — основні параметри гравця.
func (a *App) GetWorldPlayer(kind, id, world, file string) ([]worldedit.Field, error) {
	_, w, err := a.worldFor(kind, id, world)
	if err != nil {
		return nil, err
	}
	return w.PlayerSettings(file)
}

// SaveWorldPlayer зберігає змінені параметри гравця.
func (a *App) SaveWorldPlayer(kind, id, world, file, name string, changes map[string]string, backup bool) (WorldEditResult, error) {
	return a.editWorld(kind, id, world, backup, worldEditNote{Op: "player", Args: map[string]string{"name": name}},
		func(w worldedit.World, s *worldedit.Stage) error { return w.SavePlayer(s, file, changes) })
}

// WorldInventory — речі гравця з назвами й картинками.
type WorldInventory struct {
	worldedit.Inventory
	About    map[string]blockinfo.Item `json:"about"`
	Icons    map[string]string         `json:"icons"`
	Enchants map[string]string         `json:"enchants"`
}

// GetWorldInventory — інвентар, одягнене та скриня Краю гравця.
func (a *App) GetWorldInventory(kind, id, world, file, lang string) (WorldInventory, error) {
	_, w, err := a.worldFor(kind, id, world)
	if err != nil {
		return WorldInventory{}, err
	}
	inv, err := w.Inventory(file)
	if err != nil {
		return WorldInventory{}, err
	}
	out := WorldInventory{Inventory: inv, Icons: map[string]string{}, Enchants: map[string]string{}}
	var ids []string
	cat, _ := a.blockCatalog(kind, id)
	texts := cat.Texts(uiLang(lang), "enchantment.")
	for _, it := range inv.Items {
		if !slices.Contains(ids, it.ID) {
			ids = append(ids, it.ID)
		}
		for e := range it.Enchants {
			ns, path, _ := strings.Cut(e, ":")
			if s := texts["enchantment."+ns+"."+path]; s != "" {
				out.Enchants[e] = s
			}
		}
	}
	out.About = cat.Items(ids, uiLang(lang))
	for k, png := range cat.ItemIcons(ids) {
		out.Icons[k] = pngDataURL(png)
	}
	return out, nil
}

// WorldInventoryEdit — нове розташування предметів: місце -> де предмет лежав. Решта предметів видаляється.
type WorldInventoryEdit struct {
	Kind   string            `json:"kind"`
	ID     string            `json:"id"`
	World  string            `json:"world"`
	File   string            `json:"file"`
	Name   string            `json:"name"`
	Rev    string            `json:"rev"`
	Layout map[string]string `json:"layout"`
	Backup bool              `json:"backup"`
}

// SaveWorldInventory зберігає переставлені й видалені предмети.
func (a *App) SaveWorldInventory(q WorldInventoryEdit) (WorldEditResult, error) {
	return a.editWorld(q.Kind, q.ID, q.World, q.Backup, worldEditNote{Op: "player-items", Args: map[string]string{"name": q.Name}},
		func(w worldedit.World, s *worldedit.Stage) error { return w.SaveInventory(s, q.File, q.Rev, q.Layout) })
}

// DeleteWorldPlayer видаляє дані гравця; stats — разом із досягненнями та статистикою.
func (a *App) DeleteWorldPlayer(kind, id, world, file, name string, stats, backup bool) (WorldEditResult, error) {
	return a.editWorld(kind, id, world, backup, worldEditNote{Op: "player-delete", Args: map[string]string{"name": name}},
		func(w worldedit.World, s *worldedit.Stage) error { return w.DeletePlayer(s, file, stats) })
}

// WorldPlayerMove — куди переставити гравця.
type WorldPlayerMove struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	World string `json:"world"`
	File  string `json:"file"`
	Name  string `json:"name"`
	Dim   string `json:"dim"`
	X     int    `json:"x"`
	Z     int    `json:"z"`
}

// WorldPlayerMoved — підсумок переміщення.
type WorldPlayerMoved struct {
	UndoID string `json:"undoId"`
	Y      int    `json:"y"`
}

// Блоки, крізь які гравець проходить. Звірка з моделлю окремо ловить решту рослин і дрібниць модів.
var passThrough = []string{"water", "lava", "bubble_column", "grass", "short_grass", "tall_grass", "fern", "large_fern", "seagrass", "tall_seagrass", "kelp", "kelp_plant", "fire", "soul_fire"}

var thinButSolid = []string{"glass", "fence", "wall", "bars", "pane", "door", "chain", "bed", "chest", "anvil", "ladder", "scaffolding"}

// MoveWorldPlayer переставляє гравця на найвищий твердий блок у точці x, z.
func (a *App) MoveWorldPlayer(q WorldPlayerMove) (WorldPlayerMoved, error) {
	cat, _ := a.blockCatalog(q.Kind, q.ID)
	solid := func(names []string) []bool {
		cat.Prepare(names)
		out := make([]bool, len(names))
		for i, n := range names {
			ns, path, _ := strings.Cut(n, ":")
			switch {
			case strings.HasSuffix(n, "air"):
			case ns == "minecraft" && slices.Contains(passThrough, path):
			default:
				look, known := cat.Look(n)
				out[i] = !known || !look.Thin || slices.ContainsFunc(thinButSolid, func(s string) bool { return strings.Contains(path, s) })
			}
		}
		return out
	}
	var y int
	res, err := a.editWorld(q.Kind, q.ID, q.World, false, worldEditNote{Op: "player-move", Args: map[string]string{"name": q.Name, "x": fmt.Sprint(q.X), "z": fmt.Sprint(q.Z)}},
		func(w worldedit.World, s *worldedit.Stage) error {
			d, err := w.Dim(q.Dim)
			if err != nil {
				return err
			}
			y, err = w.MovePlayer(s, q.File, d, q.X, q.Z, solid)
			return err
		})
	return WorldPlayerMoved{res.UndoID, y}, err
}

// WorldsInUse — у яких світах власника зараз хтось грає (гра тримає session.lock).
func (a *App) WorldsInUse(kind, id string) []string {
	out := []string{}
	t, err := a.worldTargetFor(kind, id)
	if err != nil {
		return out
	}
	entries, _ := os.ReadDir(t.Root)
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") && worldedit.InUse(filepath.Join(t.Root, e.Name())) {
			out = append(out, e.Name())
		}
	}
	return out
}

// WorldState — чи можна змінювати світ і чи є в ньому гравець.
type WorldState struct {
	Busy   bool `json:"busy"`
	Inside bool `json:"inside"`
}

// GetWorldState — легка перевірка для відкритої сторінки світу.
func (a *App) GetWorldState(kind, id, world string) WorldState {
	_, w, err := a.worldFor(kind, id, world)
	if err != nil {
		return WorldState{}
	}
	return WorldState{Busy: a.worldFree(kind, id, w) != nil, Inside: worldedit.InUse(w.Dir)}
}

// WorldBiome — біом, який можна поставити.
type WorldBiome struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Mod   string `json:"mod,omitempty"`
}

// datapackBiomes — біоми з датапаків самого світу (тека або zip).
func datapackBiomes(world string) []string {
	var out []string
	add := func(path string) {
		rest, ok := strings.CutPrefix(path, "data/")
		ns, p, _ := strings.Cut(rest, "/")
		name, isBiome := strings.CutPrefix(p, "worldgen/biome/")
		name, isJSON := strings.CutSuffix(name, ".json")
		if ok && isBiome && isJSON {
			out = append(out, ns+":"+name)
		}
	}
	root := filepath.Join(world, "datapacks")
	packs, _ := os.ReadDir(root)
	for _, p := range packs {
		full := filepath.Join(root, p.Name())
		if p.IsDir() {
			files, _ := filepath.Glob(filepath.Join(full, "data", "*", "worldgen", "biome", "*.json"))
			for _, f := range files {
				if rel, err := filepath.Rel(full, f); err == nil {
					add(filepath.ToSlash(rel))
				}
			}
		} else if zr, err := zip.OpenReader(full); err == nil {
			for _, f := range zr.File {
				add(f.Name)
			}
			_ = zr.Close()
		}
	}
	return out
}

func (a *App) biomeIDs(kind, id, world string) []string {
	cat, _ := a.blockCatalog(kind, id)
	ids := cat.Biomes()
	if _, w, err := a.worldFor(kind, id, world); err == nil {
		ids = append(ids, datapackBiomes(w.Dir)...)
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

func (a *App) knownBiome(kind, id, world, biome string) bool {
	return slices.Contains(a.biomeIDs(kind, id, world), biome)
}

// WorldBiomes — біоми гри, модів і датапаків.
func (a *App) WorldBiomes(kind, id, world, lang string) ([]WorldBiome, error) {
	ids := a.biomeIDs(kind, id, world)
	if len(ids) == 0 {
		return nil, errors.New("біомів не знайдено")
	}
	cat, _ := a.blockCatalog(kind, id)
	texts := cat.Texts(uiLang(lang), "biome.")
	out := make([]WorldBiome, len(ids))
	for i, b := range ids {
		ns, path, _ := strings.Cut(b, ":")
		title := texts["biome."+ns+"."+strings.ReplaceAll(path, "/", ".")]
		if title == "" {
			title = strings.ReplaceAll(path, "_", " ")
		}
		out[i] = WorldBiome{ID: b, Title: title}
		if ns != "minecraft" {
			out[i].Mod = ns
		}
	}
	slices.SortStableFunc(out, func(x, y WorldBiome) int { return strings.Compare(x.Title, y.Title) })
	return out, nil
}
