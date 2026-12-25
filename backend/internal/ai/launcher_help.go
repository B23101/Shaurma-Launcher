package ai

import "strings"

// uiNames — назви розділів і кнопок українською та англійською за ключами файлів мов інтерфейсу.
var uiNames = map[string][2]string{
	"nav.instances":             {"Мої збірки", "My packs"},
	"nav.servers":               {"Сервери", "Servers"},
	"nav.settings":              {"Налаштування", "Settings"},
	"pack.tab.content":          {"Контент", "Content"},
	"pack.tab.worlds":           {"Світи", "Worlds"},
	"pack.tab.variants":         {"Варіанти", "Variants"},
	"pack.tab.basic":            {"Основне", "General"},
	"pack.tab.perf":             {"Продуктивність", "Performance"},
	"pack.tab.files":            {"Файли", "Files"},
	"pack.tab.health":           {"Діагностика", "Diagnostics"},
	"pack.sandbox":              {"Пісочниця", "Sandbox"},
	"pack.repair":               {"Полагодити", "Repair"},
	"pack.perf.separateJava":    {"Окрема Java для цієї збірки", "Use separate Java for this instance"},
	"mods.addMod":               {"Додати мод", "Add mod"},
	"mods.searchOnline":         {"Шукати моди", "Search mods"},
	"mods.updateAll":            {"Оновити всі", "Update all"},
	"mods.changeVersion":        {"Змінити версію", "Change version"},
	"mods.deps":                 {"Залежності", "Dependencies"},
	"mods.compare":              {"Порівняти збірки", "Compare packs"},
	"mods.backups":              {"Резервні копії", "Backups"},
	"wm.tab.blocks":             {"Блоки", "Blocks"},
	"wm.tab.data":               {"NBT", "NBT"},
	"wm.tab.history":            {"Історія змін", "Change history"},
	"wb.restore":                {"Відновити", "Restore"},
	"settings.tab.javaDefaults": {"Java за замовчуванням", "Java Defaults"},
	"servers.tabs.mods":         {"Моди", "Mods"},
	"servers.tabs.plugins":      {"Плагіни", "Plugins"},
	"servers.tabs.worlds":       {"Світи", "Worlds"},
	"servers.tabs.files":        {"Файли", "Files"},
	"servers.tabs.properties":   {"server.properties", "server.properties"},
	"servers.nav.basic":         {"Основні", "General"},
	"servers.nav.config":        {"Конфігурація", "Configuration"},
}

const packHelp = `Усе нижче — на сторінці збірки в розділі {nav.instances}.
- Моди: вкладка {pack.tab.content}. Там мод вмикають і вимикають перемикачем, видаляють, міняють його версію ({mods.changeVersion}), оновлюють усі разом ({mods.updateAll}), шукають і встановлюють нові ({mods.searchOnline}, {mods.addMod}). {mods.deps} показує, чого модам бракує. {mods.compare} показує різницю з іншою збіркою. {mods.backups} повертає файли модів, які були до оновлення.
- Причини збоїв: вкладка {pack.tab.health}. Вона знаходить відомі проблеми й сама виправляє обрані.
- Пам'ять, аргументи Java та кнопка {pack.repair}: вкладка {pack.tab.perf}. {pack.repair} перевіряє файли гри, бібліотеки й Java та докачує лише пошкоджене.
- Інша версія Java лише для цієї збірки: {pack.tab.perf}, перемикач {pack.perf.separateJava}. Java для всіх збірок: {nav.settings}, {settings.tab.javaDefaults}. Лаунчер сам завантажує потрібну версію.
- Версія Minecraft і завантажувача: вкладка {pack.tab.basic}.
- Світи: вкладка {pack.tab.worlds}. Копію світу повертає {wb.restore}; зламаний блок чи предмет прибирають у {wm.tab.blocks}, дані гравця та файли світу правлять у {wm.tab.data}, а правку скасовує {wm.tab.history}.
- Перевірити підозру без ризику: вкладка {pack.tab.variants} дає окремий набір модів у тій самій збірці, а {pack.sandbox} запускає гру без доступу до особистих файлів.
- Конфіги модів: вкладка {pack.tab.files}, у ній є редактор тексту. Зламаний конфіг можна видалити, мод створить новий.`

const serverHelp = `Усе нижче — на сторінці сервера в розділі {nav.servers}.
- Моди сервера: вкладка {servers.tabs.mods}; плагіни: вкладка {servers.tabs.plugins}. Їх там вмикають, вимикають, видаляють, оновлюють і встановлюють. Мод лише для клієнта (карти, шейдери, меню) на сервері треба вимкнути.
- Пам'ять, Java та аргументи запуску: {servers.nav.config}. Ядро та версію міняють у {servers.nav.basic}.
- Порт, дальність промальовування та інші параметри: вкладка {servers.tabs.properties}.
- Світи сервера: вкладка {servers.tabs.worlds}. Копію світу повертає {wb.restore}; зламаний блок чи предмет прибирають у {wm.tab.blocks}, а правку скасовує {wm.tab.history}.
- Файли сервера, eula.txt і конфіги: вкладка {servers.tabs.files}, у ній є редактор тексту.
- Моди сервера й збірки гравців мають збігатися за версіями: їх порівнює {mods.compare}.`

// launcherHelp — коротка довідка про розділи лаунчера з назвами мовою інтерфейсу.
func launcherHelp(lang string, server bool) string {
	text := packHelp
	if server {
		text = serverHelp
	}
	i := 0
	if lang == "en" {
		i = 1
	}
	pairs := make([]string, 0, len(uiNames)*2)
	for key, names := range uiNames {
		pairs = append(pairs, "{"+key+"}", "«"+names[i]+"»")
	}
	return strings.NewReplacer(pairs...).Replace(text)
}
