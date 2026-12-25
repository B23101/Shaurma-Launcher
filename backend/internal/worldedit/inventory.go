package worldedit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"shaurma-launcher-backend/internal/nbt"
)

// Речі гравця. Предмети переставляються цілими записами: дані модів усередині лишаються недоторканими.
// Назви місць: "0".."35" — інвентар, "head", "chest", "legs", "feet", "offhand" — одягнене, "e0".. — скриня Краю.

// Item — предмет у слоті.
type Item struct {
	Slot  string `json:"slot"`
	ID    string `json:"id"`
	Count int64  `json:"count"`
	// Custom — назва, яку предметові дали на ковадлі.
	Custom   string         `json:"custom,omitempty"`
	Damage   int64          `json:"damage,omitempty"`
	Enchants map[string]int `json:"enchants,omitempty"`
	// Inside — скільки предметів лежить усередині (шалкер, рюкзак).
	Inside int `json:"inside,omitempty"`
}

// Inventory — речі гравця. Rev змінюється разом із ними: правка старого вигляду відхиляється.
type Inventory struct {
	Rev   string `json:"rev"`
	Items []Item `json:"items"`
	// Ender — скільки місць у скрині Краю: деякі моди її збільшують.
	Ender int `json:"ender"`
	// Other — предмети в місцях, яких гра без модів не знає; вони лишаються як є.
	Other int `json:"other"`
}

var wornSlots = map[int64]string{100: "feet", 101: "legs", 102: "chest", 103: "head", -106: "offhand"}

const enderSize = 27

func slotKey(ender bool, n int64) string {
	switch {
	case ender && n&255 < 216:
		return "e" + itoa(n&255)
	case ender:
	case n >= 0 && n < 36:
		return itoa(n)
	default:
		return wornSlots[n]
	}
	return ""
}

func isWorn(slot string) bool {
	for _, s := range wornSlots {
		if s == slot {
			return true
		}
	}
	return false
}

// wearsApart — одягнене лежить окремо від інвентаря (з 1.21.5).
func wearsApart(c *nbt.Compound) bool {
	ver, _ := c.Int("DataVersion")
	return ver >= verRespawnBox || c.Has("equipment")
}

type stored struct {
	items  map[string]*nbt.Compound
	order  []string
	extras map[string][]any // предмети невідомих місць, за списком
}

func storedItems(c *nbt.Compound) stored {
	s := stored{items: map[string]*nbt.Compound{}, extras: map[string][]any{}}
	add := func(slot string, it *nbt.Compound) bool {
		if slot == "" || s.items[slot] != nil || it.Get("id") == nil {
			return false
		}
		s.items[slot] = it
		s.order = append(s.order, slot)
		return true
	}
	if box := c.Compound("equipment"); box != nil {
		for _, e := range box.Entries {
			if it, ok := e.Value.(*nbt.Compound); ok && isWorn(e.Name) {
				add(e.Name, it)
			}
		}
	}
	for _, list := range []string{"Inventory", "EnderItems"} {
		for _, it := range c.List(list).Compounds() {
			n, ok := it.Int("Slot")
			if !ok || !add(slotKey(list == "EnderItems", n), it) {
				s.extras[list] = append(s.extras[list], it)
			}
		}
	}
	return s
}

func (s stored) rev() string {
	h := sha256.New()
	for _, slot := range s.order {
		b, err := nbt.Encode(&nbt.Root{Compound: s.items[slot]})
		if err != nil {
			return ""
		}
		h.Write([]byte(slot + "\x00"))
		h.Write(b)
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// plainText — видимий текст назви: рядок, JSON або запис із частин.
func plainText(v any) string {
	switch x := v.(type) {
	case nbt.String:
		s := x.UTF8()
		var j any
		if strings.HasPrefix(s, "{") || strings.HasPrefix(s, "[") || strings.HasPrefix(s, `"`) {
			if json.Unmarshal([]byte(s), &j) == nil {
				return plainText(j)
			}
		}
		return s
	case string:
		return x
	case []any:
		out := ""
		for _, p := range x {
			out += plainText(p)
		}
		return out
	case map[string]any:
		return plainText(x["text"]) + plainText(x["extra"])
	case *nbt.List:
		return plainText(x.Items)
	case *nbt.Compound:
		return plainText(x.Get("text")) + plainText(x.Get("extra"))
	}
	return ""
}

func describe(slot string, it *nbt.Compound) Item {
	out := Item{Slot: slot, ID: it.Str("id"), Count: 1}
	if n, ok := it.Int("id"); ok {
		out.ID = "#" + itoa(n) // до 1.8 замість назви стоїть номер
	}
	for _, k := range []string{"count", "Count"} {
		if n, ok := it.Int(k); ok {
			out.Count = n
		}
	}
	enchant := func(id string, lvl int64) {
		if id == "" {
			return
		}
		if out.Enchants == nil {
			out.Enchants = map[string]int{}
		}
		if !strings.Contains(id, ":") {
			id = "minecraft:" + id
		}
		out.Enchants[id] = int(lvl)
	}
	if tag := it.Compound("tag"); tag != nil {
		out.Damage, _ = tag.Int("Damage")
		out.Custom = plainText(tag.Compound("display").Get("Name"))
		for _, k := range []string{"Enchantments", "StoredEnchantments"} {
			for _, e := range tag.List(k).Compounds() {
				lvl, _ := e.Int("lvl")
				enchant(e.Str("id"), lvl)
			}
		}
		out.Inside = len(tag.Compound("BlockEntityTag").List("Items").Compounds())
	}
	if parts := it.Compound("components"); parts != nil {
		out.Damage, _ = parts.Int("minecraft:damage")
		out.Custom = plainText(parts.Get("minecraft:custom_name"))
		for _, k := range []string{"minecraft:enchantments", "minecraft:stored_enchantments"} {
			c := parts.Compound(k)
			if l := c.Compound("levels"); l != nil {
				c = l
			}
			if c == nil {
				continue
			}
			for _, e := range c.Entries {
				if lvl, ok := nbt.ToInt(e.Value); ok {
					enchant(e.Name, lvl)
				}
			}
		}
		out.Inside = len(parts.List("minecraft:container").Compounds())
	}
	if len([]rune(out.Custom)) > 120 {
		out.Custom = string([]rune(out.Custom)[:120])
	}
	return out
}

// Inventory — речі гравця з файлу rel.
func (w World) Inventory(rel string) (Inventory, error) {
	docs, err := w.playerDocs(rel)
	if err != nil {
		return Inventory{}, err
	}
	s := storedItems(docs[len(docs)-1].data)
	out := Inventory{Rev: s.rev(), Items: []Item{}, Ender: enderSize, Other: len(s.extras["Inventory"]) + len(s.extras["EnderItems"])}
	for _, slot := range s.order {
		out.Items = append(out.Items, describe(slot, s.items[slot]))
		if n, ok := strings.CutPrefix(slot, "e"); ok {
			if i, err := strconv.Atoi(n); err == nil {
				out.Ender = max(out.Ender, (i/9+1)*9)
			}
		}
	}
	return out, nil
}

var errStale = errors.New("речі гравця вже змінились: відкрийте інвентар ще раз")

// SaveInventory розкладає предмети: layout — нове місце -> де предмет лежить зараз. Чого в layout немає, те видаляється.
func (w World) SaveInventory(s *Stage, rel, rev string, layout map[string]string) error {
	docs, err := w.playerDocs(rel)
	if err != nil {
		return err
	}
	have := storedItems(docs[len(docs)-1].data)
	if have.rev() != rev {
		return errStale
	}
	used := map[string]bool{}
	for to, from := range layout {
		if have.items[from] == nil || used[from] {
			return errStale
		}
		used[from] = true
		if n, ok := strings.CutPrefix(to, "e"); ok {
			if i, err := strconv.Atoi(n); err != nil || i < 0 || i >= 216 {
				return errors.New("такого місця немає: " + to)
			}
		} else if i, err := strconv.Atoi(to); !isWorn(to) && (err != nil || i < 0 || i >= 36) {
			return errors.New("такого місця немає: " + to)
		}
	}
	for _, p := range docs {
		// У кожного запису свої предмети невідомих місць: вони лишаються.
		playerData{p.data}.setItems(have.items, layout, storedItems(p.data).extras)
	}
	return putPlayers(s, docs)
}

type playerData struct{ *nbt.Compound }

func (c playerData) setItems(items map[string]*nbt.Compound, layout map[string]string, extras map[string][]any) {
	apart := wearsApart(c.Compound)
	lists := map[string][]any{}
	worn := map[string]*nbt.Compound{}
	put := func(list, to string, n int64) {
		from, ok := layout[to]
		if !ok {
			return
		}
		src := items[from]
		it := &nbt.Compound{Entries: append([]nbt.Entry(nil), src.Entries...)}
		if list == "" {
			it.Delete("Slot")
			worn[to] = it
			return
		}
		it.Set("Slot", int8(n))
		lists[list] = append(lists[list], it)
	}
	for n := range int64(36) {
		put("Inventory", itoa(n), n)
	}
	for _, n := range []int64{100, 101, 102, 103, -106} {
		if apart {
			put("", wornSlots[n], n)
		} else {
			put("Inventory", wornSlots[n], n)
		}
	}
	for n := range int64(216) {
		put("EnderItems", "e"+itoa(n), n)
	}
	for _, name := range []string{"Inventory", "EnderItems"} {
		l := &nbt.List{Items: append(lists[name], extras[name]...)}
		if len(l.Items) > 0 {
			l.Elem = nbt.TagCompound
		}
		c.Set(name, l)
	}
	if !apart {
		return
	}
	box := c.Compound.Compound("equipment")
	if box == nil {
		box = &nbt.Compound{}
	}
	for _, slot := range wornSlots {
		if worn[slot] == nil {
			box.Delete(slot)
		} else {
			box.Set(slot, worn[slot])
		}
	}
	c.Set("equipment", box)
}

// DeletePlayer прибирає дані гравця; stats — разом із досягненнями та статистикою. Наступного разу він зайде як новий.
func (w World) DeletePlayer(s *Stage, rel string, stats bool) error {
	docs, err := w.playerDocs(rel)
	if err != nil {
		return err
	}
	var gone []string
	for _, p := range docs {
		if p.rel != fileLevel {
			gone = append(gone, p.rel, p.rel+"_old")
			continue
		}
		p.doc.Root.Compound.Compound("Data").Delete("Player")
		if err := s.Put(p.rel, p.doc); err != nil {
			return err
		}
	}
	if uuid, ok := strings.CutSuffix(path.Base(rel), ".dat"); stats && ok && rel != fileLevel {
		root := ""
		if path.Dir(rel) == "players/data" {
			root = "players"
		}
		gone = append(gone, path.Join(root, "advancements", uuid+".json"), path.Join(root, "stats", uuid+".json"))
	}
	for _, f := range gone {
		if _, err := os.Lstat(filepath.Join(w.Dir, filepath.FromSlash(f))); err != nil {
			continue
		}
		if err := s.put(f, nil); err != nil {
			return err
		}
	}
	return nil
}
