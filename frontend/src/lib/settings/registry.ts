// registry.ts — єдине джерело правди про структуру налаштувань: • які є розділи і як вони згруповані в меню.

export type SectionId =
  | 'general' | 'appearance' | 'notifications' | 'account'
  | 'game' | 'java' | 'defaults' | 'console'
  | 'downloads' | 'privacy' | 'aiagent'
  | 'folders' | 'storage' | 'cloud' | 'about'

export interface SectionDef {
  id: SectionId
  icon: string
  titleKey: string
  descKey: string
  groupId: string
}

export interface NavGroup {
  id: string
  titleKey: string
  sections: SectionDef[]
}

const sec = (id: SectionId, icon: string, groupId: string): SectionDef => ({
  id, icon, groupId, titleKey: `st.s.${id}`, descKey: `st.s.${id}.d`,
})

export const navGroups: NavGroup[] = [
  {
    id: 'launcher', titleKey: 'st.nav.launcher',
    sections: [
      sec('general', 'ti-adjustments', 'launcher'),
      sec('appearance', 'ti-palette', 'launcher'),
      sec('notifications', 'ti-bell', 'launcher'),
      sec('account', 'ti-user-circle', 'launcher'),
    ],
  },
  {
    id: 'minecraft', titleKey: 'st.nav.minecraft',
    sections: [
      sec('game', 'ti-device-gamepad-2', 'minecraft'),
      sec('java', 'ti-coffee', 'minecraft'),
      sec('defaults', 'ti-sparkles', 'minecraft'),
      sec('console', 'ti-terminal-2', 'minecraft'),
    ],
  },
  {
    id: 'online', titleKey: 'st.nav.online',
    sections: [
      sec('downloads', 'ti-download', 'online'),
      sec('privacy', 'ti-shield-lock', 'online'),
      sec('aiagent', 'ti-robot', 'online'),
    ],
  },
  {
    id: 'data', titleKey: 'st.nav.data',
    sections: [
      sec('folders', 'ti-folder', 'data'),
      sec('storage', 'ti-database', 'data'),
      sec('cloud', 'ti-cloud', 'data'),
      sec('about', 'ti-info-circle', 'data'),
    ],
  },
]

export const settingsSections: SectionDef[] = navGroups.flatMap((g) => g.sections)
export const settingsSectionIds: string[] = settingsSections.map((s) => s.id)
export const settingsSectionById: Record<string, SectionDef> =
  Object.fromEntries(settingsSections.map((s) => [s.id, s]))

const legacySections: Record<string, SectionId> = {
  window: 'general',
  autopacks: 'defaults',
  performance: 'java',
  shortcuts: 'folders',
  curseforge: 'downloads',
}
export function normalizeSectionId(id: string | undefined | null): SectionId {
  if (!id) return 'general'
  if (settingsSectionById[id]) return id as SectionId
  return legacySections[id] ?? 'general'
}

export interface SearchItem {
  id: string
  section: SectionId
  card: string
  kw?: string
  os?: string // лише для цієї ОС (runtime.GOOS), напр. 'linux'
}

const I = (section: SectionId, card: string, entries: Array<string | [string, string]>): SearchItem[] =>
  entries.map((e) => (typeof e === 'string' ? { id: e, section, card } : { id: e[0], section, card, kw: e[1] }))

export const searchItems: SearchItem[] = [
  ...I('general', 'language', [['language', 'language мова інтерфейсу english українська'], ['x:importLang', 'переклад json своя мова']]),
  ...I('general', 'updates', [['autoUpdate', 'update оновлення'], ['updateChannel', 'beta бета стабільний stable канал']]),
  ...I('general', 'startup', [['startupMode', 'автозапуск автозавантаження startup windows система трей tray']]),
  ...I('general', 'window', [['closeAction', 'закрити хрестик close tray трей вихід'], ['minimizeAction', 'згорнути minimize трей панель завдань']]),

  ...I('appearance', 'theme', [
    ['x:theme', 'тема theme темна світла dark light oled система'],
    ['x:accent', 'акцент колір accent color градієнт'],
    ['uiScale', 'масштаб інтерфейсу розмір зум zoom scale ui більше менше'],
  ]),
  ...I('appearance', 'customTheme', [
    ['themeCustomBg', 'фон background колір власна тема custom'],
    ['themeCustomCard', 'картки cards панелі колір'],
    ['themeCustomText', 'текст text колір'],
    ['x:customTheme', 'власна тема бічна панель рамки скруглення тіні радіус border radius shadow sidebar тонке налаштування'],
  ]),
  ...I('appearance', 'font', [['font', 'шрифт font typeface'], ['fontPath', 'ttf otf файл шрифту'], ['x:fontsFolder', 'тека шрифтів fonts folder']]),
  ...I('appearance', 'sidebar', [
    ['sidebarOnlyPinned', 'закріплені pinned бічна панель сайдбар'],
    ['x:sidebarScale', 'розмір масштаб scale сайдбар'],
    ['x:sidebarWidth', 'ширина width сайдбар'],
    ['x:sidebarHideCreate', 'кнопка створити збірку сховати прибрати сайдбар hide create button'],
    ['x:sidebarHideSwitch', 'перемикач типів шаурма кастомні сховати прибрати сайдбар hide type switch'],
    ['sidebarAnimAlways', 'gif іконки анімація сайдбар'],
    ['pinnedServersCompact', 'сервери закріплені компактні'],
  ]),
  ...I('appearance', 'pages', [['packBannerFull', 'банер збірки на всю ширину'], ['x:contentView', 'вигляд карток каталог список сітка grid']]),
  ...I('appearance', 'winter', [
    ['winterMode', 'зима сніг сніжинки новий рік свято winter snow'],
    ['x:winterDates', 'дати сезон сніг зима winter dates'],
  ]),
  ...I('appearance', 'motion', [
    ['animationsEnabled', 'анімації animations ефекти'],
    ['performanceMode', 'слабкий пк продуктивність розмиття blur'],
    ['inactiveWindowMode', 'неактивне вікно заморожування пауза анімацій фокус фон freeze inactive background'],
    ['lowMemoryMode', 'економія пам\'яті оперативна пам\'ять low memory'],
    ['hardwareAcceleration', 'gpu апаратне прискорення'],
  ]),

  ...I('notifications', 'notify', [
    ['notifyEnabled', 'повідомлення чат друзі трей toast'],
    ['notifyDurationSec', 'тривалість секунди час показу'],
    ['notifyDnd', 'dnd не турбувати тиша'],
    ['chatMuteAll', 'чат mute вимкнути чат'],
    ['notifyProfileActivity', 'профіль коментар реакція сповіщення'],
    ['notifyFriendServers', 'сервери друзів запустив зупинив сповіщення відкрив'],
    ['notifyRemoteControl', 'віддалене керування мій сервер друг запускає сповіщення'],
  ]),

  ...I('account', 'accounts', [['x:accounts', 'акаунти microsoft офлайн нік вхід вийти account']]),
  ...I('account', 'profile', [['x:profile', 'профіль шаурми shaurma id нік статистика']]),

  ...I('game', 'window', [
    ['fullscreen', 'повний екран fullscreen'],
    ['windowWidth', 'розмір вікна ширина шаблон 1280 1920 width resolution роздільна'],
    ['windowHeight', 'висота вікна height resolution роздільна'],
  ]),
  ...I('game', 'whilePlaying', [
    ['gameLaunchAction', 'згорнути лаунчер під час гри'],
    ['gameLaunchDelaySec', 'затримка згортання'],
    ['gameExitAction', 'після закриття гри показати лаунчер'],
    ['restoreOnCrash', 'краш крах впала показати'],
  ]),
  ...I('game', 'confirm', [
    ['confirmOnStop', 'зупинка гри підтвердження kill'],
    ['showRamWarnings', 'ram оперативна пам\'ять попередження'],
    ['tempModsDeleteByDefault', 'тимчасові моди видалення'],
  ]),
  ...I('game', 'serverChecks', [
    ['showServerWarnings', 'сервер запуск перевірка порт eula'],
    ['serverWarnIgnoreRam', 'сервер ram брак пам\'яті'],
    ['serverWarnIgnoreJava', 'сервер java версія'],
    ['serverWarnIgnoreDisk', 'сервер диск місце'],
    ['serverWarnIgnoreCrash', 'сервер краш минулий запуск'],
  ]),
  ...I('game', 'playtime', [
    ['recordGameTime', 'playtime ігровий час рахувати'],
    ['showGameTime', 'час під збірками'],
    ['showGameTimeOnPage', 'час на сторінці збірки'],
    ['showSessionTime', 'сесія поточна'],
    ['showTotalGameTime', 'загальний час'],
    ['gameTimeInHours', 'години hours'],
  ]),

  ...I('java', 'memory', [['maxRAM', 'ram оперативка оперативна пам\'ять memory xmx гб mb']]),
  ...I('java', 'jvm', [
    ['javaProvider', 'провайдер java adoptium temurin zulu azul mojang jre jdk'],
    ['javaArgs', 'jvm аргументи java args xmx флаги'],
  ]),
  ...I('java', 'gpu', [['useDedicatedGPU', 'gpu відеокарта nvidia amd ноутбук дискретна']]),
  ...I('java', 'linux', [
    ['useGameMode', 'gamemode feral linux продуктивність'],
    ['useMangoHud', 'mangohud fps оверлей linux'],
    ['useZink', 'zink vulkan opengl mesa linux'],
    ['useSystemGLFW', 'glfw wayland системна бібліотека linux'],
    ['useSystemOpenAL', 'openal звук системна бібліотека linux'],
  ]).map((it) => ({ ...it, os: 'linux' })),
  ...I('java', 'profiling', [
    ['visualVMPath', 'visualvm профілювання profiler лаги jvm'],
    ['jprofilerPath', 'jprofiler профілювання profiler лаги jvm'],
  ]),
  ...I('java', 'commands', [
    ['preLaunchCommand', 'команда перед запуском pre-launch'],
    ['wrapperCommand', 'wrapper обгортка optirun gamemode'],
    ['postExitCommand', 'команда після виходу post-exit'],
    ['envVars', 'змінні середовища env environment'],
  ]),

  ...I('defaults', 'newPacks', [['autoDownloadAfterCreate', 'завантажувати одразу створення імпорт']]),
  ...I('defaults', 'defaultServers', [['x:defaultServers', 'сервери за замовчуванням нові збірки servers default версії діапазон']]),
  ...I('defaults', 'mcOptions', [['x:mcOptions', 'options.txt мова звук клавіші керування fov fps sensitivity чутливість гучність']]),
  ...I('defaults', 'autopacks', [['x:autopacks', 'auto-vanilla auto-snapshot снапшот реліз автоматичні']]),
  ...I('defaults', 'import', [['x:import', 'prism multimc gdlauncher modrinth curseforge atlauncher ftb technic міграція імпорт інші лаунчери']]),

  ...I('console', 'show', [
    ['showConsoleOnLaunch', 'консоль при запуску'],
    ['showConsoleOnCrash', 'консоль при краху'],
    ['showConsoleOnClose', 'консоль після закриття'],
  ]),
  ...I('console', 'look', [
    ['consoleFontFamily', 'шрифт консолі mono'],
    ['consoleFontMode', 'шрифт info warn error'],
    ['consoleFontSize', 'розмір тексту консолі'],
    ['consoleWrap', 'перенесення рядків wrap'],
    ['consoleMaxLines', 'максимум рядків буфер'],
    ['consoleInfoColor', 'колір звичайних повідомлень info'],
    ['consoleWarnColor', 'колір попереджень warn'],
    ['consoleErrorColor', 'колір помилок error'],
  ]),
  ...I('console', 'logs', [['saveLogs', 'журнал логи latest.log']]),
  ...I('console', 'crash', [
    ['disableAutoRepair', 'діагностика крах автоаналіз auto repair'],
    ['consoleAI', 'ші ai gemini аналіз збою'],
    ['consoleAIKey', 'gemini api ключ key'],
  ]),

  ...I('downloads', 'speed', [
    ['maxConcurrentDownloads', 'одночасні завантаження швидкість потоки'],
    ['maxRetries', 'повтори помилка retry'],
    ['httpTimeoutSec', 'таймаут timeout очікування'],
  ]),
  ...I('console', 'installLog', [['x:installLog', 'журнал встановлень помилка завантаження повторити звіт підтримка install log report retry']]),
  ...I('downloads', 'mods', [
    ['allowAlphaBetaModUpdates', 'alpha beta оновлення модів'],
    ['useModrinthForBlocked', 'заблоковані моди curseforge modrinth'],
    ['disableModSuggestions', 'рекомендації модів підказки'],
  ]),
  ...I('downloads', 'curseforge', [['curseForgeApiKey', 'curseforge api ключ key']]),
  ...I('downloads', 'proxy', [
    ['proxyMode', 'проксі proxy socks socks5 http мережа vpn'],
    ['proxyHost', 'проксі адреса host сервер'],
    ['proxyPort', 'проксі порт port'],
    ['proxyUser', 'проксі логін користувач user'],
    ['proxyPassword', 'проксі пароль password'],
  ]),

  ...I('privacy', 'modSafety', [
    ['warnUnknownFiles', 'невідомі файли моди підозрілі вірус попередження безпека unknown files warning'],
    ['x:trustedMods', 'довірені моди теки проєктів свої моди gradle build libs trusted'],
    ['sandboxMode', 'пісочниця sandbox ізоляція захист віруси appcontainer bubblewrap'],
    ['sandboxNetwork', 'пісочниця інтернет мережа sandbox network'],
    ['sandboxDownloads', 'пісочниця завантаження downloads'],
    ['sandboxDocuments', 'пісочниця документи documents'],
    ['sandboxFolders', 'пісочниця теки доступ folders'],
  ]),
  ...I('privacy', 'skins', [['disableSkins', 'скіни офлайн skins'], ['disableMojangSkinFallback', 'скіни mojang']]),
  ...I('privacy', 'p2p', [['disableP2P', 'p2p lan через інтернет мережа гра з друзями']]),
  ...I('privacy', 'discord', [
    ['discordRpcEnabled', 'discord rich presence присутність'],
    ['discordRPCDetails', 'discord перший рядок'],
    ['discordRPCState', 'discord другий рядок'],
  ]),
  ...I('privacy', 'cloud', [['disableCloudPlaytime', 'хмара ігровий час резервна копія cloud']]),

  ...I('folders', 'folders', [['x:folders', 'теки шляхи папка збірок кешу логів java каталог']]),
  ...I('folders', 'shortcuts', [['x:shortcuts', 'ярлики робочий стіл пуск shortcut']]),

  ...I('aiagent', 'aiConnection', [
    ['x:aiEnable', 'ai agent mcp claude cursor ші агент нейромережа увімкнути вимкнути підключення сервер'],
    ['x:aiCommand', 'claude code команда термінал mcp add підключити'],
    ['x:aiConfig', 'json mcp.json claude desktop cursor конфіг'],
    ['x:aiToken', 'токен пароль доступ bearer новий перегенерувати безпека'],
  ]),
  ...I('aiagent', 'aiPerms', [
    ['x:aiEditPolicy', 'зміни моїх даних копія оригінал редагувати поточну питати підтвердження безпека захист політика'],
    ['x:aiPreset', 'набір прав лише читання безпечний повний пресет дозволи permissions'],
    ['x:aiPermMods', 'моди контент шейдери ресурспаки текстури датапаки shaders resourcepacks datapacks встановлювати оновлювати вимикати відкат міграція mods modrinth curseforge'],
    ['x:aiPermBuildSettings', 'ram java аргументи jvm пресет графіки активний шейдер iris ресурспак options.txt конфіги автовхід автовиправлення налаштування збірок'],
    ['x:aiPermCreate', 'створення збірок копія дублювати модпак нова збірка'],
    ['x:aiPermDeleteOwn', 'видалення видаляти власні збірки агента прибрати'],
    ['x:aiPermStyle', 'оформлення назва опис колір іконка сортування закріплення папки порядок збірок стиль'],
    ['x:aiPermLaunch', 'запуск запускати зупиняти гру тест у світі world test краш'],
    ['x:aiPermWorlds', 'зміни у світах блоки гравці параметри world edit'],
    ['x:aiPermSnapshots', 'знімки світів бекап резервна копія світ снапшот'],
    ['x:aiPermServers', 'сервери проксі velocity paper команди консоль server мережа'],
    ['x:aiPermGameControl', 'керування грою скріншот клавіші миша камера чат fps гра бот агент game control screenshot'],
    ['x:aiPermLauncherSettings', 'налаштування лаунчера глобальні java аргументи завантажити java'],
  ]),
  ...I('aiagent', 'aiAsk', [
    ['x:aiAskBulk', 'питати масові зміни оновлення всіх модів міграція модпак підтвердження'],
    ['x:aiAskServerCreate', 'питати створення сервера eula копія сервера підтвердження'],
    ['x:aiAskDelete', 'питати видалення збірки підтвердження'],
    ['x:aiAskLauncherSettings', 'питати налаштування лаунчера java підтвердження'],
    ['x:aiAskGameControl', 'питати керування грою скріншоти клавіші миша чат один раз за сеанс підтвердження'],
    ['x:aiAskLaunch', 'питати запуск гри тест у світі підтвердження'],
    ['x:aiAskCommands', 'питати команди консолі сервера чат підтвердження'],
    ['x:aiAskCreateBuild', 'питати створення нової збірки підтвердження'],
  ]),
  ...I('aiagent', 'aiBehavior', [
    ['x:aiIndicator', 'плашка індикатор куток що робить агент показувати'],
    ['x:aiLock', 'блокування збірки секунди тайм-аут редагування lock'],
    ['x:aiPort', 'порт сервер mcp 47615 адреса'],
  ]),

  ...I('cloud', 'cloud', [['x:cloud', 'хмара google диск drive cloud синхронізація відправити збірку на інший пк резервна копія']]),
  ...I('storage', 'usage', [['x:storageUsage', 'місце на диску кеш очистити розмір']]),
  ...I('storage', 'worldCopies', [['x:worldCopies', 'копії світів бекап backup тека світ відновити']]),
  ...I('storage', 'storagePacks', [['x:storagePacks', 'встановлені збірки розмір видалити']]),
  ...I('storage', 'cleanup', [
    ['x:cleanup', 'очищення зайві версії java бібліотеки асети сироти'],
    ['cleanupAfterPackDelete', 'видалення збірки авто очищення версії'],
    ['hashOldPacks', 'хешувати моди старих збірок дедуплікація хеш місце диск'],
  ]),

  ...I('about', 'app', [['x:version', 'версія version система архітектура'], ['x:updatesCheck', 'перевірити оновлення update']]),
  ...I('about', 'help', [['x:bug', 'баг помилка github issues'], ['x:community', 'discord спільнота підтримка'], ['x:donate', 'донат donatello підтримати розробку'], ['x:errorLog', 'журнал помилок mclo.gs логи лаунчера']]),
]

// i18n-ключ назви елемента.
export const labelKeyOf = (id: string) => (id.startsWith('x:') ? `st.x.${id.slice(2)}` : `st.k.${id}`)
// i18n-ключ підказки (може не існувати — перевіряйте через hasText).
export const hintKeyOf = (id: string) => (id.startsWith('x:') ? `st.x.${id.slice(2)}.d` : `st.k.${id}.d`)
export const cardKeyOf = (card: string) => `st.c.${card}`

const norm = (s: string) =>
  s.toLowerCase().replace(/[’ʼ'`]/g, '').replace(/ё/g, 'е').replace(/\s+/g, ' ').trim()

export interface SearchHit extends SearchItem {
  score: number
}

// Шукає налаштування за назвою, підказкою, назвою картки/розділу та синонімами.
export function searchSettings(query: string, t: (k: string) => string, limit = 12): SearchHit[] {
  const tokens = norm(query).split(' ').filter(Boolean)
  if (!tokens.length) return []
  const out: SearchHit[] = []
  const platform = typeof document !== 'undefined' ? document.documentElement.getAttribute('data-platform') ?? '' : ''
  searchItems.forEach((it, idx) => {
    if (it.os && it.os !== platform) return
    const label = norm(t(labelKeyOf(it.id)))
    const hintRaw = t(hintKeyOf(it.id))
    const hint = hintRaw === hintKeyOf(it.id) ? '' : norm(hintRaw)
    const where = norm(`${t(cardKeyOf(it.card))} ${t(`st.s.${it.section}`)}`)
    const kw = norm(`${it.kw ?? ''} ${it.id}`)
    let score = 0
    for (const tok of tokens) {
      let s = 0
      if (label.startsWith(tok)) s = 10
      else if (label.split(' ').some((w) => w.startsWith(tok))) s = 8
      else if (label.includes(tok)) s = 5
      else if (kw.split(' ').some((w) => w.startsWith(tok))) s = 4
      else if (kw.includes(tok)) s = 2.5
      else if (hint.includes(tok)) s = 2
      else if (where.includes(tok)) s = 1
      if (s === 0) return
      score += s
    }
    out.push({ ...it, score: score - idx / 10000 })
  })
  return out.sort((a, b) => b.score - a.score).slice(0, limit)
}

// Прокручує сторінку до елемента з `data-setting-key=id` і коротко підсвічує його.
export function revealSetting(id: string, tries = 60): void {
  const el = document.querySelector<HTMLElement>(`[data-setting-key="${CSS.escape(id)}"]`)
  if (el && el.getClientRects().length > 0) {
    el.scrollIntoView({ block: 'center', behavior: 'smooth' })
    el.classList.remove('st-flash')
    void el.offsetWidth
    el.classList.add('st-flash')
    window.setTimeout(() => el.classList.remove('st-flash'), 2400)
    return
  }
  if (tries <= 0) return
  requestAnimationFrame(() => revealSetting(id, tries - 1))
}
