export interface Instance {
  id: string
  name: string
  loader: string
  mcVersion: string
  loaderVersion: string
  icon: string
  color: string
  type: string
  status: string
  downloaded: number
  totalBytes: number
  isShaurma: boolean
  gameDir: string
}

export interface Account {
  id: string
  username: string
  type: string
  uuid: string
  isLicensed: boolean
  isShaurmaSkinAccount?: boolean
  licensedNickMine?: boolean
  xblToken?: string
  xblUHS?: string
  gamertag?: string
  xboxUserID?: string
}

export interface Settings {
  language: string
  accent: string
  accentCustom: string
  accentCustom2?: string
  accentCustomMode?: string
  theme: string
  uiScale?: number
  inactiveWindowMode?: string
  performanceMode?: boolean
  presenceMode?: string
  animationsEnabled: boolean
  sidebarAnimAlways?: boolean
  pinnedServersCompact?: boolean
  packBannerFull?: boolean
  lowMemoryMode?: boolean
  winterMode?: boolean
  winterStart?: string // «ММ-ДД»
  winterEnd?: string
  font: string
  fontPath: string
  sidebarWidth: number
  sidebarScale: number
  sidebarOnlyPinned: boolean
  sidebarCollapsed?: boolean
  sidebarHideCreate?: string
  sidebarHideSwitch?: string
  themeCustomBg: string
  themeCustomCard: string
  themeCustomText: string
  themeCustomExtra?: string
  autoUpdate: boolean
  updateChannel: string
  lastUpdateCheck?: string
  showConsole: boolean
  saveLogs: boolean
  instanceDir: string
  javaPath: string
  javaProvider?: string
  maxRAM: number
  javaArgs: string
  activeAccountId: string

  consoleMaxLines: number
  consoleInfoColor: string
  consoleWarnColor: string
  consoleErrorColor: string
  consoleWrap: boolean
  consoleFontSize: number
  consoleFontFamily: string
  consoleFontMode: string
  consoleInfoFont: string
  consoleWarnFont: string
  consoleErrorFont: string
  consoleFontPath: string
  consoleAI: boolean
  consoleAIKey: string
  showConsoleOnLaunch: boolean
  showConsoleOnCrash: boolean
  showConsoleOnClose: boolean
  disableAutoRepair: boolean

  maxConcurrentDownloads: number
  maxRetries: number
  httpTimeoutSec: number
  proxyMode?: 'system' | 'none' | 'http' | 'socks5'
  proxyHost?: string
  proxyPort?: number
  proxyUser?: string
  proxyPassword?: string
  useGameMode?: boolean
  useMangoHud?: boolean
  useZink?: boolean
  useSystemGLFW?: boolean
  useSystemOpenAL?: boolean
  visualVMPath?: string
  jprofilerPath?: string

  preLaunchCommand: string
  wrapperCommand: string
  postExitCommand: string
  envVars: string

  fullscreen: boolean
  windowWidth: number
  windowHeight: number
  startupMode: 'never' | 'window' | 'background'
  closeAction: 'quit' | 'tray'
  minimizeAction: 'taskbar' | 'tray'
  gameLaunchAction: 'keep' | 'minimize' | 'tray'
  gameLaunchDelaySec: number
  gameExitAction: 'restore' | 'stay' | 'quit'
  restoreOnCrash: boolean
  confirmOnStop: boolean
  warnUnknownFiles?: boolean
  sandboxMode?: 'never' | 'unknown' | 'always'
  sandboxNetwork?: boolean
  sandboxDownloads?: boolean
  sandboxDocuments?: boolean
  sandboxFolders?: string

  showRamWarnings: boolean
  showServerWarnings: boolean
  serverWarnIgnoreRam: boolean
  serverWarnIgnoreJava: boolean
  serverWarnIgnoreDisk: boolean
  serverWarnIgnoreCrash: boolean

  showGameTime: boolean
  recordGameTime: boolean
  showTotalGameTime: boolean
  gameTimeInHours: boolean
  showSessionTime: boolean
  showGameTimeOnPage: boolean
  tempModsDeleteByDefault: boolean

  discordRpcEnabled: boolean
  discordRPCDetails: string
  discordRPCState: string

  cleanupAfterPackDelete: boolean
  hashOldPacks?: boolean

  xboxOnlineNotify?: boolean

  disableSkins?: boolean
  disableMojangSkinFallback?: boolean
  disableP2P?: boolean
  disableCloudPlaytime?: boolean

  notifyEnabled?: boolean
  notifyDurationSec?: number
  notifyDnd?: boolean
  notifyProfileActivity?: boolean
  notifyFriendServers?: boolean
  notifyRemoteControl?: boolean
}

export interface FolderPaths {
  baseDir: string
  installations: string
  java: string
  cache: string
  logs: string
  config: string
  installationsCustom: string
  javaCustom: string
  cacheCustom: string
  logsCustom: string
  defaultBaseDir: string
}

// FontFile — один шрифт із теки шрифтів лаунчера (<dataDir>/fonts).
export interface FontFile {
  name: string
  path: string
}

export interface StorageEntry {
  name: string
  path: string
  bytes: number
}

export interface StorageInfo {
  entries: StorageEntry[]
  totalBytes: number
  freeDiskMB: number
}

export interface StoragePackEntry {
  id: string
  name: string
  bytes: number
  iconUrl: string
  icon: string
  color: string
}

// Один встановлений мажор Java в теці лаунчера (рядок модалки аналізу): номер, розмір на диску і чи потрібен він хоч одній.
export interface JavaMajorInfo {
  major: number
  bytes: number
  used: boolean
}

// Java, встановлена лаунчером, і версії, яких не потребує жодна збірка.
export interface UnusedJavaInfo {
  installed: JavaMajorInfo[]
  unused: number[]
  totalBytes: number
}

export interface StorageVersionEntry {
  id: string
  type: string
  bytes: number
  used: boolean
  inherit?: string
}

export interface StorageVersionsInfo {
  installed: StorageVersionEntry[]
  unused: string[]
  totalBytes: number
  autoDelete: boolean
  librariesMB: number
  assetsMB: number
}

export interface StorageLibrariesInfo {
  usedPaths: number
  orphanFiles: number
  orphanBytes: number
  usedBytes: number
  scanDone: boolean
  error?: string
  removedFiles: number
  removedBytes: number
}

export interface StorageAssetsInfo {
  usedObjects: number
  orphanObjects: number
  orphanBytes: number
  removed: number
  removedBytes: number
  scanDone: boolean
  error?: string
}

export interface StorageSuggestion {
  id: string
  name: string
  iconUrl: string
  icon: string
  color: string
  bytes: number
  playSeconds: number
  recommended: boolean
}

export interface SystemInfo {
  cpuCount: number
  totalRAMMB: number
  freeDiskMB: number
  os?: string
  arch?: string
  platform?: string
}

export interface JavaStatus {
  installed: boolean
  dir: string
  exePath: string
  version: string
}

export interface SettingOption {
  value: string
  label: string
  desc?: string
  icon?: string
}

// Умова показу налаштування (SettingDef.showIf): settings[key] ∈ in (або ∉, якщо not).
export interface SettingCond {
  key: string
  in: string[]
  not?: boolean
}

// Налаштування гри «за замовчуванням» (options.txt) — те, що лаунчер застосовує до нових збірок.
export interface MinecraftDefaults {
  enabled: boolean
  language: string
  guiScale: number
  soundLevels: Record<string, number>
  keyBindings: Record<string, string>
  fullscreen: boolean
  enableVsync: boolean
  maxFps: number
  autoJump: boolean
  mouseSensitivity: number
  invertYMouse: boolean
  fov: number
  darkMojangStudiosBackground: boolean
}

// Знімок options.txt збірки для розділу «Гра» на сторінці збірки.
export interface PackOptionsView {
  exists: boolean
  options: Record<string, string>
  path: string
}

// Справжній (з lang-файлу мода) підпис бінда клавіші, повернутий App.GetKeyBindLabels — див. backend/internal/mods/manager.go.
export interface KeyBindLabel {
  bind: string
  modId: string
  modName: string
  label: string
  category?: string
}

export interface SettingDef {
  key: string
  type: string
  group: string
  label: string
  desc: string
  default: any
  options?: SettingOption[]
  min?: number
  max?: number
  step?: number
  placeholder?: string
  action?: string
  multiline?: boolean
  showIf?: SettingCond[]
}

export interface SetupProgress {
  step: number
  instanceDir: string
  javaPath: string
  language: string
  accent: string
  maxRAM: number
  javaArgs: string
}

export interface DownloadProgress {
  instanceId: string
  fileName: string
  downloaded: number
  total: number
  speed: number
  percent: number
}

export interface BrowserEntry {
  id: string
  name: string
  type: string
  version: string
  loader: string
  mcVersion: string
  description: string
  downloads: number
  followers: number
  likes: number
  iconUrl: string
  bannerUrl?: string
  source: string
  projectId: string
  author: string
  categories: string[]
  loaders: string[]
  dateCreated: string
  dateModified: string
  compatibilityUnconfirmed?: boolean
  compatibilityChecking?: boolean
}

// Подія browser:compat: результат фонової перевірки сумісності одного проєкту з каталогу.
export interface BrowserCompatEvent {
  source: string
  projectId: string
  compatible: boolean
  unconfirmed: boolean
}

// Стан оновлення лаунчера (App.GetLauncherUpdate, подія launcher:update).
export interface LauncherUpdateView {
  state: '' | 'available' | 'downloading' | 'ready' | 'failed'
  version?: string
  current: string
  size?: number
  percent: number
  error?: string
  updatedFrom?: string
}

export interface UpdateInfo {
  available: boolean
  version: string
  downloadUrl: string
  changelogUrl: string
  isCritical: boolean
}


// BrowserProjectDetail — опис проєкту для сторінки модпаку (джерело Modrinth або CurseForge — поля уніфіковані бекендом).
export interface BrowserProjectDisclosure {
  type: string
  uses?: string[]
  note?: string
  consent?: string
  data_collected?: string[]
  features?: string[]
  interactions?: string[]
  sources?: { label: string; link?: string; note?: string }[]
}

export interface BrowserProjectDetail {
  disclosures?: BrowserProjectDisclosure[]
  source: string
  projectId: string
  slug: string
  projectType: string
  name: string
  description: string
  body: string
  iconUrl: string
  downloads: number
  followers: number
  categories: string[]
  mcVersions: string[]
  loaders: string[]
  gallery: BrowserGalleryImage[]
  projectUrl: string
  published: string
  updated: string
  licenseId: string
  licenseName: string
  licenseUrl: string
  clientSide: string
  serverSide: string
  issuesUrl: string
  sourceUrl: string
  discordUrl: string
  wikiUrl: string
  author: string
  authorId?: string
  authorAvatar?: string
  authorUrl?: string
  creators?: BrowserCreator[] | null
}

export interface BrowserCreator {
  id: string
  name: string
  avatar: string
  role: string
  isOwner: boolean
  isOrg: boolean
  url: string
}

// BrowserTranslation — результат ШІ-перекладу сторінки проєкту (Groq).
export interface BrowserTranslation {
  lang: string
  description: string
  body: string
  fromCache: boolean
  created: string
}

// BrowserReview — AI-відгук про проєкт (аналіз + веб-пошук).
export interface BrowserReview {
  lang: string
  review: string
  sources: string[]
  fromCache: boolean
  created: string
}

// BrowserAuthor — профіль автора/організації для сторінки автора (аватар, біо, дата реєстрації + усі його проєкти).
export interface BrowserAuthor {
  source: string
  authorId: string
  username: string
  name: string
  avatar: string
  bio: string
  role: string
  created: string
  isOrg: boolean
  hasProfile: boolean
  profileUrl: string
}

export interface BrowserGalleryImage {
  url: string
  rawUrl?: string
  title: string
  description?: string
  created?: string
  featured?: boolean
}

// BrowserVersionView — версія проєкту (сторінка модпаку / «Оновити з джерела»).
export interface BrowserVersionView {
  id: string
  name: string
  versionNumber: string
  versionType: string
  gameVersions: string[]
  loaders: string[]
  environment?: string
  datePublished: string
  downloads?: number
  changelog: string
  fileName: string
  fileUrl: string
  downloadUrl: string
  fileSize: number
  sha1: string
}

export interface BrowserVersionFile {
  name: string
  url: string
  size: number
  sha1: string
  primary: boolean
  type?: string
}

export interface BrowserVersionDependency {
  projectId: string
  versionId?: string
  name: string
  iconUrl?: string
  relation: string
}

export interface BrowserVersionDetail extends BrowserVersionView {
  files: BrowserVersionFile[] | null
  dependencies: BrowserVersionDependency[] | null
}

export interface BrowserAdvancedFilters {
  categoryGroups: string[][]
  excludedCategories: string[]
  includedDisclosures: string[]
  excludedDisclosures: string[]
  dependencies: { id: string; kinds: string[] }[]
  excludedLoaders: string[]
  excludedTypes: string[]
  excludedProjects: string[]
  closedSource: boolean
  serverTarget: boolean
}

// BrowserSearchResult — результати пошуку, згруповані по джерелах (Modrinth і CurseForge показуються окремими секціями).
export interface BrowserSearchResult {
  modrinth: BrowserEntry[]
  curseforge: BrowserEntry[]
  cfDisabled: boolean
  cfError?: string
  modrinthError?: string
  totalHits: number
  hasMore: boolean
  cfTotalHits?: number
  cfHasMore?: boolean
  smartSearchTerms?: string[]
}

// BrowserCompatiblePack — кастомна збірка, сумісна з контентом (є версія під її mcVersion/loader).
export interface BrowserServerCompatEntry {
  serverId: string
  compatible: boolean
  unconfirmed?: boolean
  reason?: string
  alreadyInstalled?: boolean
  installedFileName?: string
}

export interface BrowserServerCompat {
  clientSide: string
  serverSide: string
  clientOnly: boolean
  serverOnly: boolean
  servers: BrowserServerCompatEntry[] | null
}

export interface BrowserCompatiblePack {
  packId: string
  name: string
  iconUrl: string
  icon?: string
  color: string
  mcVersion: string
  loader: string
  alreadyInstalled: boolean
  installedFileName?: string
  whitelisted?: boolean
  unconfirmed?: boolean
}

export interface BrowserInstallResult {
  packId?: string
  fileName?: string
  installedTo?: string
  message: string
}

// DesktopShortcut — стан ярлика збірки на робочому столі (пкм по збірці → «Створити ярлик на робочому столі»).
export interface DesktopShortcut {
  packId: string
  name: string
  path: string
  exists: boolean
  accountId?: string
  autoJoinServer?: string
}

// PendingShortcutLaunch — дані запуску з ярлика: packID + персональні опції ярлика (акаунт, автоприєднання).
export interface PendingShortcutLaunch {
  packId: string
  accountId?: string
  autoJoinServer?: string
  world?: string
  mode?: 'window' | 'plain'
}

// ShortcutWindowInfo — що показує вікно запуску ярлика (shortcut.html).
export interface ShortcutWindowInfo {
  packId: string
  name: string
  iconUrl: string
  presetIcon: string
  color: string
}

// BrowserCategory — тег-категорія у фільтрі браузера (джерело + назва + іконка) — ті самі теги з іконками, що у SearchSidebarFilter.
export interface BrowserCategory {
  source: string
  name: string
  icon: string
  header: string
  cfId: number
}

// BrowserInstalledItem — встановлений файл контенту у збірці, зіставлений з проєктом (аналіз «вже встановлено» за sha1).
export interface BrowserInstalledItem {
  projectId: string
  projectSlug: string
  versionId: string
  versionNumber: string
  fileName: string
  dir: string
  source: string
}

// BrowserGameVersion — версія гри для фільтра браузера.
export interface BrowserGameVersion {
  id: string
  versionType: string
  date: string
  major?: boolean
}

// BrowserLoaderTag — лоадер для фільтра браузера з /tag/loader Modrinth.
export interface BrowserLoaderTag {
  name: string
  icon: string
  types: string[]
}

// BrowserModpackInstallCheck — результат CheckBrowserModpackInstalled: чи модпак (source, projectId) уже доданий у «Моїх збірках».
export interface BrowserModpackInstallCheck {
  alreadyInstalled: boolean
  existingPackId?: string
  existingPackName?: string
}

// BrowserProgress — прогрес встановлення контенту (подія browser:progress).
export interface BrowserProgress {
  projectId: string
  packId: string
  fileName: string
  downloaded: number
  total: number
  percent: number
}


export interface ConsoleLine {
  id: number
  time: string
  level: string
  text: string
}

export interface ConsoleContext {
  instanceId: string
  name: string
  mcVersion: string
  loader: string
  running: boolean
  ramMb: number
  iconUrl?: string
  icon?: string
  color?: string
  active?: boolean
  status?: string
  progress?: BuildProgress
  accountId?: string
  accountName?: string
  accounts?: ConsoleAccountInfo[]
  launching?: boolean
  launchStage?: string
  launchMessage?: string
  launchPercent?: number
  crashed?: boolean
  lastExitCode?: number
  diagnosis?: AIDiagnosis | null
}

export interface AIRecommendedAction {
  type: string
  targetMod: string
  dependencyName: string
  suggestedRamMb: number
}

export interface AIResult {
  kind: string
  cause: string
  explanation: string
  steps?: string[]
  facts: string[]
  actionable: boolean
  recommendedAction: AIRecommendedAction
  copyText: string
  model: string
}

export interface AIDiagnosis {
  kind: string
  crashReportFile: string
  currentRamMb: number
  rawLogText?: string
  aiEnabled: boolean
  aiAvailable: boolean
  aiError: string
  aiResult?: AIResult
}

export interface AIFixResult {
  success: boolean
  message: string
  projectUrl: string
  source: string
  installedTo: string
}

// Опції експорту списку модів: формат + поля.
export interface ModListExportOptions {
  format: 'html' | 'markdown' | 'plain' | 'json' | 'csv'
  authors: boolean
  url: boolean
  version: boolean
  fileName: boolean
  onlyEnabled: boolean
  fileNames?: string[]
}

// Запис встановленого контенту збірки (вкладка «Контент»: ресурспаки / датапаки / шейдери).
export interface ContentFileEntry {
  fileName: string
  name: string
  enabled: boolean
  isDir: boolean
  fileSize?: number
  sha1?: string
  projectId?: string
  slug?: string
  source?: string
  version?: string
  latestVersion?: string
  hasUpdate?: boolean
  author?: string
  iconUrl?: string
}

// WhitelistEntry — один запис білого списку моду шаурма-збірки.
export interface WhitelistEntry {
  modId: string
  name?: string
  source?: string
  sourceRef?: string
  platform?: string
  projectId?: string
  iconUrl?: string
  projectUrl?: string
  addedAt?: string
}

// PackWikiDoc — вікі шаурма-збірки (packs/<id>/wiki.json), яку адмін створив у Pack Manager.
export interface PackWikiSection {
  id: string
  title: string
  icon?: string
  image?: string
  body?: string
  format?: string
}
export interface PackWikiDoc {
  enabled: boolean
  title?: string
  description?: string
  updatedAt?: string
  sections: PackWikiSection[]
}

// Прикріплене до збірки/сервера джерело: окремий jar або уся тека модів.
export type ModSourceKind = 'file' | 'folder' | 'pick'

export interface ModSourceView {
  id: string
  kind: ModSourceKind
  path: string
  fileName?: string
  addedAt: number
  missing: boolean
  title?: string
  version?: string
  icon?: string
  loaders?: string[]
  problem?: 'sources' | 'broken'
  starred?: boolean
  files?: string[]
}

/** Джерело, позначене зіркою: спільне для всіх збірок. */
export interface SavedModSource {
  id: string
  kind: ModSourceKind
  path: string
  title: string
  version?: string
  icon?: string
  count: number
  missing: boolean
}

/** Перевірений jar із теки-джерела. */
export interface ModFolderFile {
  fileName: string
  key: string
  name: string
  version?: string
  loaders: string[]
  status: 'mod' | 'unknown' | 'sources' | 'broken'
  older: boolean
  wrongLoader: boolean
  use: boolean
  size: number
  icon?: string
}

export interface ModSourcesView {
  sources: ModSourceView[]
  locked: boolean
  folderPath?: string
  removing?: string[]
}

export interface ModSourcesProgress {
  packId: string
  done: number
  total: number
  file: string
  action: 'check' | 'copy' | 'remove'
  percent: number
}

export interface ModEntry {
  inheritedFrom?: string
  originPath?: string
  originExact?: boolean
  id: string
  fileName: string
  name: string
  version: string
  loader: string
  enabled: boolean
  hasUpdate: boolean
  source: string
  sourceKind?: ModSourceKind
  sourcePath?: string
  sourceMissing?: boolean
  author?: string
  description?: string
  iconUrl?: string
  hasIcon?: boolean
  iconData?: string
  fileSize?: number
  installedDate?: string
  projectSlug?: string
  projectId?: string
  mcVersion?: string
  latestVersion?: string
  latestUrl?: string
  dependsOn?: string[]
  provides?: string[]
  hasMissingDeps?: boolean
  missingDeps?: string[]
  sha1?: string
  status?: string
  error?: string
  isDuplicate?: boolean
  hashed?: boolean
  incompatible?: boolean
  incompatibleReason?: string
  viaConnector?: boolean
  loaders?: string[]
  environment?: string
  pendingAction?: 'remove' | 'disable'
}

export interface ModVersionOption {
  id: string
  name: string
  versionNumber: string
  gameVersion: string
  loader: string
  url: string
  filename: string
  sha1: string
  datePublished: string
  isCurrent?: boolean
  versionType?: string
  changelog?: string
}

// SuggestedMod — рекомендація на вкладці «Контент»: hard-залежність уже встановлених модів, якої самої ще немає в збірці.
export interface SuggestedMod {
  depId: string
  projectId: string
  slug: string
  name: string
  iconUrl: string
  requiredBy: string[]
}

// DependencyResult — результат пошуку/завантаження залежності (Modrinth), повертається InstallSuggestedMod (і рештою dependency-пайплайну).
export interface DependencyResult {
  success: boolean
  source: string
  message: string
  projectUrl?: string
  installedTo?: string
}

export interface ModImportResult {
  imported: string[]
  skipped: string[]
  failed: string[]
}

export interface ModDependency {
  modId: string
  name: string
  version: string
  downloadUrl: string
  filename: string
  iconUrl: string
  resolved: boolean
  error?: string
}

export interface ModBackupEntry {
  id: string
  modId: string
  name: string
  version: string
  fileName: string
  backupFile: string
  date: string
  sourceUrl?: string
}

export interface DuplicateModGroup {
  sha1: string
  mods: ModEntry[]
}

export interface ModUpdateResult {
  updated: string[]
  failed: string[]
  backedUp: boolean
}

export interface PreLaunchModIssues {
  hasIssues: boolean
  duplicates: DuplicateModGroup[]
  missingDeps: string[]
  blockedMods?: string[]
}

// Параметри створення ярлика: назва + місце (робочий стіл / меню «Пуск» / довільна тека).
export interface ShortcutOptions {
  name: string
  location: string
  accountId?: string
  autoJoinServer?: string
}


// MigrationPackItem — одна збірка, знайдена при скануванні.
export interface MigrationPackItem {
  kind: string
  id: string
  name: string
  mcVersion: string
  loader: string
  loaderVersion: string
  iconPath?: string
  alreadyImported?: boolean
  gameDir: string
  sizeBytes: number
  maxRamMb?: number
  minRamMb?: number
  javaPath?: string
  jvmArgs?: string
  hasConfig: boolean
}

// MigrationLauncher — джерело зі списком знайдених збірок.
export interface MigrationLauncher {
  kind: string
  name: string
  dataDir: string
  found: boolean
  packs: MigrationPackItem[]
}

// MigrationScanResult — результат сканування (перемикачі між лаунчерами).
export interface MigrationScanResult {
  launchers: MigrationLauncher[]
  foundLaunchers: number
}

// MigrateStatus — стан міграції (пост-логін вікно + віджет у налаштуваннях).
export interface MigrateStatus {
  shouldShow: boolean
  promptShown: boolean
  hasAccounts: boolean
  foundLaunchers: number
  packCount: number
  launchers: MigrationLauncher[]
}

// MigrateImportProgress — прогрес імпорту однієї збірки (подія migrate:progress).
export interface MigrateImportProgress {
  launcher: string
  packId: string
  packName: string
  stage: string
  filesDone: number
  filesTotal: number
  newPackId?: string
  error?: string
}

// MigrateImportRequest — вибір користувача: збірки одного лаунчера (вкладки).
export interface MigrateImportRequest {
  launcher: string
  packIds: string[]
  folder?: string
}

// MigrateImportResult — підсумок імпорту (подія migrate:done).
export interface MigrateImportResult {
  imported: string[]
  failed: string[]
  errors: Record<string, string>
}

// DBHealth — стан бази даних при старті (відновлення з бекупу / навмисне скидання / робота в пам'яті) — модальне вікно з поясненням.
export interface DBHealth {
  restoredFromBackup: boolean
  backupAt?: string
  erasedIntentionally: boolean
  erasedAt?: string
  fallbackMemory: boolean
}

// Міграція модів між збірками: вибір «Звідки/Куди», аналіз зі звітом, перенесення.

export interface MigrationPack {
  packId: string
  name: string
  mcVersion: string
  loader: string
  iconUrl: string
  icon?: string
  color: string
  modCount: number
  kind?: string
}

export interface MigrationItem {
  sourceName: string
  sourceFileName: string
  sourceSha1: string
  sourceModId?: string
  status: string
  projectId: string
  projectSlug: string
  resolvedName: string
  resolvedVersion: string
  resolvedFilename: string
  resolvedUrl: string
  resolvedSha1: string
  source: string
  iconUrl: string
  willReplace: boolean
  localCopy?: boolean
  sourcePackId?: string
  side?: 'server' | 'client' | 'unknown'
}

export interface ModMigrationReport {
  items: MigrationItem[]
  found: number
  notFound: number
  already: number
  needsUpdate: number
  sourcePackName: string
  targetMcVersion: string
  targetLoader: string
  cancelled: boolean
}

export interface ModMigrationResult {
  migrated: string[]
  failed: string[]
  skipped: number
}

// На відміну від MigrationPack/MigrationItem вище (одностороння міграція: джерело → ціль), тут обидві збірки рівноправні — кожен.

export interface ModComparePack {
  packId: string
  name: string
  mcVersion: string
  loader: string
  iconUrl?: string
  icon?: string
  color?: string
}

export interface ModCompareSide {
  status: 'present' | 'outdated' | 'missing'

  fileName?: string
  version?: string
  enabled?: boolean
  sha1?: string
  modId?: string

  canInstall?: boolean
  compatNote?: 'noCompatVersion' | ''
  localCopy?: boolean
  source?: 'modrinth' | 'curseforge' | ''
  projectId?: string
  projectSlug?: string
  resolvedName?: string
  resolvedVersion?: string
  resolvedFilename?: string
  resolvedUrl?: string
  resolvedSha1?: string
  sourcePackId?: string
  sourceFileName?: string
}

export interface ModCompareRow {
  key: string
  name: string
  author?: string
  iconUrl?: string
  left: ModCompareSide
  right: ModCompareSide
  sameVersion: boolean
}

export interface ModCompareReport {
  rows: ModCompareRow[]
  bothSame: number
  diff: number
  onlyLeft: number
  onlyRight: number
  sameLoaderVersion: boolean
}

export interface CompareInstallRequest {
  targetPackId: string
  side: ModCompareSide
  sourceName: string
  replace: boolean
}

// Перевірка ID збірки перед створенням (CheckCustomPackID): slug з назви, чи вже зайнятий, і перший вільний варіант (id, id-2, id-3…).
export interface BlockedCFMod {
  projectId: number
  fileId: number
  fileName: string
  sha1: string
  websiteUrl: string
  required: boolean
}

// BlockedModInfo — мод, який не вдалося завантажити при імпорті (зберігається в Pack.BlockedMods).
export interface BlockedModInfo {
  fileName: string
  websiteUrl?: string
  required: boolean
  sha1?: string
  downloaded?: boolean
}

// GameLanguage — одна мова гри з оригінального asset index Mojang (minecraft/lang/<code>.json).
export interface GameLanguage {
  code: string
  name: string
}

export interface CustomPackIDCheck {
  id: string
  exists: boolean
  suggested: string
}

// Результат App.GetLaunchWarnings(packID): фронтенд викликає його перед LaunchInstance і, якщо ShowRecommended/ShowLowRam — показує модалку.
export interface LaunchWarnings {
  packId: string
  effectiveRamMb: number
  recommendedRamMb: number
  availableRamMb: number
  totalRamMb: number
  recommendedDismissed: boolean
  lowRamDismissed: boolean
  warningsEnabled: boolean
  showRecommended: boolean
  showLowRam: boolean
}

// Результат App.GetControllerOffer(packID): чи питати про Controlify перед запуском.
export interface ControllerOffer {
  offer: boolean
  projectId?: string
}

export interface ServerPing {
  online: boolean
  version?: string
  protocol?: number
  players?: number
  maxPlayers?: number
  motd?: string
  favicon?: string
  error?: string
  /** P2P-кімната Шаурми (через лаунчер). */
  p2p?: boolean
  /** "online" | "offline" | причина відмови P2P ("hostOffline", …; тексти p2p.rej.<ключ>). */
  state?: string
  latencyMs?: number
}

// Результат копіювання одного сервера в іншу збірку (батч CopyServersToPack).
export interface ServerCopyResult {
  address: string
  name?: string
  exists: boolean
  copied: boolean
  error?: string
}

// Новий двочерговий рушій Шаурма-збірок шле прогрес у форматі RunnerProgress (а не SessionProgress старого download.Engine).
export interface SyncProgress {
  packId: string
  packName: string
  mode: string
  filesTotal: number
  filesCompleted: number
  bytesTotal: number
  bytesDownloaded: number
  overallPercent: number
  currentFile: string
  speedBps: number
  stage: string
  noInternet: boolean
  done: boolean
  errorMsg?: string
  iconUrl?: string
}

export interface PackIndexEntry {
  id: string
  name: string
  description: string
  mc_version: string
  loader_type: string
  loader_version: string
  icon_url: string
  background_url: string
  mrpack_url: string
  updated_at: string
  tags: string[]
  color?: string
  version?: string
  icon?: string
  server_ip?: string
  folder_id?: string
  folder_name?: string
  folder_color?: string
  folder_order?: number
  folder_position?: number
}


// PackFolder — папка кастомних збірок («Мої збірки»/sidebar).
export interface PackFolder {
  id: string
  name: string
  color?: string
  icon?: string
  packIds: string[]
  serverManaged?: boolean
}

// ServerFolder — папка серверів у «Бібліотеці серверів» (як PackFolder для збірок).
export interface ServerFolder {
  id: string
  name: string
  color?: string
  icon?: string
  serverIds: string[]
}

// Зберігається на диску через App.GetUIState()/SaveUIState() (бекенд: store.UIState, файл .ui-state.json) — НЕ в localStorage.
export interface PackUIState {
  tab?: string
  scroll?: number
  scrolls?: Record<string, number>
}

export interface UIState {
  page?: string
  instanceTab?: string
  settingsTab?: string
  openPackId?: string
  lastPacks?: string[]
  pages?: Record<string, number>
  packs?: Record<string, PackUIState>
}

export type BuildKind = 'shaurma' | 'custom'

export type BuildStatus =
  | 'not-installed'
  | 'needs-update'
  | 'ready'
  | 'downloading'
  | 'updating'
  | 'running'
  | 'error'

export interface BuildProgress {
  percent: number
  bytesDone: number
  bytesTotal: number
  filesDone: number
  filesTotal: number
  currentFile: string
  speedBps: number
  mode?: string
  stage?: string
  noInternet?: boolean
}

export interface Build {
  id: string
  kind: BuildKind
  name: string
  description: string
  mcVersion: string
  loaderType: string
  loaderVersion: string
  iconUrl: string
  backgroundUrl: string
  icon?: string
  color: string
  version: string
  source: string
  sourceProjectId?: string
  sourceVersionId?: string
  serverIp: string
  tags: string[]
  folderId?: string
  folderName?: string
  folderColor?: string
  folderOrder?: number
  folderPosition?: number
  group?: string
  variantLabel?: string
  variantCount?: number
  /** Якою збіркою та яким її варіантом була самостійна збірка. */
  originName?: string
  originVariant?: string
  inSidebar?: boolean
}

export interface BuildView {
  build: Build
  status: BuildStatus
  installed: boolean
  progress?: BuildProgress
  runningOn?: RunningAccount[]
  startedAtMs?: number
  error?: string
}

// Акаунт, на якому збірка запущена на іншому акаунті (для голів у UI).
export interface RunningAccount {
  accountId: string
  accountName: string
}

// Стадії ensure-Java/ensure-Loader/worker-перевірки перед стартом процесу гри — не плутати з BuildProgress (той про якання файлів модпаку).
export type LaunchStage = 'checking' | 'worker_update' | 'java' | 'loader' | 'starting' | 'done' | ''

export interface LaunchProgress {
  instanceId: string
  stage: LaunchStage
  message?: string
  percent?: number
  done: boolean
  error?: string
  warning?: string
  issues?: LaunchIssue[]
}

/** Чого бракує збірці під час запуску: зникле джерело мода, невдале оновлення, файл з основи або інтернет. */
export interface LaunchIssue {
  kind: 'file' | 'pick' | 'folder' | 'error' | 'base' | 'offline'
  packId?: string
  sourceId?: string
  path?: string
  name?: string
  version?: string
  icon?: string
  copies: number
  detail?: string
}

export interface BuildStartEvent {
  buildId: string
  accountId: string
  accountName: string
  startedAt?: number
}

export interface BuildExitEvent {
  buildId: string
  accountId: string
  code: number
  wasUserStop?: boolean
}

// Новий AI-діагноз крашу для конкретної збірки (подія console:ai): buildId дозволяє у режимі «кілька вікон консолі по збірках».
export interface ConsoleAIEvent {
  buildId: string
  diagnosis: AIDiagnosis
}

export interface BuildConsoleLine {
  buildId: string
  accountId: string
  line: string
}

export interface InstanceServer {
  id: string
  name: string
  address: string
  icon?: string
  pinned: boolean
  official: boolean
  temp?: boolean
}

// Закріплений сервер разом із інформацією про збірку, з якої він походить (секція «Закріплені сервери» над картками на «Моїх збірках»).
export interface PinnedServerView {
  packId: string
  packName: string
  packKind: 'shaurma' | 'custom'
  packColor: string
  packIconUrl: string
  packIcon?: string
  address: string
  name: string
  icon?: string
}

// Редаговані per-instance параметри збірки.
export interface InstanceConfig {
  id: string
  maxRamOverride: number
  minRamOverride: number
  javaArgsOverride: string
  fullscreenOverride: boolean | null
  windowWidthOverride: number
  windowHeightOverride: number
  preLaunchCommandOverride: string
  wrapperCommandOverride: string
  postExitCommandOverride: string
  envVarsOverride: string
  useCustomCommands: boolean
  useSeparateJava: boolean
  javaPathOverride: string
  javaProviderOverride?: string
  accountIdOverride: string
  autoJoinEnabled: boolean
  autoJoinType: string
  autoJoinWorld: string
  autoJoinServer: string
  skinPresetId: string
  skinRestoreOnExit: boolean | null
  skinSystemOverride?: '' | 'shaurma' | 'mojang'
  contentInstallChannel?: '' | 'release' | 'beta' | 'alpha'
  sandboxModeOverride?: '' | 'never' | 'unknown' | 'always'
  sandboxNetworkOverride?: boolean | null
  sandboxFoldersOverride?: string
  pinnedServerIps?: string[]
  servers?: InstanceServer[]
}


export interface MCVersionEntry {
  id: string
  type: string
  releaseTime: string
}

export interface LoaderVersionEntry {
  version: string
  stable: boolean
  recommended: boolean
}

export type CustomLoader = 'vanilla' | 'fabric' | 'forge' | 'neoforge' | 'quilt'

export interface CustomPack {
  id: string
  name: string
  description: string
  iconPath: string
  backgroundPath: string
  icon?: string
  color: string
  mcVersion: string
  loader: string
  loaderVersion: string
  useCustomRam: boolean
  minRamMb: number
  maxRamMb: number
  useSeparateJava: boolean
  javaPath: string
  source: string
  importFile: string
  sourceProjectId?: string
  sourceVersionId?: string
  sourceProjectSlug?: string
  sourceFiles?: string[]
  blockedMods?: BlockedModInfo[]
  createdAt: string
  updatedAt: string
}

export interface CustomPackFormParams {
  name: string
  description: string
  iconSrcPath: string
  backgroundSrcPath: string
  backgroundRemove?: boolean
  icon?: string
  iconChanged?: boolean
  color: string
  mcVersion: string
  loader: string
  loaderVersion: string
  useCustomRam: boolean
  minRamMb: number
  maxRamMb: number
  useSeparateJava: boolean
  javaPath: string
  javaProvider?: string
  location?: string
}

// Плащі Шаурми (App.GetShaurmaCapes / RedeemShaurmaCape).
export interface ShaurmaCape {
  id: string
  title: string
  kind: 'default' | 'code'
  texture: string
}
export interface ShaurmaCapes {
  licensed: boolean
  source: 'mojang' | 'shaurma'
  active: string
  capes: ShaurmaCape[]
}
export interface CapeRedeemResult {
  result: 'granted' | 'invalid' | 'already_owned' | 'already_redeemed' | 'too_many_attempts' | 'bad_format'
  retryAfterSec?: number
  cape?: ShaurmaCape
}

// Вікно «З'єднання» (App.GetConnectionState).
export interface JoinAttempt {
  id: string; at: number; address: string; state: 'trying' | 'ok' | 'failed'; reason?: string
  local?: boolean; tookMs: number; details?: string[]
}
export interface NetHost {
  subdomain: string; localPort: string; guests: number; pingMs?: number; relayed: number; disabled?: boolean; problem?: 'publish' | 'closed'
}
export interface NetRoom { address: string; pingMs?: number; route?: 'direct' | 'relay' }
export interface ConnectionState {
  server: { state: 'unknown' | 'good' | 'fair' | 'poor' | 'down'; pingMs: number; jitterMs: number; lossPct: number; samples: number[] }
  serverIssue?: string
  p2p: { state: '' | 'ok' | 'idle' | 'off' | 'broken'; reason?: string; detail?: string; ip?: string; hosts: NetHost[]; rooms: NetRoom[]; joins: JoinAttempt[] }
  firewallBlocked: boolean
  account: boolean
}

// Перевірка своєї Java (App.InspectJava).
export interface JavaCheck {
  ok: boolean
  path: string
  major: number
  version: string
  vendor: string
  arch: string
  bits: number
  required: number
  status: 'ok' | 'newer' | 'too_old' | 'legacy' | '32bit' | 'not_java' | 'error'
  error?: string
}

export type ModpackFormat = 'mrpack' | 'curseforge' | 'generic' | 'shaurmpack'

export interface DetectedPack {
  format: ModpackFormat
  suggestedName: string
  mcVersion: string
  loader: string
  loaderVersion: string
  modCount: number
  hasOverrides: boolean
  unresolvedCFCount: number
  iconDataUrl?: string
}

// .shaurmpack — власний формат модпаків.
export interface ShaurmpackPreview {
  packId: string
  name: string
  description?: string
  versionId: string
  authors?: string[]
  gameVersion: string
  loader: string
  loaderVersion?: string
  color?: string
  fileCount: number
  bundledCount: number
  resolvedCount: number
  launcherName?: string
  iconDataUrl?: string
}

export interface ExportShaurmpackRequest {
  packId: string
  name: string
  version?: string
  description?: string
  authors?: string[]
  outDir: string
  included?: string[]
  excluded?: string[]
  force?: boolean
}

export interface ExportShaurmpackResult {
  outPath: string
  conflict?: boolean
  totalFiles: number
  bundledFiles: number
  resolvedFiles: number
}

// .shaurmbundle — груповий формат: одна збірка у файлі — це .shaurmpack, а .shaurmbundle містить кілька збірок.
export interface ShaurmbundlePreviewPack {
  packId: string
  name: string
  description?: string
  color?: string
  mcVersion: string
  loader: string
  loaderVersion?: string
  fileCount: number
  bundledCount: number
  resolvedCount: number
}

export interface ShaurmbundlePreview {
  format: string
  description?: string
  launcherName?: string
  createdAt?: string
  packCount: number
  totalFiles: number
  bundledFiles: number
  resolvedFiles: number
  packs: ShaurmbundlePreviewPack[]
}

export interface ShaurmbundleImportPack {
  packId: string
  name: string
}

export interface ShaurmbundleImportResult {
  packs: ShaurmbundleImportPack[]
  totalFiles: number
  filesCopied: number
  folderId?: string
}

export interface ExportShaurmbundleRequest {
  folderId: string
  outDir: string
  name: string
  force?: boolean
}

export interface ExportShaurmbundleResult {
  outPath: string
  conflict?: boolean
  packCount: number
  totalFiles: number
  totalSize: number
}


export interface PackFileEntry {
  name: string
  path: string
  isDir: boolean
  size: number
  modified: string
}

export interface PackDirListing {
  rootId: string
  path: string
  entries: PackFileEntry[]
}

export interface PackFileContent {
  content: string
  size: number
  binary: boolean
  mime?: string
}


export interface ScreenshotEntry {
  fileName: string
  size: number
  modified: string
  modifiedTs: number
  title?: string
  description?: string
  width?: number
  height?: number
}

// Подія 'gallery:new-screenshot' — новий скріншот запущеної збірки (плаваючий віджет знизу справа, NewScreenshotWidget.svelte).
export interface NewScreenshotEvent {
  packId: string
  packName: string
  entry: ScreenshotEntry
}


export interface ConsoleAccountInfo {
  accountId: string
  accountName: string
  uuid: string
  licensed: boolean
  running: boolean
}


export interface SkinPreset {
  id: string
  name: string
  skinPath: string
  slimArms: boolean
  capePath?: string
  capeUrl?: string
  source: string
  sourceNick?: string
  createdAt: number
  capeSystem?: string
  shaurmaCapeId?: string
}

// Стан повернення скіна збірки після зупинки гри (бекенд → UI).
export interface SkinRestoreStatus {
  buildId: string
  accountId: string
  status: string
  attempt?: number
  maxAttempts?: number
  error?: string
  restoreOnExit: boolean
}

// Що UI знає про акаунт Шаурми активного акаунта лаунчера.
export interface ShaurmaAccountInfo {
  hasAccount: boolean
  accountId?: string
  nickname?: string
  launcherAccountId?: string
  launcherNick?: string
  isLicensed: boolean
  type?: 'licensed' | 'unlicensed'
  uuid?: string
  createdAt?: number
  nickLocked: boolean
  canUpgrade: boolean
  reason?: 'no_launcher_account' | 'no_hwid'
}

// Профіль акаунта Шаурми для сторінки «Акаунт»: серверні дані (тип, UUID, дата створення, ліміт змін ніка) + локальна статистика лаунчера.
export interface ShaurmaProfile {
  hasAccount: boolean
  accountId?: string
  nickname?: string
  type?: 'licensed' | 'unlicensed'
  licensed: boolean
  uuid?: string
  createdAt?: number
  nickLocked: boolean
  nickChangesLeft: number
  nickResetAt?: number
  handle?: string
  handleNextChangeAt?: number
  bio?: string
  color?: string
  launcherAccountId?: string
  launcherNick?: string
  canUpgrade: boolean
  gameSeconds: number
  buildsCount: number
  friends: number
  reason?: 'no_launcher_account' | 'no_hwid' | 'no_shaurma_account'
}

// Стан сесії скін-системи (бекенд → UI).
export interface SkinAuthStatus {
  loggedIn: boolean
  email?: string
  nickname?: string
  expiresAt?: number
  expired?: boolean
}

// Відповідь CheckSkinNickname — перевірка ніка ДО Google-логіну (без JWT/сесії на бекенді, дешевий GET на воркер).
export interface NicknameCheckResult {
  available: boolean
  reason?: 'taken' | 'invalid'
  message?: string
  mojangOwned?: boolean
  mojangName?: string
}

// Результат App.RenameOfflineAccount (backend/app.go): акаунт уже з новим ID/UUID + окреме попередження про скін-нік.
export interface RenameOfflineAccountResult {
  account: Account
  skinWarning?: string
}


export interface ExportCandidate {
  path: string
  type: 'directory' | 'file'
  size?: number
  modified?: number
  defaultSelected: boolean
}

export interface ExportPackRequest {
  packId: string
  name: string
  version?: string
  summary?: string
  formats: ('mrpack' | 'zip' | 'curseforge')[]
  outDir: string
  included: string[]
  excluded: string[]
  force?: boolean
}

export interface ExportPackResult {
  files?: string[]
  conflicts?: string[]
}

// Подія export:progress (бекенд шле на кожен файл).
export interface ExportProgress {
  packId: string
  stage: 'mod_sources' | 'scan' | 'hash' | 'resolve' | 'pack' | 'done'
  current: number
  total: number
  fileName: string
  modName?: string
  iconUrl?: string
  percent?: number
}

// Копія збірки з вибором файлів (як в експорті), іконкою/кольором, назвою/ID та опційним копіюванням налаштувань.

export interface DuplicatePackRequest {
  sourcePackId: string
  newId: string
  newName: string
  description: string
  copyIcon: boolean
  iconSrcPath: string
  icon: string
  useCustomColor: boolean
  color: string
  copySettings: boolean
  included: string[]
  excluded: string[]
}

export interface DuplicatePackResult {
  pack: CustomPack
  filesCopied: number
}

// Перевірка ID перед дублюванням (CheckDuplicatePackID).
export interface DuplicatePackIDCheck {
  id: string
  exists: boolean
  suggested: string
}

// Подія duplicate:progress (бекенд шле на кожен скопійований файл).
export interface DuplicateProgress {
  stage: 'copy' | 'done'
  current: number
  total: number
  fileName?: string
}

export interface CapeInfo {
  id: string
  alias: string
  url: string
  active: boolean
}

export interface PlayerProfile {
  nickname: string
  uuid: string
  slimArms: boolean
  skinUrl: string
  capeUrl?: string
}

export interface ActiveLook {
  skinDataUrl: string
  capeDataUrl?: string
  slimArms: boolean
}


// AnalyticsPoint — один стовпчик діаграми.
export interface AnalyticsPoint {
  start: string
  seconds: number
}

// AnalyticsInstance — агрегат по одній збірці для топу «найбільше грав».
export interface AnalyticsInstance {
  instanceId: string
  seconds: number
  sessions: number
}

// Один запис: час (RFC3339), джерело (звідки прийшла помилка), суть і опціональна деталь (stack/raw error).
export interface LauncherErrorEntry {
  time: string
  source: string
  message: string
  detail?: string
}

// AnalyticsSummary — повний знімок аналітики ігрового часу: підсумки + три серії діаграм (тижні/місяці/роки) + топ збірок за одним викликом.
export interface AnalyticsSummary {
  totalSeconds: number
  totalSessions: number
  playedInstances: number
  avgSessionSeconds: number
  last7Days: AnalyticsPoint[]
  weeks: AnalyticsPoint[]
  months: AnalyticsPoint[]
  years: AnalyticsPoint[]
  topInstances: AnalyticsInstance[]
}


export type HealthCheckSeverity = 'ok' | 'warning' | 'error'

export interface HealthCheckItem {
  id: string
  severity: HealthCheckSeverity
  title: string
  detail?: string
  fixable: boolean
  fixActionId?: string
  allocatedMb?: number
  availableMb?: number
  recommendedMb?: number
  totalMb?: number
  suggestedMb?: number
  ramIssue?: 'low' | 'recommended'
}

export interface HealthCheckReport {
  packId: string
  items: HealthCheckItem[]
  overall: HealthCheckSeverity
}


// BrowserInstalledInPack — одна збірка користувача, у якій знайдено поточний проєкт (сторінка контенту: «Також встановлено у: ...»).
export interface BrowserInstalledInPack {
  packId: string
  packName: string
  versionNumber: string
}

// Дві кастомні збірки, які лаунчер створює автоматично після першого майстра і які самі стежать за найновішими версіями Minecraft.
export interface AutoPackView {
  kind: string
  id: string
  name: string
  enabled: boolean
  created: boolean
  mcVersion?: string
  loader?: string
  iconUrl?: string
  icon?: string
  color?: string
  targetVersion?: string
  hasNewVersion?: boolean
}


// Колекція контенту: гравець збирає моди, ресурспаки й шейдери, щоб ставити їх разом.
export interface BrowserCollection {
  id: string
  name: string
  description?: string
  icon?: string
  color?: string
  itemCount: number
  createdAt: string
  updatedAt: string
}

// CollectionItemVersion — версія, закріплена за конкретним записом колекції.
export interface CollectionItemVersion {
  versionId?: string
  versionNumber?: string
}

// CollectionInstallPlanItem — один рядок плану групового встановлення (PlanCollectionInstall), що показується перед реальним.
export interface CollectionInstallPlanItem {
  source: string
  projectId: string
  name: string
  projectType: string
  versionId?: string
  versionNumber?: string
  status: string
  message?: string
}


// TempModInfo — тимчасова мітка одного мода: коли і як (видалити чи вимкнути) лаунчер автоматично прибере його зі збірки.
export interface TempModInfo {
  fileName: string
  expiresAt: string
  action: string
  addedByDependency?: boolean
  requiredBy?: string
  secondsRemaining: number
}


// SearchHistoryItem — один запис історії: запит, що дав результат.
export interface SearchHistoryItem {
  query: string
  projectType: string
  resultCount: number
  searchedAt: string
}


export interface ServerView {
  id: string
  name: string
  dir: string
  core: string
  coreLabel: string
  mcVersion: string
  loaderVer: string
  javaMajor: number
  javaInstalled: boolean
  coreInstalled: boolean
  ramMB: number
  port: number
  jvmArgs?: string
  programArgs?: string
  notes?: string
  status: string
  pid?: number
  uptimeSec?: number
  exitCode?: number
  recovered?: boolean
  iconData?: string
  icon?: string
  launcherIconData?: string
  color?: string
  networkId?: string
  networkRole?: string
  hasWorlds: boolean
  hasMods: boolean
  hasPlugins: boolean
  lastError?: string
  createdAt: number
  autoBackup: ServerBackupConfig
  autoStartP2P?: boolean
  /** Хвилин без гравців до вимкнення (0 — не вимикати). */
  idleStopMin?: number
  /** Запускати сервер, коли хтось заходить. */
  wakeOnJoin?: boolean
}

export interface IdleTimerView { serverId: string; active: boolean; deadline: number; secondsLeft: number }

export interface ServerBackupConfig {
  enabled: boolean
  intervalMin: number
  keepCount: number
  keepDays: number
  maxPerDay: number
  worldDir: string
  backupOnStop?: boolean
  backupOnStart?: boolean
}

// Дзеркало backend/internal/servers/preflight.go: перелік того, що заважає старту (порт/RAM/Java/EULA/диск/ядро/минулий краш).
export interface ServerWarning {
  kind: string
  level: 'error' | 'warn' | 'info'
  message: string
  hint?: string
  fatal: boolean
  ignorable: boolean
}

export interface ServerPreflight {
  warnings: ServerWarning[]
  canStart: boolean
  checkedAt: number
}

export interface NewServerRequest {
  core: string
  mcVersion: string
  loaderVer: string
  name: string
  id?: string
  dir: string
  ramMB: number
  port: number
  requirePort?: boolean
  onlineMode?: boolean
  commandBlocks?: boolean
  maxPlayers?: number
  motd?: string
  acceptEula: boolean
  javaMajor: number
  jvmArgs: string
  programArgs: string
}

// ServerFolderCheck — стан ID сервера (ім'я теки на диску): як він виглядатиме після санітизації і чи не зайнятий іншим сервером.
export interface ServerFolderCheck {
  folder: string
  free: boolean
  reason?: string
}

export interface CoreDetectResult {
  core: string
  mcVersion: string
  loaderVer: string
  javaMajor: number
  port: number
  confidence: 'high' | 'medium' | 'low'
  messages: string[]
  serverJar?: string
  installerJar?: string
}

// ChangeCoreRequest — зміна ядра/версії гри/лоадера існуючого сервера.
export interface ChangeCoreRequest {
  core?: string
  mcVersion?: string
  loaderVer?: string
  javaMajor?: number
}

export interface ServerConfigPatch {
  name?: string
  ramMB?: number
  jvmArgs?: string
  programArgs?: string
  port?: number
  icon?: string
  color?: string
  notes?: string
  javaMajor?: number
  autoBackup?: ServerBackupConfig
  autoStartP2P?: boolean
  idleStopMin?: number
  wakeOnJoin?: boolean
}

// ServerCoreVersionEntry — одна версія ядра сервера (Paper build, Forge версія тощо) для селектора у створенні сервера — та сама.
export type ServerCoreVersionEntry = LoaderVersionEntry

export interface ServerStatus {
  status: string
  pid: number
  uptimeSec: number
  exitCode: number
  lastError: string
}

export interface ServerLiveStats {
  ramMB: number
  cpuPercent: number
  heapUsedMB: number
  heapCommittedMB: number
  heapMaxMB: number
  heapSource: 'jvm' | 'rss'
  gcCount: number
  gcLastPauseMs: number
  gcPauseTotalMs: number
  gcLastAt: number
  playerCount: number
  maxPlayers: number
  uptimeSec: number
  pid: number
}

export interface CheckPortResult {
  free: boolean
  holder?: string
  ourServer?: string
}

// Дзеркало backend/internal/servers/diagnostics.go CheckRAMResult.
export interface CheckRAMResult {
  ok: boolean
  available: number
  total: number
  usedByLauncher: number
  usedByServers: number
}

// Адреса = базова назва + випадковий 6-значний цифровий суфікс, який Worker генерує сам — суфікс слугує одночасно і унікальним.
export interface ClaimResult {
  subdomain: string
  address: string
  reused?: boolean
}

// P2PClaimedAddress — адреса, зайнята цим акаунтом і збережена локально (backend/internal/p2p/store.go).
export interface P2PClaimedAddress {
  subdomain: string
  baseName: string
  accountId?: string
  label?: string
  createdAt: number
  lastUsedAt: number
}

export type P2PAccess = 'all' | 'accounts' | 'friends' | 'list'
// P2PEntry — запис списку: повний id акаунта або кастомний handle (VPS зводить його до id).
export interface P2PEntry { id?: string; handle?: string; nick?: string; kind?: 'allow' | 'deny' }
export interface P2PEntryResult { key: string; op: string; status: string }
export interface P2PApplyResult { ok: boolean; results: P2PEntryResult[] }
export interface P2PACLItem { id: string; nick: string; handle?: string; color?: string }
export interface P2PACLList { allow: P2PACLItem[]; deny: P2PACLItem[] }
export interface P2PCohostRow { id: string; nick: string; handle?: string; color?: string; addedAt: number }
export interface P2PCohostList {
  cohosts: P2PCohostRow[]
  host: { accountId: string; nick: string; leaseExpiresAt: number } | null
  max: number
}
export interface P2PSharedRoom {
  subdomain: string; address: string; ownerNick: string; access: string
  ownerId?: string; ownerHandle?: string; ownerColor?: string
  disabled: boolean; busy: boolean; mine: boolean; hostNick: string
}

export interface P2PHostStatus {
  access?: string
  active: boolean
  subdomain?: string
  address: string
  udpPort?: string
  udpError?: string
  playerCount?: number
  disabled?: boolean
  error?: string
  activeCount?: number
  maxCount?: number
}

// P2PConnection — гість, під'єднаний до хост-сесії (backend: App.HostP2PConnections).
export interface P2PConnection {
  id: string
  guestIp?: string
  remoteAddr: string
  connectedAt: number
  lastSeen: number
  bytesIn: number
  bytesOut: number
  pingMs: number
  route?: 'direct' | 'relay'
  relay?: string
}

// P2PUDPStatus — стан UDP-тунелю голосового чату (backend: App.GetP2PUDPStatus).
export interface P2PUDPStatus {
  enabled: boolean
  voicePort: number
  tunnelPort?: number
  roomAddress?: string
  reason?: string
}

// P2PStatus — чи може P2P працювати взагалі: чи ввімкнена фіча в налаштуваннях лаунчера і чи налаштований Headscale на сервері.
export interface P2PStatus {
  configured: boolean
  roomDomain?: string
  reason?: string
  disabledByUser: boolean
  accountOk: boolean
  accountReason?: string
}

export interface PropEntry {
  key: string
  value: string
  type: string
  description?: string
  hint?: string
  comment?: string
  enum?: string[]
  min?: number
  max?: number
  default?: string
  group?: string
  known?: boolean
  unit?: string
  slider?: boolean
  step?: number
  secret?: boolean
  newWorldOnly?: boolean
  open?: boolean
  since?: string
  until?: string
  status?: string
  order?: number
}

export interface PropertiesDoc {
  entries: PropEntry[]
  raw: string
  mcVersion?: string
}

export interface PropUpdate {
  key: string
  value: string
}

export interface LinkedPack {
  packId: string
  launchWithPack: boolean
  stopWithPack: boolean
}

export interface ServerPresetIcon {
  name: string
  color: string
  icon: string
}

export interface ServerModInfo {
  name: string
  version: string
  fileName: string
  enabled: boolean
  sizeMB: number
  sourceKind?: ModSourceKind
  sourcePath?: string
  sourceMissing?: boolean
  source?: string
}

export type ServerPluginInfo = ServerModInfo

export interface WorldInfo {
  name: string
  path: string
  sizeMB: number
  modified: string
  active: boolean
}

// Що знайдено в zip/теці перед імпортом світу.
export interface WorldImportPreview {
  kind: 'zip' | 'folder'
  source: string
  name: string
  sizeMB: number
  files: number
  levelPath?: string
}

export interface ServerWorldImportProgress {
  serverId: string
  world: string
  stage: string
  files: number
  done: number
  percent: number
  message: string
  error?: string
}

export interface BackupInfo {
  id: string
  name: string
  sizeMB: number
  created: string
  world: string
  files?: number
  auto?: boolean
  kind?: 'manual' | 'auto' | 'pre-restore' | 'imported'
  device?: string
  path?: string
  createdBy?: string
}

export type CloudKind = 'pack' | 'server'

export interface WorldBackupConfig {
  enabled: boolean
  onExit: boolean
  onStart: boolean
  intervalMin: number
  keepCount: number
  keepDays: number
  maxPerDay: number
  dir: string
  cloud: boolean
  cloudOnly?: boolean
  cloudPurge?: boolean
  usedDirs?: string[]
}

export interface WorldBackupWorld {
  name: string
  sizeMB: number
  /** Розмір ще рахується: прийде подією world:measured. */
  measuring?: boolean
  modified: string
  active: boolean
  icon?: string
  config: WorldBackupConfig
  dir: string
  count: number
  last?: string
  movable: number
  sameDisk: boolean
  offline: boolean
  pending: boolean
  cloudAt?: string
  cloudAccount?: string
  info?: import('./worlds/types').WorldInfoDat
  /** Сусідні теки того ж світу (Paper). */
  parts?: string[]
}

export interface WorldBackupsView {
  worlds: WorldBackupWorld[]
  running: boolean
  defaultDir: string
}

export interface WorldCopyPreview {
  levelName?: string
  lastPlayed?: number
  icon?: string
  files: number
  bytes: number
}

export interface CloudAccount {
  id: string
  email: string
}

export interface CloudStatusView {
  configured: boolean
  accounts: CloudAccount[]
  active: string
  limitKBs: number
}

export interface CloudUpdate {
  snapshot: string
  deviceName: string
  at: string
}

/** Стан хмари для плитки й банера: at — остання синхронізація, from і since — звідки й коли новіша копія. */
export interface CloudBadge { state: 'linked' | 'update'; at: string; from?: string; since?: string }

export interface CloudState {
  linked: boolean
  /** Копія є варіантом хмарної мультизбірки. */
  grouped?: boolean
  account?: string
  email?: string
  cloudId?: string
  /** Версія, на якій стоїть збірка. */
  base?: string
  sentAt?: string
  syncedAt?: string
  unsent: boolean
  update?: CloudUpdate | null
  /** Копію прибрали з Диска з іншого ПК. */
  gone?: boolean
  /** Акаунт, з яким пов'язана збірка, від'єднано. */
  lostEmail?: string
  included: string[] | null
  excluded: string[] | null
  look: boolean
  settings: boolean
  error?: string
  undo?: { id: string; at: string; files: number } | null
  parts: { path: string; files: number; bytes: number }[] | null
  changes: { path: string; action: 'add' | 'update' | 'delete'; size: number }[] | null
  more?: number
}

export interface CloudPushRequest {
  kind: CloudKind
  id: string
  account?: string
  included: string[]
  excluded: string[]
  look: boolean
  settings: boolean
  force: boolean
  /** Варіант іде разом із головною збіркою. */
  together?: boolean
}

export interface CloudPushResult {
  needsUpdate: boolean
  deviceName?: string
  files: number
  bytes: number
  newBytes: number
}

export interface CloudChange {
  path: string
  action: 'add' | 'update' | 'delete'
  conflict: boolean
  size: number
  /** Файл того самого мода, який поступиться місцем. */
  replaces?: string
  /** Мод прибрали на цьому ПК, а в хмарі він оновився. */
  removed?: boolean
  /** Можна взяти хмарне й лишити власні параметри. */
  mergeable?: boolean
}

export interface CloudReviewView {
  snapshot: string
  deviceName: string
  at: string
  build?: string
  restore: boolean
  /** Гілки розійшлися: результат треба буде відправити. */
  merge?: boolean
  changes: CloudChange[] | null
}

export interface CloudUsage {
  limit: number
  used: number
  ours: number
  items: { id: string; name: string; kind: 'build' | 'server' | 'world'; bytes: number }[]
}

export interface CloudVersion {
  id: string
  at: string
  branch?: string
  deviceName?: string
  build?: string
  parent?: string
  merged?: string[]
  size?: number
  files?: number
  added?: number
  updated?: number
  deleted?: number
  /** На цій версії стоїть збірка цього ПК. */
  here?: boolean
}

/** Гілка — збірка на певному ПК. state: як вона співвідноситься зі збіркою цього ПК. */
export interface CloudBranch {
  id: string
  deviceName: string
  build?: string
  snapshot: string
  at: string
  mine?: boolean
  latest?: boolean
  state: 'same' | 'ahead' | 'behind' | 'diverged'
}

export interface CloudVersionsView { versions: CloudVersion[]; branches: CloudBranch[] }

export interface CloudFileChange {
  path: string
  action: 'add' | 'update' | 'delete'
  size: number
  oldSize?: number
  from?: string
}

export interface CloudDiffView { against?: string; at?: string; changes: CloudFileChange[] }

export interface CloudFileDiffView { binary?: boolean; lines: { op: ' ' | '+' | '-' | '@'; text?: string; skip?: number }[] }

export interface PackSandboxState { on: boolean; running: boolean; reason?: string; network: boolean }

/** Підсумок одного фонового відправлення (подія cloud:push-done). */
export interface CloudPushDone {
  kind: CloudKind; id: string; name: string
  status: 'sent' | 'same' | 'newer' | 'cancelled' | 'error'
  files: number; bytes: number; newBytes: number; deviceName?: string; error?: string; left: number
}

export interface CloudEntry {
  id: string
  kind: 'build' | 'server'
  name: string
  meta?: Record<string, string>
  head: string
  at: string
  deviceName?: string
  size: number
  localId?: string
  /** Скільки збірок цього ПК уже прив'язано до копії. */
  locals: number
  /** ПК, який зараз відправляє копію: брати її ще не можна. */
  busy?: string
}

export interface CloudWorldCopy {
  cloudId: string
  snapshot: string
  deviceName: string
  at: string
  copyIds?: string[]
}

export interface CloudProgress {
  kind: string
  id: string
  stage: 'scan' | 'upload' | 'download' | 'world' | 'done'
  done: number
  total: number
}

// ServerBackupProgress — дзеркало backend/internal/servers/worlds.go BackupProgress.
export interface ServerBackupProgress {
  serverId: string
  world: string
  stage: string
  files: number
  done: number
  percent: number
  message: string
  path?: string
  error?: string
  auto?: boolean
}

// ServerPlayer — гравець, який зараз на сервері (App.GetServerPlayers).
export interface ServerPlayer {
  name: string
  joinedAt?: number
  source?: string
}

// ServerPlayerPlaytime — накопичений час гри гравця на сервері (App.GetServerPlayerPlaytimes, з <світ>/stats/*.json).
export interface ServerPlayerPlaytime {
  name: string
  uuid: string
  seconds: number
  lastSeen?: number
  online?: boolean
  sessionStart?: number
  unknown?: boolean
}

// RosterPlayer — гравець сервера з ops.json / banned-players.json / usercache.json (App.GetServerRoster).
export interface RosterPlayer {
  name: string
  uuid?: string
  online: boolean
  op: boolean
  banned: boolean
  reason?: string
  opLevel?: number
}

export interface ServerRoster {
  players: RosterPlayer[]
  running: boolean
}

// ServerPlayerEvent — подія "server:player" (вхід/вихід гравця).
export interface ServerPlayerEvent {
  serverId: string
  name: string
  action: 'join' | 'leave' | 'reset'
  at: number
  count: number
  reason?: string
  list: string[]
}

// Дзеркалює структуру LaunchProgress для клієнтського запуску.
export interface ServerBrowserContextView {
  serverId: string
  mcVersion: string
  core: string
  modLoader: string
  pluginLoader: string
  installedMods: string[]
  installedPlugins: string[]
}

export interface ServerInstallProgress {
  stage: string
  percent: number
  message: string
}


// Мережа Velocity (backend/internal/servers/network*.go).
export interface NetworkMemberView {
  serverId: string
  name: string
  core: string
  mcVersion: string
  port: number
  running: boolean
  status: string
  inNetwork: boolean
  order: number
  delaySec: number
  alias: string
  autoStart: boolean
  startsNetwork: boolean
  inTry: boolean
  forcedHost: string
  otherNetwork?: string
  forwarding: '' | 'paper' | 'fabric-proxy' | 'pcf'
  players: string[]
}

export interface NetworkHost {
  host: string
  servers: string[]
}

export interface NetworkRouting {
  try: string[]
  hosts: NetworkHost[]
}

export interface ProxySettings {
  motd: string
  showMaxPlayers: number
  onlineMode: boolean
  forceKeyAuthentication: boolean
  preventClientProxyConnections: boolean
  forwardingMode: 'modern' | 'legacy' | 'bungeeguard' | 'none'
  announceForge: boolean
  kickExistingPlayers: boolean
  pingPassthrough: 'disabled' | 'mods' | 'description' | 'all' | 'custom'
  failoverOnUnexpectedDisconnect: boolean
  compressionThreshold: number
  compressionLevel: number
  loginRatelimit: number
  connectionTimeout: number
  readTimeout: number
  haproxyProtocol: boolean
  tcpFastOpen: boolean
  logCommandExecutions: boolean
  logPlayerConnections: boolean
  queryEnabled: boolean
  queryPort: number
  queryMap: string
  queryShowPlugins: boolean
  samplePlayersInPing: boolean
  logPlayerAddresses: boolean
  bungeePluginChannel: boolean
  showPingRequests: boolean
  announceProxyCommands: boolean
  acceptsTransfers: boolean
  enableReusePort: boolean
  commandRateLimit: number
  forwardCommandsIfRateLimited: boolean
  kickAfterRateLimitedCommands: number
  tabCompleteRateLimit: number
  kickAfterRateLimitedTabCompletes: number
  packetLimitInterval: number
  packetsPerSecond: number
  bytesPerSecond: number
  decompressedBytesPerSecond: number
}

export interface NetworkSettings {
  proxyPort: number
  proxy: ProxySettings
  stopMembersWithProxy: boolean
  lockBackends: boolean
}

export interface NetworkView {
  proxyServerId: string
  proxyName: string
  proxyPort: number
  proxyRunning: boolean
  proxyStatus: string
  networkSaved: boolean
  members: NetworkMemberView[]
  external: ExternalServer[]
  try: string[]
  players: string[]
  hosts: NetworkHost[]
  settings: NetworkSettings
}

// Запис [servers] velocity.toml, якого немає в лаунчері (інша машина тощо).
export interface ExternalServer {
  alias: string
  address: string
  inTry: boolean
  forcedHost?: string
}

// Готова мережа в одній теці (проксі й сервери в підтеках).
export interface NetworkFolderServer {
  dir: string
  name: string
  core: string
  mcVersion: string
  port: number
  known: boolean
  skip?: string
}
export interface NetworkFolderInfo {
  dir: string
  hasProxy: boolean
  servers: NetworkFolderServer[]
}
export interface NetworkImportResult {
  proxyId: string
  added: number
  errors: string[]
}

export interface NetworkIssue {
  level: 'error' | 'warn' | 'info' | 'ok'
  serverId?: string
  title: string
  detail?: string
  fixable?: boolean
  key: string
  ignored?: boolean
}

export type SocialStatus = 'online' | 'away' | 'in_game' | 'offline'
export type SocialConn = 'off' | 'connecting' | 'online'
export type SocialShowTo = 'everyone' | 'friends' | 'nobody'
export type SocialWhoCanMessage = 'friends' | 'everyone' | 'nobody'
export type SocialFriendRequests = 'everyone' | 'friends_of_friends' | 'nobody'

export interface SocialPresence {
  status: SocialStatus
  packName?: string
  packColor?: string
  updatedAt: number
  lastSeenAt?: number
}
export interface RemoteServer {
  ownerId: string; ownerOnline: boolean; id: string; name: string; state: string; color?: string; core?: string
  canStart: boolean; canStop: boolean; canConsole?: boolean; canExec?: boolean
  network?: string; p2p?: boolean; p2pAddr?: string
  icon?: string; img?: string
}
// network — лише для проксі: запуск/зупинка діє й на сервери його мережі.
export interface RemoteGrant { accountId: string; start: boolean; stop: boolean; console: boolean; exec: boolean; network?: boolean; added: number }
export interface RemoteServerAccess { serverId: string; allowStopWithPlayers: boolean; allowPrivileged: boolean; grants: RemoteGrant[] }
export interface RemoteAccessView { paused: boolean; servers: RemoteServerAccess[] }
export interface RemoteAuditEntry { ts: number; friend: string; nick: string; server: string; name: string; op: string; result: string; cmd?: string }
export interface RemoteResultEvent { reqId: string; ownerId: string; serverId: string; op: string; sid?: string; ok: boolean; code?: string; state?: string; final: boolean }
export interface RemoteConsoleEvent { sid: string; ownerId: string; serverId: string; lines?: { i: number; t: string; l: string; x: string }[]; end?: boolean; reason?: string }

export interface SocialFriend {
  accountId: string
  nickname: string
  handle?: string
  bio?: string
  color?: string
  since: number
  presence: SocialPresence
}
export interface SocialInvite {
  id: string
  fromAccountId: string
  fromNickname: string
  fromHandle?: string
  createdAt: number
}
export interface SocialPrivacy {
  showStatusTo: SocialShowTo
  showServerTo: SocialShowTo
  friendRequests: SocialFriendRequests
  whoCanMessage?: SocialWhoCanMessage
}

// ChatMuteState — три рівні муту чатів (бекенд chatmute_shaurma.go).
export interface ChatMuteState {
  all: boolean
  sound: boolean
  muted: string[]
}
export interface SocialState {
  loggedIn: boolean
  conn: SocialConn
  me?: string
  meStatus?: SocialStatus
  friends: SocialFriend[]
  invites: SocialInvite[]
  privacy: SocialPrivacy
  privacyLoaded: boolean
  unread?: Record<string, number>
  activity?: Record<string, number>
  error?: string
  diag?: string
}
export interface SocialBlockedAccount {
  accountId: string
  nickname: string
  handle?: string
  since: number
}
export interface SocialUserHit {
  accountId: string
  nickname: string
  handle?: string
}
export interface SocialPeerProfile {
  accountId: string
  nickname: string
  handle?: string
}
// Профіль друга з сервера (GET /friends/profile/{id}).
export interface SocialFriendProfile {
  accountId: string
  nickname: string
  handle?: string
  since: number
  hidden: boolean
  bio?: string
  color?: string
  createdAt?: number
  gameSeconds?: number
  buildsCount?: number
  friendsCount?: number
  isFriend?: boolean
  mutualCount?: number
  mutualFriends?: { accountId: string; nickname: string }[]
  mutualGroupsCount?: number
  mutualGroups?: { id: string; title: string }[]
  canMessage?: boolean
  canRequest?: boolean
  requestPending?: boolean
  presence?: { status: 'online' | 'away' | 'in_game' | 'offline'; packName?: string; packColor?: string; dropInOpen?: boolean }
}
// Коментар у профілі (до 40 символів; ліміти тримає сервер).
export interface SocialProfileComment {
  id: number
  authorId: string
  nickname: string
  handle?: string
  text: string
  createdAt: number
  reactions?: Record<string, number>
  mine?: string
  canDelete: boolean
}
export interface SocialProfileComments {
  comments: SocialProfileComment[]
  myCount: number
  canPost: boolean
}
// Кому я показую свій профіль (біо, колір, статистику).
export type SocialProfileVisibility = 'everyone' | 'friends' | 'nobody'
export interface SocialPresenceEvent {
  accountId: string
  presence: SocialPresence
}

// Текст повідомлення приходить готовим до показу з internal/social.
export interface SocialChatInvite {
  id: string
  serverAddr: string
  packId?: string
  packName?: string
  expiresAt: number
  revoked: boolean
  active: boolean
}
export interface SocialChatMessage {
  id: number
  from: string
  bodyType: 'text' | 'server_invite' | 'system' | 'build_offer'
  createdAt: number
  plaintext?: string
  unreadable?: boolean
  invite?: SocialChatInvite
  replyToId?: number
  editedAt?: number
  reactions?: SocialReaction[]
}
// Одна реакція на повідомлення (by = accountId того, хто відреагував).
export interface SocialReaction {
  by: string
  emoji: string
}
export interface SocialChatPage {
  messages: SocialChatMessage[]
  hasMore: boolean
  pinned?: SocialChatMessage[]
  reads?: { by: string; upTo: number }[]
}
// chat:deleted — повідомлення видалено «для всіх».
export interface SocialDeletedEvent {
  chatId: string
  messageId: number
  by: string
}
// chat:edited — автор змінив текст повідомлення (plaintext приходить готовим з internal/social).
export interface SocialEditedEvent {
  chatId: string
  messageId: number
  by: string
  editedAt: number
  plaintext?: string
  unreadable?: boolean
}
// chat:pins — повний актуальний список закріплених діалогу.
export interface SocialPinsEvent {
  chatId: string
  pinned: SocialChatMessage[]
  by: string
  action: 'pin' | 'unpin' | 'removed'
  messageId: number
}
export interface SocialChatEvent {
  chatId: string
  from: string
  id: number
  ts: number
  plaintext?: string
  unreadable?: boolean
  bodyType?: string
  mine?: boolean
  replyToId?: number
}
// chat:reactions — повний актуальний список реакцій одного повідомлення.
export interface SocialReactionsEvent {
  chatId: string
  messageId: number
  reactions: SocialReaction[]
  by: string
  emoji: string
  action: 'set' | 'removed'
}
export interface SocialChatAck {
  clientMessageId: string
  chatId: string
  id: number
  ts: number
}
export interface SocialTypingEvent {
  chatId: string
  accountId: string
}
export interface SocialReadEvent {
  chatId: string
  upToMessageId: number
}
export interface SocialServerInviteEvent {
  chatId: string
  from: string
  serverAddr: string
  packId?: string
  packName?: string
  inviteId: string
}

// Окреме вікно (notify.html).
export type SocialNotifyKind = 'chat' | 'invite' | 'group' | 'info' | 'event'

// Семантичний тип багатого сповіщення.
export type NotifyEventKind =
  | 'download_done' | 'install_failed' | 'action_needed' | 'cape_granted'
  | 'friend_request'
  | 'share_build' | 'share_server' | 'share_mod'
  | 'invite_temp' | 'invite_perm'
  | 'server_started' | 'server_stopped'
  | 'profile_comment' | 'profile_reaction'
export interface SocialNotifyPayload {
  groupIcon?: string
  groupColor?: string
  id: string
  kind: SocialNotifyKind
  title: string
  body: string
  accountId: string
  ts: number
  durationMs?: number
  event?: NotifyEventKind
  sub?: string
  chips?: string[]
  icon?: string
  iconName?: string
  color?: string
  packId?: string
  ref?: string
  messageId?: number
}


// Тимчасові запрошення (tinvite_shaurma.go).
export interface LocalServer { port: number; kind: 'lan' | 'server' | 'modded'; motd: string; version: string; players: number; max: number; lan: boolean }
export interface TempInvite { id: string; address: string; subdomain: string; meta: LocalServer; guests: string[]; packId: string; packName: string; udpPort: number }
export interface TempVoiceInfo { detected: boolean; source: '' | 'server' | 'game'; name: string; autoPort: number; sameAsWorld: boolean; configPath?: string; issues: { code: string; severity: 'info' | 'warn' | 'error'; message: string }[] }
export interface TempInviteState { address: string; id: string; active: boolean; host: boolean; kind: string; motd: string; version: string; players: number; max: number; guests?: string[]; permanent?: boolean; status?: 'online' | 'offline' | 'deleted' }

// Авто-починка / дерево залежностей / метрика ресурсів.

export interface RepairFix {
  id: string
  action: string
  label: string
  steps: string[]
  params: Record<string, unknown>
  recommended: boolean
}

export interface RepairIssue {
  id: string
  title: string
  detail: string
  evidence: string[]
  fixes: RepairFix[]
  manual: string
}

export interface RepairReport {
  exitCode: number | null
  issues: RepairIssue[]
  mutedIssues: string[]
}

export interface RepairFixResult {
  id: string
  ok: boolean
  message: string
  needsLogin?: boolean
}

export interface RepairIssueKind {
  id: string
  title: string
}

export interface RepairReportEvent {
  packId: string
  report: RepairReport
}

// repair:progress — який крок лагодження виконується зараз (довгі кроки качають Minecraft/лоадер/Java хвилинами, тож модалка показує прогрес).
export interface RepairProgressEvent {
  packId: string
  done: number
  total: number
  label: string
}

export interface ModGraphDependency {
  id: string
  constraint: string
  optional: boolean
}

export interface ModGraphNode {
  id: string
  file: string
  displayName: string
  version: string
  enabled: boolean
  loader: string
  corrupted: boolean
  description?: string
  color?: string
  dependencies: ModGraphDependency[] | null
  dependents: number
  viaConnector?: boolean
}

export interface ModGraphEdge {
  from: string
  to: string
  optional: boolean
  constraint: string
}

export interface ModGraphMissing {
  id: string
  requiredBy: string
  requiredByAll: string[] | null
  optional: boolean
  disabledFile?: string
}

export interface ModDependencyGraph {
  nodes: ModGraphNode[] | null
  edges: ModGraphEdge[] | null
  missing: ModGraphMissing[] | null
  cycles: string[][] | null
  connector?: boolean
}

export interface ModRemovalImpact {
  modId: string
  breaks: string[] | null
  degrades: string[] | null
}

export interface PackMetricSample {
  t: number
  cpu: number
  ramMb: number
  procs: number
}

export interface PackMetrics {
  packId: string
  running: boolean
  startedAt: number
  endedAt: number
  cores: number
  samples: PackMetricSample[] | null
  curCpu: number
  curRamMb: number
  peakCpu: number
  peakRamMb: number
  avgCpu: number
  avgRamMb: number
  diskMb: number
}


// P2P: голос + жива діагностика (backend/p2p_voice.go).
export interface P2PCheck {
  id: string
  level: 'ok' | 'info' | 'warn' | 'error'
  title: string
  detail?: string
  fix?: 'udp_on' | 'udp_auto' | 'start_p2p' | 'restart_p2p' | 'recheck' | ''
}
export interface VoiceSolution {
  kind: 'svc' | 'plasmo'
  name: string
  where: 'mod' | 'plugin'
  enabled: boolean
  file: string
  configPath?: string
  rawPort: number
  portSet: boolean
  port: number
  sameAsServer: boolean
  bindAddr?: string
}
export interface P2PUDPStats { sessions: number; active: number; pktsOut: number; pktsIn: number }
export interface P2PVoiceProbe { checked: boolean; at: number; listening: boolean; port?: string; detail?: string; closedSec?: number }
export interface P2PVoiceGuest {
  guestIp: string
  remoteAddr?: string
  connectedAt: number
  state: 'ok' | 'silent' | 'no-udp'
  pktsOut: number
  pktsIn: number
}
export interface P2PHostLive {
  active: boolean
  subdomain: string
  address: string
  alive: boolean
  tunnelIp?: string
  localPort?: string
  uptimeSec: number
  guests: number
  access?: string
  disabled?: boolean
  publishedAt?: number
  publishError?: string
  localGameOk: boolean
  localGameErr?: string
  udpPort?: string
  udpError?: string
  udp: P2PUDPStats
  voiceProbe?: P2PVoiceProbe
  voiceGuests?: P2PVoiceGuest[]
  self: { checked: boolean; ok: boolean; at: number; problem?: string }
}
export interface P2PVoiceState {
  serverId: string
  serverPort: number
  subdomain: string
  saved: boolean
  enabled: boolean
  customPort: number
  voiceLimit: number
  maxPlayers: number
  voice: {
    solutions: VoiceSolution[]
    autoPort: number
    effectivePort: number
    issues: { code: string; severity: 'info' | 'warn' | 'error'; message: string }[]
  }
  host: P2PHostLive
  serverStatus: string
  level: 'off' | 'ok' | 'warn' | 'error'
  headline: string
  checks: P2PCheck[]
  autoStart: boolean
  autoStartError?: string
}

// PackServerLink — сервер, що запускається разом зі збіркою (backend/internal/servers/packlink.go).
export interface PackServerLink {
  packId: string
  packName?: string
  serverId: string
  serverName?: string
  serverAddr?: string
  launchWithPack: boolean
  stopWithPack: boolean
  joinOnLaunch: boolean
}

// Сервер за замовчуванням для нових збірок (Налаштування → Нові збірки).
export interface DefaultServer {
  id: string
  name: string
  address: string
  /** Діапазон версій: "" — усі, "1.21.1+", "1.20-1.20.6", "<1.19", "1.21.x", "!1.21.4" (через кому). */
  versions?: string
  enabled: boolean
}

// ── Мультизбірка ──
export type InheritMode = 'sync' | 'once' | 'off'
export interface InheritRule { mode: InheritMode; edit?: 'keep-mine' | 'parent-wins' | 'merge' }
export interface InheritLaunch {
  ram: boolean; java: boolean; jvmArgs: boolean; window: boolean; commands: boolean; account: boolean; autoJoin: boolean
}
export interface InheritRules {
  schema?: number
  parent: string
  storage: 'shared' | 'full-folder'
  categories: Record<string, InheritRule>
  paths?: { path: string; mode: InheritMode; edit?: string }[]
  mods?: { modId: string; mode: InheritMode }[]
  launch: InheritLaunch
}
export interface VariantInfo {
  id: string; name: string; label: string; root: boolean; parent?: string; copiedFrom?: string
  mcVersion: string; loader: string; loaderVersion?: string; running: boolean
  modes?: Record<string, InheritMode>; launchInherit: boolean
  conflicts?: string[]; missing?: string[]; problems?: VariantProblem[]; canRollback: boolean; sidebar?: boolean
}
/** Файл основи, якого варіант не отримав: зник із теки, поступився власному моду або його не вдалося поставити. */
export interface VariantProblem {
  kind: 'missing' | 'skipped' | 'failed'
  path?: string; name?: string; version?: string; hasIcon?: boolean
  own?: string; ownVersion?: string
  reason?: 'busy' | 'denied' | 'virus' | 'full' | 'gone' | 'changed' | 'other'; detail?: string
}
export interface SharedFileInfo { path: string; level: string; members: string[]; conflicts: number; canUndo: boolean }
export interface MultiView { root: string; name: string; variants: VariantInfo[]; shared: SharedFileInfo[]; exportId?: string; shareId?: string }
export interface VariantReport {
  added: number; updated: number; removed: number
  conflicts?: string[]; missing?: string[]; skipped?: string[]; copied?: boolean; paths?: string[]
}
export interface VariantFile { path: string; size: number; modId?: string; name?: string; version?: string; hasIcon?: boolean }
export interface VariantPreview {
  categories: { id: string; files: number; bytes: number }[]
  files: VariantFile[]; worlds: string[]; sharedStorage: boolean
}
export interface CreateVariantRequest {
  parent: string; label: string; empty: boolean
  mcVersion: string; loader: string; loaderVersion: string
  rules?: InheritRules; worlds: string[]; copyExport: boolean
  form?: CustomPackFormParams
}
export interface ConflictRow { key: string; values: Record<string, string> }
export interface TrashedVariant { key: string; id: string; name: string; deletedAt: string; worlds: number; until: string }

// Посилання shaurma://launch/… (App.TakeLaunchLink).
export interface LaunchLink { packId: string; packName: string; world?: string; server?: string; error?: string }

// Група збірок зі спільними налаштуваннями (App.GetSyncGroups).
export interface SyncGroup { id: string; name: string; kinds: string[]; packs: string[]; configs?: string[] }
export interface SyncEntry {
  rev: number; at: number; packId?: string; packName?: string; undo?: boolean; total: number
  changes: { kind: string; item: string; action: 'add' | 'change' | 'remove' }[]
}

// Група модів збірки (App.GetModGroups).
export interface ModGroup { id: string; name: string; color?: string; mods: string[] }

// Файли модів, яких немає серед відомих (App.CheckModFiles / CheckModpackFiles).
export interface UnknownFile { name: string; sha1: string; size: number }
export interface UnknownResult { unknown: UnknownFile[]; complete: boolean }
export interface ModTrustView { folders: string[]; files: { sha1: string; name: string; at: number }[] }

// Запис журналу встановлень (App.ListInstalls).
export interface InstallJob {
  id: string
  kind: 'pack' | 'update' | 'minecraft' | 'migrate' | 'server'
  target: string
  title: string
  state: 'running' | 'paused' | 'done' | 'failed' | 'cancelled' | 'interrupted'
  startedAt: number
  endedAt?: number
  stages: { name: string; at: number }[]
  percent: number
  file?: string
  files?: number
  filesTotal?: number
  bytes?: number
  bytesTotal?: number
  error?: string
  rolledBack?: boolean
  canRetry: boolean
}

/** Налаштування твінків збірки; у nick {num} замінюється номером. */
export interface TwinSettings {
  count: number
  ramMb: number
  nick: string
  server: string
  showWindow: boolean
  delaySec: number
}

export interface TwinView {
  num: number
  nick: string
  status: 'stopped' | 'waiting' | 'starting' | 'loading' | 'connecting' | 'online' | 'kicked' | 'stopping' | 'failed'
  message?: string
  visible: boolean
  startedAt?: number
}

export interface TwinsView {
  settings: TwinSettings
  twins: TwinView[]
  windowControl: boolean
}
