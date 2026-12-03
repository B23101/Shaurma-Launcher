// Package mcoptions — читання та запис options.txt Minecraft (налаштування гри «за замовчуванням»).
package mcoptions

// soundCategories — ванільні категорії звуку, які лаунчер показує/редагує.
func soundCategories() []string {
	return []string{
		"master", "music", "record", "weather", "block",
		"hostile", "neutral", "player", "ambient", "voice",
	}
}

// bindKeys — ванільні прив'язки клавіш (ключі без префікса "key_").
func bindKeys() []string {
	return []string{
		"key.attack", "key.use", "key.forward", "key.back",
		"key.left", "key.right", "key.jump", "key.sneak",
		"key.sprint", "key.inventory", "key.swapOffhand", "key.drop",
		"key.chat", "key.command", "key.playerlist", "key.pickItem",
		"key.screenshot", "key.togglePerspective", "key.fullscreen",
		"key.spectatorOutlines", "key.smoothCamera", "key.advancements",
		"key.saveToolbarActivator", "key.loadToolbarActivator",
		"key.hotbar.1", "key.hotbar.2", "key.hotbar.3", "key.hotbar.4",
		"key.hotbar.5", "key.hotbar.6", "key.hotbar.7", "key.hotbar.8",
		"key.hotbar.9",
	}
}

// VisibleKeys повертає всі ключі options.txt.
func VisibleKeys() []string {
	keys := []string{
		"lang", "guiScale",
		"fullscreen", "enableVsync", "maxFps",
		"autoJump", "mouseSensitivity", "invertYMouse",
		"fov", "darkMojangStudiosBackground",
	}
	for _, cat := range soundCategories() {
		keys = append(keys, "soundCategory_"+cat)
	}
	for _, b := range bindKeys() {
		keys = append(keys, "key_"+b)
	}
	return keys
}
