package packsync

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"shaurma-launcher-backend/internal/mcoptions"
)

// optionKeys — налаштування гри, які мають той самий зміст у всіх версіях. Активні ресурспаки, розмір вікна,
// останній сервер і службові позначки сюди навмисно не входять: вони належать окремій збірці.
var optionKeys = func() map[string]bool {
	m := map[string]bool{}
	for _, k := range strings.Fields(`lang guiScale fullscreen enableVsync maxFps fov fovEffectScale gamma renderDistance simulationDistance
		entityDistanceScale entityShadows particles mipmapLevels biomeBlendRadius ao graphicsMode graphicsPreset fancyGraphics renderClouds clouds
		cloudStatus cloudRange bobView screenEffectScale glintSpeed glintStrength darknessEffectScale attackIndicator autosaveIndicator
		autoJump toggleCrouch toggleSprint mouseSensitivity invertYMouse invertXMouse mouseWheelSensitivity rawMouseInput discrete_mouse_scroll
		touchscreen allowCursorChanges operatorItemsTab autoSuggestions chatVisibility chatOpacity chatLineSpacing textBackgroundOpacity
		backgroundForChatOnly chatScale chatWidth chatHeightFocused chatHeightUnfocused chatDelay chatColors chatLinks chatLinksPrompt
		chatPreview reducedDebugInfo narrator narratorHotkey showSubtitles directionalAudio soundDevice musicToast musicFrequency
		darkMojangStudiosBackground hideLightningFlashes hideSplashTexts highContrast highContrastBlockOutline menuBackgroundBlurriness
		notificationDisplayTime damageTiltStrength panoramaScrollSpeed mainHand hideMatchedNames onlyShowSecureChat syncChunkWrites
		prioritizeChunkUpdates rotateWithMinecart sprintWindow realmsNotifications allowServerListing japaneseGlyphVariants forceUnicodeFont`) {
		m[k] = true
	}
	return m
}()

func syncedOption(k string) bool {
	return optionKeys[k] || strings.HasPrefix(k, "soundCategory_") || strings.HasPrefix(k, "modelPart_")
}

var mcVer = regexp.MustCompile(`^(\d+)\.(\d+)(?:\.(\d+))?`)

// atLeast — чи версія гри не старіша за вказану. Снапшоти й незнайомі формати вважаються новими.
func atLeast(mc string, major, minor, patch int) bool {
	m := mcVer.FindStringSubmatch(strings.TrimSpace(mc))
	if m == nil {
		return true
	}
	have := [3]int{}
	for i := range have {
		have[i], _ = strconv.Atoi(m[i+1])
	}
	want := [3]int{major, minor, patch}
	for i := range have {
		if have[i] != want[i] {
			return have[i] > want[i]
		}
	}
	return true
}

// shape — форма запису значення. Версії гри міняли формат (true → 1 → "fancy"), тож значення переноситься
// лише туди, де форма збігається: інакше гра скинула б увесь рядок або файл.
func shape(v string) byte {
	switch {
	case v == "true" || v == "false":
		return 'b'
	case strings.HasPrefix(v, `"`):
		return 'q'
	}
	if _, err := strconv.ParseFloat(v, 64); err == nil {
		return 'n'
	}
	return 's'
}

func legacyKeys(mc string) bool { return !atLeast(mc, 1, 13, 0) }

// keyToShared зводить клавішу до сучасного запису (key.keyboard.w).
func keyToShared(v, mc string) (string, bool) {
	if !legacyKeys(mc) {
		return v, strings.HasPrefix(v, "key.") || strings.HasPrefix(v, "scancode.")
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return "", false
	}
	if n >= -100 && n < 0 {
		switch n {
		case -100:
			return "key.mouse.left", true
		case -99:
			return "key.mouse.right", true
		case -98:
			return "key.mouse.middle", true
		}
		return "key.mouse." + strconv.Itoa(n+101), true
	}
	name, ok := lwjglKeys[n]
	return name, ok
}

// keyFromShared записує клавішу так, як її розуміє версія гри.
func keyFromShared(v, mc string) (string, bool) {
	if !legacyKeys(mc) {
		return v, true
	}
	// Модифікатори Forge (key.keyboard.x:CONTROL) у старих версіях записувались інакше — такі не переносимо.
	switch v {
	case "key.mouse.left":
		return "-100", true
	case "key.mouse.right":
		return "-99", true
	case "key.mouse.middle":
		return "-98", true
	}
	if s, ok := strings.CutPrefix(v, "key.mouse."); ok {
		n, err := strconv.Atoi(s)
		return strconv.Itoa(n - 101), err == nil && n > 3
	}
	n, ok := lwjglCodes[v]
	return strconv.Itoa(n), ok
}

func langFor(v, mc string) string {
	base, region, ok := strings.Cut(v, "_")
	if ok && !atLeast(mc, 1, 11, 0) {
		return strings.ToLower(base) + "_" + strings.ToUpper(region)
	}
	return strings.ToLower(v)
}

func optionsPath(p Pack) string { return filepath.Join(p.GameDir, "options.txt") }

// readOptions повертає налаштування і клавіші збірки в спільному записі. nil — файлу ще немає.
func readOptions(p Pack) (opts, keys values, err error) {
	m, err := mcoptions.ParseFile(optionsPath(p))
	if os.IsNotExist(err) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	opts, keys = values{}, values{}
	for k, v := range m {
		if name, ok := strings.CutPrefix(k, "key_"); ok {
			if s, ok := keyToShared(v, p.MC); ok {
				keys[name] = s
			}
		} else if syncedOption(k) {
			if k == "lang" {
				v = strings.ToLower(v)
			}
			opts[k] = v
		}
	}
	return opts, keys, nil
}

// writeOptions записує лише ті спільні значення, які ця версія гри зрозуміє. Решта файлу не змінюється.
func writeOptions(p Pack, opts, keys values) (bool, error) {
	path := optionsPath(p)
	m, err := mcoptions.ParseFile(path)
	fresh := os.IsNotExist(err)
	if err != nil && !fresh {
		return false, err
	}
	if fresh {
		if !atLeast(p.MC, 1, 13, 0) {
			return false, nil // старі версії створюють файл самі; спільне отримають наступного разу
		}
		m = map[string]string{"version": "3465"}
	}
	changed := false
	set := func(k, v string) {
		if m[k] != v {
			m[k], changed = v, true
		}
	}
	for k, v := range opts {
		if k == "lang" {
			v = langFor(v, p.MC)
		}
		cur, has := m[k]
		if has && shape(cur) != shape(v) {
			continue
		}
		if !has && (!fresh || !universal[k] && !strings.HasPrefix(k, "soundCategory_")) {
			continue
		}
		set(k, v)
	}
	for k, v := range keys {
		s, ok := keyFromShared(v, p.MC)
		if _, has := m["key_"+k]; ok && (has || !legacyKeys(p.MC)) {
			set("key_"+k, s)
		}
	}
	if !changed {
		return false, nil
	}
	return true, mcoptions.WriteFile(path, m)
}

// universal — ключі, які можна записати в ще порожній options.txt будь-якої версії від 1.13.
var universal = map[string]bool{"lang": true, "guiScale": true, "fullscreen": true, "enableVsync": true, "maxFps": true, "fov": true,
	"gamma": true, "renderDistance": true, "bobView": true, "autoJump": true, "mouseSensitivity": true, "invertYMouse": true}

var lwjglKeys, lwjglCodes = func() (map[int]string, map[string]int) {
	names := map[int]string{0: "unknown", 1: "escape", 12: "minus", 13: "equal", 14: "backspace", 15: "tab", 26: "left.bracket", 27: "right.bracket",
		28: "enter", 29: "left.control", 39: "semicolon", 40: "apostrophe", 41: "grave.accent", 42: "left.shift", 43: "backslash", 51: "comma",
		52: "period", 53: "slash", 54: "right.shift", 55: "keypad.multiply", 56: "left.alt", 57: "space", 58: "caps.lock", 69: "num.lock",
		70: "scroll.lock", 71: "keypad.7", 72: "keypad.8", 73: "keypad.9", 74: "keypad.subtract", 75: "keypad.4", 76: "keypad.5", 77: "keypad.6",
		78: "keypad.add", 79: "keypad.1", 80: "keypad.2", 81: "keypad.3", 82: "keypad.0", 83: "keypad.decimal", 87: "f11", 88: "f12", 100: "f13",
		101: "f14", 102: "f15", 141: "keypad.equal", 156: "keypad.enter", 157: "right.control", 181: "keypad.divide", 183: "print.screen",
		184: "right.alt", 197: "pause", 199: "home", 200: "up", 201: "page.up", 203: "left", 205: "right", 207: "end", 208: "down",
		209: "page.down", 210: "insert", 211: "delete", 219: "left.win", 220: "right.win"}
	row := func(from int, chars string) {
		for i, c := range chars {
			names[from+i] = string(c)
		}
	}
	row(2, "1234567890")
	row(16, "qwertyuiop")
	row(30, "asdfghjkl")
	row(44, "zxcvbnm")
	for i := 0; i < 10; i++ {
		names[59+i] = "f" + strconv.Itoa(i+1)
	}
	keys, codes := map[int]string{}, map[string]int{}
	for n, s := range names {
		keys[n] = "key.keyboard." + s
		codes[keys[n]] = n
	}
	return keys, codes
}()
