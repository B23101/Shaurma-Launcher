package main

import (
	"bytes"
	"shaurma-launcher-backend/internal/imageconvert"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"shaurma-launcher-backend/internal/atomicfile"
	"shaurma-launcher-backend/internal/imagemime"
	"shaurma-launcher-backend/internal/shortcuts"
	"sort"
	"strings"
	"sync"
)

// DesktopShortcut — опис створеного ярлика (для UI-повідомлень і стану).
type DesktopShortcut struct {
	PackID         string `json:"packId"`
	Name           string `json:"name"`
	Path           string `json:"path"`
	Exists         bool   `json:"exists"`
	AccountID      string `json:"accountId,omitempty"`
	AutoJoinServer string `json:"autoJoinServer,omitempty"`
	Mode           string `json:"mode,omitempty"`
}

// shortcutEntry — значення в реєстрі ярликів.
type shortcutEntry struct {
	Path           string `json:"path"`
	AccountID      string `json:"accountId,omitempty"`
	AutoJoinServer string `json:"autoJoinServer,omitempty"`
	IconPath       string `json:"iconPath,omitempty"`
	Exe            string `json:"exe,omitempty"`
	Kind           string `json:"kind,omitempty"`
	Name           string `json:"name,omitempty"` // назва світу для ярлика у світ
}

// shortcutRegistry — мапа packID → shortcutEntry (закодована в JSON) або ім'я чи шлях .lnk.
type shortcutRegistry map[string]string

// encodeShortcutEntry серіалізує запис реєстру (шлях + опції) у значення.
func encodeShortcutEntry(e shortcutEntry) string {
	b, _ := json.Marshal(e)
	return string(b)
}

// decodeShortcutEntry розбирає значення реєстру.
func decodeShortcutEntry(v string) shortcutEntry {
	var e shortcutEntry
	if err := json.Unmarshal([]byte(v), &e); err != nil || e.Path == "" {
		return shortcutEntry{Path: v}
	}
	return e
}

// shortcutsFile повертає шлях до легасі shortcuts.json.
func (a *App) shortcutsFile() string {
	return filepath.Join(a.cfg.Dir(), "shortcuts.json")
}

// loadShortcutRegistry читає реєстр ярликів з shaurma.json (порожня мапа, якщо записів немає — це не помилка).
func (a *App) loadShortcutRegistry() shortcutRegistry {
	if st := a.cfg.Store(); st != nil {
		reg, err := st.LoadShortcuts()
		if err != nil {
			return shortcutRegistry{}
		}
		if reg == nil {
			return shortcutRegistry{}
		}
		return shortcutRegistry(reg)
	}
	data, err := os.ReadFile(a.shortcutsFile())
	if err != nil {
		return shortcutRegistry{}
	}
	var reg shortcutRegistry
	if err := json.Unmarshal(data, &reg); err != nil {
		return shortcutRegistry{}
	}
	if reg == nil {
		return shortcutRegistry{}
	}
	return reg
}

func (a *App) saveShortcutRegistry(reg shortcutRegistry) error {
	if st := a.cfg.Store(); st != nil {
		return st.SaveShortcuts(map[string]string(reg))
	}
	data, err := json.MarshalIndent(reg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(a.shortcutsFile(), data, 0644)
}

// packIconPNG повертає байти PNG-іконки збірки в такому порядку: 1.
func (a *App) packIconPNG(packID string) ([]byte, bool) {
	var preset, color string

	if cp, ok := a.customPacks.Get(packID); ok {
		preset = cp.Icon
		color = cp.Color
		if cp.IconPath != "" {
			iconPath := a.packAssetURL(cp, cp.IconPath)
			if strings.HasPrefix(iconPath, "local-file://") {
				iconPath = localFilePath(iconPath)
			}
			if b, err := os.ReadFile(iconPath); err == nil && len(b) > 0 {
				return b, true
			}
		}
	} else if a.packs != nil {
		if entry, err := a.packs.GetPackByID(packID); err == nil {
			color = entry.Color
			if entry.IconURL != "" {
				if dataURL, err := a.packs.AssetDataURL(entry.IconURL); err == nil {
					if _, b, ok := imagemime.ParseDataURL(dataURL); ok {
						return b, true
					}
				}
			}
		}
	}

	if preset != "" {
		if b, ok := shortcuts.PresetIconToPNG(preset, color, 256); ok {
			return b, true
		}
	}
	return nil, false
}

// shortcutIconsDir — постійна тека .ico іконок ярликів.
func (a *App) shortcutIconsDir() string {
	return filepath.Join(a.cfg.ConfigDir(), "shortcut-icons")
}

// shortcutIconPath — де має лежати .ico збірки.
func (a *App) shortcutIconPath(packID string) string {
	return filepath.Join(a.shortcutIconsDir(), strings.ReplaceAll(packID, ":", "_")+shortcutIconExt)
}

// legacyShortcutIconPath — додаткове місце .ico у теці кешу.
func (a *App) legacyShortcutIconPath(packID string) string {
	return filepath.Join(a.cfg.CacheDir(), "shortcuts", packID+".ico")
}

// removeShortcutIcons прибирає .ico збірки (основне й запасне місце).
func (a *App) removeShortcutIcons(packID string) {
	_ = os.Remove(a.shortcutIconPath(packID))
	_ = os.Remove(a.legacyShortcutIconPath(packID))
}

// existingShortcutIcon повертає шлях до вже наявного .ico збірки (або "").
func (a *App) existingShortcutIcon(packID string) string {
	path := a.shortcutIconPath(packID)
	if st, err := os.Stat(path); err == nil && st.Size() > 0 {
		return path
	}
	legacy := a.legacyShortcutIconPath(packID)
	if b, err := os.ReadFile(legacy); err == nil && len(b) > 0 {
		if err := os.MkdirAll(a.shortcutIconsDir(), 0755); err == nil {
			if atomicfile.WriteFile(path, b, 0o644) == nil {
				return path
			}
		}
	}
	return ""
}

// ensureShortcutIcon готує .ico іконки збірки в постійній теці (shortcutIconsDir).
func (a *App) ensureShortcutIcon(packID string) string {
	if _, world := splitShortcutKey(packID); world != "" {
		return a.worldShortcutIcon(packID)
	}
	if png, ok := a.packIconPNG(packID); ok {
		// Іконка збірки може бути GIF, WebP чи JPG, а ярлик розуміє лише PNG усередині ICO.
		var conv bytes.Buffer
		if imageconvert.ToPNG(bytes.NewReader(png), &conv) == nil {
			png = imageconvert.ResizePNGToFit(conv.Bytes(), 256)
		}
		ico, err := png, error(nil)
		if shortcutIconExt == ".ico" {
			ico, err = shortcuts.PNGToICO(png)
		}
		if err == nil {
			if err := os.MkdirAll(a.shortcutIconsDir(), 0755); err == nil {
				path := a.shortcutIconPath(packID)
				if atomicfile.WriteFile(path, ico, 0o644) == nil {
					return path
				}
			}
		}
	}
	return a.existingShortcutIcon(packID)
}

// shortcutPackName — назва збірки для імені/опису ярлика.
func (a *App) shortcutPackName(packID string) string {
	return a.packDisplayName(packID)
}

// writeShortcutLNK створює/перезаписує .lnk і повертає запис реєстру з тим, що реально прописано (IconPath/Exe).
func (a *App) writeShortcutLNK(lnkPath, name, args, icoPath string) (shortcutEntry, error) {
	exe := execPath()
	iconLocation := exe + ",0"
	if icoPath != "" {
		iconLocation = icoPath + ",0"
	}
	desc := fmt.Sprintf("%s — Shaurma Launcher", name)
	if err := createLNK(lnkPath, exe, args, filepath.Dir(exe), iconLocation, desc); err != nil {
		return shortcutEntry{}, err
	}
	return shortcutEntry{Path: lnkPath, IconPath: icoPath, Exe: exe}, nil
}

// parseShortcutLaunchArgs розбирає аргументи .lnk нашого лаунчера.
func parseShortcutLaunchArgs(args string) (packID string, opts ShortcutOptions, ok bool) {
	f := shortcutArgs(args)
	opts.AccountID, opts.AutoJoinServer = f["--account"], f["--server"]
	if w := f["--world"]; w != "" {
		opts.World = decodeWorldArg(w)
	}
	packID = f["--launch"]
	return packID, opts, packID != ""
}

// discoverShortcuts сам шукає ярлики збірок нашого лаунчера і вносить їх у реєстр.
func (a *App) discoverShortcuts(reg shortcutRegistry) bool {
	exeName := filepath.Base(execPath())
	dirs := map[string]struct{}{}
	add := func(d string, err error) {
		if err == nil && d != "" {
			dirs[filepath.Clean(d)] = struct{}{}
		}
	}
	add(desktopDir())
	add(startMenuDir())
	for _, val := range reg {
		if p := a.resolveShortcutPath(val); p != "" {
			add(filepath.Dir(p), nil)
		}
	}
	changed := false
	for dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, de := range entries {
			if de.IsDir() || !strings.EqualFold(filepath.Ext(de.Name()), shortcutFileExt) {
				continue
			}
			path := filepath.Join(dir, de.Name())
			target, args, err := readShellLink(path)
			if err != nil || !strings.EqualFold(filepath.Base(target), exeName) {
				continue
			}
			pid, opts, ok := parseShortcutLaunchArgs(args)
			if !ok {
				continue
			}
			name := ""
			if opts.World != "" {
				pid = shortcutKey(pid, opts.World)
				name = strings.TrimSuffix(de.Name(), filepath.Ext(de.Name()))
			}
			if val, has := reg[pid]; has {
				cur := a.resolveShortcutEntry(val)
				if _, statErr := os.Stat(cur.Path); statErr == nil {
					continue
				}
				cur.Path = path
				reg[pid] = encodeShortcutEntry(cur)
				changed = true
				continue
			}
			reg[pid] = encodeShortcutEntry(shortcutEntry{
				Path: path, AccountID: opts.AccountID, AutoJoinServer: opts.AutoJoinServer, Name: name,
			})
			changed = true
		}
	}
	return changed
}

// shortcutKind — тип збірки для запису реєстру.
func (a *App) shortcutKind(packID string) string {
	packID, _ = splitShortcutKey(packID)
	if a.isShaurmaRegistered(packID) {
		return "shaurma"
	}
	if info, ok := a.findPack(packID); ok {
		return info.kind()
	}
	return ""
}

// repairShortcuts відновлює іконки й шляхи ярликів збірок; повертає кількість виправлених.
func (a *App) repairShortcuts() int {
	if runtime.GOOS != "windows" {
		return 0
	}
	reg := a.loadShortcutRegistry()
	changed := a.discoverShortcuts(reg)
	if len(reg) == 0 {
		return 0
	}
	exe := execPath()
	repaired := 0
	known := func(id string) bool {
		_, ok := a.findPack(id)
		return ok || a.isShaurmaRegistered(id)
	}
	var packIDs []string
	for _, p := range a.customPacks.List() {
		packIDs = append(packIDs, p.ID)
	}
	rewrite := healShortcutKeys(reg, a.resolveShortcutPath, known, packIDs)
	changed = changed || len(rewrite) > 0
	for pid, val := range reg {
		e := a.resolveShortcutEntry(val)
		if e.Path == "" {
			continue
		}
		if _, err := os.Stat(e.Path); err != nil {
			if dirExists(filepath.Dir(e.Path)) {
				delete(reg, pid)
				a.removeShortcutIcons(pid)
				changed = true
			}
			continue
		}
		kind := e.Kind
		if kind == "" {
			kind = a.shortcutKind(pid)
		}
		if kind == "custom" {
			owner, _ := splitShortcutKey(pid)
			if _, ok := a.customPacks.Get(owner); !ok {
				_ = os.Remove(e.Path)
				delete(reg, pid)
				a.removeShortcutIcons(pid)
				changed = true
				continue
			}
		}
		// Збірки зараз не видно (індекс не завантажився, ID незнайомий) — перезапис стер би її іконку.
		if owner, _ := splitShortcutKey(pid); !known(owner) {
			continue
		}
		args := a.shortcutLaunchArgs(pid, ShortcutOptions{AccountID: e.AccountID, AutoJoinServer: e.AutoJoinServer})
		if _, onDisk, err := readShellLink(e.Path); err == nil && onDisk != args {
			rewrite[pid] = true
		}
		kindChanged := kind != e.Kind
		ico := a.existingShortcutIcon(pid)
		if ico == "" {
			ico = a.ensureShortcutIcon(pid)
		}
		if e.Exe == exe && e.IconPath == ico && !rewrite[pid] {
			if kindChanged {
				e.Kind = kind
				reg[pid] = encodeShortcutEntry(e)
				changed = true
			}
			continue
		}
		ne, err := a.writeShortcutLNK(e.Path, firstNonEmpty(e.Name, a.shortcutPackName(pid)), args, ico)
		if err != nil {
			continue
		}
		ne.AccountID, ne.AutoJoinServer, ne.Kind, ne.Name = e.AccountID, e.AutoJoinServer, kind, e.Name
		reg[pid] = encodeShortcutEntry(ne)
		repaired++
		changed = true
	}
	if changed {
		_ = a.saveShortcutRegistry(reg)
	}
	return repaired
}

// ShortcutOptions — параметри створення ярлика.
type ShortcutOptions struct {
	Name           string `json:"name"`
	Location       string `json:"location"`
	AccountID      string `json:"accountId,omitempty"`
	AutoJoinServer string `json:"autoJoinServer,omitempty"`
	World          string `json:"-"`
}

// CreateDesktopShortcut створює ярлик збірки на робочому столі.
func (a *App) CreateDesktopShortcut(packID string) (DesktopShortcut, error) {
	return a.CreateShortcut(packID, ShortcutOptions{Name: "", Location: "desktop"})
}

// CreateShortcut створює ярлик збірки з гнучкими налаштуваннями (назва + місце).
func (a *App) CreateShortcut(packID string, opts ShortcutOptions) (DesktopShortcut, error) {
	if packID == "" {
		return DesktopShortcut{}, errors.New("порожній packID")
	}
	name := strings.TrimSpace(opts.Name)
	if name == "" {
		name = a.packDisplayName(packID)
	}

	targetDir, err := shortcutTargetDir(opts.Location)
	if err != nil {
		return DesktopShortcut{}, err
	}

	icoPath := a.ensureShortcutIcon(packID)

	lnkName := fileSlug(name)
	if lnkName == "pack" {
		if pid := fileSlug(packID); pid != "pack" && pid != "" {
			lnkName = pid
		}
	}
	lnkName += shortcutFileExt
	lnkPath := filepath.Join(targetDir, lnkName)

	reg := a.loadShortcutRegistry()
	_, world := splitShortcutKey(packID)
	if world != "" {
		lnkPath = a.freeShortcutPath(reg, packID, lnkPath)
	}
	for pid, val := range reg {
		oldPath := a.resolveShortcutPath(val)
		if pid != packID && filepath.Clean(oldPath) == filepath.Clean(lnkPath) {
			_ = os.Remove(oldPath)
			delete(reg, pid)
		}
		if pid == packID && filepath.Clean(oldPath) != filepath.Clean(lnkPath) {
			_ = os.Remove(oldPath)
			delete(reg, pid)
		}
	}

	args := a.shortcutLaunchArgs(packID, opts)
	entry, err := a.writeShortcutLNK(lnkPath, name, args, icoPath)
	if err != nil {
		return DesktopShortcut{}, err
	}
	entry.AccountID, entry.AutoJoinServer = opts.AccountID, opts.AutoJoinServer
	entry.Kind = a.shortcutKind(packID)
	if world != "" {
		entry.Name = name
	}
	reg[packID] = encodeShortcutEntry(entry)
	_ = a.saveShortcutRegistry(reg)

	return DesktopShortcut{
		PackID: packID, Name: name, Path: lnkPath, Exists: true,
		AccountID: opts.AccountID, AutoJoinServer: opts.AutoJoinServer,
	}, nil
}

// shortcutLaunchArgs будує аргументи запуску для ярлика збірки: світ, акаунт, сервер.
func (a *App) shortcutLaunchArgs(packID string, opts ShortcutOptions) string {
	packID, world := splitShortcutKey(packID)
	args := "--launch " + quoteShortcutArg(packID)
	if world != "" {
		args += " --world " + encodeWorldArg(world)
	}
	if opts.AccountID != "" {
		args += " --account " + quoteShortcutArg(opts.AccountID)
	}
	if opts.AutoJoinServer != "" {
		args += " --server " + quoteShortcutArg(opts.AutoJoinServer)
	}
	return args
}

// shortcutTargetDir визначає теку призначення ярлика за Location.
func shortcutTargetDir(location string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(location)) {
	case "", "desktop":
		return desktopDir()
	case "startmenu":
		return startMenuDir()
	default:
		dir := strings.TrimSpace(location)
		if dir == "" {
			return "", errors.New("порожня тека ярлика")
		}
		if err := os.MkdirAll(dir, 0755); err != nil {
			return "", fmt.Errorf("тека ярлика недоступна: %w", err)
		}
		return dir, nil
	}
}

// resolveShortcutPath — registry зберігає повний шлях до .lnk.
func (a *App) resolveShortcutPath(regVal string) string {
	return a.resolveShortcutEntry(regVal).Path
}

func (a *App) resolveShortcutEntry(regVal string) shortcutEntry {
	if regVal == "" {
		return shortcutEntry{}
	}
	e := decodeShortcutEntry(regVal)
	path := e.Path
	if !strings.ContainsAny(path, "\\/") && path != "" {
		desktop, err := desktopDir()
		if err == nil {
			path = filepath.Join(desktop, path)
		}
	}
	e.Path = path
	return e
}

// updateDesktopShortcut оновлює існуючий ярлик збірки при зміні її назви/ іконки.
func (a *App) updateDesktopShortcut(packID string) error {
	reg := a.loadShortcutRegistry()
	oldVal, ok := reg[packID]
	if !ok {
		return nil
	}
	oldEntry := a.resolveShortcutEntry(oldVal)
	oldPath := oldEntry.Path
	oldName := filepath.Base(oldPath)

	if _, err := os.Stat(oldPath); err != nil {
		delete(reg, packID)
		_ = a.saveShortcutRegistry(reg)
		return nil
	}

	name := a.packDisplayName(packID)
	newName := fileSlug(name)
	if newName == "pack" {
		if pid := fileSlug(packID); pid != "pack" && pid != "" {
			newName = pid
		}
	}
	newName += shortcutFileExt
	newPath := filepath.Join(filepath.Dir(oldPath), newName)

	if newName != oldName && newPath != oldPath {
		for pid, val := range reg {
			other := a.resolveShortcutPath(val)
			if pid != packID && filepath.Clean(other) == filepath.Clean(newPath) {
				_ = os.Remove(other)
				delete(reg, pid)
			}
		}
		if err := os.Rename(oldPath, newPath); err != nil {
			newPath = oldPath
			newName = oldName
		}
	}

	icoPath := a.ensureShortcutIcon(packID)
	args := a.shortcutLaunchArgs(packID, ShortcutOptions{
		AccountID: oldEntry.AccountID, AutoJoinServer: oldEntry.AutoJoinServer,
	})
	entry, err := a.writeShortcutLNK(newPath, name, args, icoPath)
	if err != nil {
		return err
	}
	entry.AccountID, entry.AutoJoinServer = oldEntry.AccountID, oldEntry.AutoJoinServer
	entry.Kind = a.shortcutKind(packID)
	reg[packID] = encodeShortcutEntry(entry)
	_ = a.saveShortcutRegistry(reg)
	return nil
}

// renameShortcut переносить ярлик збірки з oldID на newID при зміні ID кастомної збірки (ChangeCustomPackID).
func (a *App) renameShortcut(oldID, newID string) error {
	for key := range a.loadShortcutRegistry() {
		if p, world := splitShortcutKey(key); p == oldID && world != "" {
			if err := a.renameShortcutKey(key, shortcutKey(newID, world)); err != nil {
				return err
			}
		}
	}
	return a.renameShortcutKey(oldID, newID)
}

func (a *App) renameShortcutKey(oldID, newID string) error {
	reg := a.loadShortcutRegistry()
	oldVal, ok := reg[oldID]
	if !ok {
		return nil
	}
	oldEntry := a.resolveShortcutEntry(oldVal)
	oldPath := oldEntry.Path

	if _, err := os.Stat(oldPath); err != nil {
		delete(reg, oldID)
		_ = a.saveShortcutRegistry(reg)
		return nil
	}

	icoPath := a.ensureShortcutIcon(newID)
	args := a.shortcutLaunchArgs(newID, ShortcutOptions{
		AccountID: oldEntry.AccountID, AutoJoinServer: oldEntry.AutoJoinServer,
	})
	entry, err := a.writeShortcutLNK(oldPath, firstNonEmpty(oldEntry.Name, a.shortcutPackName(newID)), args, icoPath)
	if err != nil {
		return err
	}
	entry.AccountID, entry.AutoJoinServer = oldEntry.AccountID, oldEntry.AutoJoinServer
	entry.Kind, entry.Name = a.shortcutKind(newID), oldEntry.Name
	a.removeShortcutIcons(oldID)

	delete(reg, oldID)
	reg[newID] = encodeShortcutEntry(entry)
	return a.saveShortcutRegistry(reg)
}

// RemoveDesktopShortcut видаляє ярлик збірки (робочий стіл, меню «Пуск» чи довільна тека — див. реєстр).
func (a *App) RemoveDesktopShortcut(packID string) error {
	reg := a.loadShortcutRegistry()
	lnkVal, ok := reg[packID]
	if !ok {
		return nil
	}
	lnkPath := a.resolveShortcutPath(lnkVal)
	_ = os.Remove(lnkPath)

	delete(reg, packID)
	_ = a.saveShortcutRegistry(reg)

	a.removeShortcutIcons(packID)
	return nil
}

// HasDesktopShortcut повідомляє, чи існує ярлик цієї збірки.
func (a *App) HasDesktopShortcut(packID string) bool {
	reg := a.loadShortcutRegistry()
	lnkVal, ok := reg[packID]
	if !ok {
		return false
	}
	_, err := os.Stat(a.resolveShortcutPath(lnkVal))
	return err == nil
}

// GetDesktopShortcut повертає стан ярлика збірки.
func (a *App) GetDesktopShortcut(packID string) DesktopShortcut {
	name := a.packDisplayName(packID)
	reg := a.loadShortcutRegistry()
	lnkVal, ok := reg[packID]
	path := ""
	exists := false
	var accID, joinServer string
	if ok {
		e := a.resolveShortcutEntry(lnkVal)
		path = e.Path
		accID = e.AccountID
		joinServer = e.AutoJoinServer
		name = firstNonEmpty(e.Name, name)
		_, err := os.Stat(path)
		exists = err == nil
	}
	return DesktopShortcut{
		PackID: packID, Name: name, Path: path, Exists: exists,
		AccountID: accID, AutoJoinServer: joinServer,
	}
}

// GetAllShortcuts повертає список усіх створених ярликів (для менеджера ярликів у налаштуваннях).
func (a *App) GetAllShortcuts() []DesktopShortcut {
	reg := a.loadShortcutRegistry()
	out := make([]DesktopShortcut, 0, len(reg))
	for pid := range reg {
		sc := a.GetDesktopShortcut(pid)
		if sc.Path == "" {
			continue
		}
		out = append(out, sc)
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

// PendingShortcutLaunch — дані запуску з ярлика: packID + персональні опції ярлика (акаунт, автоприєднання).
type PendingShortcutLaunch struct {
	PackID         string `json:"packId"`
	AccountID      string `json:"accountId,omitempty"`
	AutoJoinServer string `json:"autoJoinServer,omitempty"`
	World          string `json:"world,omitempty"`
	Mode           string `json:"mode,omitempty"`
}

var (
	pendingShortcutLaunch   PendingShortcutLaunch
	pendingShortcutLaunchMu sync.Mutex
)

// setPendingShortcutLaunch запам'ятовує дані запуску з ярлика (packID + опції).
func setPendingShortcutLaunch(p PendingShortcutLaunch) {
	pendingShortcutLaunchMu.Lock()
	pendingShortcutLaunch = p
	pendingShortcutLaunchMu.Unlock()
}

// TakePendingShortcutLaunch повертає і очищає дані запуску, передані через "--launch" (packID + опції ярлика).
func (a *App) TakePendingShortcutLaunch() PendingShortcutLaunch {
	pendingShortcutLaunchMu.Lock()
	defer pendingShortcutLaunchMu.Unlock()
	p := pendingShortcutLaunch
	pendingShortcutLaunch = PendingShortcutLaunch{}
	return p
}
