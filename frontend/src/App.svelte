<script lang="ts">
  import { pinnedServers, loadPinnedServers, pingAllPinned, pingOnePinned, reorderPinnedServers, unpinPinnedServer } from './lib/servers/pinnedServersStore.svelte'
  import { storage, invalidateStorageInfo, loadStorageInfo, clearPackLogs, analyzeUnusedJava, openJavaModal, analyzeStorageVersions, openVersionsModal, cleanupUnusedVersions, analyzeOrphanLibs, openOrphanLibsModal, cleanupOrphanLibs, analyzeOrphanAssets, openOrphanAssetsModal, cleanupOrphanAssets, loadStorageSuggestions, storageTabSetup, cleanupUnusedJava } from './lib/settings/storageStore.svelte'
  import { buildToPack, packIconSrc, glowClass, launchStageIcon, syncStageIcon, loaderImgFor, spBtnClass, spBtnTitle, packSubText, statusBtnClass, statusTitle } from './lib/packs/packTile'
  import { setCssUIZoom, applyUIScale } from './lib/ui/zoom'
  import { skinHeadDataUrl, capeFrontDataUrl } from './lib/wardrobe/skinImages'
  import { withBundledFonts } from './lib/ui/fonts'
  import { errorText } from './lib/ui/errors'
  import { tip as launcherTip } from './lib/friends/tooltip'

  import UiModal from './lib/ui/UiModal.svelte'
  import QuickSettingModal from './lib/settings/QuickSettingModal.svelte'
  import P2PNetworkDialog from './lib/servers/P2PNetworkDialog.svelte'
  import NewCapesModal from './lib/wardrobe/NewCapesModal.svelte'
  import './lib/settings/settings.css'
  import './style.css'
  import { onMount, onDestroy, untrack } from 'svelte'
  import { fade, fly, slide } from 'svelte/transition'
  import { flip } from 'svelte/animate'
  import { cubicOut, quintOut } from 'svelte/easing'
  import { t, setLanguage, getLanguage, languageTemplateJson, registerCustomLanguage, removeCustomLanguage, getCustomLanguages, onLanguageChange, p2pRejectTexts } from './lib/i18n.svelte'
  import { pirateNicknameError } from './lib/ui/validation'
  import { lazyComponent, preloadWhenIdle } from './lib/ui/lazy.svelte'
  import { toBrowserServer, type BrowserServer } from './lib/servers/serverTargets'
  import { applyAccent, applyTheme, applyFont, applyAnimations, applyPerformanceMode, applyPlatform, loadConsoleFonts, consoleFontValues, fontFamilyFromPath, registerBundledFonts } from './lib/ui/theme.svelte'
  import { installPressFx } from './lib/ui/pressFx'
  import { slideTabs } from './lib/ui/slideTabs'
  import { installRangeFx } from './lib/ui/rangeFx'
  import { sharedPackPicker } from './lib/packs/packPickerStore.svelte'
  import { App, on, Application, Window, withCallTimeout, type SignInResult, type DeviceChoice } from './lib/wails'
  import { startUIPerfWatch } from './lib/perfwatch'
  import { machineLoad, watchMachineLoad } from './lib/ui/load.svelte'
  import { flushAllPendingConfigs } from './lib/packs/pendingConfigFlush'
  import { toast, confirmDialog, confirmChoice, setToastAvatar } from './lib/ui/toast.svelte'
  import { resolveSettingRef, tp, settingPathText } from './lib/settings/nav'
  import type { Account, Settings, SyncProgress, BrowserEntry, BrowserVersionView, PackIndexEntry, SettingDef, UpdateInfo, FolderPaths, BuildView, BuildProgress, BuildStartEvent, LaunchProgress, PreLaunchModIssues, LaunchWarnings, PackFolder, BlockedCFMod, SystemInfo, AnalyticsSummary, SkinPreset, DBHealth, AutoPackView, ServerPlayerEvent } from './lib/types'
  import { autoPackIcons } from './lib/packs/autoPackIcons'
  import type { PackRow, PackFolderRow, PackPickerItem } from './lib/packs/PackPicker.svelte'
  import PackPicker from './lib/packs/PackPicker.svelte'
  import FolderViewModal from './lib/packs/FolderViewModal.svelte'
  import FolderEditorModal from './lib/packs/FolderEditorModal.svelte'
  import { safeFolderIcon } from './lib/packs/folderMeta'
  import LauncherMigrationModal from './lib/settings/LauncherMigrationModal.svelte'
  import ShortcutDialog from './lib/launch/ShortcutDialog.svelte'
  const Wizard = lazyComponent(() => import('./lib/wizard/Wizard.svelte'))
  import BirthdayMode from './lib/layout/BirthdayMode.svelte'
  import Toasts from './lib/ui/Toasts.svelte'
  import CloudHost from './lib/cloud/CloudHost.svelte'
  import { worldNav } from './lib/worlds/worldStore.svelte'
  import { cloud, cloudJob, cloudJobIcon, cloudJobText, openCloud, syncCloud } from './lib/cloud/cloudStore.svelte'
  import { originLabel } from './lib/cloud/groups'
import AIAgentIndicator from './lib/aiagent/AIAgentIndicator.svelte'
  import { aiBusyLabel, initAIEdit } from './lib/aiagent/aiAgentEdit.svelte'
  import NewScreenshotWidget from './lib/packs/NewScreenshotWidget.svelte'
  import { initShareStore, shareRecoverable, shareUi, showOffer } from './lib/friends/shareStore.svelte'
  import P2PJoinModal from './lib/servers/components/P2PJoinModal.svelte'
  import ConfirmModal from './lib/ui/ConfirmModal.svelte'
  import HiddenPacks from './lib/packs/HiddenPacks.svelte'
  import UnknownFilesModal from './lib/packs/UnknownFilesModal.svelte'
  import { askUnknown, bindUnknownSetting, confirmPack } from './lib/packs/unknownFiles.svelte'
  import QuitProgressModal from './lib/ui/QuitProgressModal.svelte'
  import ErrorPanel from './lib/ui/ErrorPanel.svelte'
  const MascotSettings = lazyComponent(() => import('./lib/mascot/MascotSettings.svelte'))
  const PackInstancePage = lazyComponent(() => import('./lib/packs/PackInstancePage.svelte'))
  import LaunchIntro from './lib/layout/LaunchIntro.svelte'
  const CreatePackPage = lazyComponent(() => import('./lib/packs/CreatePackPage.svelte'))
  const CreateVariantPage = lazyComponent(() => import('./lib/multi/CreateVariantPage.svelte'))
  import { variantDone, type VariantCreated } from './lib/multi/variantJobs'
  import DeleteMultiModal from './lib/multi/DeleteMultiModal.svelte'
  import CoachTour from './lib/layout/CoachTour.svelte'
  const AnalyticsPanel = lazyComponent(() => import('./lib/settings/AnalyticsPanel.svelte'))
  const WorldPage = lazyComponent(() => import('./lib/worlds/WorldPage.svelte'))
  const CloudBuildPage = lazyComponent(() => import('./lib/cloud/CloudBuildPage.svelte'))
  const FriendsPage = lazyComponent(() => import('./lib/friends/FriendsPage.svelte'))
  import AddFriendModal from './lib/friends/AddFriendModal.svelte'
  import { parseFriendLink, type FriendLink } from './lib/friends/friendLink'
  const Wardrobe = lazyComponent(() => import('./lib/wardrobe/Wardrobe.svelte'))
  import PinnedServersSection from './lib/servers/PinnedServersSection.svelte'
  const ContentBrowser = lazyComponent(() => import('./lib/catalog/ContentBrowser.svelte'))
  const ModpackPage = lazyComponent(() => import('./lib/catalog/ModpackPage.svelte'))
  const AuthorPage = lazyComponent(() => import('./lib/catalog/AuthorPage.svelte'))
  import VariantTarget from './lib/multi/VariantTarget.svelte'
  const ExportPackModal = lazyComponent(() => import('./lib/packs/ExportPackModal.svelte'))
  const DuplicatePackModal = lazyComponent(() => import('./lib/packs/DuplicatePackModal.svelte'))
  import Topbar from './lib/layout/Topbar.svelte'
  import Sidebar from './lib/layout/Sidebar.svelte'
  import BlockedModsDialog from './lib/packs/BlockedModsDialog.svelte'
  import PreLaunchModsWarning from './lib/packs/PreLaunchModsWarning.svelte'
  import MascotLayer from './lib/mascot/MascotLayer.svelte'
  import { theft } from './lib/mascot/theft.svelte'
  import LaunchIssuesModal from './lib/launch/LaunchIssuesModal.svelte'
  import type { LaunchIssue } from './lib/types'
  import PackHealthCheck from './lib/packs/PackHealthCheck.svelte'
  import RamWarningModal from './lib/launch/RamWarningModal.svelte'
  import ControllerPromptModal from './lib/launch/ControllerPromptModal.svelte'
  import { initControllerNav, setPadHandlers } from './lib/ui/controller'
  import { pad, loadBigPicturePref, bigPictureOffered, markBigPictureOffered } from './lib/ui/controllerState.svelte'
  import { applyBigPicture } from './lib/ui/controllerMode'
  import ControllerHints from './lib/ui/ControllerHints.svelte'
  import ControllerTransition from './lib/ui/ControllerTransition.svelte'
  import ControllerLaunchFx from './lib/ui/ControllerLaunchFx.svelte'
  import { playPadSound } from './lib/ui/controllerSound'
  import ControllerHelp from './lib/ui/ControllerHelp.svelte'
  import ControllerKeyboard from './lib/ui/ControllerKeyboard.svelte'
  import ControllerNav from './lib/layout/ControllerNav.svelte'
  import ControllerHome, { type BpItem } from './lib/launch/ControllerHome.svelte'
  import CrashModal from './lib/launch/CrashModal.svelte'
  import AutoRepairDialog from './lib/launch/AutoRepairDialog.svelte'
  import LoginModal from './lib/account/LoginModal.svelte'
  import SkinNickModal from './lib/wardrobe/SkinNickModal.svelte'
  import NickChoiceModal from './lib/account/NickChoiceModal.svelte'
  import DeviceLimitModal from './lib/account/DeviceLimitModal.svelte'
  import SkinOfferModal from './lib/wardrobe/SkinOfferModal.svelte'
  import SkinReloginModal from './lib/wardrobe/SkinReloginModal.svelte'
  import MsReloginModal from './lib/account/MsReloginModal.svelte'
  import RenameAccountModal from './lib/account/RenameAccountModal.svelte'
  import GlobalSearchModal from './lib/layout/GlobalSearchModal.svelte'
  const SettingsPage = lazyComponent(() => import('./lib/settings/SettingsPage.svelte'))
  const ServersLibraryPage = lazyComponent(() => import('./lib/servers/ServerLibraryPage.svelte'))
  const ServerInstancePage = lazyComponent(() => import('./lib/servers/ServerInstancePage.svelte'))
  const ServerWizard = lazyComponent(() => import('./lib/servers/ServerWizard.svelte'))
  import { grpTitleKeys, normalizeSectionId } from './lib/settings/settingsMeta'
  import { searchSettings as searchSettingsIndex, labelKeyOf, revealSetting, settingsSectionById } from './lib/settings/registry'
  import { packAsset, isGifAsset } from './lib/packs/packAssets.svelte'
  import { orderMainBuildViews, orderFlatBuildViews, deriveServerFolders, mergeFolders } from './lib/packs/packOrder'
  import AnimatedIcon from './lib/ui/AnimatedIcon.svelte'
  import FolderTile from './lib/packs/FolderTile.svelte'
  import { windowVisibility } from './lib/ui/visible.svelte'
  import Snowfall from './lib/winter/Snowfall.svelte'
  import { winterActive } from './lib/winter/season'
  import './lib/winter/winter.css'
  import { windowActive as windowActiveState, initWindowActive, setInactiveFreeze } from './lib/ui/windowActive.svelte'
  import { launchStageLabel, launchStageColor, launchStagePct, downloadStageLabel, downloadStageColor } from './lib/launch/launchStages'
  import { getUIState, updateUIState, pushPackHistory, removePackState, resolveOpenPackId, readContentScroll, restoreContentScroll, setPackUI, initUIState, flushUIState } from './lib/layout/uiState'
  import steveHead from './assets/images/steve-head.png'

  let currentPage = $state('instances')
  let openServerId = $state('')
  let openRemote = $state<{ ownerId: string; serverId: string } | null>(null)
  let openServerAutoStart = $state(false)
  let showServerWizard = $state(false)
  let serverWizardTab = $state<'create' | 'cloud'>('create')
  let sbResizing = $state(false)
  let accDropdownOpen = $state(false)
  let settingsTab = $state('general')
  let instanceTab = $state('shaurma')

  let accounts = $state<Account[]>([])
  let networkOnline = $state(true)
  let activeAccountId = $state('')
  let settings = $state<Settings>({
    language: 'uk', accent: 'orange', accentCustom: '#ff8a00', theme: 'dark', font: 'inter', fontPath: '',
    animationsEnabled: true,
    sidebarWidth: 220, sidebarScale: 1, sidebarOnlyPinned: false,
    themeCustomBg: '#0f0f0f', themeCustomCard: '#161616', themeCustomText: '#ffffff',
    autoUpdate: true, updateChannel: 'stable',
    startupMode: 'window', closeAction: 'quit', minimizeAction: 'taskbar', gameLaunchAction: 'keep', gameLaunchDelaySec: 0, gameExitAction: 'restore', restoreOnCrash: true,
    showConsole: false, saveLogs: true,
    instanceDir: '', javaPath: '', maxRAM: 4096, javaArgs: '', activeAccountId: '',
    consoleMaxLines: 10000, consoleInfoColor: '#8fd3ff', consoleWarnColor: '#ffd166', consoleErrorColor: '#ff6b6b', consoleWrap: false, consoleFontSize: 12, consoleFontFamily: 'mono',
    consoleFontMode: 'all', consoleInfoFont: 'mono', consoleWarnFont: 'mono', consoleErrorFont: 'mono', consoleFontPath: '',
    consoleAI: true, consoleAIKey: '', showConsoleOnLaunch: false, showConsoleOnCrash: true, showConsoleOnClose: false, disableAutoRepair: false,
    maxConcurrentDownloads: 10, maxRetries: 6, httpTimeoutSec: 60,
    preLaunchCommand: '', wrapperCommand: '', postExitCommand: '', envVars: '',
    fullscreen: false, windowWidth: 854, windowHeight: 480, confirmOnStop: true,
    showRamWarnings: true,
    warnUnknownFiles: true,
    showServerWarnings: true,
    serverWarnIgnoreRam: false, serverWarnIgnoreJava: false, serverWarnIgnoreDisk: false, serverWarnIgnoreCrash: false,
    showGameTime: false, recordGameTime: true, showTotalGameTime: false, gameTimeInHours: false,
    showSessionTime: true, showGameTimeOnPage: true,
    tempModsDeleteByDefault: false,
    discordRpcEnabled: true, discordRPCDetails: '{pack}', discordRPCState: '{list}',
    cleanupAfterPackDelete: true
  })
  let settingsSchema = $state<SettingDef[]>([])

  let playtimes = $state<Record<string, number>>({})
  let analytics = $state<AnalyticsSummary | null>(null)
  let folderPaths = $state<FolderPaths | null>(null)
  let fontsDir = $state('')
  let fontsDirLoaded = false
  async function loadFontsDir(force = false) {
    if (fontsDirLoaded && !force) return
    fontsDirLoaded = true
    try { fontsDir = await App.GetFontsDir() } catch (e) {
      fontsDirLoaded = false
      console.error('loadFontsDir:', e)
    }
  }
  let aboutVersion = $state('')
  let updateResult = $state<UpdateInfo | null>(null)
  let gameRunning = $state(false)
  let browserPackContext = $state<{ id: string; name: string; mcVersion: string; loader: string; projectType?: string; isServer?: boolean } | null>(null)
  let browserServerContext = $state<{ id: string; name: string; mcVersion: string; loader: string; kind: 'mods' | 'plugins' } | null>(null)
  let browserServers = $state<BrowserServer[]>([])
  let browserServersAt = 0
  let browserServersPrevPage = ''

  let serverNamesCache: Record<string, string> = {}
  let serverNamesBusy = false
  function loadServerNames() {
    if (serverNamesBusy) return
    serverNamesBusy = true
    App.ListServers()
      .then((list) => {
        const map: Record<string, string> = {}
        for (const s of list ?? []) map[s.id] = s.name
        serverNamesCache = map
      })
      .catch(() => {})
      .finally(() => { serverNamesBusy = false })
  }

  function reloadBrowserServers(force = false) {
    if (!force && Date.now() - browserServersAt < 3_000) return
    browserServersAt = Date.now()
    App.ListServers()
      .then((list) => {
        browserServers = (list ?? []).map(toBrowserServer)
      })
      .catch((e) => { browserServersAt = 0; console.error(e) })
  }
  $effect(() => {
    const page = currentPage
    const entered = page === 'browser' && browserServersPrevPage !== 'browser'
    browserServersPrevPage = page
    if (entered) reloadBrowserServers(true)
  })
  // browserProject — відкрита сторінка модпаку (інтернет-збірка чекає «Завантажити»).
  type BrowserProjectRoute = {
    source: string
    projectId: string
    versionId?: string
    parent?: BrowserProjectRoute
    /** Збірка чи сервер, звідки відкрили сторінку: «Назад» повертає туди. */
    from?: { kind: 'pack' | 'server'; id: string }
  }
  let browserProject = $state.raw<BrowserProjectRoute | null>(null)
  let browserCategoryNavigation = $state.raw<{ source: string; projectType: string; name: string } | null>(null)
  let browserQueryNavigation = $state.raw<{ text: string } | null>(null)
  function browserProjectBack() {
    const { parent, from } = browserProject ?? {}
    browserProject = parent ?? null
    if (parent || !from) return
    browserPackContext = null
    openOwner(from.kind, from.id)
  }
  let browserAuthor = $state<{ source: string; authorId: string; authorName: string } | null>(null)

  let browserVisited = $state(false)
  $effect(() => {
    if (currentPage === 'browser') browserVisited = true
  })
  // [збірка-фільтр] › Браузер контенту › Розділ › [іконка] Проєкт › Автор.
  type CbSection = { id: string; label: string; icon: string; color: string }
  let browserState = $state<{ section: CbSection; pack: { id: string; name: string; img: string; icon: string; color: string; isServer: boolean } | null } | null>(null)
  let browserProjectMeta = $state<{ source: string; projectId: string; name: string; iconUrl: string; projectType: string } | null>(null)
  $effect(() => {
    const onState = (e: Event) => { browserState = (e as CustomEvent).detail ?? null }
    const onProj = (e: Event) => { browserProjectMeta = (e as CustomEvent).detail ?? null }
    window.addEventListener('browser:state', onState)
    window.addEventListener('browser:project', onProj)
    return () => { window.removeEventListener('browser:state', onState); window.removeEventListener('browser:project', onProj) }
  })
  function cbSectionFor(type: string): CbSection | null {
    const map: Record<string, CbSection> = {
      modpack: { id: 'modpack', label: t('browser.tab.modpacks'), icon: 'ti-package', color: 'var(--orange)' },
      mod: { id: 'mod', label: t('browser.tab.mods'), icon: 'ti-puzzle', color: 'var(--green)' },
      plugin: { id: 'plugin', label: t('browser.tab.plugins'), icon: 'ti-plug', color: '#14b8a6' },
      resourcepack: { id: 'resourcepack', label: t('browser.tab.resourcepacks'), icon: 'ti-photo', color: 'var(--violet)' },
      shader: { id: 'shader', label: t('browser.tab.shaders'), icon: 'ti-brush', color: '#ff6b9d' },
      datapack: { id: 'datapack', label: t('browser.tab.datapacks'), icon: 'ti-database', color: 'var(--blue)' },
    }
    return map[type] ?? null
  }
  function cbGoto(id: string) {
    browserProject = null; browserAuthor = null
    window.dispatchEvent(new CustomEvent('browser:goto', { detail: { id } }))
  }
  const browserTrail = $derived.by(() => {
    if (currentPage !== 'browser') return null
    const inProject = !!browserProject
    const items: { key: string; label: string; icon?: string; img?: string; color?: string; onclick?: (() => void) | null }[] = []
    let pk: { id: string; name: string; img: string; icon: string; color: string; isServer: boolean } | null = null
    if (inProject) {
      const c = browserPackContext
      if (c) {
        const bp = browserPacks.find(p => p.id === c.id)
        pk = { id: c.id, name: c.name, img: packAsset(bp?.iconUrl) || '', icon: bp?.icon || (c.isServer ? 'ti-server' : 'ti-puzzle'), color: bp?.color || '', isServer: !!c.isServer }
      }
    } else pk = browserState?.pack ?? null
    if (pk) {
      const id = pk.id
      items.push({ key: 'pack:' + id, label: pk.name, img: pk.img || undefined, icon: pk.icon, color: pk.color || undefined, onclick: () => openOwner(pk!.isServer ? 'server' : 'pack', id) })
    }
    items.push({ key: 'browser', label: t('nav.browser'), icon: 'ti-package', onclick: inProject || browserAuthor ? () => { browserProject = null; browserAuthor = null } : null })
    const meta = inProject && browserProjectMeta && browserProjectMeta.projectId === browserProject!.projectId ? browserProjectMeta : null
    const sec = inProject ? (meta ? cbSectionFor(meta.projectType) : null) : browserState?.section ?? null
    if (sec) items.push({ key: 'sec:' + sec.id, label: sec.label, icon: sec.icon, color: sec.color, onclick: inProject || browserAuthor ? () => cbGoto(sec.id) : null })
    if (inProject) {
      items.push({
        key: 'proj:' + browserProject!.projectId,
        label: meta?.name || '…',
        img: meta?.iconUrl || undefined,
        icon: meta ? (sec?.icon ?? 'ti-cube') : 'ti-loader-2',
        color: sec?.color,
        onclick: browserAuthor ? () => { browserAuthor = null } : null,
      })
      if (browserAuthor) items.push({ key: 'author:' + browserAuthor.authorId, label: browserAuthor.authorName, icon: 'ti-user' })
    }
    return items
  })

  let serverMeta = $state<{ id: string; name: string } | null>(null)
  $effect(() => {
    const on = (e: Event) => { serverMeta = (e as CustomEvent).detail ?? null }
    window.addEventListener('server:meta', on)
    return () => window.removeEventListener('server:meta', on)
  })
  let friendsMeta = $state<{ kind: string; id: string; name: string } | null>(null)
  $effect(() => {
    const on = (e: Event) => { friendsMeta = (e as CustomEvent).detail ?? null }
    window.addEventListener('friends:meta', on)
    return () => window.removeEventListener('friends:meta', on)
  })
  // Назва варіанта відкритої збірки та її головна; null — варіантів немає.
  const openVariant = $derived.by(() => {
    const own = builds.find(b => b.build.id === openPackId)?.build
    const group = own?.group
    if (!group || !builds.some(b => b.build.group === group && b.build.id !== group)) return null
    const main = builds.find(b => b.build.id === group)?.build
    return main ? { main: main.name, label: own.variantLabel || t('multi.main') } : null
  })

  type TrailEntry = { key: string; label: string; icon?: string; img?: string; color?: string; onclick?: (() => void) | null }
  const sectionTrail = $derived.by((): TrailEntry[] | null => {
    const page = currentPage
    const root = (deeper: boolean, fn: () => void): TrailEntry => ({
      key: 'root:' + page, label: t(pageTitles[page]), icon: pageIcons[page], onclick: deeper ? fn : null,
    })
    if (page === 'instances') {
      if (showCreatePack) {
        return [
          root(true, closeCreatePack),
          { key: 'create', label: t('createPack.title'), icon: 'ti-plus', onclick: null },
          { key: 'create:' + createPackTab, label: t(createPackTab === 'cloud' ? 'cloud.fromCloud' : 'createPack.tab.' + createPackTab), icon: createPackTab === 'import' ? 'ti-file-import' : createPackTab === 'cloud' ? 'ti-cloud' : 'ti-hammer', onclick: null },
        ]
      }
      if (openPackId) {
        const pk = openPack
        if (variantBase) {
          return [
            root(true, () => navigate('instances')),
            { key: 'pack:' + openPackId, label: pk?.name ?? '…', img: packAsset(builds.find(b => b.build.id === openPackId)?.build.iconUrl) || undefined, icon: pk?.icon || 'ti-box', color: pk?.color || undefined, onclick: closeCreateVariant },
            { key: 'variant:new', label: t('multi.newVariant'), icon: 'ti-plus', onclick: null },
          ]
        }
        const own = builds.find(b => b.build.id === openPackId)?.build
        const items: TrailEntry[] = [
          root(true, () => navigate('instances')),
          { key: 'pack:' + openPackId, label: openVariant?.main ?? pk?.name ?? '…', img: packAsset(own?.iconUrl) || undefined, icon: pk?.icon || 'ti-box', color: pk?.color || undefined, onclick: null },
        ]
        if (openVariant) items.push({ key: 'variant:' + openPackId, label: openVariant.label, icon: 'ti-versions', onclick: null })
        return items
      }
      return null
    }
    if (page === 'analytics') {
      return [{ key: 'inst', label: t('nav.instances'), icon: pageIcons.instances, onclick: () => navigate('instances') }, { key: 'an', label: t('nav.analytics'), icon: pageIcons.analytics, onclick: null }]
    }
    if (page === 'world' && worldNav.route) {
      const r = worldNav.route
      const list = r.kind === 'server' ? 'servers' : 'instances'
      return [
        { key: 'root:' + list, label: t(pageTitles[list]), icon: pageIcons[list], onclick: () => navigate(list) },
        { key: 'own:' + r.id, label: r.owner || '…', img: r.kind === 'pack' ? packAsset(builds.find(b => b.build.id === r.id)?.build.iconUrl) || undefined : undefined, icon: r.kind === 'server' ? 'ti-server-2' : 'ti-box', onclick: () => openOwner(r.kind, r.id) },
        { key: 'worlds', label: t('wm.worlds'), icon: 'ti-world', onclick: closeWorld },
        { key: 'world:' + r.world, label: r.title, img: r.icon, icon: 'ti-map-2', onclick: null },
      ]
    }
    if (page === 'cloudpack' && cloud.target) {
      const c = cloud.target
      const own: TrailEntry = { key: 'cloud:' + c.id + (c.item?.cloudId ?? ''), label: c.name, img: c.kind === 'pack' ? packAsset(builds.find(b => b.build.id === c.id)?.build.iconUrl) || undefined : undefined,
        icon: c.kind === 'server' ? 'ti-server-2' : 'ti-box', onclick: c.id ? () => openOwner(c.kind, c.id) : null }
      return [{ key: 'root:cloud', label: t('cloud.btn'), icon: 'ti-cloud', onclick: () => navigate('cloud') }, own]
    }
    if (page === 'servers') {
      if (showServerWizard) return [root(true, () => { showServerWizard = false }), { key: 'new', label: t('servers.lib.create'), icon: 'ti-plus', onclick: null }]
      if (openRemote || openServerId) {
        const id = openRemote ? openRemote.serverId : openServerId
        return [
          root(true, () => { openRemote = null; openServerId = ''; openServerAutoStart = false }),
          { key: 'srv:' + id, label: serverMeta && serverMeta.id === id ? serverMeta.name : '…', icon: openRemote ? 'ti-cloud' : 'ti-server-2', onclick: null },
        ]
      }
      return null
    }
    if (page === 'friends') {
      if (!friendsMeta) return null
      return [
        root(true, () => window.dispatchEvent(new CustomEvent('friends:close'))),
        { key: 'fr:' + friendsMeta.id, label: friendsMeta.name || '…', icon: friendsMeta.kind === 'group' ? 'ti-users-group' : 'ti-user', onclick: null },
      ]
    }
    if (page === 'settings') {
      const sec = settingsSectionById[normalizeSectionId(settingsTab)] ?? settingsSectionById.general
      return [
        root(true, () => { settingsTab = 'general' }),
        { key: 'st:' + sec.id, label: t(sec.titleKey), icon: sec.icon, onclick: null },
      ]
    }
    return null
  })

  let browserScrolled = $state(false)
  $effect(() => {
    const onScroll = (e: Event) => {
      browserScrolled = !!((e as CustomEvent<{ scrolled: boolean }>).detail?.scrolled)
    }
    window.addEventListener('browser:scroll', onScroll)
    return () => window.removeEventListener('browser:scroll', onScroll)
  })

  let updateSourceDialog = $state<{ packId: string; name: string; versions: BrowserVersionView[]; loading: boolean; selected: string; running: boolean } | null>(null)
  let folderEditor = $state<{ id: string; name: string; color: string; icon: string; mode: 'create' | 'edit'; selected: Set<string> } | null>(null)
  let gameCrashed = $state(false)
  let sessionStartedAtByBuild = $state<Record<string, number>>({})
  let launchedPackId = $state<string | null>(null)
  let launchStarting = $state<Set<string>>(new Set())
  function isLaunchStarting(id: string) { return launchStarting.has(id) }
  // Поки файли збірки читає чи пише хмара, гра їх зіпсувала б.
  function cloudBlocksLaunch(id: string): boolean {
    if (!cloudJob(id)) return false
    toast(t('cloud.job.locked'), 'info')
    return true
  }
  function markLaunchStarting(id: string) {
    if (launchStarting.has(id)) return false
    launchStarting = new Set(launchStarting).add(id)
    return true
  }
  function clearLaunchStarting(id: string) {
    if (!launchStarting.has(id)) return
    const next = new Set(launchStarting)
    next.delete(id)
    launchStarting = next
  }
  // Скасування до виклику бекенда: кожне «Скасувати» зупиняє поточну спробу запуску.
  const launchCancelGen = new Map<string, number>()
  const launchInBackend = new Set<string>()
  function launchAttempt(id: string) {
    const gen = launchCancelGen.get(id) ?? 0
    return () => (launchCancelGen.get(id) ?? 0) !== gen
  }
  let consoleSignal = $state(0)
  let modsFocusSignal = $state(0)
  let gallerySignal = $state(0)
  function openGalleryFor(packId: string) {
    gallerySignal++
    openPackPage(packId)
  }
  let crashBannerHidden = $state(false)
  function crashBannerDontShow() {
    crashBannerHidden = true
    try { localStorage.setItem('shaurma.crashBannerHidden', '1') } catch (e) { }
  }
  function crashBannerDismiss() {
    gameCrashed = false
  }
  // Відкрити консоль з модалки краху: закриваємо модалку, переходимо на сторінку збірки, яка впала, і відкриваємо її вкладку «Консоль».
  function crashBannerOpenConsole() {
    gameCrashed = false
    if (launchedPackId) {
      consoleSignal++
      openPackPage(launchedPackId)
    }
  }
  const AUTO_REPAIR_OFF = false
  let repairDialog = $state<null | { packId: string; report: import('./lib/types').RepairReport }>(null)
  function closeRepairDialog() {
    repairDialog = null
  }
  let modalLogin = $state(false)
  let loginGate = $state(false)
  let migrationOpen = $state(false)
  let migrationInitial = $state<import('./lib/types').MigrationLauncher[]>([])
  let migrationPromptDone = $state(false)
  let dbHealthInfo = $state<DBHealth | null>(null)
  let isShaurmaEdition = $state(false)
  let skinSupport = $state(false)
  const skinsEnabled = $derived(skinSupport)
  let openPackId = $state<string | null>(null)
  let builds = $state<BuildView[]>([])

  let packLayout = $state<{ order: string[]; pinned: string[] }>({ order: [], pinned: [] })
  let layoutLoaded = $state(false)
  let foldersLoaded = $state(false)
  let packFolders = $state<PackFolder[]>([])
  let packRenamePending = $state(false)
  let openFolderIds = $state<string[]>(loadOpenFolderIds())

  function loadOpenFolderIds(): string[] {
    try {
      const raw = localStorage.getItem('shaurma.openFolders')
      if (raw) {
        const arr = JSON.parse(raw)
        if (Array.isArray(arr)) return arr.filter((x): x is string => typeof x === 'string')
      }
    } catch { }
    return []
  }
  let folderModalId = $state<string | null>(null)
  const windowActive = $derived(windowActiveState.active)

  // Зимове оформлення: дату перевіряємо й під час роботи, щоб сезон увімкнувся без перезапуску.
  let winterClock = $state(0)
  const winter = $derived.by(() => {
    void winterClock
    return winterActive(settings.winterMode === true, settings.winterStart ?? '', settings.winterEnd ?? '')
  })
  $effect(() => { document.documentElement.toggleAttribute('data-winter', winter) })
  $effect(() => {
    const id = setInterval(() => winterClock++, 15 * 60 * 1000)
    return () => clearInterval(id)
  })
  let sidebarAnimAlways = $state(false)
  let pinnedServersCompact = $state(false)
  let dragPackId = $state<string | null>(null)
  let dragSrcId = $state<string | null>(null)
  let dropTargetId = $state<string | null>(null)
  let dropPos = $state<'before' | 'after' | null>(null)
  let dragPackColor = $state('var(--orange)')
  let dragGhostPos = $state<{ x: number; y: number } | null>(null)
  const dragGhostInfo = $derived.by(() => {
    const id = dragPackId ?? dragFolderId
    if (!id) return null
    const bv = builds.find(b => b.build.id === id)
    if (bv) {
      const icon = packIconSrc(packAsset(bv.build.iconUrl, 128))
      return { id, name: bv.build.name, icon, ti: icon ? '' : (bv.build.icon || 'ti-puzzle'), color: bv.build.color || 'var(--orange)' }
    }
    const folder = packFolders.find(f => f.id === id)
    if (folder) return { id, name: folder.name, icon: '', ti: 'ti-folder', color: folder.color || 'var(--violet)' }
    return null
  })
  let dragPointerDown = $state<{ id: string; x: number; y: number; color: string } | null>(null)
  let dragFromFolderId = $state<string | null>(null)
  let dragPointerActive = $state(false)
  let suppressPackClick = $state(false)
  let downloadByPack = $state<Record<string, BuildProgress>>({})
  let autoPacksInfo = $state<AutoPackView[]>([])
  const autoPackIds = $derived(new Set(autoPacksInfo.filter(v => v.created && v.id).map(v => v.id)))
  let migrateByPack = $state<Record<string, { done: number; total: number; currentFile: string; name: string; iconUrl: string; status: string }>>({})
  const packIndex = $derived(builds.map(bv => buildToPack(bv.build)))
  // Варіанти живуть на сторінці головної збірки: у списках, панелі й пошуку їх немає.
  let hiddenPacks = $state<string[]>([])
  App.GetHiddenPacks().then((ids) => (hiddenPacks = ids ?? [])).catch(() => {})
  const shownBuilds = $derived(builds.filter(b => !b.build.group || b.build.group === b.build.id || b.build.inSidebar))
  const listBuilds = $derived(hiddenPacks.length ? shownBuilds.filter(b => !hiddenPacks.includes(b.build.id)) : shownBuilds)
  const hiddenBuilds = $derived(shownBuilds.filter(b => hiddenPacks.includes(b.build.id) && (instanceTab === 'shaurma') === (b.build.kind === 'shaurma')))
  async function setPackHidden(id: string, hidden: boolean) {
    const before = hiddenPacks
    hiddenPacks = hidden ? [...before.filter(x => x !== id), id] : before.filter(x => x !== id)
    try {
      await App.SetPackHidden(id, hidden)
      if (hidden) toast(t('hidden.done'), 'info', 5000, { label: t('hidden.show'), onClick: () => void setPackHidden(id, false) })
    } catch (e: any) {
      hiddenPacks = before
      toast(t('error.withMessage', { message: e }), 'error')
    }
  }
  let multiDelete = $state<string | null>(null)
  const foundOpenPack = $derived(packIndex.find(p => p.id === openPackId) ?? null)
  let lastOpenPack = $state<PackIndexEntry | null>(null)
  $effect(() => { if (foundOpenPack) lastOpenPack = foundOpenPack })
  const openPack = $derived(
    foundOpenPack ?? (openPackId && lastOpenPack?.id === openPackId ? lastOpenPack : null),
  )
  let _stableCache: PackIndexEntry | null = null
  const stablePack = $derived.by((): PackIndexEntry => {
    const cur = openPack
    if (cur) { _stableCache = cur; return cur }
    if (_stableCache && (!openPackId || _stableCache.id === openPackId)) return _stableCache
    return (_stableCache ?? ({ id: openPackId ?? '' } as PackIndexEntry))
  })
  const customBuildsCount = $derived(listBuilds.filter(b => b.build.kind === 'custom').length)
  const shaurmaBuildsCount = $derived(listBuilds.filter(b => b.build.kind === 'shaurma').length)
  let installError = $state('')
  let toastMsg = $state<{ kind: 'error' | 'done'; title: string; text: string } | null>(null)
  let toastTimer: ReturnType<typeof setTimeout> | null = null
  function showToast(kind: 'error' | 'done', title: string, text: string) {
    toastMsg = { kind, title, text }
    if (toastTimer) clearTimeout(toastTimer)
    toastTimer = setTimeout(() => { toastMsg = null }, 7000)
  }
  let launchProgress = $state<Record<string, LaunchProgress>>({})
  let launchIssues = $state<{ pack: string; list: LaunchIssue[] } | null>(null)
  let launchCancelled = $state<Set<string>>(new Set())
  let launchOverlay = $state<{ packId: string; name: string; iconUrl: string; presetIcon: string; color: string } | null>(null)
  let shortcutLaunchOpts = $state<{ accountId: string; autoJoinServer: string; world?: string }>({ accountId: '', autoJoinServer: '' })
  let loaded = $state(false)
  let uiRestored = $state(false)
  let isMaximized = $state(false)

  let showWizard = $state(false)

  let showIntro = $state(false)

  let loginMsStep = $state<'idle' | 'waiting'>('idle')
  let p2pDisabledAsking = false
  let skinLoginStep = $state<'idle' | 'waiting' | 'need-nick'>('idle')
  let skinNickBusy = $state(false)
  let skinLoginEmail = $state('')
  let skinNickIdentity = $state<'google' | 'microsoft'>('google')

  const pageTitles: Record<string, string> = {
    instances: 'nav.instances', browser: 'nav.browser',
    analytics: 'nav.analytics', wardrobe: 'nav.wardrobe', settings: 'nav.settings', servers: 'nav.servers',
    friends: 'nav.friends', world: 'wm.world', cloudpack: 'cloud.btn'
  }
  const pageIcons: Record<string, string> = {
    instances: 'ti-layout-grid', browser: 'ti-package',
    analytics: 'ti-chart-bar', wardrobe: 'ti-shirt', settings: 'ti-settings', servers: 'ti-server',
    friends: 'ti-users', world: 'ti-world', cloudpack: 'ti-cloud'
  }

  let showCreatePack = $state(false)
  // Створення варіанта відкривається поверх сторінки збірки й повертає на неї ж.
  let variantDraft = $state<{ pack: string; base: string } | null>(null)
  const variantBase = $derived(currentPage === 'instances' && !showCreatePack && variantDraft && variantDraft.pack === openPackId ? variantDraft.base : '')
  function openCreateVariant(base: string) { if (openPackId) pageTransition(() => { variantDraft = { pack: openPackId!, base } }) }
  function closeCreateVariant() { pageTransition(() => { variantDraft = null }) }
  async function onVariantCreated(id: string) {
    await refreshBuilds()
    openPackPage(id)
  }
  // Варіант створюється у фоні: підсумок приходить, навіть якщо гравець уже на іншій сторінці.
  async function onVariantDone(d: VariantCreated) {
    await refreshBuilds()
    variantDone(d)
    if (d.cancelled || d.error) {
      if (openPackId === d.id) navigate('instances')
      if (d.error) toast(t('multi.createFailed', { name: d.label, error: d.error }), 'error', 10000)
      return
    }
    toast(t('multi.created', { name: d.label }), 'success', 8000, openPackId === d.id ? undefined : { label: t('multi.open'), onClick: () => openPackPage(d.id) })
  }
  async function cancelVariant(id: string) {
    const ok = await confirmDialog(t('multi.cancelTitle'), t('multi.cancelMsg'), { confirmLabel: t('multi.cancelCreate'), cancelLabel: t('multi.keepCreating'), danger: true })
    if (ok) await App.DeletePack(id).catch((e: any) => toast(t('error.withMessage', { message: e }), 'error', 6000))
  }
  const topbarIcon = $derived(
    showCreatePack ? 'ti-plus' : pageIcons[currentPage]
  )
  const topbarTitle = $derived(
    showCreatePack ? t('createPack.title') : t(pageTitles[currentPage])
  )
  const topbarCrumb = $derived.by(() => {
    if (!showCreatePack && !openPackId && currentPage !== 'analytics') return null
    if (showCreatePack) {
      return { text: t(createPackTab === 'cloud' ? 'cloud.fromCloud' : 'createPack.tab.' + createPackTab), back: false, onback: null }
    }
    if (currentPage === 'analytics') {
      return { text: t('nav.instances'), back: true, onback: () => navigate('instances') }
    }
    return { text: openPack?.name ?? '', back: false, onback: null }
  })


  let heads = $state<Record<string, string>>({})

  async function refreshHeads() {
    const next: Record<string, string> = {}
    await Promise.all(accounts.map(async (acc) => {
      try {
        const url = await App.GetAccountHead(acc.uuid, acc.username, !!acc.isLicensed)
        const key = acc.uuid || acc.username
        if (key && url) next[key] = url
      } catch (e) { }
    }))
    heads = next
  }

  function headFor(uuid?: string): string {
    return (uuid && heads[uuid]) || steveHead
  }

  // Поточний акаунт для відображення у сайдбарі та гри: обраний у дропдауні, а якщо не вибраний/видалений — перший у списку.
  function activeAccount(): Account | undefined {
    return accounts.find(a => a.id === activeAccountId) ?? accounts[0]
  }

  // Перечитує акаунти після входу, видалення чи зміни ніка. Статус «запущено» рахується для активного акаунта,
  // тому разом із ним оновлюються й збірки.
  async function reloadAccounts() {
    const list = (await App.GetAccounts()) ?? []
    settings = await App.GetSettings()
    accounts = list
    const active = settings.activeAccountId ?? ''
    if (active !== activeAccountId) {
      activeAccountId = active
      sessionStartedAtByBuild = {}
    }
    refreshHeads()
    await refreshBuilds()
  }

  async function switchAccount(id: string) {
    activeAccountId = id
    accDropdownOpen = false
    socialChatTarget = ''
    socialActiveId = ''
    try {
      await App.SetActiveAccount(id)
      settings = await App.GetSettings()
      sessionStartedAtByBuild = {}
      toast(t('acc.switched'), 'success')
      refreshBuilds()
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    }
  }

  $effect(() => { if (currentPage !== 'friends') socialChatTarget = '' })
  // Відкриває розділ «Друзі».
  function toggleMinecraftDrawer() {
    accDropdownOpen = false
    navigate('friends')
  }


  let skinAuth = $state<{ ok: boolean; nick: string; expired: boolean; email: string }>({ ok: false, nick: '', expired: false, email: '' })
  let skinAuthKnown = $state(false)
  const shaurmaFriendsReady = $derived(skinAuth.ok)
  const shaurmaFriendsVisible = true
  let socialInvites = $state(0)
  let socialUnread = $state<Record<string, number>>({})
  const socialUnreadTotal = $derived(Object.values(socialUnread).reduce((a, b) => a + (b || 0), 0))
  const socialBadge = $derived(socialInvites + socialUnreadTotal)
  let socialChatTarget = $state('')
  let socialActiveId = $state('')
  $effect(() => {
    if (!shaurmaFriendsReady) { socialInvites = 0; socialUnread = {}; return }
    App.GetFriendsState().then(s => {
      socialInvites = s?.invites?.length ?? 0
      socialUnread = s?.unread ?? {}
    }).catch(() => {})
  })

  async function refreshSkinAuth() {
    if (!skinsEnabled) { skinAuth = { ok: false, nick: '', expired: false, email: '' }; skinAuthKnown = true; return }
    try {
      const info = await App.GetShaurmaAccount()
      skinAuth = {
        ok: !!info?.hasAccount,
        nick: (info?.nickname ?? '').trim(),
        expired: false,
        email: '',
      }
    } catch {
      skinAuth = { ok: false, nick: '', expired: false, email: '' }
    }
    skinAuthKnown = true
  }
  $effect(() => {
    void skinsEnabled
    void activeAccount()?.id
    refreshSkinAuth()
  })
  $effect(() => {
    const h = () => { refreshSkinAuth() }
    window.addEventListener('skin-auth:changed', h)
    return () => window.removeEventListener('skin-auth:changed', h)
  })

  let skinReloginOpen = $state(false)
  let skinReloginWaiting = $state(false)
  let skinReloginDismissed = $state(false)
  let skinLinkMode = $state(false)
  let skinReloginSeq = 0

  function openSkinRelogin(force = false) {
    if (!skinsEnabled) return
    if (!force && skinReloginDismissed) return
    skinReloginOpen = true
  }

  async function skinReloginStart() {
    if (skinReloginWaiting) { try { await App.CancelGoogleSkinLogin() } catch { } }
    const mine = ++skinReloginSeq
    skinReloginWaiting = true
    try {
      const url = await App.StartGoogleSkinLogin()
      if (url) App.OpenExternal(url).catch(() => {})
      const st = await App.AwaitGoogleSkinLogin()
      if (mine !== skinReloginSeq) return
      await refreshSkinAuth()
      window.dispatchEvent(new CustomEvent('skin-auth:changed'))
      skinReloginOpen = false
      skinReloginDismissed = false
      skinLinkMode = false
      toast(st?.email ? `Вхід виконано: ${st.email}` : 'Вхід виконано', 'success')
      if (!(st?.nickname ?? '').trim()) {
        window.dispatchEvent(new CustomEvent('open-settings-skin-account'))
      }
    } catch (e: any) {
      if (mine === skinReloginSeq) toast(t('error.withMessage', { message: e }), 'error')
    } finally {
      if (mine === skinReloginSeq) skinReloginWaiting = false
    }
  }

  function skinReloginCancel() {
    skinReloginSeq++
    if (skinReloginWaiting) App.CancelGoogleSkinLogin()
    skinReloginWaiting = false
  }

  function skinReloginLater() {
    skinReloginCancel()
    skinReloginOpen = false
    skinReloginDismissed = true
    skinLinkMode = false
  }

  $effect(() => {
    if (!skinAuthKnown) return
    if (skinAuth.expired) { skinLinkMode = false; openSkinRelogin() }
    else if (skinAuth.ok) { skinLinkMode = false; skinReloginDismissed = false; if (!skinReloginWaiting) skinReloginOpen = false }
  })
  $effect(() => {
    if (!skinsEnabled) return
    const id = setInterval(() => { if (!document.hidden) refreshSkinAuth() }, 10 * 60 * 1000)
    return () => clearInterval(id)
  })
  $effect(() => {
    const h = () => openSkinRelogin(true)
    window.addEventListener('skin-relogin:open', h)
    return () => window.removeEventListener('skin-relogin:open', h)
  })
  $effect(() => {
    const h = () => { accDropdownOpen = false; loginMsStep = 'idle'; modalLogin = true }
    window.addEventListener('open-login-modal', h)
    return () => window.removeEventListener('open-login-modal', h)
  })

  $effect(() => {
    const h = () => {
      currentPage = 'settings'
      settingsTab = 'account'
      requestAnimationFrame(() => requestAnimationFrame(() => {
        document.getElementById('settings-account')?.scrollIntoView({ behavior: 'smooth', block: 'start' })
      }))
    }
    window.addEventListener('open-settings-skin-account', h)
    return () => window.removeEventListener('open-settings-skin-account', h)
  })

  let wardrobeVisible = $derived.by(() => {
    const acc = activeAccount()
    if (!acc) return false
    if (acc.isLicensed === true) return true
    return !!skinsEnabled
  })

  let wardrobeNickMismatch = $derived.by(() => {
    const acc = activeAccount()
    if (!acc || acc.isLicensed === true || !skinsEnabled) return false
    if (!skinAuth.ok || !skinAuth.nick) return false
    return skinAuth.nick.toLowerCase() !== (acc.username ?? '').trim().toLowerCase()
  })

  $effect(() => {
    if (currentPage !== 'wardrobe' || wardrobeVisible) return
    if (activeAccount()?.isLicensed !== true && skinsEnabled && !skinAuthKnown) return
    currentPage = 'instances'
  })

  let friendInvite = $state<FriendLink | null>(null)

  // Явне відкриття з браузера (shaurma://friend/…): гравець сам натиснув «Відкрити в Shaurma».
  function openFriendLinkFromOS(url: string | undefined | null) {
    const l = parseFriendLink(url)
    if (!l) return
    friendInvite = l
    void App.FocusMainWindow().catch(() => {})
  }

  function closeFriendInvite() {
    friendInvite = null
  }

  let deactivatedNavPage = $state<string | null>(null)
  let deactivatedPackId = $state<string | null>(null)
  let deactivateTimer: ReturnType<typeof setTimeout> | undefined
  function flashDeactivate(prevPage: string | null, prevPackId: string | null) {
    clearTimeout(deactivateTimer)
    deactivatedNavPage = prevPage
    deactivatedPackId = prevPackId
    deactivateTimer = setTimeout(() => {
      deactivatedNavPage = null
      deactivatedPackId = null
    }, 240)
  }

  // resetBrowser — «почати заново»: скидає відкриту сторінку проєкту/ автора і фільтр збірки в Браузері.
  function navigate(page: string, resetBrowser = false) {
    // Хмара — розділ налаштувань, а не окрема сторінка.
    if (page === 'cloud') { navigate('settings'); settingsTab = 'cloud'; return }
    if (page === currentPage && openPackId === null) {
      if (resetBrowser && page === 'browser') { browserProject = null; browserAuthor = null; browserPackContext = null; browserServerContext = null }
      return
    }
    pageTransition(() => {
      if (currentPage === 'instances' && openPackId) flashDeactivate(null, openPackId)
      else flashDeactivate(currentPage, null)
      currentPage = page; openPackId = null; showCreatePack = false; variantDraft = null
      if (page === 'browser' && resetBrowser) { browserProject = null; browserAuthor = null; browserPackContext = null; browserServerContext = null }
    })
  }

  // Сторінка світу відкривається зі збірки чи сервера й повертає туди ж, на вкладку «Світи».
  function openOwner(kind: string, id: string, worlds = false, world = '') {
    if (worlds) worldNav.returnTo = id
    worldNav.focus = world ? { id, world } : null
    if (kind === 'pack') { openPackPage(id); return }
    pageTransition(() => { currentPage = 'servers'; openPackId = null; openRemote = null; showServerWizard = false; openServerAutoStart = false; openServerId = id })
  }
  function closeWorld() {
    const r = worldNav.route
    worldNav.route = null
    if (r) openOwner(r.kind, r.id, true)
    else navigate('instances')
  }
  $effect(() => {
    if (worldNav.route) untrack(() => { if (currentPage !== 'world') pageTransition(() => { currentPage = 'world'; openPackId = null; showCreatePack = false }) })
  })
  $effect(() => { if (currentPage !== 'world') untrack(() => { worldNav.route = null }) })
  // Сторінка хмари відкривається звідусіль і повертає туди, звідки її відкрили.
  let cloudFrom: { page: string; pack: string | null; server: string } = { page: 'cloud', pack: null, server: '' }
  $effect(() => {
    if (cloud.target) untrack(() => {
      if (currentPage === 'cloudpack') return
      cloudFrom = { page: currentPage === 'settings' ? 'cloud' : currentPage, pack: openPackId, server: currentPage === 'servers' ? openServerId : '' }
      pageTransition(() => { currentPage = 'cloudpack'; openPackId = null; showCreatePack = false })
    })
  })
  $effect(() => { if (currentPage !== 'cloudpack' || openPackId || showCreatePack) untrack(() => { cloud.target = null }) })
  function closeCloudPage() {
    const f = cloudFrom
    if (f.pack) openOwner('pack', f.pack)
    else if (f.server) openOwner('server', f.server)
    else navigate(f.page)
  }
  $effect(() => { if (cloud.library) untrack(() => { cloud.library = false; navigate('cloud') }) })
  $effect(() => {
    const made = cloud.created
    if (made) untrack(() => { cloud.created = null; void refreshBuilds().then(() => openOwner(made.kind, made.id)) })
  })
  const cloudOwners = $derived([
    ...builds.map((b) => ({ kind: 'pack' as const, id: b.build.id, name: b.build.name })),
    ...browserServers.map((s) => ({ kind: 'server' as const, id: s.id, name: s.name })),
  ])
  $effect(() => { if (currentPage === 'settings' && settingsTab === 'cloud') untrack(() => reloadBrowserServers()) })

  let pageReady = $state(true)
  let pageReadyRaf = 0
  let pageReadyTimer: ReturnType<typeof setTimeout> | undefined
  function pageTransition(change: () => void) {
    cancelAnimationFrame(pageReadyRaf)
    clearTimeout(pageReadyTimer)
    pageReady = false
    change()
    const ready = () => {
      cancelAnimationFrame(pageReadyRaf)
      clearTimeout(pageReadyTimer)
      pageReady = true
    }
    pageReadyRaf = requestAnimationFrame(() => { pageReadyRaf = requestAnimationFrame(ready) })
    pageReadyTimer = setTimeout(ready, 120)
  }

  let searchOpen = $state(false)
  let searchQuery = $state('')
  let searchScope = $state<'all' | 'packs' | 'content' | 'settings' | 'wardrobe' | 'actions'>('all')
  const searchActions = $derived([
    { id: 'page:instances', icon: 'ti-box', label: t('nav.instances'), keywords: 'packs збірки modpacks' },
    { id: 'page:browser', icon: 'ti-world-search', label: t('nav.browser'), keywords: 'modrinth curseforge mods моди browser' },
    { id: 'page:servers', icon: 'ti-server-2', label: t('nav.servers'), keywords: 'server сервер' },
    { id: 'page:cloud', icon: 'ti-cloud', label: t('nav.cloud'), keywords: 'cloud хмара google drive диск копії backup' },
    { id: 'page:friends', icon: 'ti-users', label: t('nav.friends'), keywords: 'chat чат friends друзі' },
    ...(wardrobeVisible ? [{ id: 'page:wardrobe', icon: 'ti-shirt', label: t('nav.wardrobe'), keywords: 'skin скін cape плащ' }] : []),
    { id: 'page:analytics', icon: 'ti-chart-bar', label: t('nav.analytics'), keywords: 'stats статистика playtime час' },
    { id: 'page:settings', icon: 'ti-settings', label: t('nav.settings'), keywords: 'settings options опції' },
    { id: 'act:create', icon: 'ti-plus', label: t('instances.create'), keywords: 'new create нова створити' },
    { id: 'act:import', icon: 'ti-download', label: t('createPack.tab.import'), keywords: 'import mrpack zip імпорт' },
    { id: 'act:folder', icon: 'ti-folder-open', label: t('packs.openInstancesFolder'), keywords: 'folder тека папка explorer' },
  ])
  function searchRunAction(id: string) {
    searchOpen = false
    if (id.startsWith('page:')) navigate(id.slice(5), id === 'page:browser')
    else if (id === 'act:create') openCreatePack()
    else if (id === 'act:import') openImportPack()
    else if (id === 'act:folder') App.OpenInstancesFolder().catch((e) => toast(t('error.withMessage', { message: e }), 'error'))
  }
  let searchBrowserLoading = $state(false)
  let searchPacks = $state<BuildView[]>([])
  let searchPresets = $state<SkinPreset[]>([])
  let searchPresetHeads = $state<Record<string, string>>({})
  let searchPresetCapes = $state<Record<string, string>>({})
  let searchBrowser = $state<BrowserEntry[]>([])
  let searchSettings = $state<SettingDef[]>([])
  // Пресети для пошуку: підвантажуються при відкритті пошуку для активного акаунта, якому доступний гардероб.
  async function loadSearchPresets() {
    const acc = activeAccount()
    if (!wardrobeVisible || !acc?.id) { searchPresets = []; return }
    try {
      searchPresets = await App.GetWardrobePresets(acc.id)
    } catch { searchPresets = [] }
  }

  const qNorm = (s: string) => s.toLowerCase().trim()
  
  let searchPresetResults = $derived(
    searchPresets.filter(p => qNorm(p.name).includes(qNorm(searchQuery))).slice(0, 5)
  )

  $effect(() => {
    if (!searchOpen) return
    const tks = qNorm(searchQuery).split(/\s+/).filter(Boolean)
    const folderName = new Map<string, string>()
    for (const f of packFolders) for (const id of f.packIds) folderName.set(id, f.name)
    searchPacks = orderedAllBuildViews.filter(b => {
      const hay = `${b.build.name} ${b.build.loaderType ?? ''} ${b.build.mcVersion ?? ''} ${folderName.get(b.build.id) ?? ''}`.toLowerCase()
      return tks.every(tk => hay.includes(tk))
    }).slice(0, 8)
    for (const p of searchPresetResults) {
      if (searchPresetHeads[p.id] !== undefined) continue
      App.GetWardrobeTextureDataURL(p.skinPath)
        .then((d) => skinHeadDataUrl(d))
        .then((head) => { if (head) searchPresetHeads[p.id] = head })
        .catch(() => {})
      if (p.capePath) {
        App.GetWardrobeTextureDataURL(p.capePath)
          .then((d) => capeFrontDataUrl(d))
          .then((cape) => { if (cape) searchPresetCapes[p.id] = cape })
          .catch(() => {})
      }
    }
    searchSettings = searchSettingsIndex(searchQuery, t, 6).map((h) => ({
      key: h.id, type: 'bool', group: h.section, label: labelKeyOf(h.id), desc: '', default: null,
    }) as SettingDef)
    const q = searchQuery.trim()
    if (q.length < 2 || (searchScope !== 'all' && searchScope !== 'content')) { searchBrowser = []; searchBrowserLoading = false; return }
    searchBrowserLoading = true
    let cancelled = false
    const timer = setTimeout(async () => {
      try {
        const res = await App.BrowserSearch(q, '', 'all', '', '', '', 'relevance', false, false, false, 8, 0)
        if (!cancelled) searchBrowser = [...(res.modrinth ?? []), ...(res.curseforge ?? [])].slice(0, 8)
      } catch { if (!cancelled) searchBrowser = [] }
      if (!cancelled) searchBrowserLoading = false
    }, 250)
    return () => { cancelled = true; clearTimeout(timer) }
  })

  function openGlobalSearch() {
    searchQuery = ''; searchScope = 'all'; searchBrowser = []; searchPacks = []; searchSettings = []; searchPresets = []; searchOpen = true
    searchPresetHeads = {}; searchPresetCapes = {}
    loadSearchPresets()
  }
  function closeGlobalSearch() { searchOpen = false }

  // Керування геймпадом: розділи лаунчера (LT/RT), «назад» (B) і пошук (Y).
  const navPages = $derived((wardrobeVisible ? ['instances', 'browser', 'wardrobe'] : ['instances', 'browser'])
    .concat(shaurmaFriendsVisible ? ['friends'] : [], ['servers'], ['settings']))
  function padSection(delta: 1 | -1) {
    let i = navPages.indexOf(currentPage)
    if (i < 0) i = 0
    navigate(navPages[(i + delta + navPages.length) % navPages.length], true)
  }
  function padBack(): boolean {
    if (searchOpen) { closeGlobalSearch(); return true }
    if (showCreatePack) { closeCreatePack(); return true }
    if (variantBase) { closeCreateVariant(); return true }
    if (currentPage === 'instances' && openPackId) { navigate('instances'); return true }
    if (currentPage === 'browser') {
      if (browserAuthor) { browserAuthor = null; return true }
      if (browserProject) { browserProjectBack(); return true }
    }
    if (currentPage === 'world') { closeWorld(); return true }
    if (currentPage === 'cloudpack') { closeCloudPage(); return true }
    if (currentPage === 'servers') {
      if (showServerWizard) { showServerWizard = false; return true }
      if (openRemote) { openRemote = null; return true }
      if (openServerId) { openServerId = ''; openServerAutoStart = false; return true }
    }
    return false
  }
  async function toggleBigPicture(on: boolean) {
    pad.helpOpen = false
    await applyBigPicture(on)
  }
  // Перший раз, коли гравець узявся за геймпад: пропонуємо режим для контролера.
  $effect(() => {
    if (!pad.active || pad.bigPicture || bigPictureOffered()) return
    markBigPictureOffered()
    void confirmDialog(t('pad.bp.on'), t('pad.bp.offer'), { confirmLabel: t('pad.bp.offerYes'), cancelLabel: t('pad.bp.offerNo') })
      .then(ok => { if (ok) void applyBigPicture(true) })
  })

  $effect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey &&
          (['KeyF', 'KeyK'].includes(e.code) || ['f', 'а', 'k', 'л'].includes(e.key.toLowerCase()))) {
        e.preventDefault()
        e.stopImmediatePropagation()
        if (!e.repeat && !searchOpen) openGlobalSearch()
      } else if (e.key === 'Escape' && searchOpen) {
        closeGlobalSearch()
      }
    }
    window.addEventListener('keydown', onKey, true)
    return () => window.removeEventListener('keydown', onKey, true)
  })

  // Перехід з пошуку: збірка → її сторінка, контент → сторінка проєкту, пресет гардероба → гардероб з вибором пресета, налаштування →.
  function searchGoPack(id: string) {
    searchOpen = false
    openPackPage(id)
  }
  function searchGoBrowser(be: BrowserEntry) {
    searchOpen = false
    navigate('browser')
    browserProject = { source: be.source, projectId: be.id }
    browserAuthor = null
  }
  function searchGoSettings(sectionId: string, key: string) {
    searchOpen = false
    navigate('settings')
    settingsTab = sectionId
    revealSetting(key)
  }
  // Вікно швидкого налаштування: будь-яке місце лаунчера шле 'open-quick-setting' { keys, title? }.
  let quickSetting = $state<{ keys: string[]; title?: string; icon?: string } | null>(null)
  $effect(() => {
    const h = (e: Event) => {
      const d = (e as CustomEvent).detail
      if (d?.keys?.length) quickSetting = { keys: d.keys, title: d.title, icon: d.icon }
    }
    window.addEventListener('open-quick-setting', h)
    return () => window.removeEventListener('open-quick-setting', h)
  })
  $effect(() => {
    const h = (e: Event) => {
      const r = resolveSettingRef(String((e as CustomEvent).detail ?? ''))
      if (!r) return
      searchOpen = false
      navigate('settings')
      settingsTab = r.section
      if (r.anchor) revealSetting(r.anchor)
    }
    window.addEventListener('open-setting', h)
    return () => window.removeEventListener('open-setting', h)
  })
  function searchGoPreset(id: string) {
    searchOpen = false
    navigate('wardrobe')
    window.dispatchEvent(new CustomEvent('wardrobe:select', { detail: id }))
  }
  let searchTargetQuery = $state('')
  $effect(() => { if (searchTargetQuery) { const q = searchTargetQuery; searchTargetQuery = ''; window.dispatchEvent(new CustomEvent('global-search-query', { detail: q })) } })
  function openPackPage(id: string) {
    pageTransition(() => {
      if (id !== openPackId || currentPage !== 'instances') {
        if (currentPage === 'instances' && openPackId) flashDeactivate(null, openPackId)
        else if (currentPage !== 'instances') flashDeactivate(currentPage, null)
      }
      pushPackHistory(id); openPackId = id; currentPage = 'instances'; showCreatePack = false; variantDraft = null
    })
    App.SelectActivePack(id)
  }

  const pageKey = $derived(
    showCreatePack ? 'instances:create'
      : variantBase ? 'instances:variant:create'
      : openPackId ? `instances:pack:${openPackId}`
      : currentPage === 'world' && worldNav.route ? `world:${worldNav.route.kind}:${worldNav.route.id}:${worldNav.route.world}`
      : currentPage === 'cloudpack' && cloud.target ? `cloud:${cloud.target.kind}:${cloud.target.id}:${cloud.target.item?.cloudId ?? ''}`
      : currentPage === 'servers' && showServerWizard ? 'servers:create'
      : currentPage === 'servers' && openRemote ? `servers:remote:${openRemote.ownerId}:${openRemote.serverId}`
      : currentPage === 'servers' && openServerId ? `servers:instance:${openServerId}`
      : currentPage
  )
  let createPackTab = $state<'manual' | 'import' | 'cloud'>('manual')
  function openCreatePack() { createPackTab = 'manual'; showCreatePack = true; openPackId = null; currentPage = 'instances' }
  function openCloudPack() { createPackTab = 'cloud'; showCreatePack = true; openPackId = null; currentPage = 'instances' }
  function openImportPack() { createPackTab = 'import'; showCreatePack = true; openPackId = null; currentPage = 'instances' }
  function closeCreatePack() { showCreatePack = false }
  async function onPackCreated(packId: string, folderId?: string) {
    showCreatePack = false
    instanceTab = 'custom'
    const isFirstCustom = !!packId && createPackTab === 'manual' && customBuildsCount === 0
    if (packId && folderId && packFolders.some(f => f.id === folderId)) addPackToFolder(folderId, packId)
    await loadData()
    if (packId) openPackPage(packId)
    if (isFirstCustom) {
      await ensureAutoPacksFirstTime()
    }
  }

  async function openPackFile(path: string) {
    if (!path) return
    try {
      if (/\.shaurmpack$/i.test(path)) {
        const answer = await confirmPack(path)
        if (answer === 'cancel') return
        const pack = await App.StartShaurmpackImport(path)
        if (answer === 'sandbox') await App.SetPackSandbox(pack.id, 'always')
        toast(t('osPack.started', { name: pack?.name ?? '' }), 'info')
        instanceTab = 'custom'
        navigate('instances')
        await loadData()
        if (pack?.id) openPackPage(pack.id)
      } else if (/\.mrpack$/i.test(path)) {
        const detected = await App.DetectModpackArchive(path)
        const answer = await confirmPack(path)
        if (answer === 'cancel') return
        const pack = await App.ImportModpackArchive(path, detected, detected?.suggestedName ?? '', '#ff8a00', '', '')
        if (answer === 'sandbox') await App.SetPackSandbox(pack.id, 'always')
        toast(t('osPack.started', { name: pack?.name ?? detected?.suggestedName ?? '' }), 'info')
        instanceTab = 'custom'
        navigate('instances')
        await loadData()
        if (pack?.id) openPackPage(pack.id)
      } else if (/\.shaurmbundle$/i.test(path)) {
        toast(t('osPack.bundleStarted'), 'info')
        const res = await App.ImportShaurmbundleFile(path, '')
        toast(t('osPack.bundleDone', { count: res?.packs?.length ?? 0 }), 'success')
        instanceTab = 'custom'
        navigate('instances')
        await loadData()
      } else {
        toast(t('osPack.unknown'), 'error')
      }
    } catch (e: any) {
      toast(t('osPack.error', { message: String(e?.message ?? e ?? '') }), 'error')
    }
  }
  function toggleSidebar() {
    updateSetting('sidebarCollapsed', !sidebarCollapsed)
  }

  const sidebarOnlyPinned = $derived(!!settings.sidebarOnlyPinned)
  const sidebarScale = $derived((settings.sidebarScale ?? 1) as number)
  const sidebarWidth = $derived((settings.sidebarWidth ?? 220) as number)
  const sidebarCollapsed = $derived(!!settings.sidebarCollapsed)
  const sidebarHideCreate = $derived((settings.sidebarHideCreate ?? '') as string)
  const sidebarHideSwitch = $derived((settings.sidebarHideSwitch ?? '') as string)
  function toggleSidebarOnlyPinned() {
    updateSetting('sidebarOnlyPinned', !settings.sidebarOnlyPinned)
  }
  function setSidebarScale(v: number) {
    updateSetting('sidebarScale', Math.min(1.25, Math.max(0.8, v)))
  }
  // Повзунок ширини сайдбара в налаштуваннях: змінює той самий sidebarWidth, що й перетягування правого краю.
  function saveSidebarWidth() {
    updateSetting('sidebarWidth', sidebarWidth)
  }

  // Ресайз sidebar перетягуванням правого краю (лише розгорнутий): ширина від 220px (мінімум — теперішній розмір) до 400px.
  function startSidebarResize(e: MouseEvent) {
    e.preventDefault()
    if (sidebarCollapsed) return
    const startX = e.clientX
    const startW = sidebarWidth
    sbResizing = true
    document.body.style.userSelect = 'none'
    const move = (ev: MouseEvent) => {
      updateSetting('sidebarWidth', Math.min(400, Math.max(220, startW + (ev.clientX - startX))))
    }
    const up = () => {
      sbResizing = false
      document.body.style.userSelect = ''
      window.removeEventListener('mousemove', move)
      window.removeEventListener('mouseup', up)
      saveSidebarWidth()
    }
    window.addEventListener('mousemove', move)
    window.addEventListener('mouseup', up)
  }
  function toggleAccDropdown() { accDropdownOpen = !accDropdownOpen }

  $effect(() => {
    if (!accDropdownOpen) return
    const close = (e: MouseEvent) => {
      const t = e.target as HTMLElement | null
      if (t?.closest('.sidebar-footer') || t?.closest('.acc-dropdown')) return
      accDropdownOpen = false
    }
    document.addEventListener('click', close)
    return () => document.removeEventListener('click', close)
  })

  // Після першого завантаження даних повертаємось на ту саму сторінку / вкладку збірок / налаштування та у відкриту збірку.
  function restoreLastWindow() {
    const s = getUIState()
    const knownPages = ['instances', 'browser', 'analytics', 'wardrobe', 'settings', 'servers', 'friends']
    currentPage = knownPages.includes(s.page) ? s.page : 'instances'
    if (s.instanceTab === 'custom') instanceTab = 'custom'
    else if (s.instanceTab === 'shaurma') instanceTab = isShaurmaEdition ? 'shaurma' : 'custom'
    else instanceTab = isShaurmaEdition ? 'shaurma' : 'custom'
    settingsTab = normalizeSectionId(s.settingsTab)
    const valid = new Set(builds.map(b => b.build.id))
    const savedPack = resolveOpenPackId(valid)
    if (savedPack) {
      openPackId = savedPack
      currentPage = 'instances'
      App.SelectActivePack(savedPack)
    }
    uiRestored = true
    if (!openPackId) restoreContentScroll(getUIState().pages[currentPage] ?? 0)
  }

  $effect(() => {
    if (!uiRestored) return
    const page = currentPage
    const tab = instanceTab
    const st = settingsTab
    const open = openPackId
    updateUIState({ page, instanceTab: tab, settingsTab: st, openPackId: open })
  })

  $effect(() => {
    if (!uiRestored || openPackId) return
    const page = currentPage
    restoreContentScroll(getUIState().pages[page] ?? 0)
  })

  let pageScrollTimer: ReturnType<typeof setTimeout> | undefined
  function onMainScroll() {
    if (openPackId) return
    clearTimeout(pageScrollTimer)
    pageScrollTimer = setTimeout(() => {
      const s = getUIState()
      updateUIState({ pages: { ...s.pages, [currentPage]: readContentScroll() } })
    }, 150)
  }
  function persistMainScrollNow() {
    if (openPackId) return
    const s = getUIState()
    updateUIState({ pages: { ...s.pages, [currentPage]: readContentScroll() } })
  }

  async function loadData() {
    const [accR, setR, buildR, schemaR, playR, anR, verR, edR, autoR, platR, skinR] = await Promise.allSettled([
      App.GetAccounts(),
      App.GetSettings(),
      App.GetBuilds(),
      App.GetSettingsSchema(),
      App.GetPlaytime(),
      App.GetAnalytics(''),
      App.GetVersion(),
      App.IsShaurmaEdition(),
      App.GetAutoPacks(),
      App.GetPlatform(),
      App.HasSkinSupport(),
    ])
    applyPlatform(platR.status === 'fulfilled' ? platR.value : '')
    accounts = accR.status === 'fulfilled' ? (accR.value ?? []) : []
    settings = setR.status === 'fulfilled' ? setR.value : settings
    activeAccountId = settings.activeAccountId ?? ''
    onLanguageChange('p2p-reject', () => { App.SetP2PRejectTexts(p2pRejectTexts()).catch(() => {}) })
    setLanguage(settings.language)
    applyAccent(settings.accent, settings.accentCustom, settings.accentCustomMode, settings.accentCustom2)
    applyTheme(settings.theme, { bg: settings.themeCustomBg, card: settings.themeCustomCard, text: settings.themeCustomText, extra: settings.themeCustomExtra })
    applyAnimations(settings.animationsEnabled !== false)
    applyUIScale(settings.uiScale)
    setInactiveFreeze(settings.inactiveWindowMode === undefined || settings.inactiveWindowMode === 'freeze')
    applyPerformanceMode(!!settings.performanceMode)
    sidebarAnimAlways = !!(settings.sidebarAnimAlways)
    pinnedServersCompact = !!(settings.pinnedServersCompact)
    applyFont(settings.font, settings.fontPath)
    loadConsoleFonts(consoleFontValues(settings), settings.consoleFontPath).catch(() => {})
    builds = buildR.status === 'fulfilled' ? (buildR.value ?? []) : []
    autoPacksInfo = autoR.status === 'fulfilled' ? (autoR.value ?? []) : autoPacksInfo
    applySessionTimerFallback(builds)
    settingsSchema = schemaR.status === 'fulfilled' ? withBundledFonts(schemaR.value ?? []) : []
    playtimes = playR.status === 'fulfilled' ? (playR.value ?? {}) : {}
    analytics = anR.status === 'fulfilled' ? (anR.value ?? null) : null
    loadPinnedServers()
    aboutVersion = verR.status === 'fulfilled' ? verR.value : ''
    isShaurmaEdition = edR.status === 'fulfilled' ? edR.value : false
    skinSupport = skinR.status === 'fulfilled' ? skinR.value : isShaurmaEdition
    if (!isShaurmaEdition) instanceTab = 'custom'
    on('access:changed', async () => {
      try { isShaurmaEdition = await App.IsShaurmaEdition() } catch { isShaurmaEdition = false }
      if (!isShaurmaEdition && instanceTab === 'shaurma') instanceTab = 'custom'
      refreshBuilds()
    })
    if (!uiRestored) { await initUIState(); restoreLastWindow() }
    refreshHeads()
    loaded = true
    loginGate = accounts.length === 0 && !showWizard
    if (loginGate) { loginMsStep = 'idle'; modalLogin = true }
  }

  // Завантаження збірки: Шаурма-збірки (server-backed) якають через App.DownloadPack (packs-сервіс з api.PackIndexEntry).
  async function downloadPack(id: string) {
    const bv = builds.find(b => b.build.id === id)
    if (bv?.build.kind === 'custom' && (bv.build.source === 'modrinth' || bv.build.source === 'curseforge')) {
      try {
        await App.DownloadBrowserModpack(id)
      } catch (e: any) {
        toast(t('error.withMessage', { message: e }), 'error')
      }
      return
    }
    if (bv?.build.kind === 'custom' && autoPackIds.has(id)) {
      try {
        await App.RefreshAutoPackFiles(id)
      } catch (e: any) {
        toast(t('error.withMessage', { message: e }), 'error')
      }
      return
    }
    App.DownloadPack(id)
  }

  // Створюються автоматично після завершення майстра першої збірки (onPackCreated), керуються в налаштуваннях.
  async function loadAutoPacks() {
    try {
      autoPacksInfo = (await App.GetAutoPacks()) ?? []
    } catch (e) { console.error(e) }
  }

  async function ensureAutoPacksFirstTime() {
    try {
      const created = (await App.EnsureAutoVersionPacks(autoPackIcons.vanilla, autoPackIcons.shaphot, false)) ?? []
      await loadAutoPacks()
      await loadData()
      const names = created.filter(v => v.created).map(v => v.name)
      if (names.length > 0) {
        toast(t('settings.autopacks.created', { names: names.join(', ') }), 'success')
      }
    } catch (e: any) {
      console.error('EnsureAutoVersionPacks', e)
      toast(t('settings.autopacks.createFailed', { message: String(e) }), 'error')
    }
  }

  async function autoPacksToggle(kind: string, enabled: boolean) {
    try {
      const icon = kind === 'release' ? autoPackIcons.vanilla : autoPackIcons.shaphot
      await App.SetAutoPackEnabled(kind, enabled, icon)
      await loadAutoPacks()
      loadData()
      if (enabled) {
        const v = autoPacksInfo.find(x => x.kind === kind)
        if (v?.created) toast(t('settings.autopacks.registered', { name: v.name }), 'success')
      }
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    }
  }

  async function autoPacksDelete(view: AutoPackView) {
    const ok = await confirmDialog(
      t('settings.autopacks.deleteConfirmTitle', { name: view.name }),
      t('settings.autopacks.deleteConfirmHint'),
      { confirmLabel: t('pack.delete'), cancelLabel: t('pack.cancel'), danger: true },
    )
    if (!ok) return
    try {
      await App.DeletePack(view.id)
      await loadAutoPacks()
      await loadData()
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    }
  }


  $effect(() => {
    if (currentPage === 'instances' && !openPackId && !showCreatePack) {
      loadPinnedServers().then(() => pingAllPinned())
    }
  })

  $effect(() => {
    if (!windowVisibility.visible) return
    if (currentPage !== 'instances' || openPackId || showCreatePack) return
    const stale = pinnedServers.list.some(s => pinnedServers.pings[s.address] === undefined)
    if (stale) pingAllPinned()
  })



  // Запустити гру і одразу приєднати до сервера — єдина точка входу для будь-якої кнопки «Приєднатись»/«Грати на сервері».
  async function joinPinnedServer(packId: string, address: string) {
    await launchWithHealthGuard(packId, address)
  }


  async function copyAddress(address: string) {
    try {
      await App.CopyToClipboard(address)
      toast(t('pack.servers.copied'), 'success')
    } catch { }
  }

  /** Moves folders, order and pins of a renamed pack to its new id and reopens it. */
  function onPackRenamed(oldId: string, newId: string) {
    if (oldId === newId) return
    packRenamePending = true
    const rename = (id: string) => id === oldId ? newId : id
    packFolders = packFolders.map(f => ({ ...f, packIds: f.packIds.map(rename) }))
    savePackFolders()
    if (packLayout.order.includes(oldId) || packLayout.pinned.includes(oldId)) {
      packLayout = { order: packLayout.order.map(rename), pinned: packLayout.pinned.map(rename) }
      savePackLayout()
    }
    openPackId = newId
    pushPackHistory(newId)
    Promise.all([loadPackLayout(), loadPackFolders(), refreshBuilds()])
      .catch(() => {})
      .finally(() => { packRenamePending = false })
  }
  async function restoreVariant(id: string) {
    try {
      const entry = (await App.ListVariantTrash()).find(x => x.id === id)
      if (!entry) return
      await App.RestoreVariant(entry.key)
      await refreshBuilds()
      openPackPage(id)
    } catch (e: any) { toast(t('error.withMessage', { message: e }), 'error', 6000) }
  }

  // Повний ануінстал збірки (файли + реєстр + конфіг).
  async function deletePack(id: string) {
    const pk = packIndex.find(p => p.id === id)
    const bv = builds.find(b => b.build.id === id)
    const group = bv?.build.group
    const isVariant = !!group && group !== id
    if (group) {
      try {
        const mv = await App.GetMultiBuild(id)
        const needsChoice = mv.variants.some(v => v.parent === id) || (!isVariant && mv.variants.length > 1)
        if (needsChoice) { multiDelete = id; return }
      } catch (e: any) { toast(t('error.withMessage', { message: e }), 'error'); return }
    }
    const ok = await confirmDialog(t('pack.deleteConfirm'), isVariant ? t('multi.deleteVariant', { name: pk?.name ?? id }) : `${pk?.name ?? id}\n\n${t(bv?.build.kind === 'shaurma' ? 'pack.deleteConfirmHint' : 'pack.deleteConfirmHintCustom')}`, {
      confirmLabel: t('pack.delete'), cancelLabel: t('cancel'), danger: true
    })
    if (!ok) return
    try {
      await App.DeletePack(id)
      removePackState(id)
      if (isVariant) {
        openPackPage(group!)
        toast(t('multi.deleted', { name: pk?.name ?? id }), 'success', 10000, {
          label: t('multi.undo'),
          onClick: () => void restoreVariant(id),
        })
      }
      if (bv?.build.kind !== 'shaurma') {
        packLayout = {
          order: packLayout.order.filter(x => x !== id),
          pinned: packLayout.pinned.filter(x => x !== id),
        }
        savePackLayout()
        if (packFolders.some(f => !f.serverManaged && f.packIds.includes(id))) {
          packFolders = packFolders.map(f =>
            f.serverManaged ? f : { ...f, packIds: f.packIds.filter(x => x !== id) }
          )
          savePackFolders()
        }
      }
      if (!isVariant) toast(t('pack.deleted'), 'success')
      if (bv?.build.kind === 'shaurma') openPackId = id
      else if (openPackId === id) openPackId = null
      await loadData()
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    }
  }



  // Фолбек для таймера «у сесії» на кнопці «Зупинити»: якщо подію build:started пропущено.
  function applySessionTimerFallback(list: BuildView[]) {
    const patch: Record<string, number> = {}
    for (const b of list) {
      if (b.status === 'running' && b.startedAtMs && !(b.build.id in sessionStartedAtByBuild)) {
        patch[b.build.id] = b.startedAtMs
      }
    }
    if (Object.keys(patch).length > 0) sessionStartedAtByBuild = { ...sessionStartedAtByBuild, ...patch }
  }

  // Перечит станів з бекенду (GetBuilds), зберігаючи живий прогрес.
  let buildsSeq = 0
  async function refreshBuilds() {
    const seq = ++buildsSeq
    try {
      const list = (await App.GetBuilds()) ?? []
      if (seq !== buildsSeq) return // новіший запит уже несе свіжіший стан
      builds = list.map(b => ({ ...b, progress: b.progress ?? downloadByPack[b.build.id] }))
      applySessionTimerFallback(list)
    } catch (e) { console.error(e) }
  }

  let packsPollTimer = 0
  let stopControllerNav: () => void = () => {}
  onDestroy(() => { window.clearInterval(packsPollTimer); stopControllerNav() })

  // Точкова зміна однієї збірки (події build:started/build:exit).
  function patchBuild(id: string, fn: (b: BuildView) => BuildView) {
    const i = builds.findIndex(b => b.build.id === id)
    if (i < 0) return
    builds = builds.map((b, idx) => idx === i ? fn(b) : b)
  }

  let settingsSaveChain: Promise<unknown> = Promise.resolve()
  function queueSettingsSave<T>(fn: () => Promise<T>): Promise<T> {
    const p = settingsSaveChain.then(fn, fn)
    settingsSaveChain = p.catch(() => {})
    return p
  }

  function savePackLayout() {
    const order = [...packLayout.order]
    const pinned = [...packLayout.pinned]
    queueSettingsSave(() => App.SavePackLayout(order, pinned)).catch((e: any) => console.error('savePackLayout:', e))
  }

  async function loadPackLayout() {
    try {
      const p = await App.GetPackLayout()
      if (p && Array.isArray(p.order) && Array.isArray(p.pinned)) {
        packLayout = { order: p.order, pinned: p.pinned }
        layoutLoaded = true
      }
    } catch (e) { console.error('loadPackLayout:', e) }
  }

  function savePackFolders() {
    const snapshot = packFolders.map(f => ({ ...f, packIds: [...f.packIds] }))
    queueSettingsSave(() => App.SavePackFolders(snapshot)).catch((e: any) => console.error('savePackFolders:', e))
  }

  async function loadPackFolders() {
    try {
      const f = await App.GetPackFolders()
      if (Array.isArray(f)) packFolders = f
      foldersLoaded = true
    } catch (e) { console.error('loadPackFolders:', e) }
  }

  $effect(() => {
    if (builds.length === 0) return
    if (packRenamePending) return
    const customIds = new Set(builds.filter(b => b.build.kind === 'custom').map(b => b.build.id))
    let changed = false
    const cleaned = packFolders.map(f => {
      const packIds = f.packIds.filter(id => customIds.has(id))
      if (packIds.length !== f.packIds.length) changed = true
      return { ...f, packIds }
    })
    if (changed) {
      packFolders = cleaned
      savePackFolders()
    }
  })

  // Папка, якій належить збірка (або null).
  function folderOfPack(packId: string): PackFolder | null {
    return packFolders.find(f => f.packIds.includes(packId)) ?? null
  }


  // Чи можна показувати анімований варіант іконки в цьому контексті.
  function canAnimateIcon(animatedUrl: string | undefined, scope: 'sidebar' | 'grid' | 'folder', isSelected: boolean): boolean {
    if (!animatedUrl || !isGifAsset(animatedUrl)) return true
    if (!windowActive) return false
    if (scope === 'sidebar') return isSelected || sidebarAnimAlways
    return true
  }


  // shouldPauseIcon — чи має AnimatedIcon заморозити цю іконку: анімований GIF/WebP у контексті, де анімація заборонена.
  function shouldPauseIcon(icon: string | undefined, scope: 'sidebar' | 'grid' | 'folder', isSelected: boolean): boolean {
    return !!icon && isGifAsset(icon) && !canAnimateIcon(icon, scope, isSelected)
  }

  // Додати збірку в папку (якщо вже в іншій — переміщується).
  function addPackToFolder(folderId: string, packId: string) {
    addPackToFolderAt(folderId, packId, null, null)
  }

  // Додати збірку в папку.
  function addPackToFolderAt(folderId: string, packId: string, targetPackId: string | null, pos: 'before' | 'after' | null) {
    const pk = builds.find(b => b.build.id === packId)
    if (pk && pk.build.kind !== 'custom') {
      toast(t('packs.folderNoShaurma'), 'error')
      return
    }
    packFolders = packFolders.map(f => {
      if (f.id !== folderId) return { ...f, packIds: f.packIds.filter(x => x !== packId) }
      let ids = f.packIds.includes(packId) ? f.packIds : [...f.packIds]
      if (targetPackId && ids.includes(targetPackId)) {
        const without = ids.filter(x => x !== packId)
        const ti = without.indexOf(targetPackId)
        if (ti >= 0) {
          const at = pos === 'before' ? ti : ti + 1
          without.splice(at, 0, packId)
          ids = without
        } else if (!ids.includes(packId)) {
          ids = [...ids, packId]
        }
      } else if (!ids.includes(packId)) {
        ids = [...ids, packId]
      }
      return { ...f, packIds: ids }
    })
    if (packLayout.pinned.includes(packId)) {
      packLayout = { ...packLayout, pinned: packLayout.pinned.filter(x => x !== packId) }
      savePackLayout()
    }
    savePackFolders()
  }

  // Перемістити папку на іншу позицію (drag&drop заголовка/плитки): папки стоять у єдиному порядку зі збірками (packLayout.order).
  function moveFolder(fromId: string, toId: string, pos: 'before' | 'after') {
    commitPackReorder(fromId, toId, pos)
  }

  // Витягнути збірку з папки (без видалення папки).
  function removePackFromFolder(packId: string) {
    const f = folderOfPack(packId)
    if (!f) return
    packFolders = packFolders.map(x =>
      x.id === f.id ? { ...x, packIds: x.packIds.filter(p => p !== packId) } : x
    )
    savePackFolders()
  }

  // Створити папку (з можливістю одразу додати збірку).
  function createFolder(name: string, color: string, packIds: string[] = [], icon = '') {
    const id = 'fld_' + Math.random().toString(36).slice(2, 10)
    const folder: PackFolder = { id, name, color, packIds, ...(icon && icon !== 'ti-folder' ? { icon } : {}) }
    const next = [...packFolders]
    if (packIds.length > 0) {
      const idx = orderedBuildViews.findIndex(b => b.build.id === packIds[0])
      if (idx >= 0) next.splice(Math.min(idx, next.length), 0, folder)
      else next.push(folder)
    } else {
      next.push(folder)
    }
    packFolders = next
    if (!packLayout.order.some(isFolderId)) {
      const pinnedSet = new Set(packLayout.pinned)
      const inFolder = new Set(next.flatMap(f => f.packIds))
      const packSeq = packLayout.order.filter(x => !pinnedSet.has(x) && !inFolder.has(x))
      const folderIds = next.map(f => f.id)
      const out: string[] = []
      for (let i = 0; i < folderIds.length; i++) {
        if (packSeq[i]) out.push(packSeq[i])
        out.push(folderIds[i])
      }
      for (let i = folderIds.length; i < packSeq.length; i++) out.push(packSeq[i])
      packLayout = { ...packLayout, order: out }
    } else {
      packLayout = { ...packLayout, order: [...packLayout.order, id] }
    }
    savePackLayout()
    savePackFolders()
    openFolderIds = [...openFolderIds, id]
    return id
  }

  // Відкрити модалку створення папки: назва, колір + вибір збірок, які одразу додадуться в папку.
  let mascotOpen = $state(false)
  // Що бачить живий талісман і що йому дозволено робити.
  const mascotWorld = $derived({
    page: currentPage,
    pack: currentPage === 'instances' && openPackId ? openPackId : '',
    packs: listBuilds.map((b) => ({ id: b.build.id, name: b.build.name, ready: b.status === 'ready', seconds: playtimes[b.build.id] ?? 0 })),
    playing: builds.filter((b) => b.status === 'running').map((b) => b.build.id),
    launch: (id: string) => { void launchWithHealthGuard(id) },
    openPack: openPackPage,
    openPage: (page: string) => navigate(page),
    openCatalog: (id: string, type: string) => {
      if (id) { openBrowserForPack(id, type); return }
      browserProject = null; browserAuthor = null; browserPackContext = null; browserServerContext = null
      browserQueryNavigation = { text: '' }
      navigate('browser')
    },
  })
  function openCreateFolderModal() {
    folderEditor = {
      id: '',
      name: t('packs.folderNewName'),
      color: '#ff8a00',
      icon: 'ti-folder',
      mode: 'create',
      selected: new Set(),
    }
  }

  // Перейменувати/перефарбувати папку.
  function renameFolder(folderId: string, name: string, color: string, icon = '') {
    packFolders = packFolders.map(f => f.id === folderId ? { ...f, name, color, icon: icon && icon !== 'ti-folder' ? icon : undefined } : f)
    savePackFolders()
  }

  // Відкрити редактор папки (назва/колір) з поточними значеннями.
  function openFolderEditor(folderId: string) {
    const f = packFolders.find(x => x.id === folderId)
    if (!f) return
    folderEditor = { id: folderId, name: f.name, color: f.color || '#ff8a00', icon: f.icon || 'ti-folder', mode: 'edit', selected: new Set(f.packIds ?? []) }
  }

  function saveFolderEditor() {
    if (!folderEditor) return
    const fe = folderEditor
    if (!fe.name.trim()) return
    if (fe.mode === 'create') {
      const packIds = [...fe.selected]
      const id = createFolder(fe.name.trim(), fe.color, packIds, fe.icon)
      for (const pid of packIds) {
        const cur = folderOfPack(pid)
        if (cur && cur.id !== id) removePackFromFolder(pid)
      }
      folderEditor = null
      toast(t('packs.folderCreated'), 'success')
    } else {
      renameFolder(fe.id, fe.name.trim(), fe.color, fe.icon)
      folderEditor = null
    }
  }

  // Видалити папку — збірки повертаються в головний список.
  function deleteFolder(folderId: string) {
    packFolders = packFolders.filter(f => f.id !== folderId)
    packLayout = { ...packLayout, order: packLayout.order.filter(id => id !== folderId) }
    openFolderIds = openFolderIds.filter(id => id !== folderId)
    if (folderModalId === folderId) folderModalId = null
    savePackLayout()
    savePackFolders()
  }

  // Розгорнути/згорнути папку в sidebar.
  function toggleFolderOpen(folderId: string) {
    openFolderIds = openFolderIds.includes(folderId)
      ? openFolderIds.filter(id => id !== folderId)
      : [...openFolderIds, folderId]
  }

  let openFoldersLoaded = false
  $effect(() => {
    const ids = openFolderIds
    try { localStorage.setItem('shaurma.openFolders', JSON.stringify(ids)) } catch { }
    if (openFoldersLoaded) {
      const snapshot = [...ids]
      queueSettingsSave(() => App.SaveOpenFolders(snapshot)).catch((e: any) => console.error('saveOpenFolders:', e))
    }
  })

  async function loadOpenFolders() {
    try {
      const ids = await App.GetOpenFolders()
      if (Array.isArray(ids) && ids.length > 0) {
        openFolderIds = ids.filter((x): x is string => typeof x === 'string')
      }
    } catch (e) { console.error('loadOpenFolders:', e) }
    openFoldersLoaded = true
  }

  const serverFolders = $derived(deriveServerFolders(builds))
  const allFolders = $derived(mergeFolders(packFolders, serverFolders))
  const orderedBuildViews = $derived(orderMainBuildViews(listBuilds, packLayout, allFolders))
  const orderedAllBuildViews = $derived(orderFlatBuildViews(listBuilds, packLayout, allFolders))

  const folderViews = $derived.by(() => {
    const byId = new Map(listBuilds.map(bv => [bv.build.id, bv]))
    const source = instanceTab === 'shaurma' ? serverFolders : packFolders
    return source
      .map(f => ({ folder: f, packs: f.packIds.map(id => byId.get(id)).filter((b): b is BuildView => !!b) }))
  })

  // Папки стоять В одному списку зі збірками: packLayout.order може містити і ID папок (fld_*), тож папку можна поставити між двома.
  function isFolderId(id: string): boolean { return id.startsWith('fld_') }

  type LayoutItem = { kind: 'pack' | 'folder'; id: string }
  const customLayoutItems = $derived.by((): LayoutItem[] => {
    const items: LayoutItem[] = []
    const byId = new Map(listBuilds.map(bv => [bv.build.id, bv]))
    const folderById = new Map(packFolders.map(f => [f.id, f]))
    const pinnedSet = new Set(packLayout.pinned)
    const inFolder = new Set(packFolders.flatMap(f => f.packIds))
    const placed = new Set<string>()
    for (const id of packLayout.order) {
      if (!id) continue
      if (placed.has(id)) continue
      if (isFolderId(id)) {
        if (folderById.has(id)) { items.push({ kind: 'folder', id }); placed.add(id) }
      } else {
        if (byId.has(id) && byId.get(id)!.build.kind === 'custom' && !inFolder.has(id) && !pinnedSet.has(id)) {
          items.push({ kind: 'pack', id }); placed.add(id)
        }
      }
    }
    for (const f of packFolders) {
      if (!placed.has(f.id)) { items.push({ kind: 'folder', id: f.id }); placed.add(f.id) }
    }
    for (const bv of listBuilds) {
      const id = bv.build.id
      if (bv.build.kind !== 'custom') continue
      if (inFolder.has(id) || pinnedSet.has(id) || placed.has(id)) continue
      items.push({ kind: 'pack', id }); placed.add(id)
    }
    return items
  })

  const sidebarLayoutItems = $derived.by((): LayoutItem[] => {
    if (instanceTab !== 'custom') {
      const packs: LayoutItem[] = (sidebarOnlyPinned ? [] : tabUnpinned).map(bv => ({ kind: 'pack' as const, id: bv.build.id }))
      if (sidebarOnlyPinned) return packs
      const folders: LayoutItem[] = serverFolders.map(f => ({ kind: 'folder' as const, id: f.id }))
      return [...packs, ...folders]
    }
    return customLayoutItems
  })

  let folderOrderMigrated = false
  $effect(() => {
    if (folderOrderMigrated) return
    if (packFolders.length === 0) return
    if (packLayout.order.length === 0 && packLayout.pinned.length === 0) return
    if (packLayout.order.some(isFolderId)) { folderOrderMigrated = true; return }
    const pinnedSet = new Set(packLayout.pinned)
    const inFolder = new Set(packFolders.flatMap(f => f.packIds))
    const packSeq = packLayout.order.filter(id => !pinnedSet.has(id) && !inFolder.has(id))
    const folderIds = packFolders.map(f => f.id)
    const out: string[] = []
    for (let i = 0; i < folderIds.length; i++) {
      if (packSeq[i]) out.push(packSeq[i])
      out.push(folderIds[i])
    }
    for (let i = folderIds.length; i < packSeq.length; i++) out.push(packSeq[i])
    packLayout = { ...packLayout, order: out }
    savePackLayout()
    folderOrderMigrated = true
  })

  // Нова збірка стає в самий низ і лишається там: місце одразу записується в порядок, без сортування за назвою чи датою.
  $effect(() => {
    if (!layoutLoaded || !foldersLoaded || packRenamePending) return
    const known = new Set(packLayout.order)
    const fresh = customLayoutItems.filter(it => !known.has(it.id)).map(it => it.id)
    if (fresh.length === 0) return
    packLayout = { ...packLayout, order: [...packLayout.order, ...fresh] }
    savePackLayout()
  })

  const browserPacks = $derived(
    orderedAllBuildViews
      .filter(b => b.build.kind === 'custom')
      .map(b => ({
        id: b.build.id,
        name: b.build.name,
        mcVersion: b.build.mcVersion,
        loader: b.build.loaderType,
        iconUrl: b.build.iconUrl,
        icon: b.build.icon,
        color: b.build.color,
      }))
  )

  // Варіантів немає серед browserPacks: браузер контенту шукає вибрану ціль і тут.
  const browserVariants = $derived(
    builds
      .filter(b => b.build.kind === 'custom' && b.build.group && b.build.group !== b.build.id)
      .map(b => ({
        id: b.build.id,
        name: `${builds.find(m => m.build.id === b.build.group)?.build.name ?? b.build.name} · ${b.build.variantLabel || b.build.name}`,
        mcVersion: b.build.mcVersion,
        loader: b.build.loaderType,
        iconUrl: b.build.iconUrl,
        icon: b.build.icon,
        color: b.build.color,
      }))
  )

  const packPicker = $derived.by(() => {
    const rowById = new Map<string, PackRow>()
    for (const bv of builds) {
      if (bv.build.kind !== 'custom') continue
      rowById.set(bv.build.id, {
        name: bv.build.name,
        color: bv.build.color,
        iconUrl: bv.build.iconUrl,
        icon: bv.build.icon,
        loader: bv.build.loaderType,
        mcVersion: bv.build.mcVersion,
      })
    }
    const folderById = new Map<string, PackFolderRow>()
    for (const f of packFolders) {
      folderById.set(f.id, {
        name: f.name,
        color: f.color,
        packIds: f.packIds.filter(id => rowById.has(id)),
      })
    }
    const items: PackPickerItem[] = customLayoutItems
      .filter(it => it.kind === 'folder' ? folderById.has(it.id) : rowById.has(it.id))
      .map(it => ({ kind: it.kind, id: it.id }))
    return { items, rowById, folderById }
  })
  $effect(() => { sharedPackPicker.value = packPicker })

  // Список цілей браузера контенту: головна збірка розгортається у свої варіанти.
  const browserPicker = $derived.by(() => {
    const rowById = new Map([...packPicker.rowById].map(([id, row]) => [id, { ...row }]))
    for (const bv of builds) {
      const main = bv.build.group && bv.build.group !== bv.build.id ? rowById.get(bv.build.group) : undefined
      if (main && rowById.has(bv.build.id)) (main.variants ??= []).push({ id: bv.build.id, label: bv.build.variantLabel || bv.build.name })
    }
    return { ...packPicker, rowById }
  })

  const tabBuilds = $derived.by(() =>
    orderedBuildViews.filter(b => (instanceTab === 'shaurma') === (b.build.kind === 'shaurma'))
  )
  const tabPinned = $derived.by(() => {
    const pin = new Set(packLayout.pinned)
    return tabBuilds.filter(b => pin.has(b.build.id))
  })
  const tabUnpinned = $derived.by(() => {
    const pin = new Set(packLayout.pinned)
    return tabBuilds.filter(b => !pin.has(b.build.id))
  })

  // Чи закріплена збірка (для кнопки-канцелярки та бейджа).
  function isPinned(id: string): boolean {
    return packLayout.pinned.includes(id)
  }

  function togglePin(id: string) {
    const wasPinned = packLayout.pinned.includes(id)
    if (wasPinned) {
      packLayout = {
        order: packLayout.order.includes(id) ? packLayout.order : [...packLayout.order, id],
        pinned: packLayout.pinned.filter(x => x !== id),
      }
    } else {
      packLayout = {
        order: packLayout.order.filter(x => x !== id),
        pinned: [...packLayout.pinned, id],
      }
    }
    savePackLayout()
  }

  let ctxMenu = $state<{ id: string; x: number; y: number } | null>(null)
  let folderCtxMenu = $state<{ id: string; x: number; y: number } | null>(null)
  let ctxExportPackId = $state<string | null>(null)
  let ctxDuplicatePackId = $state<string | null>(null)
  const ctxPack = $derived<BuildView | null>(
    ctxMenu ? builds.find(b => b.build.id === ctxMenu?.id) ?? null : null
  )
  let shortcutByPack = $state<Record<string, boolean>>({})
  let shortcutDialogId = $state<string | null>(null)

  function openCtxMenu(e: MouseEvent, id: string) {
    e.preventDefault()
    const W = 220, H = 380
    ctxMenu = {
      id,
      x: Math.max(4, Math.min(e.clientX, window.innerWidth - W - 8)),
      y: Math.max(4, Math.min(e.clientY, window.innerHeight - H - 8)),
    }
    App.HasDesktopShortcut(id).then((has: boolean) => { shortcutByPack = { ...shortcutByPack, [id]: has } }).catch(() => {})
  }

  $effect(() => {
    if (!ctxMenu) return
    const close = () => { ctxMenu = null }
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') ctxMenu = null }
    window.addEventListener('click', close)
    window.addEventListener('blur', close)
    window.addEventListener('keydown', onKey)
    return () => {
      window.removeEventListener('click', close)
      window.removeEventListener('blur', close)
      window.removeEventListener('keydown', onKey)
    }
  })

  // Інструменти профілювання (VisualVM / JProfiler), доступні для запущеної гри.
  let profilerTools = $state<{ visualVM: boolean; jprofiler: boolean }>({ visualVM: false, jprofiler: false })
  $effect(() => { if (ctxMenu) App.GetProfilerTools().then((v: any) => { profilerTools = v }).catch(() => {}) })
  async function profileGame(id: string, tool: 'visualvm' | 'jprofiler') {
    try {
      await App.ProfileGame(id, tool)
      toast(tool === 'jprofiler' ? t('pack.profileJProfilerStarted') : t('pack.profileStarted'), 'success')
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    }
  }

  function ctxAction(act: string, id: string) {
    ctxMenu = null
    const bv = builds.find(b => b.build.id === id)
    switch (act) {
      case 'open': openPackPage(id); break
      case 'pin': togglePin(id); break
      case 'hide': void setPackHidden(id, !hiddenPacks.includes(id)); break
      case 'play': if (bv) buildAction(bv); break
      case 'download': downloadPack(id); break
      case 'console': App.OpenPackConsole(id); break
      case 'folder': App.OpenPackFolder(id).catch((e: any) => toast(t('error.withMessage', { message: e }), 'error')); break
      case 'repair': App.RepairPack(id).catch((e: any) => toast(t('error.withMessage', { message: e }), 'error')); break
      case 'export': ctxExportPackId = id; break
      case 'duplicate': ctxDuplicatePackId = id; break
      case 'updateSource': openUpdateSource(id); break
      case 'shortcut': openShortcutDialog(id); break
      case 'shortcutRemove': removePackShortcut(id); break
      case 'profileVisualVM': profileGame(id, 'visualvm'); break
      case 'profileJProfiler': profileGame(id, 'jprofiler'); break
      case 'delete': deletePack(id); break
    }
  }

  // Гнучке створення ярлика: відкриває діалог (назва + місце).
  function openShortcutDialog(id: string) {
    shortcutDialogId = id
  }

  // Видалити ярлик збірки (робочий стіл / меню «Пуск» / довільна тека).
  async function removePackShortcut(id: string) {
    try {
      await App.RemoveDesktopShortcut(id)
      toast(t('pack.shortcutRemoved'), 'success')
      shortcutByPack = { ...shortcutByPack, [id]: false }
    } catch (e: any) {
      toast(t('pack.shortcutError', { message: e }), 'error')
    }
  }

  // Створити ярлик на робочому столі одним кліком (стара поведінка) — залишаємо для зручності, без діалогу.
  async function toggleDesktopShortcut(id: string) {
    try {
      const has = await App.HasDesktopShortcut(id)
      if (has) {
        await App.RemoveDesktopShortcut(id)
        toast(t('pack.shortcutRemoved'), 'success')
      } else {
        await App.CreateDesktopShortcut(id)
        toast(t('pack.shortcutCreated'), 'success')
      }
      shortcutByPack = { ...shortcutByPack, [id]: !has }
    } catch (e: any) {
      toast(t('pack.shortcutError', { message: e }), 'error')
    }
  }

  // пкм по заголовку папки в sidebar: те саме позиціонування, що й у карток, але дії інші (папка не запускається і не видаляє файли).
  function openFolderCtxMenu(e: MouseEvent, id: string) {
    e.preventDefault()
    e.stopPropagation()
    const W = 200, H = 200
    folderCtxMenu = {
      id,
      x: Math.max(4, Math.min(e.clientX, window.innerWidth - W - 8)),
      y: Math.max(4, Math.min(e.clientY, window.innerHeight - H - 8)),
    }
  }

  $effect(() => {
    if (!folderCtxMenu) return
    const close = () => { folderCtxMenu = null }
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') folderCtxMenu = null }
    window.addEventListener('click', close)
    window.addEventListener('blur', close)
    window.addEventListener('keydown', onKey)
    return () => {
      window.removeEventListener('click', close)
      window.removeEventListener('blur', close)
      window.removeEventListener('keydown', onKey)
    }
  })

  function folderCtxAction(act: string, id: string) {
    folderCtxMenu = null
    switch (act) {
      case 'open': toggleFolderOpen(id); break
      case 'rename': openFolderEditor(id); break
      case 'delete': deleteFolder(id); toast(t('packs.folderDeleted'), 'success'); break
    }
  }

  let folderBundleExport = $state<{
    folderId: string
    name: string
    outDir: string
    busy: boolean
    done: number
    total: number
  } | null>(null)
  function openFolderBundleExport(id: string) {
    const fv = folderViews.find(v => v.folder.id === id)
    folderModalId = null
    folderBundleExport = {
      folderId: id,
      name: fv?.folder.name ?? '',
      outDir: '', busy: false, done: 0, total: 0,
    }
  }

  async function pickBundleExportDir() {
    const st = folderBundleExport
    if (!st) return
    try {
      const p = await App.BrowseFolder()
      if (p) st.outDir = p
    } catch { }
  }

  async function startFolderBundleExport() {
    const st = folderBundleExport
    if (!st || st.busy) return
    if (!st.name.trim()) { toast(t('packs.bundleExportNameReq'), 'error'); return }
    if (!st.outDir) { toast(t('packs.bundleExportDirReq'), 'error'); return }
    st.busy = true
    st.done = 0
    st.total = 0
    try {
      let res = await App.ExportShaurmbundle({ folderId: st.folderId, outDir: st.outDir, name: st.name.trim() })
      if (res.conflict) {
        st.busy = false
        const ok = await confirmDialog(
          t('packs.bundleExportOverwriteTitle'),
          t('packs.bundleExportOverwriteBody', { path: res.outPath }),
          { confirmLabel: t('packs.bundleExportOverwriteOk'), cancelLabel: t('cancel'), danger: true }
        )
        if (!ok) return
        st.busy = true
        res = await App.ExportShaurmbundle({ folderId: st.folderId, outDir: st.outDir, name: st.name.trim(), force: true })
      }
      const out = res.outPath
      folderBundleExport = null
      toast(t('packs.bundleExportDone', { path: out }), 'success')
    } catch (e: any) {
      toast(t('packs.bundleExportError', { message: String(e) }), 'error')
    } finally {
      if (folderBundleExport) folderBundleExport.busy = false
    }
  }

  // Відкрити діалог «Оновити з джерела» для інтернет-збірки (Modrinth/ CurseForge): завантажуємо список версій модпаку з сервісу.
  async function openUpdateSource(id: string) {
    const bv = builds.find(b => b.build.id === id)
    updateSourceDialog = { packId: id, name: bv?.build.name ?? id, versions: [], loading: true, selected: '', running: false }
    try {
      const versions = (await App.GetPackSourceVersions(id)) ?? []
      const rec = versions.find(v => v.versionType === 'release') ?? versions[0]
      if (updateSourceDialog) {
        updateSourceDialog.versions = versions
        updateSourceDialog.selected = rec ? rec.id : ''
        updateSourceDialog.loading = false
      }
    } catch (e: any) {
      updateSourceDialog = null
      toast(t('error.withMessage', { message: e }), 'error')
    }
  }

  async function runUpdateFromSource() {
    const d = updateSourceDialog
    if (!d || !d.selected || d.running) return
    d.running = true
    try {
      await App.UpdatePackFromSource(d.packId, d.selected)
      toast(t('browser.update.done', { v: d.versions.find(v => v.id === d.selected)?.versionNumber || d.selected }), 'success')
      updateSourceDialog = null
      refreshBuilds()
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    } finally {
      if (updateSourceDialog) updateSourceDialog.running = false
    }
  }

  // Drag&drop збірок (pointer-based).
  function packPointerDown(e: PointerEvent, id: string, color: string, fromFolder?: boolean) {
    // Кнопка в рядку — це натискання, а не початок перетягування: рука з мишею рідко стоїть нерухомо.
    if (e.button !== 0 || (e.target as Element | null)?.closest('button')) return
    dragPointerDown = { id, x: e.clientX, y: e.clientY, color }
    dragPointerActive = false
    suppressPackClick = false
    dragFromFolderId = fromFolder ? (folderOfPack(id)?.id ?? null) : null
  }

  function packPointerMove(e: PointerEvent) {
    if (!dragPointerDown) return
    if (!dragPointerActive) {
      const dx = e.clientX - dragPointerDown.x
      const dy = e.clientY - dragPointerDown.y
      if (dx * dx + dy * dy < 25) return
      dragPointerActive = true
      dragPackId = dragPointerDown.id
      dragSrcId = dragPointerDown.id
      dragPackColor = dragPointerDown.color
      window.addEventListener('mousemove', pointerDragMove)
      window.addEventListener('mouseup', pointerDragEnd, { once: true })
    }
    pointerDragMove(e)
  }

  let dragScrollRaf = 0
  function startDragScroll(el: Element, vertical: boolean, speed: number) {
    cancelAnimationFrame(dragScrollRaf)
    function tick() {
      if (!dragPackId) return
      if (vertical) el.scrollTop += speed
      else (el as HTMLElement).scrollLeft += speed
      dragScrollRaf = requestAnimationFrame(tick)
    }
    dragScrollRaf = requestAnimationFrame(tick)
  }
  function stopDragScroll() { cancelAnimationFrame(dragScrollRaf); dragScrollRaf = 0 }

  let dragFolderTarget = $state<string | null>(null)
  let dropTargetKind = $state<'pack' | 'folder' | null>(null)

  let dragFolderId = $state<string | null>(null)
  let dragFolderDown = $state<{ id: string; x: number; y: number } | null>(null)

  function folderPointerDown(e: PointerEvent, id: string) {
    if (e.button !== 0 || (e.target as Element | null)?.closest('button')) return
    dragFolderDown = { id, x: e.clientX, y: e.clientY }
    dragPointerDown = null
    dragPointerActive = false
    suppressPackClick = false
    const target = e.currentTarget as HTMLElement | null
    try { target?.setPointerCapture?.(e.pointerId) } catch (err) { }
  }

  function folderPointerMove(e: PointerEvent) {
    if (!dragFolderDown) return
    if (!dragFolderId) {
      const dx = e.clientX - dragFolderDown.x
      const dy = e.clientY - dragFolderDown.y
      if (dx * dx + dy * dy < 25) return
      dragFolderId = dragFolderDown.id
      dragPackColor = 'var(--violet)'
      window.addEventListener('mousemove', pointerDragMove)
      window.addEventListener('mouseup', pointerDragEnd, { once: true })
    }
    pointerDragMove(e)
  }

  function pointerDragMove(e: MouseEvent) {
    if (!dragPackId && !dragFolderId) { dropTargetId = null; dropPos = null; dropTargetKind = null; dragFolderTarget = null; stopDragScroll(); return }
    dragGhostPos = { x: e.clientX, y: e.clientY }
    const el = document.elementFromPoint(e.clientX, e.clientY)
    const draggingFolder = !!dragFolderId
    const draggedId = dragPackId ?? dragFolderId
    if (dragPackId && folderModalId && dragFromFolderId) {
      if (!el?.closest?.('.folder-modal')) folderModalId = null
    }
    const card = el?.closest?.('[data-pack-id]') as HTMLElement | null
    if (card) {
      dragFolderTarget = null
      const tid = card.dataset.packId ?? ''
      if (!tid || tid === draggedId) { dropTargetId = null; dropPos = null; dropTargetKind = null; }
      else if (!draggingFolder && packLayout.pinned.includes(dragPackId ?? '') !== packLayout.pinned.includes(tid)) {
        dropTargetId = null; dropPos = null; dropTargetKind = null;
      } else {
        const isList = !card.classList.contains('inst-tile')
        const rect = card.getBoundingClientRect()
        const ratio = isList
          ? (e.clientY - rect.top) / (rect.height || 1)
          : (e.clientX - rect.left) / (rect.width || 1)
        dropTargetId = tid
        dropTargetKind = 'pack'
        dropPos = ratio < 0.5 ? 'before' : 'after'
      }
    } else {
      dropTargetId = null
      dropPos = null
      dropTargetKind = null
      dragFolderTarget = null
      if (draggingFolder) {
        const folderCard = el?.closest?.('[data-folder-id]') as HTMLElement | null
        if (folderCard) {
          const tid = folderCard.dataset.folderId ?? ''
          if (tid && tid !== draggedId) {
            const rect = folderCard.getBoundingClientRect()
            const ratio = !folderCard.classList.contains('inst-tile')
              ? (e.clientY - rect.top) / (rect.height || 1)
              : (e.clientX - rect.left) / (rect.width || 1)
            dropTargetId = tid
            dropTargetKind = 'folder'
            dropPos = ratio < 0.5 ? 'before' : 'after'
          }
        } else {
          const folderEl = el?.closest?.('[data-folder-drop]') as HTMLElement | null
          dragFolderTarget = folderEl?.dataset?.folderDrop ?? null
          if (dragFolderTarget && dragFolderTarget !== draggedId) {
            dropTargetId = dragFolderTarget
            dropTargetKind = 'folder'
            dropPos = 'after'
          }
        }
      } else {
        const folderRow = el?.closest?.('[data-folder-id]') as HTMLElement | null
        if (folderRow) {
          const fid = folderRow.dataset.folderId ?? ''
          if (fid && fid !== draggedId) {
            const rect = folderRow.getBoundingClientRect()
            const isTile = folderRow.classList.contains('inst-tile')
            const ratio = isTile
              ? (e.clientX - rect.left) / (rect.width || 1)
              : (e.clientY - rect.top) / (rect.height || 1)
            if (ratio < 0.3) {
              dropTargetId = fid
              dropTargetKind = 'folder'
              dropPos = 'before'
            } else if (ratio > 0.7) {
              dropTargetId = fid
              dropTargetKind = 'folder'
              dropPos = 'after'
            } else {
              dragFolderTarget = fid
            }
          }
        } else {
          const folderEl = el?.closest?.('[data-folder-drop]') as HTMLElement | null
          dragFolderTarget = folderEl?.dataset?.folderDrop ?? null
        }
      }
      if (!dropTargetId && !dragFolderTarget) {
        const container = el?.closest?.('.sb-packs, .sf-packs-inner, .tile-grid, .fm-grid') as HTMLElement | null
        if (container) {
          const slot = dropSlotFromPointer(container, e.clientX, e.clientY, draggedId, draggingFolder)
          if (slot) {
            dropTargetId = slot.id
            dropTargetKind = slot.kind
            dropPos = slot.pos
          }
        }
      }
    }
    const zone = 60, maxSpeed = 8
    let scrolled = false
    const sbPacks = document.querySelector('.sb-packs') as HTMLElement | null
    if (sbPacks) {
      const r = sbPacks.getBoundingClientRect()
      if (e.clientX >= r.left && e.clientX <= r.right) {
        if (e.clientY < r.top + zone && sbPacks.scrollTop > 0) {
          const speed = -Math.round(maxSpeed * (1 - (e.clientY - r.top) / zone))
          startDragScroll(sbPacks, true, speed); scrolled = true
        } else if (e.clientY > r.bottom - zone && sbPacks.scrollTop < sbPacks.scrollHeight - sbPacks.clientHeight) {
          const speed = Math.round(maxSpeed * (1 - (r.bottom - e.clientY) / zone))
          startDragScroll(sbPacks, true, speed); scrolled = true
        }
      }
    }
    if (!scrolled) {
      const contentEl = document.querySelector('.content') as HTMLElement | null
      if (contentEl) {
        const r = contentEl.getBoundingClientRect()
        if (e.clientX >= r.left && e.clientX <= r.right) {
          if (e.clientY < r.top + zone && contentEl.scrollTop > 0) {
            const speed = -Math.round(maxSpeed * (1 - (e.clientY - r.top) / zone))
            startDragScroll(contentEl, true, speed); scrolled = true
          } else if (e.clientY > r.bottom - zone && contentEl.scrollTop < contentEl.scrollHeight - contentEl.clientHeight) {
            const speed = Math.round(maxSpeed * (1 - (r.bottom - e.clientY) / zone))
            startDragScroll(contentEl, true, speed); scrolled = true
          }
        }
      }
    }
    if (!scrolled) stopDragScroll()
  }

  // Використовується коли курсор над контейнером списку/сітки, але не над карткою (тобто «в провулку» між елементами).
  function dropSlotFromPointer(
    container: HTMLElement,
    x: number,
    y: number,
    draggedId: string | null,
    draggingFolder: boolean
  ): { id: string; kind: 'pack' | 'folder'; pos: 'before' | 'after' } | null {
    const isGrid = container.classList.contains('tile-grid') || container.classList.contains('fm-grid')
    const items: { el: HTMLElement; id: string; kind: 'pack' | 'folder' }[] = []
    const push = (el: HTMLElement) => {
      const pid = el.dataset.packId
      const fid = el.dataset.folderId
      if (pid) items.push({ el, id: pid, kind: 'pack' })
      else if (fid) items.push({ el, id: fid, kind: 'folder' })
    }
    for (const el of Array.from(container.children) as HTMLElement[]) {
      if (isGrid) {
        if (el.matches('.inst-tile')) push(el)
      } else if (el.matches('.sb-pack, .sf-row')) {
        push(el)
      } else if (el.classList.contains('sb-folder')) {
        const row = el.querySelector(':scope > .sf-row') as HTMLElement | null
        if (row) items.push({ el: row, id: row.dataset.folderId ?? '', kind: 'folder' })
      }
    }
    const cands = items.filter(it => it.id && it.id !== draggedId)
    if (!cands.length) return null

    const rects = cands.map(it => ({ it, r: it.el.getBoundingClientRect() }))
    let target: { it: typeof cands[number]; r: DOMRect } | null = null
    let pos: 'before' | 'after' = 'before'

    if (isGrid) {
      const rows: { top: number; items: typeof rects }[] = []
      for (const q of [...rects].sort((a, b) => a.r.top - b.r.top)) {
        const row = rows.find(r => Math.abs(r.top - q.r.top) < 10)
        if (row) row.items.push(q)
        else rows.push({ top: q.r.top, items: [q] })
      }
      let row = rows.find(r => y >= r.top && y <= r.top + r.items[0].r.height) ?? null
      if (!row) {
        row = [...rows].sort((a, b) => {
          const ca = a.top + a.items[0].r.height / 2
          const cb = b.top + b.items[0].r.height / 2
          return Math.abs(y - ca) - Math.abs(y - cb)
        })[0] ?? null
      }
      if (row) {
        row.items.sort((a, b) => a.r.left - b.r.left)
        let idx = row.items.findIndex(q => x < q.r.left + q.r.width / 2)
        if (idx === -1) { target = row.items[row.items.length - 1]; pos = 'after' }
        else { target = row.items[idx]; pos = 'before' }
      }
    } else {
      const sorted = [...rects].sort((a, b) => a.r.top + a.r.height / 2 - (b.r.top + b.r.height / 2))
      const idx = sorted.findIndex(q => y < q.r.top + q.r.height / 2)
      if (idx === -1) { target = sorted[sorted.length - 1]; pos = 'after' }
      else if (idx === 0) { target = sorted[0]; pos = 'before' }
      else { target = sorted[idx]; pos = 'before' }
    }
    if (!target) return null

    if (!draggingFolder && dragPackId) {
      const draggedPinned = packLayout.pinned.includes(dragPackId)
      const targetPinned = target.it.kind === 'pack' && packLayout.pinned.includes(target.it.id)
      if (draggedPinned !== targetPinned) return null
    }
    return { id: target.it.id, kind: target.it.kind, pos }
  }

  // Переупорядкування збірок всередині папки (drop на картку тієї ж папки): спільний код для модального вікна папки і розгорнутої.
  function reorderInFolder(folderId: string, dragged: string, target: string, pos: 'before' | 'after') {
    const folder = packFolders.find(f => f.id === folderId)
    if (!folder) return
    const without = folder.packIds.filter(x => x !== dragged)
    const ti = without.indexOf(target)
    if (ti < 0) return
    const at = pos === 'before' ? ti : ti + 1
    without.splice(at, 0, dragged)
    packFolders = packFolders.map(f => f.id === folderId ? { ...f, packIds: without } : f)
    savePackFolders()
  }

  function pointerDragEnd(e?: MouseEvent) {
    const dragged = dragPackId
    const draggedFolder = dragFolderId
    const fromFolderId = dragFromFolderId
    const target = dropTargetId
    const targetKind = dropTargetKind
    const pos = dropPos
    const folderTarget = dragFolderTarget
    const wasDrag = dragPointerActive || !!draggedFolder
    window.removeEventListener('mousemove', pointerDragMove)
    dragPointerDown = null
    dragPointerActive = false
    dragFolderDown = null
    endPackDrag(wasDrag)
    if (!wasDrag) return

    if (dragged && fromFolderId && folderModalId) {
      const insideModal = !!(e?.target && (e.target as HTMLElement).closest?.('.folder-modal'))
      if (insideModal) {
        const srcFolder = folderOfPack(dragged)
        if (srcFolder && target && targetKind === 'pack' && folderOfPack(target)?.id === srcFolder.id) {
          reorderInFolder(srcFolder.id, dragged, target, pos ?? 'after')
        }
        return
      }
      folderModalId = null
      removePackFromFolder(dragged)
      commitPackReorder(dragged, target, pos)
      return
    }

    if (draggedFolder) {
      if (target && pos) {
        moveFolder(draggedFolder, target, pos)
      }
      return
    }

    if (dragged && folderTarget) {
      if (folderModalId && dragged) folderModalId = null
      addPackToFolder(folderTarget, dragged)
      return
    }

    if (dragged && target && targetKind === 'folder') {
      if (folderModalId) folderModalId = null
      if (pos) {
        if (folderOfPack(dragged)) removePackFromFolder(dragged)
        commitPackReorder(dragged, target, pos)
      } else {
        addPackToFolder(target, dragged)
      }
      return
    }

    if (dragged && target && targetKind === 'pack') {
      const targetFolder = folderOfPack(target)
      if (targetFolder) {
        const srcFolder = folderOfPack(dragged)
        if (!srcFolder || srcFolder.id !== targetFolder.id) {
          if (folderModalId) folderModalId = null
          addPackToFolderAt(targetFolder.id, dragged, target, pos)
          return
        }
      }
    }

    if (dragged && fromFolderId) {
      const srcFolder = folderOfPack(dragged)
      if (srcFolder) {
        const targetFolder = target ? folderOfPack(target) : null
        if (targetFolder && targetFolder.id === srcFolder.id) {
          reorderInFolder(srcFolder.id, dragged, target!, pos ?? 'after')
        } else {
          removePackFromFolder(dragged)
          commitPackReorder(dragged, target, pos)
        }
      }
      return
    }

    commitPackReorder(dragged, target, pos)
  }

  function endPackDrag(suppressClick = false) {
    stopDragScroll()
    dragPackId = null
    dragSrcId = null
    dropTargetId = null
    dropPos = null
    dropTargetKind = null
    dragFolderTarget = null
    dragFromFolderId = null
    dragFolderId = null
    dragFolderDown = null
    dragGhostPos = null
    if (suppressClick) {
      suppressPackClick = true
      setTimeout(() => { suppressPackClick = false }, 60)
    }
  }

  const gridItems = $derived.by((): LayoutItem[] => {
    if (instanceTab !== 'custom') {
      const packs: LayoutItem[] = tabBuilds.map(bv => ({ kind: 'pack' as const, id: bv.build.id }))
      const folders: LayoutItem[] = serverFolders.map(f => ({ kind: 'folder' as const, id: f.id }))
      return [...packs, ...folders]
    }
    const pinned: LayoutItem[] = tabPinned.map(bv => ({ kind: 'pack' as const, id: bv.build.id }))
    return [...pinned, ...customLayoutItems]
  })

  // Полиця режиму для контролера: ті самі збірки й теки, що й у сітці.
  const bpItems = $derived.by((): BpItem[] => {
    const out: BpItem[] = []
    for (const item of gridItems) {
      if (item.kind === 'folder') {
        const fv = folderViews.find(f => f.folder.id === item.id)
        if (!fv) continue
        out.push({
          id: fv.folder.id, kind: 'folder', name: fv.folder.name, sub: `${fv.packs.length} ${t('packs.folderCount')}`,
          color: fv.folder.color || 'var(--orange)', iconSrc: '', icon: fv.folder.icon || 'ti-folder', live: false,
          actionLabel: t('pad.open'), actionIcon: 'ti-folder-open',
        })
        continue
      }
      const bv = builds.find(b => b.build.id === item.id)
      if (!bv) continue
      const lp = launchProgress[bv.build.id]
      const busy = !!lp && !lp.done
      out.push({
        id: bv.build.id, kind: 'pack', name: bv.build.name,
        sub: busy ? launchStageLabel(lp.stage) : packSubText(bv, lp),
        color: bv.build.color || 'var(--orange)',
        iconSrc: packIconSrc(packAsset(bv.build.iconUrl, 256)), icon: bv.build.icon || 'ti-puzzle',
        live: bv.status === 'running' || busy || bv.status === 'downloading' || bv.status === 'updating',
        actionLabel: tileBtnLabel(bv, lp),
        actionIcon: bv.status === 'running' ? 'ti-player-stop' : bv.status === 'downloading' || bv.status === 'updating' ? 'ti-download' : 'ti-player-play',
      })
    }
    return out
  })
  // Повноекранна анімація запуску: картка збірки розгортається від свого місця на весь екран.
  function startLaunchFx(it: { id: string; name: string; color: string; iconSrc: string; icon: string }, rect?: { x: number; y: number; w: number; h: number }) {
    const el = document.activeElement as HTMLElement | null
    const r = rect ?? (el && el !== document.body ? (() => { const b = el.getBoundingClientRect(); return { x: b.left, y: b.top, w: b.width, h: b.height } })() : { x: innerWidth / 2 - 80, y: innerHeight / 2 - 80, w: 160, h: 160 })
    pad.launchFx = { id: it.id, name: it.name, color: it.color, iconSrc: it.iconSrc, icon: it.icon, rect: r }
    playPadSound('launch')
  }
  // Анімація йде, доки збірка не запуститься; якщо запуск перервало вікно (RAM, мод) — одразу знімаємо.
  $effect(() => {
    const fx = pad.launchFx
    if (!fx) return
    if (controllerPrompt || ramWarnings) { pad.launchFx = null; return }
    const bv = builds.find(b => b.build.id === fx.id)
    if (bv?.status === 'running') {
      const id = window.setTimeout(() => { if (pad.launchFx?.id === fx.id) pad.launchFx = null }, 1400)
      return () => window.clearTimeout(id)
    }
  })

  // Пропозиція мода для геймпада (Controlify) показується прямо на картці збірки.
  let bpOffers = $state<Record<string, boolean>>({})
  const bpOfferProject: Record<string, string> = {}
  const bpOfferAsked = new Set<string>()
  async function bpSelect(it: BpItem) {
    if (it.kind !== 'pack' || !pad.connected || bpOfferAsked.has(it.id)) return
    bpOfferAsked.add(it.id)
    const offer = await withCallTimeout(App.GetControllerOffer(it.id), 6000).catch(() => null)
    if (offer?.offer) {
      bpOfferProject[it.id] = offer.projectId || 'controlify'
      bpOffers = { ...bpOffers, [it.id]: true }
    }
  }
  function bpOffer(it: BpItem) {
    controllerPrompt = { packId: it.id, projectId: bpOfferProject[it.id] || 'controlify', serverAddress: '', launch: false }
  }

  // commitPackReorder — реальне переміщення (спільне для sidebar і сітки).
  function commitPackReorder(dragged: string | null, target: string | null, pos: 'before' | 'after' | null) {
    if (!dragged || !target || dragged === target || !pos) return
    const draggedPinned = packLayout.pinned.includes(dragged)
    const targetPinned = packLayout.pinned.includes(target)
    if (draggedPinned !== targetPinned) return

    if (draggedPinned) {
      const without = packLayout.pinned.filter(id => id !== dragged)
      const ti = without.indexOf(target)
      if (ti < 0) return
      const at = pos === 'before' ? ti : ti + 1
      without.splice(at, 0, dragged)
      packLayout = { order: packLayout.order, pinned: without }
      savePackLayout()
      return
    }

    const items = customLayoutItems
    const di = items.findIndex(it => it.id === dragged)
    const ti = items.findIndex(it => it.id === target)
    if (di < 0 || ti < 0) return
    const without = items.filter(it => it.id !== dragged)
    const ti2 = without.findIndex(it => it.id === target)
    if (ti2 < 0) return
    const at = pos === 'before' ? ti2 : ti2 + 1
    without.splice(at, 0, items[di])
    packLayout = { order: without.map(it => it.id), pinned: packLayout.pinned }
    savePackLayout()
  }

  // Живий прогрес V2-синхронізації Шаурма-збірок (sync:progress від sync.Runner).
  function applySyncProgress(p: SyncProgress) {
    if (p.mode === 'complete' || p.mode === 'cancelled' || p.mode === 'error') {
      const { [p.packId]: _drop, ...rest } = downloadByPack
      downloadByPack = rest
      refreshBuilds()
      return
    }
    const prog: BuildProgress = {
      percent: p.overallPercent, bytesDone: p.bytesDownloaded, bytesTotal: p.bytesTotal,
      filesDone: p.filesCompleted, filesTotal: p.filesTotal,
      currentFile: p.currentFile, speedBps: p.speedBps,
      mode: p.mode, stage: p.stage, noInternet: p.noInternet,
    }
    downloadByPack = { ...downloadByPack, [p.packId]: prog }
    patchBuild(p.packId, b => ({
      ...b,
      build: p.iconUrl && p.iconUrl !== b.build.iconUrl ? { ...b.build, iconUrl: p.iconUrl } : b.build,
      status: b.status === 'running' ? b.status
        : (b.installed ? 'updating' : 'downloading'),
      progress: prog,
    }))
  }

  // Дія за станом збірки: зупинити / грати / оновити / завантажити.
  function buildAction(bv: BuildView) {
    const st = bv.status
    if (st === 'running') stopInstance(bv.build.id)
    else if (st === 'ready') void launchWithHealthGuard(bv.build.id)
    else if (st === 'not-installed' || st === 'needs-update') downloadPack(bv.build.id)
    else if (st === 'error') refreshBuilds()
  }

  // Дія кнопки завантаження залежить від стану збірки: почати, пауза або продовжити.
  function downloadAction(bv: BuildView) {
    if (bv.progress?.mode === 'variant') {
      // Уже готовий варіант лише добирає зміни основи: це недовго, переривати нема чого.
      if (bv.installed) toast(t('multi.syncWait'), 'info')
      else void cancelVariant(bv.build.id)
      return
    }
    if (bv.progress?.mode === 'paused') downloadPack(bv.build.id)
    else App.PauseDownload(bv.build.id)
  }

  // Загальна дія кнопки (sidebar + тайли).
  function packBtnAction(bv: BuildView) {
    if (migrateByPack[bv.build.id]) return
    const st = bv.status
    if (st === 'downloading' || st === 'updating') downloadAction(bv)
    else buildAction(bv)
  }






  // Текст кнопки тайла (з текстом).
  function tileBtnLabel(bv: BuildView, lp?: LaunchProgress | null): string {
    const st = bv.status
    if (lp && !lp.done) return launchStageLabel(lp.stage)
    if (st === 'ready' && isLaunchStarting(bv.build.id)) return t('pack.starting')
    if (st === 'downloading' || st === 'updating') {
      if (bv.progress?.mode === 'variant') return t(bv.installed ? 'multi.syncing' : 'multi.cancelCreate', { n: bv.progress.percent })
      return bv.progress?.mode === 'paused' ? t('pack.resume') : t('pack.pause')
    }
    return statusTitle(st)
  }




  // Бекенд (tray.go / QuitLauncher) шле sync:quit-warning, коли користувач намагається закрити вікно/вийти, а збірки ще качаються.
  async function confirmQuitWhileSyncing(packIDs: string[]) {
    const names = (packIDs || [])
      .map(id => packIndex.find(p => p.id === id)?.name ?? id)
      .join(', ')
    const ok = await confirmDialog(t('quit.syncTitle'), t('quit.syncMsg', { packs: names }), {
      confirmLabel: t('quit.syncConfirm'), cancelLabel: t('cancel'), danger: true
    })
    if (ok) {
      await App.ConfirmQuitWhileSyncing()
    }
  }

  // «Поділитися»: закриття лаунчера під час передачі + продовження після краху.
  async function confirmQuitWhileSharing() {
    const ok = await confirmDialog(
      t('share.quit.title'),
      t('share.quit.body'),
      { confirmLabel: t('share.quit.confirm'), cancelLabel: t('share.quit.stay'), danger: true }
    )
    if (ok) await App.ConfirmQuitWhileSyncing()
  }

  // Недокачане з попереднього сеансу (краш, закриття): вікно ShareRecoveryModal пропонує продовжити / встановити / стерти.
  async function offerShareRecovery() {
    await initShareStore()
    if (shareRecoverable.items.length > 0) shareUi.recoverOpen = true
  }

  // Акаунт за іменем — для голови скіна, на якому запущена збірка.
  function accForName(name: string): Account | undefined {
    return accounts.find(a => a.username === name)
  }

  // Акаунти (знайдені у списку), на яких збірка запущена на інших акаунтах, крім поточного — для голів у sidebar/картці/сторінці збірки.
  function otherRunningAccounts(bv: BuildView | null | undefined): Account[] {
    if (!bv) return []
    const me = activeAccountId
    return (bv.runningOn ?? [])
      .filter(r => r.accountId !== me)
      .map(r => accounts.find(a => a.id === r.accountId)
        ?? (r.accountName ? accounts.find(a => a.username === r.accountName) : undefined))
      .filter((a): a is Account => !!a)
  }

  let preLaunchIssues = $state<PreLaunchModIssues | null>(null)
  let notifyPlayAddr = $state('')
  let blockedModsDialog = $state<{ packId: string; mods: BlockedCFMod[]; allowModrinth: boolean } | null>(null)
  function respondBlocked(decision: 'modrinth' | 'skip' | 'manual' | 'cancel', checked: Set<string>) {
    const d = blockedModsDialog
    if (!d) return
    blockedModsDialog = null
    App.RespondBlockedMods(d.packId, decision, [...checked].join(','))
  }
  let pendingLaunchId = $state<string | null>(null)



  let healthModal     = $state(false)
  let healthPackId    = $state('')
  let healthPackName  = $state('')

  let ramWarnings = $state<LaunchWarnings | null>(null)
  let ramWarningDismiss = $state(false)
  let ramWarningRamMb = $state(0)
  let pendingLaunchServerAddress = $state('')

  // Відповісти на модалку попередження: proceed=true → запустити.
  async function answerRamWarning(proceed: boolean) {
    const w = ramWarnings
    if (!w) return
    ramWarnings = null
    const serverAddress = pendingLaunchServerAddress || undefined
    pendingLaunchServerAddress = ''
    if (ramWarningDismiss) {
      try {
        if (w.showRecommended && !w.recommendedDismissed) await App.DismissPackWarning(w.packId, 'recommended')
        if (w.showLowRam && !w.lowRamDismissed) await App.DismissPackWarning(w.packId, 'lowram')
      } catch { }
    }
    if (ramWarningRamMb > 0 && ramWarningRamMb !== w.effectiveRamMb) {
      try { await App.SetPackRAM(w.packId, ramWarningRamMb) } catch { }
    }
    if (proceed) doLaunch(w.packId, serverAddress)
  }

  let controllerPrompt = $state<{ packId: string; projectId: string; serverAddress: string; launch?: boolean } | null>(null)
  let controllerInstalling = $state(false)

  // Відповідь на пропозицію Controlify: install — поставити мод, no — більше не питати для збірки, later — закрили вікно.
  // У будь-якому разі запуск триває далі (RAM-перевірка вже без повторної пропозиції).
  async function answerControllerPrompt(choice: 'install' | 'no' | 'later') {
    const p = controllerPrompt
    if (!p || controllerInstalling) return
    if (choice === 'install') {
      controllerInstalling = true
      try {
        await App.InstallBrowserContent(p.packId, 'modrinth', p.projectId, 'mods', false)
        bpOffers = { ...bpOffers, [p.packId]: false }
      } catch (e: any) {
        toast(t('error.withMessage', { message: e }), 'error')
      } finally {
        controllerInstalling = false
      }
    } else if (choice === 'no') {
      try { await App.DismissPackWarning(p.packId, 'controller') } catch { }
    }
    controllerPrompt = null
    if (choice === 'no') bpOffers = { ...bpOffers, [p.packId]: false }
    if (p.launch !== false) ramCheckOrLaunch(p.packId, p.serverAddress || undefined, true)
  }

  // Перевірка RAM-попереджень + запуск.
  async function ramCheckOrLaunch(id: string, serverAddress?: string, skipControllerOffer = false) {
    const aborted = launchAttempt(id)
    await withCallTimeout(flushPendingSettings(), 5000).catch(() => {})
    // Без під'єднаного геймпада мод для нього не пропонується.
    if (!skipControllerOffer && pad.connected) {
      const offer = await withCallTimeout(App.GetControllerOffer(id), 6000).catch(() => null)
      if (aborted()) return
      if (offer?.offer) {
        endShortcutWindow(true)
        const next = { ...launchProgress }
        delete next[id]
        launchProgress = next
        controllerPrompt = { packId: id, projectId: offer.projectId || 'controlify', serverAddress: serverAddress ?? '' }
        return
      }
    }
    const w = await withCallTimeout(App.GetLaunchWarnings(id), 8000).catch(() => null)
    if (aborted()) return
    if (w && (w.showRecommended || w.showLowRam)) {
      endShortcutWindow(true)
      const next = { ...launchProgress }
      delete next[id]
      launchProgress = next
      ramWarningDismiss = false
      ramWarningRamMb = w.effectiveRamMb || settings.maxRAM || 4096
      ramWarnings = w
      pendingLaunchServerAddress = serverAddress ?? ''
      return
    }
    await doLaunch(id, serverAddress)
  }

  // Перевірка перед запуском: якщо health check повертає warning/error — показує модалку Pack Doctor.
  async function launchWithHealthGuard(id: string, serverAddress?: string) {
    if (cloudBlocksLaunch(id)) return
    if (!markLaunchStarting(id)) { toast(t('launch.already'), 'info'); return }
    const aborted = launchAttempt(id)
    launchProgress = { ...launchProgress, [id]: { instanceId: id, stage: 'checking', done: false, percent: -1 } }
    // Підготовка не може тримати запуск вічно: що не встигло, те пропускається.
    await withCallTimeout(flushAllPendingConfigs().then(flushPendingSettings), 5000).catch((e) => console.warn('[launch] settings flush:', e))
    if (aborted()) return
    let healthChecked = false
    try {
      const report = await withCallTimeout(App.RunPackHealthCheck(id), 30000).catch(() => null)
      if (aborted()) return
      if (report) {
        healthChecked = true
        if (report.overall !== 'ok') {
          const bv = orderedAllBuildViews.find(b => b.build.id === id)
          healthPackId   = id
          healthPackName = bv?.build.name ?? id
          healthModal    = true
          pendingLaunchServerAddress = serverAddress ?? ''
          const next = { ...launchProgress }
          delete next[id]
          launchProgress = next
          clearLaunchStarting(id)
          return
        }
      }
    } catch { }
    if (aborted()) return
    try {
      await launchInstance(id, healthChecked, false, serverAddress)
    } finally {
      if (!aborted()) clearLaunchStarting(id)
    }
  }

  async function launchInstance(id: string, skipModCheck = false, skipRamCheck = false, serverAddress?: string) {
    if (cloudBlocksLaunch(id)) return
    const ownLock = markLaunchStarting(id)
    const aborted = launchAttempt(id)
    try {
      App.SelectActivePack(id)
      launchProgress = { ...launchProgress, [id]: { instanceId: id, stage: 'checking', done: false, percent: -1 } }
      let issues: PreLaunchModIssues | null = null
      if (!skipModCheck) {
        try {
          issues = await withCallTimeout(App.CheckPreLaunchModIssues(id), 15000)
        } catch (err) {
          console.warn('[launch] pre-launch mod check failed, launching anyway:', err)
          issues = null
        }
      }
      if (aborted()) return
      if (issues?.hasIssues) {
        pendingLaunchId = id
        preLaunchIssues = issues
        const next = { ...launchProgress }
        delete next[id]
        launchProgress = next
        if (ownLock) clearLaunchStarting(id)
        return
      }
      if (skipRamCheck) {
        await doLaunch(id, serverAddress)
      } else {
        await ramCheckOrLaunch(id, serverAddress)
      }
    } catch (e: any) { launchFail(e) }
    finally {
      if (ownLock && !aborted()) clearLaunchStarting(id)
    }
  }

  // Новіша версія з іншого ПК: пропонуємо оновити до запуску. false — запуск відкладено.
  async function checkCloudBeforeLaunch(id: string): Promise<boolean> {
    const device = await withCallTimeout(App.CloudNewer('pack', id), 5000).catch(() => '')
    if (!device) return true
    const update = await confirmChoice(t('cloud.launchTitle', { device }), t('cloud.launchMsg'),
      { confirmLabel: t('cloud.updateAndPlay'), cancelLabel: t('cloud.playAsIs'), danger: false })
    if (update === null) return false // закрили вікно — не запускати
    if (!update) return true
    try {
      const review = await App.CloudReview('pack', id, '', false)
      const changes = review.changes ?? []
      // Те, що змінене на обох ПК, вирішує лише гравець.
      if (changes.some((c) => c.conflict)) {
        openCloud('pack', id, builds.find((b) => b.build.id === id)?.build.name ?? '', true)
        return false
      }
      if (changes.length) {
        const result = await App.CloudApply('pack', id, review.snapshot, false, changes.map((c) => c.path), [])
        const undo = result.undoId
        toast(t('cloud.updatedShort'), 'success', 8000, undo ? {
          label: t('wb.undo'),
          onClick: () => { App.CloudUndo('pack', id, undo).then(() => toast(t('wb.undone'), 'success')).catch((e) => toast(String(e?.message ?? e), 'error', 8000)) },
        } : undefined)
      }
      return true
    } catch (e: any) {
      toast(String(e?.message ?? e), 'error', 8000)
      return false
    }
  }

  // doLaunch — єдина точка виклику бекенд-запуску гри для будь-якої кнопки.
  async function doLaunch(id: string, serverAddress?: string) {
    const aborted = launchAttempt(id)
    // Позначка минулого скасування не повинна приховати помилку цього запуску.
    if (launchCancelled.has(id)) {
      const cancelled = new Set(launchCancelled)
      cancelled.delete(id)
      launchCancelled = cancelled
    }
    try {
      const so = shortcutLaunchOpts
      shortcutLaunchOpts = { accountId: '', autoJoinServer: '' }
      const viaShortcut = !serverAddress && !!(so.accountId || so.autoJoinServer)
      const acc = viaShortcut ? null : activeAccount()
      if (acc) await App.SetLaunchClickAccount(id, acc.id)
      if (aborted()) return
      if (!(await checkCloudBeforeLaunch(id)) || aborted()) return
      launchInBackend.add(id)
      if (serverAddress) {
        await App.LaunchInstanceOnServer(id, serverAddress)
      } else if (so.world) {
        await App.LaunchInstanceInWorld(id, so.world, so.accountId)
      } else if (so.accountId || so.autoJoinServer) {
        await App.LaunchInstanceShortcut(id, so.accountId, so.autoJoinServer)
      } else {
        await App.LaunchInstance(id)
      }
      launchedPackId = id
      gameRunning = true
      gameCrashed = false
    } catch (e: any) {
      const wasCancelled = launchCancelled.has(id)
      if (wasCancelled) {
        const cancelled = new Set(launchCancelled)
        cancelled.delete(id)
        launchCancelled = cancelled
        return
      }
      endShortcutWindow(true)
      launchFail(e)
    } finally {
      launchInBackend.delete(id)
    }
  }

  // Грати одразу у вибраному світі (кнопка біля світу).
  function playWorld(id: string, world: string) {
    shortcutLaunchOpts = { accountId: '', autoJoinServer: '', world }
    void launchWithHealthGuard(id)
  }

  // Посилання shaurma://launch/…: його міг відкрити будь-який сайт, тому запуск підтверджує гравець.
  async function openLaunchLink() {
    const l = await App.TakeLaunchLink().catch(() => null)
    if (!l) return
    if (l.error) { toast(l.error, 'error', 8000); return }
    const text = l.world ? t('launchLink.world', { pack: l.packName, world: l.world }) : l.server ? t('launchLink.server', { pack: l.packName, server: l.server }) : t('launchLink.pack', { pack: l.packName })
    if (!(await confirmDialog(t('launchLink.title'), text, { confirmLabel: t('launchLink.play'), cancelLabel: t('cancel'), danger: false }))) return
    if (l.world) playWorld(l.packId, l.world)
    else void launchWithHealthGuard(l.packId, l.server || undefined)
  }

  // Запуск збірки з ярлика на робочому столі (--launch <packID> [--account <id>] [--server <host>]).
  async function launchFromShortcut(pid: string, opts?: { accountId?: string; autoJoinServer?: string; world?: string; mode?: string }) {
    shortcutLaunchOpts = {
      accountId: opts?.accountId || '', autoJoinServer: opts?.autoJoinServer || '', world: opts?.world || '',
    }
    if (opts?.mode === 'window') {
      const bv = builds.find(b => b.build.id === pid)
      let iconUrl = ''
      if (bv?.build.iconUrl) {
        iconUrl = packAsset(bv.build.iconUrl, 128)
          || await App.GetPackAssetThumbnail(bv.build.iconUrl, 128).catch(() => '')
          || ''
      }
      const presetIcon = bv?.build.icon && !bv.build.iconUrl ? bv.build.icon : ''
      const name = bv?.build.name || pid
      const color = bv?.build.color || ''
      launchOverlay = { packId: pid, name, iconUrl, presetIcon, color }
      App.SetShortcutWindowInfo({ packId: pid, name, iconUrl, presetIcon, color }).catch(() => {})
    }
    try { await ramCheckOrLaunch(pid) } catch (e: any) {
      endShortcutWindow(true)
      launchFail(e)
    }
  }

  // Запуск ішов через вікно ярлика (launchOverlay), але далі потрібен користувач: закриваємо вікно запуску і (escalate) відкриваємо.
  function endShortcutWindow(escalate: boolean) {
    if (!launchOverlay) return
    launchOverlay = null
    if (escalate) App.ShortcutWindowEscalate().catch(() => {})
  }

  // «Видалити дублікати»: для кожної групи лишаємо один увімкнений файл, решту видаляємо і продовжуємо запуск.
  async function deleteDuplicatesAndLaunch() {
    const id = pendingLaunchId
    const issues = preLaunchIssues
    preLaunchIssues = null
    pendingLaunchId = null
    if (!id || !issues) return
    for (const g of issues.duplicates ?? []) {
      const keep = g.mods.find(m => m.enabled) ?? g.mods[0]
      for (const m of g.mods) {
        if (m.fileName !== keep.fileName) {
          try { await App.DeleteMod(id, m.fileName) } catch { }
        }
      }
    }
    await ramCheckOrLaunch(id)
  }

  // «Все одно запустити»: користувач вирішив ігнорувати проблеми модів — але RAM-попередження все одно має пройти (окрема перевірка).
  function launchAnyway() {
    const id = pendingLaunchId
    preLaunchIssues = null
    pendingLaunchId = null
    if (id) ramCheckOrLaunch(id)
  }

  // «Відкрити моди»: сторінка збірки одразу на вкладці «Моди» — там користувач встановить залежності чи розбереться з дублікатами.
  function openModsToFix() {
    const id = pendingLaunchId
    preLaunchIssues = null
    pendingLaunchId = null
    if (id) {
      try { setPackUI(id, { tab: 'mods', scroll: 0 }) } catch { }
      modsFocusSignal++
      openPackPage(id)
    }
  }

  // Зупиняє останню запущену гру — для місць, де ID збірки невідомий.
  async function stopGame() {
    if (settings.confirmOnStop) {
      const ok = await confirmDialog(t('pack.stopConfirm'), tp('pack.stopConfirmHint'), {
        confirmLabel: t('pack.stop'), cancelLabel: t('cancel'), danger: true
      })
      if (!ok) return
    }
    try { await App.StopGame() }
    catch (e: any) { toast(t('error.withMessage', { message: e }), 'error') }
  }

  // Зупиняє конкретну збірку (packId) — завжди влучає в потрібну сесію, навіть коли на тому самому акаунті паралельно йде кілька інших збірок.
  async function cancelGameInstall(instanceId: string) {
    launchCancelGen.set(instanceId, (launchCancelGen.get(instanceId) ?? 0) + 1)
    if (launchStarting.has(instanceId) && !launchInBackend.has(instanceId)) {
      clearLaunchStarting(instanceId)
      const next = { ...launchProgress }
      delete next[instanceId]
      launchProgress = next
      endShortcutWindow(true)
      toast(t('launch.cancelled'), 'info')
    }
    try { await App.CancelGameInstall(instanceId) }
    catch (e: any) { toast(t('error.withMessage', { message: e }), 'error') }
  }

  async function stopInstance(packId: string) {
    if (settings.confirmOnStop) {
      const ok = await confirmDialog(t('pack.stopConfirm'), tp('pack.stopConfirmHint'), {
        confirmLabel: t('pack.stop'), cancelLabel: t('cancel'), danger: true
      })
      if (!ok) return
    }
    try { await App.StopInstance(packId) }
    catch (e: any) { toast(t('error.withMessage', { message: e }), 'error') }
  }

  // Відкрити браузер з контекстом збірки (кнопка «Шукати моди» в менеджері модів / «Додати з браузера» у вкладці «Контент»).
  function openBrowserForPack(id: string, projectType?: string, text = '') {
    browserProject = null; browserAuthor = null
    browserQueryNavigation = { text }
    const bv = builds.find(b => b.build.id === id)
    navigate('browser')
    browserPackContext = bv
      ? { id: bv.build.id, name: browserVariants.find(v => v.id === id)?.name ?? bv.build.name, mcVersion: bv.build.mcVersion, loader: bv.build.loaderType, projectType }
      : null
    browserServerContext = null
  }

  // Спільний резолвер цілі-сервера: за запитаним видом контенту (mods/ plugins) і контекстом ядра повертає реальний (kind, loader).
  type ServerCtx = { mcVersion: string; modLoader: string; pluginLoader: string; defaultKind?: string }
  function resolveServerTarget(ctx: ServerCtx | null, kind: 'mods' | 'plugins'): { kind: 'mods' | 'plugins'; loader: string } {
    if (!ctx) return { kind, loader: '' }
    const loaderOf = (k: 'mods' | 'plugins') => (k === 'mods' ? ctx.modLoader : ctx.pluginLoader) || ''
    if (loaderOf(kind)) return { kind, loader: loaderOf(kind) }
    const alt: 'mods' | 'plugins' = kind === 'mods' ? 'plugins' : 'mods'
    if (loaderOf(alt)) return { kind: alt, loader: loaderOf(alt) }
    return { kind, loader: '' }
  }

  // Відкрити браузер з контекстом сервера (кнопка «Знайти онлайн» у менеджері модів/плагінів сторінки сервера, ServerContentTab.svelte).
  async function openBrowserForServer(id: string, kind: 'mods' | 'plugins', text = '') {
    let ctx: (ServerCtx & { name?: string }) | null = null
    let name = id
    try {
      const [c, srv] = await Promise.all([App.ServerBrowserContext(id), App.GetServer(id)])
      ctx = c
      name = srv?.name || id
    } catch (e) { console.error(e) }
    const resolved = resolveServerTarget(ctx, kind)
    const loader = resolved.loader
    kind = resolved.kind
    if (!ctx || !loader) {
      toast(kind === 'mods' ? 'Це ядро не підтримує моди' : 'Це ядро не підтримує плагіни', 'error')
      return
    }
    navigate('browser')
    browserProject = null; browserAuthor = null
    browserQueryNavigation = { text }
    browserServerContext = { id, name, mcVersion: ctx.mcVersion, loader, kind }
    browserPackContext = null
  }

  // Обрати сервер ціллю встановлення прямо у браузері контенту (перемикач «Збірки ↔ Сервери» у фільтрі ContentBrowser).
  async function pickBrowserServer(id: string, kind: 'mods' | 'plugins') {
    let ctx: ServerCtx | null = null
    let name = id
    try {
      const [c, srv] = await Promise.all([App.ServerBrowserContext(id), App.GetServer(id)])
      ctx = c
      name = srv?.name || id
    } catch (e) { console.error(e) }
    const resolved = resolveServerTarget(ctx, kind)
    const loader = resolved.loader
    kind = resolved.kind
    if (!ctx || !loader) {
      toast(kind === 'mods' ? 'Це ядро не підтримує моди' : 'Це ядро не підтримує плагіни', 'error')
      return
    }
    browserPackContext = null
    browserServerContext = { id, name, mcVersion: ctx.mcVersion, loader, kind }
  }

  // Обрати сервер ціллю встановлення зі сторінки проєкту (ModpackPage).
  async function pickProjectServer(id: string, kind: 'mods' | 'plugins') {
    let ctx: ServerCtx | null = null
    let name = id
    try {
      const [c, srv] = await Promise.all([App.ServerBrowserContext(id), App.GetServer(id)])
      ctx = c
      name = srv?.name || id
    } catch (e) { console.error(e) }
    const resolved = resolveServerTarget(ctx, kind)
    const loader = resolved.loader
    if (!ctx || !loader) {
      toast(kind === 'mods' ? 'Це ядро не підтримує моди' : 'Це ядро не підтримує плагіни', 'error')
      return
    }
    browserPackContext = { id, name, mcVersion: ctx.mcVersion, loader, isServer: true }
  }

  // Відкрити сторінку модпаку з браузера (клік по картці модпаку).
  function openBrowserProject(source: string, projectId: string, packCtx?: { id: string; name: string; mcVersion: string; loader: string; isServer?: boolean } | null, versionId?: string) {
    browserProject = { source, projectId, versionId }
    browserAuthor = null
    browserPackContext = packCtx ?? null
  }

  function openRelatedBrowserProject(source: string, projectId: string, versionId?: string) {
    if (browserProject?.source === source && browserProject.projectId === projectId) {
      browserProject = { ...browserProject, versionId }
      return
    }
    browserProject = { source, projectId, versionId, parent: browserProject ?? undefined, from: browserProject?.from }
    browserAuthor = null
  }

  // Клік по моду в менеджері модів (сторінка збірки) → перейти на сторінку «Браузер контенту» й одразу відкрити сторінку цього мода.
  function openModPageFromPack(source: string, projectId: string) {
    const pack = currentPage === 'instances' && openPackId ? builds.find(b => b.build.id === openPackId)?.build : undefined
    const server = currentPage === 'servers' && !openRemote ? openServerId : ''
    const from = pack ? { kind: 'pack' as const, id: pack.id } : server ? { kind: 'server' as const, id: server } : undefined
    if (currentPage === 'instances' && openPackId) flashDeactivate(null, openPackId)
    else if (currentPage !== 'browser') flashDeactivate(currentPage, null)
    currentPage = 'browser'; openPackId = null; showCreatePack = false
    browserAuthor = null
    // Сторінка одразу показує версії для тієї ж збірки чи сервера, а не для вибраного в каталозі раніше.
    browserPackContext = pack ? { id: pack.id, name: browserVariants.find(v => v.id === pack.id)?.name ?? pack.name, mcVersion: pack.mcVersion, loader: pack.loaderType } : null
    browserProject = { source, projectId, from }
    if (server) void pickProjectServer(server, 'mods')
  }

  // Відкрити сторінку автора (клік по автору на сторінці проєкту): показується поверх проєкту, «назад» повертає на той самий проєкт.
  function openBrowserAuthor(source: string, authorId: string, authorName: string) {
    browserAuthor = { source, authorId, authorName }
  }

  let saveTimer: ReturnType<typeof setTimeout> | undefined
  let savingSettings = Promise.resolve()

  function flushPendingSettings() {
    if (saveTimer !== undefined) {
      clearTimeout(saveTimer)
      saveTimer = undefined
      const snapshot = { ...settings }
      savingSettings = savingSettings.then(async () => {
        try {
          await App.SaveSettings(snapshot)
        } catch (e: any) {
          toast(t('error.withMessage', { message: e }), 'error')
        }
      })
    }
    return savingSettings
  }


  bindUnknownSetting(() => settings.warnUnknownFiles !== false, () => updateSetting('warnUnknownFiles', false))
  $effect(() => on('mods:unknown', async (p: any) => {
    const answer = await askUnknown({ mode: 'shared', files: p?.unknown ?? [], complete: !!p?.complete, from: p?.from })
    if (answer === 'sandbox') App.SetPackSandbox(p.packId, 'always').then(() => toast(t('unk.sandboxDone'), 'success')).catch((e) => toast(String(e), 'error'))
  }))

  function updateSetting(key: string, v: any) {
    (settings as any)[key] = v
    if (key === 'accent' || key === 'accentCustom' || key === 'accentCustom2' || key === 'accentCustomMode') {
      applyAccent(settings.accent, settings.accentCustom, settings.accentCustomMode, settings.accentCustom2)
    }
    if (key === 'language') setLanguage(v)
    if (key === 'theme' || key === 'themeCustomBg' || key === 'themeCustomCard' || key === 'themeCustomText' || key === 'themeCustomExtra') {
      applyTheme(settings.theme, { bg: settings.themeCustomBg, card: settings.themeCustomCard, text: settings.themeCustomText, extra: settings.themeCustomExtra })
    }
    if (key === 'animationsEnabled') applyAnimations(v !== false)
    if (key === 'uiScale') applyUIScale(v)
    if (key === 'inactiveWindowMode') setInactiveFreeze(v === 'freeze')
    if (key === 'performanceMode') applyPerformanceMode(!!v)
    if (key === 'sidebarAnimAlways') sidebarAnimAlways = !!v
    if (key === 'pinnedServersCompact') pinnedServersCompact = !!v
    if (key === 'font' || key === 'fontPath') applyFont(settings.font, settings.fontPath).catch(() => {})
    if (key === 'consoleFontPath' || key === 'consoleFontFamily' || key === 'consoleFontMode' ||
        key === 'consoleInfoFont' || key === 'consoleWarnFont' || key === 'consoleErrorFont') {
      loadConsoleFonts(consoleFontValues(settings), settings.consoleFontPath).catch(() => {})
    }
    clearTimeout(saveTimer)
    saveTimer = setTimeout(flushPendingSettings, 350)
  }

  let folderPathsLoaded = false
  async function loadFolderPaths(force = false) {
    if (folderPathsLoaded && !force) return
    folderPathsLoaded = true
    try { folderPaths = await App.GetFolderPaths() } catch (e) {
      folderPathsLoaded = false
      console.error(e)
    }
  }

  // Зміна папки даних лаунчера: бекенд переносить у неї збірки, Java, кеш і логи.
  async function setFolder(kind: string) {
    if (gameRunning) { toast(t('settings.folders.runningBlocked'), 'warn'); return }
    if (kind !== 'baseDir') return
    const p = await App.BrowseFolder()
    if (!p) return
    try {
      await App.SetFolderPath(kind, p)
      toast(t('settings.saved'), 'success')
      await loadFolderPaths(true)
      settings = await App.GetSettings()
      invalidateStorageInfo()
      await refreshBuilds()
    } catch (e: any) { toast(t('error.withMessage', { message: e }), 'error') }
  }

  // Повернути папку даних лаунчера до системного дефолту.
  async function resetBaseDir() {
    if (!folderPaths) return
    const ok = await confirmDialog(t('settings.folders.reset'), t('settings.folders.resetConfirm'), {
      confirmLabel: t('settings.folders.reset'), cancelLabel: t('cancel'), danger: false
    })
    if (!ok) return
    if (gameRunning) { toast(t('settings.folders.runningBlocked'), 'warn'); return }
    try {
      await App.SetFolderPath('baseDir', folderPaths.defaultBaseDir)
      toast(t('settings.saved'), 'success')
      await loadFolderPaths(true)
      settings = await App.GetSettings()
    } catch (e: any) { toast(t('error.withMessage', { message: e }), 'error') }
  }


  // Швидке видалення збірки прямо зі списку «Встановлені збірки» (вкладка «Пам'ять і кеш»): те саме підтвердження, що й зі сторінки.
  async function deletePackFromStorage(id: string) {
    await deletePack(id)
    storage.storagePacks = (await App.GetStoragePacks()) ?? []
    loadStorageInfo(true)
    storage.unusedJava = null
    analyzeUnusedJava()
  }


  let exportingErrors = $state(false)
  async function exportLauncherErrors() {
    if (exportingErrors) return
    exportingErrors = true
    try {
      const path = await App.ExportLauncherErrors()
      if (path) {
        toast(t('settings.about.errorLogSaved'), 'success')
        App.RevealPath(path).catch(() => {})
      }
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    } finally {
      exportingErrors = false
    }
  }















  $effect(() => {
    if (settingsTab !== 'storage') return
    storageTabSetup()
  })


  const folderRows = $derived(folderPaths ? [
    { kind: 'baseDir', name: t('settings.folders.baseDir'), desc: t('settings.folders.baseDirDesc'), path: folderPaths.baseDir, custom: '', reset: true, fixed: false },
    { kind: 'installations', name: t('settings.folders.installations'), desc: t('settings.folders.installationsDesc'), path: folderPaths.installations, custom: folderPaths.installationsCustom, reset: false, fixed: true },
    { kind: 'java', name: t('settings.folders.java'), desc: t('settings.folders.javaDesc'), path: folderPaths.java, custom: folderPaths.javaCustom, reset: false, fixed: true },
    { kind: 'cache', name: t('settings.folders.cache'), desc: t('settings.folders.cacheDesc'), path: folderPaths.cache, custom: folderPaths.cacheCustom, reset: false, fixed: true },
    { kind: 'logs', name: t('settings.folders.logs'), desc: t('settings.folders.logsDesc'), path: folderPaths.logs, custom: folderPaths.logsCustom, reset: false, fixed: true }
  ] : [])

  async function clearCache() {
    const ok = await confirmDialog(t('settings.storage.clearCache'), t('settings.storage.clearCacheConfirm'), {
      confirmLabel: t('settings.storage.clearCache'), cancelLabel: t('cancel'), danger: true
    })
    if (!ok) return
    try {
      await App.ClearCache()
      toast(t('settings.storage.cleared'), 'success')
      loadStorageInfo(true)
    } catch (e: any) { toast(t('error.withMessage', { message: e }), 'error') }
  }

  async function checkUpdates() {
    if (updatingCheck) return
    updatingCheck = true
    updateResult = null
    try {
      updateResult = await App.CheckUpdate()
      if (updateResult) settings.lastUpdateCheck = new Date().toISOString()
    } catch (e: any) {
      toast(t('settings.about.checkError'), 'error')
    } finally {
      updatingCheck = false
    }
  }

  let aboutSys = $state<SystemInfo>({ cpuCount: 0, totalRAMMB: 0, freeDiskMB: 0 })
  let aboutSysLoaded = false
  let updatingCheck = $state(false)
  async function loadAboutSys() {
    if (aboutSysLoaded) return
    try {
      aboutSys = await App.GetSystemInfo()
      aboutSysLoaded = true
    } catch { }
  }
  $effect(() => { if (settingsTab === 'about') loadAboutSys() })

  let updateStarting = $state(false)
  async function updateNow() {
    if (updateStarting) return
    updateStarting = true
    try {
      await App.UpdateNow()
    } catch (e: any) {
      updateStarting = false
      toast(t('settings.about.updateError'), 'error')
    }
  }

  // Форматування ігрового часу: години завжди (gameTimeInHours) або «1 год 30 хв» у звичайному режимі.
  function fmtPlaytime(seconds: number): string {
    if (!seconds || seconds <= 0) return '—'
    const h = Math.floor(seconds / 3600)
    const m = Math.floor((seconds % 3600) / 60)
    if (settings.gameTimeInHours) return `${(seconds / 3600).toFixed(1)} год`
    if (h === 0) return `${m} хв`
    return `${h} год ${m} хв`
  }

  // Живий таймер поточної сесії (кнопка «Стоп»): на відміну від fmtPlaytime (загальний накопичений час — округлений до хвилин), тут.
  function fmtSessionTime(seconds: number): string {
    if (!seconds || seconds <= 0) return '0:00'
    const h = Math.floor(seconds / 3600)
    const m = Math.floor((seconds % 3600) / 60)
    const s = Math.floor(seconds % 60)
    const mm = h > 0 ? String(m).padStart(2, '0') : String(m)
    const ss = String(s).padStart(2, '0')
    return h > 0 ? `${h}:${mm}:${ss}` : `${mm}:${ss}`
  }


  // Wizard.
  async function startWizard() {
    const firstRun = await App.IsFirstRun()
    if (!firstRun) return
    showWizard = true
  }

  async function wizardFinished(o?: { createPack?: boolean }) {
    showWizard = false
    migrationPromptDone = true
    migrationOpen = false
    toast(t('settings.saved'), 'success')
    await loadData()
    if (o?.createPack) { openCreatePack(); createPackTour = true }
    showIntro = true
  }
  let createPackTour = $state(false)
  $effect(() => { if (!showCreatePack && createPackTour && !showIntro && !showWizard) createPackTour = false })
  const packTourSteps = $derived([
    { id: 'tabs', icon: 'ti-route', title: t('tour.pack.tabs'), text: t('tour.pack.tabsD') },
    { id: 'basic', icon: 'ti-id', title: t('tour.pack.basic'), text: t('tour.pack.basicD') },
    { id: 'version', icon: 'ti-versions', title: t('tour.pack.version'), text: t('tour.pack.versionD') },
    { id: 'loader', icon: 'ti-puzzle', title: t('tour.pack.loader'), text: t('tour.pack.loaderD') },
    { id: 'perf', icon: 'ti-cpu', title: t('tour.pack.perf'), text: t('tour.pack.perfD') },
    { id: 'java', icon: 'ti-coffee', title: t('tour.pack.java'), text: t('tour.pack.javaD') },
    { id: 'visual', icon: 'ti-palette', title: t('tour.pack.visual'), text: t('tour.pack.visualD') },
    { id: 'submit', icon: 'ti-check', title: t('tour.pack.submit'), text: t('tour.pack.submitD') },
  ])

  // Сесія Microsoft закінчилась під час запуску: замість тосту з простирадлом тексту — вікно з кнопкою «Увійти знову».
  let msRelogin = $state<null | { id: string; username: string }>(null)
  function launchFail(e: any) {
    const msg = String(e?.message ?? e ?? '')
    const m = msg.match(/ms_relogin(?::([A-Za-z0-9_-]+))?/)
    if (m) {
      // Акаунт беремо з помилки: запуск міг іти не з активного акаунта (ярлик, вибір у списку).
      const acc = (m[1] && accounts.find(a => a.id === m[1])) || activeAccount()
      msRelogin = { id: acc?.id ?? m[1] ?? '', username: acc?.username ?? msg.match(/«([^»]+)»/)?.[1] ?? '' }
      return
    }
    toast(t('launchError', { message: e }), 'error')
  }
  function msReloginCancel() {
    App.CancelMSLogin()
    if (msLoginTimer) { clearTimeout(msLoginTimer); msLoginTimer = null }
    loginMsStep = 'idle'
  }

  let msLoginTimer: ReturnType<typeof setTimeout> | null = null

  async function loginMsStart() {
    if (loginMsStep === 'waiting') {
      App.CancelMSLogin()
      if (msLoginTimer) { clearTimeout(msLoginTimer); msLoginTimer = null }
      loginMsStep = 'idle'
    }
    loginMsStep = 'waiting'
    try {
      const url = await App.StartMSLogin()
      if (!url) throw new Error(t('login.noUrl'))
      App.OpenExternal(url)
      msLoginTimer = setTimeout(() => {
        if (loginMsStep === 'waiting') {
          App.CancelMSLogin()
          loginMsStep = 'idle'
          toast(t('login.timedOut'), 'info')
        }
        msLoginTimer = null
      }, 90_000)
      const r = await App.AwaitMSLogin()
      if (msLoginTimer) { clearTimeout(msLoginTimer); msLoginTimer = null }
      loginMsStep = 'idle'
      await handleSignIn(r)
    } catch (e: any) {
      if (msLoginTimer) { clearTimeout(msLoginTimer); msLoginTimer = null }
      loginMsStep = 'idle'
      toast(t('error.withMessage', { message: e }), 'error')
    }
  }

  let signInNick = $state<null | { provider: string; noLicense: string }>(null)
  let skinOfferNick = $state('')

  async function refreshAccountsAfterSignIn() {
    await reloadAccounts()
  }

  let deviceLimit = $state<null | { devices: DeviceChoice[]; max: number }>(null)
  async function pickDeviceToReplace(id: string) {
    const r = await App.ReplaceShaurmaDevice(id)
    deviceLimit = null
    await handleSignIn(r)
  }
  function cancelDeviceLimit() {
    try { App.CancelSignIn() } catch { }
    deviceLimit = null
  }

  async function handleSignIn(r: SignInResult) {
    if (r.status === 'device_limit') {
      deviceLimit = { devices: r.devices ?? [], max: r.maxDevices ?? 10 }
      return
    }
    if (r.status === 'need_nick') {
      signInNick = { provider: r.provider, noLicense: r.noLicense ?? '' }
      return
    }
    signInNick = null
    await refreshAccountsAfterSignIn()
    if (msRelogin) {
      // Користувач міг увійти іншим Microsoft-акаунтом: тоді потрібний усе ще не оновлено — не вдаємо, що все гаразд.
      if (r.nickname && msRelogin.username && r.nickname.toLowerCase() !== msRelogin.username.toLowerCase()) {
        toast(t('msRelogin.wrong', { need: msRelogin.username, got: r.nickname }), 'error')
        return
      }
      msRelogin = null
      toast(t('msRelogin.done'), 'success')
    }
    modalLogin = false; loginGate = false
    if (!r.licensed && !r.existing && r.nickname && !showWizard) skinOfferNick = r.nickname
    else maybeShowPostLoginPrompts()
  }

  async function loginGoogleStart() {
    googleShaurmaStep = 'waiting'
    try {
      const r = await App.SignInGoogle()
      if (googleShaurmaStep !== 'waiting') return
      googleShaurmaStep = 'idle'
      await handleSignIn(r)
    } catch (e: any) {
      if (googleShaurmaStep === 'waiting') toast(t('error.withMessage', { message: e }), 'error')
      googleShaurmaStep = 'idle'
    }
  }
  function loginGoogleCancel() {
    try { App.CancelSignIn() } catch { }
    googleShaurmaStep = 'idle'
  }
  // Кидає помилку при невдачі — NickChoiceModal покаже її під полем і дасть обрати інший нік.
  async function confirmSignInNick(nick: string) {
    const r = await App.CompleteSignIn(nick)
    await handleSignIn(r)
  }
  function cancelSignInNick() {
    try { App.CancelSignIn() } catch { }
    signInNick = null
  }
  function skinOfferOpenWardrobe() {
    skinOfferNick = ''
    maybeShowPostLoginPrompts()
    navigate('wardrobe')
  }
  function skinOfferLater() { skinOfferNick = ''; maybeShowPostLoginPrompts() }

  // Microsoft-акаунт — теж особистість Шаурми: лаунчер уже обміняв його id_token на сесію Шаурми (без Xbox/XUID/ліцензії).
  async function promptSocialAfterMsLogin() {
    try {
      const st = await App.GetFriendsState()
      if (st?.loggedIn) return
      if (st?.diag === 'needs_nickname') {
        skinLoginEmail = ''
        skinNickIdentity = 'microsoft'
        modalLogin = true; loginGate = false
        skinLoginStep = 'need-nick'
        return
      }
    } catch { }
    promptGoogleLink()
  }

  // Тільки після Microsoft-входу: якщо акаунта Шаурми ще немає, ведемо гравця на сторінку «Акаунт».
  async function promptGoogleLink() {
    if (!skinsEnabled) return
    await refreshSkinAuth()
    if (skinAuth.ok) return
    window.dispatchEvent(new CustomEvent('open-settings-skin-account'))
  }

  function loginMsCancel() {
    if (msLoginTimer) { clearTimeout(msLoginTimer); msLoginTimer = null }
    App.CancelMSLogin()
    loginMsStep = 'idle'
  }

  // Закриття модалки входу (клік поза нею / кнопка «Скасувати» внизу): якщо в цей момент іде очікування Microsoft-авторизації.
  function closeLoginModal() {
    if (loginMsStep === 'waiting') loginMsCancel()
    if (skinLoginStep !== 'idle') loginSkinGoogleCancel()
    modalLogin = false
  }

  // Пост-логін черга модалок: єдиний крок — перенесення знайдених збірок (якщо вони є і ще не питали).
  async function maybeShowPostLoginPrompts() {
    if (showWizard) return
    maybeShowMigration()
  }

  // Перенесення збірок: якщо на ПК є що перенести і вікно ще не показувалось (галочка MigrateDismiss у БД) — відкриваємо модалку міграції.
  async function maybeShowMigration() {
    if (migrationPromptDone || migrationOpen || showWizard || showIntro) return
    try {
      const st = await App.MigrateStatus()
      if (st.shouldShow && st.packCount > 0) {
        migrationPromptDone = true
        migrationInitial = st.launchers ?? []
        migrationOpen = true
      }
    } catch (e) { }
  }

  // Офлайн-вхід: нік приходить з LoginModal.
  async function loginPirate(username: string): Promise<boolean> {
    const name = (username ?? '').trim()
    if (!name) return false
    const err = pirateNicknameError(name)
    if (err) { toast(err, 'error'); return false }
    try {
      await App.LoginPirate(name)
      await reloadAccounts()
      modalLogin = false; loginGate = false
      maybeShowPostLoginPrompts()
      return true
    } catch (e: any) { toast(t('error.withMessage', { message: e }), 'error'); return false }
  }

  let googleShaurmaStep = $state<'idle' | 'waiting'>('idle')
  async function loginGoogleShaurma(username: string) {
    const name = (username ?? '').trim()
    const err = pirateNicknameError(name)
    if (!name || err) { if (err) toast(err, 'error'); return }
    googleShaurmaStep = 'waiting'
    try {
      await App.LoginPirate(name)
      await reloadAccounts()
    } catch (e: any) {
      googleShaurmaStep = 'idle'
      toast(t('error.withMessage', { message: e }), 'error')
      return
    }
    try {
      await App.CreateShaurmaAccount(name, 'google')
      if (googleShaurmaStep !== 'waiting') return
      toast('Акаунт Шаурми підключено через Google', 'success')
    } catch (e: any) {
      if (googleShaurmaStep === 'waiting') toast(t('error.withMessage', { message: e }), 'error')
    } finally {
      const wasWaiting = googleShaurmaStep === 'waiting'
      googleShaurmaStep = 'idle'
      if (wasWaiting) { modalLogin = false; loginGate = false; maybeShowPostLoginPrompts() }
    }
  }
  function cancelGoogleShaurma() {
    try { App.CancelShaurmaLogin() } catch { }
    googleShaurmaStep = 'idle'
    modalLogin = false; loginGate = false
  }

  async function loginSkinGoogleStart() {
    if (skinLoginStep === 'waiting') App.CancelGoogleSkinLogin()
    skinLoginStep = 'waiting'
    try {
      const url = await App.StartGoogleSkinLogin()
      if (url) App.OpenExternal(url).catch(() => {})
      const st = await App.AwaitGoogleSkinLogin()
      if (skinLoginStep !== 'waiting') return
      await refreshSkinAuth()
      const nick = (st?.nickname ?? '').trim()
      if (nick) {
        skinLoginStep = 'idle'
        if (await loginPirate(nick)) {
          toast(st?.email ? `Скін-акаунт: ${st.email}` : 'Скін-акаунт підключено', 'success')
        }
      } else {
        skinLoginEmail = st?.email ?? ''
        skinNickIdentity = 'google'
        skinLoginStep = 'need-nick'
      }
    } catch (e: any) {
      if (skinLoginStep === 'waiting') toast(t('error.withMessage', { message: e }), 'error')
      skinLoginStep = 'idle'
    }
  }

  // Скасування Google-флоу: під час очікування закриваємо callback-сервер (порти 29121-29125 інакше лишились би зайняті до таймауту).
  function loginSkinGoogleCancel() {
    if (skinLoginStep === 'waiting') App.CancelGoogleSkinLogin()
    skinLoginStep = 'idle'
  }

  // Скасування кроку ніка: для Google просто ховаємо крок (модалка входу під нею лишиться), для Microsoft закриваємо вікно цілком.
  function skinNickCancel() {
    if (skinNickIdentity === 'microsoft') {
      skinLoginStep = 'idle'
      modalLogin = false
      return
    }
    loginSkinGoogleCancel()
  }

  // Крок 2 (лише коли skinLoginStep === 'need-nick'): користувач ввів новий нік.
  async function confirmNewSkinNickname(username: string) {
    const name = (username ?? '').trim()
    const nickErr = pirateNicknameError(name)
    if (nickErr) { toast(nickErr, 'error'); return }
    if (skinNickBusy) return
    skinNickBusy = true
    try {
      await App.SetSocialNickname(name)
      if (skinNickIdentity === 'microsoft') {
        skinLoginStep = 'idle'
        modalLogin = false
        toast('Нік збережено', 'success')
        App.RefreshFriends().catch(() => {})
        return
      }
      await refreshSkinAuth()
      if (!(await loginPirate(name))) return
      skinLoginStep = 'idle'
      toast('Нік збережено', 'success')
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    } finally {
      skinNickBusy = false
    }
  }

  // Імпорт спільнотної мови: діалог вибору JSON → читання через бекенд → парсинг → реєстрація в i18n → одразу перемикаємо на неї.
  async function importLanguageFile() {
    try {
      const path = await App.BrowseLanguageFile()
      if (!path) return
      const content = await App.LoadLanguageFile(path)
      if (!content) { toast(t('settings.importLangError'), 'error'); return }
      let parsed: unknown
      try { parsed = JSON.parse(content) } catch { toast(t('settings.importLangBadJson'), 'error'); return }
      const name = path.split(/[\\/]/).pop()?.replace(/\.json$/i, '') ?? 'Custom'
      const code = registerCustomLanguage(name, parsed)
      if (!code) { toast(t('settings.importLangInvalid'), 'error'); return }
      setLanguage(code)
      updateSetting('language', code)
      toast(t('settings.importLangDone', { name }), 'success')
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    }
  }

  async function exportLanguageFile() {
    try {
      const path = await App.ExportLanguageFile('language-template.json', languageTemplateJson(getLanguage()))
      if (path) {
        toast(t('settings.exportLangDone'), 'success')
        App.RevealPath(path).catch(() => {})
      }
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    }
  }

  function winMin()  { App.MinimizeLauncher() }
  function winMax()  {
    if (isMaximized) { Window.UnMaximise(); isMaximized = false }
    else { Window.Maximise(); isMaximized = true }
  }
  // Закриття вікна кнопкою X: стан інтерфейсу зберігається, далі виходом керує бекенд.
  function winClose() { flushUIState(); App.QuitLauncher() }

  async function removeAccount(id: string) {
    const ok = await confirmDialog(tp('acc.deleteConfirm'), t('acc.delete'), {
      confirmLabel: t('acc.delete'), cancelLabel: t('cancel'), danger: true
    })
    if (!ok) return
    await App.RemoveAccount(id)
    await reloadAccounts()
    toast(t('settings.saved'), 'success')
    if (accounts.length === 0) {
      loginGate = true; loginMsStep = 'idle'; modalLogin = true
    }
  }

  let renameAccountOpen = $state(false)
  let renameAccountTarget = $state<{ id: string; nick: string } | null>(null)

  function openRenameAccount(acc: Account) {
    renameAccountTarget = { id: acc.id, nick: acc.username }
    renameAccountOpen = true
  }

  async function onAccountRenamed(newAccountId: string, skinWarning: string) {
    renameAccountOpen = false
    renameAccountTarget = null
    await reloadAccounts()
    if (skinWarning) {
      toast(skinWarning, 'error')
    } else {
      toast(t('settings.saved'), 'success')
    }
  }

  let dragAcc: number | null = $state(null)
  let dragOverRow: number | null = $state(null)

  // Переміщення акаунта на довільне місце.
  async function moveAccountTo(from: number, to: number) {
    if (from === to || from < 0 || to < 0 || from >= accounts.length || to >= accounts.length) return
    const next = accounts.slice()
    const [moved] = next.splice(from, 1)
    const insertAt = from < to ? to - 1 : to
    next.splice(insertAt, 0, moved)
    try {
      await App.ReorderAccounts(next.map(a => a.id))
      accounts = await App.GetAccounts()
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    }
  }

  // Перезайти в акаунт: активуємо його і запускаємо MS-вхід.
  function reloginAccount(acc: Account) {
    if (acc.id !== activeAccountId) switchAccount(acc.id)
    loginMsStep = 'idle'
    modalLogin = true
  }

  onMount(async () => {
    startUIPerfWatch()
    watchMachineLoad()
    initAIEdit()
    installPressFx()
    installRangeFx()
    preloadWhenIdle([PackInstancePage, ContentBrowser, ModpackPage, SettingsPage, ServersLibraryPage, ServerInstancePage, Wardrobe, FriendsPage])
    setTimeout(() => import('./lib/servers/ServerLibraryPage.svelte').then((m) => m.warmServerList()), 2500)
    window.addEventListener('unhandledrejection', (ev) => {
      const msg = ev.reason instanceof Error
        ? ev.reason.message
        : String(ev.reason ?? 'unhandledrejection')
      const detail = ev.reason instanceof Error ? (ev.reason.stack ?? '') : ''
      App.AppendLauncherError('unhandledrejection', msg, detail).catch(() => {})
    })
    window.addEventListener('error', (ev) => {
      const msg = ev.message || 'unknown error'
      const detail = [ev.filename, ev.lineno, ev.colno].filter(Boolean).join(':')
      App.AppendLauncherError('window.onerror', msg, detail).catch(() => {})
    })

    registerBundledFonts()
    await loadPackLayout()
    await loadPackFolders()
    await loadOpenFolders()
    await startWizard()
    await loadData()
    App.SyncTempPackServers().catch(() => {})
    const pendingSc = await App.TakePendingShortcutLaunch().catch(() => null)
    if (pendingSc?.packId) {
      launchFromShortcut(pendingSc.packId, {
        accountId: pendingSc.accountId, autoJoinServer: pendingSc.autoJoinServer, world: pendingSc.world, mode: pendingSc.mode,
      })
    }
    const pendingPackFile = await App.TakePendingPackImportFile().catch(() => '')
    if (pendingPackFile) void openPackFile(pendingPackFile)
    const pendingFriend = await App.TakePendingFriendLink().catch(() => '')
    if (pendingFriend) openFriendLinkFromOS(pendingFriend)
    void openLaunchLink()
    if ((document.documentElement.dataset.platform ?? '') !== 'linux') {
      let winPosTimer = 0
      const trackWindowPos = () => {
        clearTimeout(winPosTimer)
        winPosTimer = window.setTimeout(() => {
          App.SaveWindowPosition(window.screenX, window.screenY).catch(() => {})
        }, 600)
      }
      window.addEventListener('resize', trackWindowPos, { passive: true })
      window.addEventListener('mouseup', trackWindowPos, { passive: true })
    }
    initWindowActive('window:active')
    stopControllerNav = initControllerNav()
    setPadHandlers({ section: padSection, search: openGlobalSearch, back: padBack, toggleMode: () => { void toggleBigPicture(!pad.bigPicture) } })
    if (loadBigPicturePref()) void applyBigPicture(true, false)
    packsPollTimer = window.setInterval(() => {
      if (document.hidden) return
      refreshBuilds()
    }, 25000)
    const contentEl = document.querySelector('.content') as HTMLElement | null
    contentEl?.addEventListener('scroll', onMainScroll, { passive: true })
    window.addEventListener('pagehide', persistMainScrollNow)
    // Прогрес кількох збірок застосовується разом, не частіше п'яти разів на секунду; завершення — одразу.
    const queued = new Map<string, SyncProgress>()
    let applyTimer: ReturnType<typeof setTimeout> | undefined
    const applyQueued = () => {
      applyTimer = undefined
      const list = [...queued.values()]
      queued.clear()
      for (const p of list) applySyncProgress(p)
    }
    on('sync:progress', (p: SyncProgress) => {
      if (p.mode !== 'running') { queued.delete(p.packId); applySyncProgress(p); return }
      queued.set(p.packId, p)
      applyTimer ??= setTimeout(applyQueued, 200)
    })
    on('mods:migrate-progress', (p: any) => {
      const id = p?.packId
      if (!id) return
      migrateByPack = {
        ...migrateByPack,
        [id]: {
          done: p.current ?? 0, total: p.total ?? 0,
          currentFile: p.fileName ?? '', name: p.name ?? '',
          iconUrl: p.iconUrl ?? '', status: p.status ?? '',
        },
      }
    })
    on('mods:migrate-done', (p: any) => {
      const id = p?.packId
      if (!id) return
      const migrated = (p.migrated ?? []) as string[]
      const failed = (p.failed ?? []) as string[]
      const bv = builds.find(b => b.build.id === id)
      if (migrated.length > 0) {
        toast(t('mods.migrateDone', { n: migrated.length, name: bv?.build.name ?? id }), failed.length > 0 ? 'error' : 'success')
      } else if (failed.length > 0) {
        toast(t('mods.migrateFailed', { n: failed.length }), 'error')
      }
      const next = { ...migrateByPack }
      delete next[id]
      migrateByPack = next
      refreshBuilds()
    })
    on('avatar:changed', () => refreshHeads())
    on('avatar:head', (e: any) => {
      const acc = accounts.find(a => (e?.uuid && a.uuid === e.uuid) || (e?.username && a.username === e.username))
      const key = acc && (acc.uuid || acc.username)
      if (key && typeof e.head === 'string') heads = { ...heads, [key]: e.head }
    })
    on('p2p:disabled_join', async (p: any) => {
      if (p2pDisabledAsking) return
      p2pDisabledAsking = true
      try {
        const ok = await confirmDialog(t('p2pOff.title'), t('p2pOff.text', { address: p?.address || '' }), {
          confirmLabel: t('p2pOff.enable'), cancelLabel: t('p2pOff.keep'),
        })
        if (ok) {
          updateSetting('disableP2P', false)
          toast(t('p2pOff.enabled'), 'success')
        }
      } finally { p2pDisabledAsking = false }
    })
    on('skin-auth:expired', async () => {
      await refreshSkinAuth()
      if (skinAuth.expired) openSkinRelogin()
    })
    on('import:blocked', (payload: any) => {
      if (payload && Array.isArray(payload.mods)) {
        blockedModsDialog = {
          packId: String(payload.packId ?? ''),
          mods: payload.mods,
          allowModrinth: payload.allowModrinth !== false,
        }
        if (!windowActive) {
          const pid = String(payload.packId ?? '')
          const pk = packIndex.find(p => p.id === pid)
          App.NotifyEvent({ event: 'action_needed', title: pk?.name || t('notify.title'), body: t('notify.blockedMods', { n: payload.mods.length }), packId: pid }).catch(() => {})
        }
      }
    })
    on('server:ip-updated', (p: any) => {
      if (!p || !p.newIp) return
      const msg = t('pack.servers.official.ipUpdated', { name: String(p.packName ?? ''), ip: String(p.newIp) })
      toast(msg, 'info', 7000)
      if (!windowActive) App.NotifyOS(t('notify.title'), msg)
    })
    on('download:complete', (packId?: string) => {
      installError = ''
      loadData()
      if (!windowActive) {
        const pid = typeof packId === 'string' ? packId : ''
        const pk = pid ? packIndex.find(p => p.id === pid) : undefined
        App.NotifyEvent({ event: 'download_done', title: pk?.name || t('notify.title'), body: t('notify.downloadDone'), packId: pid }).catch(() => {})
      }
    })
    on('installer:progress', (p: any) => {
      if (!p || !p.packId || typeof p.percent !== 'number') return
      const prog: BuildProgress = {
        percent: p.percent, currentFile: p.message || '',
        bytesDone: 0, bytesTotal: 0, filesDone: 0, filesTotal: 0, speedBps: 0,
        mode: 'downloading', stage: 'loader',
      }
      downloadByPack = { ...downloadByPack, [p.packId]: prog }
      patchBuild(p.packId, b => ({
        ...b,
        status: b.status === 'running' ? b.status : 'downloading',
        progress: prog,
      }))
    })
    on('installer:done', (packId: string) => {
      if (!packId) return
      const next = { ...downloadByPack }
      delete next[packId]
      downloadByPack = next
      refreshBuilds()
    })
    on('download:error', (err: any) => {
      const msg = errorText(err)
      installError = msg
      showToast('error', t('notify.installFailed'), msg)
      const pid = typeof err?.packId === 'string' ? err.packId : ''
      const pk = pid ? packIndex.find(p => p.id === pid) : undefined
      App.NotifyEvent({ event: 'install_failed', title: pk?.name || t('notify.installFailed'), sub: pk ? t('notify.installFailed') : '', body: msg, packId: pid }).catch(() => {})
    })
    on('installer:log', (msg: string) => {
      if (typeof msg === 'string' && /Помилка|помилка|error|Error|ERROR|failed|Failed/i.test(msg)) {
        installError = msg
        showToast('error', t('notify.installFailed'), msg)
      }
    })
    on('launch:progress', (p: LaunchProgress) => {
      launchProgress = { ...launchProgress, [p.instanceId]: p }
      if (p.issues?.length && !p.done && !launchOverlay) {
        // За один запуск причин може бути кілька: основа, варіант, інтернет.
        launchIssues = { pack: p.instanceId, list: [...(launchIssues?.pack === p.instanceId ? launchIssues.list : []), ...p.issues] }
      }
      if (p.done) {
        const id = p.instanceId
        setTimeout(() => {
          const next = { ...launchProgress }
          if (next[id] === p) { delete next[id]; launchProgress = next }
        }, p.error ? 4000 : 800)
      }
    })
    on('launch:cancelled', (id: string) => {
      const next = { ...launchProgress }
      delete next[id]
      launchProgress = next
      const cancelled = new Set(launchCancelled)
      cancelled.add(id)
      launchCancelled = cancelled
      toast(t('launch.cancelled'), 'info')
      refreshBuilds()
    })
    on('window:ui-state', (st: { maximised?: boolean; fullscreen?: boolean }) => {
      if (typeof st?.maximised === 'boolean') isMaximized = st.maximised
    })
    App.GetWindowUIState().then((st) => {
      if (typeof st?.maximised === 'boolean') isMaximized = st.maximised
    }).catch(() => {})
    on('network:status', (st: { online?: boolean }) => {
      if (typeof st?.online === 'boolean') networkOnline = st.online
    })
    on('sync:no-internet', (packID: string) => {
      networkOnline = false
      const name = packIndex.find(p => p.id === packID)?.name ?? packID
      toast(t('offline.syncFailed', { name }), 'warn', 6000)
    })
    App.CheckNetwork().then((ok) => { networkOnline = ok }).catch(() => {})
    on('builds:changed', () => refreshBuilds())
    on('multi:progress', (d: { id: string; progress: BuildProgress }) => {
      downloadByPack = { ...downloadByPack, [d.id]: d.progress }
      patchBuild(d.id, b => (b.status === 'running' ? b : { ...b, status: b.installed ? 'updating' : 'downloading', progress: d.progress }))
    })
    on('multi:synced', (id: string) => {
      const { [id]: _drop, ...rest } = downloadByPack
      downloadByPack = rest
    })
    on('multi:created', (d: VariantCreated) => {
      const { [d.id]: _drop, ...rest } = downloadByPack
      downloadByPack = rest
      void onVariantDone(d)
    })
    on('layout:changed', () => { loadPackLayout(); loadPackFolders() })
    on('friends:update', (s: { invites?: unknown[]; unread?: Record<string, number> }) => {
      socialInvites = Array.isArray(s?.invites) ? s.invites.length : 0
      if (s?.unread && typeof s.unread === 'object') socialUnread = s.unread
    })
    on('friends:unread', (m: Record<string, number>) => { socialUnread = m && typeof m === 'object' ? m : {} })
    on('social:open-chat', (accountId: string) => {
      socialChatTarget = accountId || ''
      if (accountId) socialActiveId = accountId
      navigate('friends')
    })
    on('notify:action', async (p: { action: string; ref: string; accountId: string }) => {
      if (!p) return
      switch (p.action) {
        case 'share-offer':
          if (!showOffer(p.ref)) { socialChatTarget = p.accountId || ''; if (p.accountId) socialActiveId = p.accountId; navigate('friends') }
          break
        case 'mod-view': {
          const [src, id] = String(p.ref).split(':')
          if (src && id) openModPageFromPack(src, id)
          break
        }
        case 'invite-play':
          try { await App.JoinTempInvite(p.ref) } catch { }
          notifyPlayAddr = p.ref
          break
        case 'open-pack':
          if (p.ref) openPackPage(p.ref)
          break
        case 'open-friends':
          socialChatTarget = p.accountId || ''
          if (p.accountId) socialActiveId = p.accountId
          navigate('friends')
          break
      }
    })
    on('build:started', (e: BuildStartEvent) => {
      patchBuild(e.buildId, b => {
        const isHere = e.accountId === activeAccountId
        if (isHere) sessionStartedAtByBuild = { ...sessionStartedAtByBuild, [e.buildId]: (e.startedAt || Date.now()) }
        const others = (b.runningOn ?? []).filter(r => r.accountId !== e.accountId)
        return {
          ...b,
          status: isHere ? 'running' : b.status,
          runningOn: isHere ? others : [...others, { accountId: e.accountId, accountName: e.accountName }],
        }
      })
    })
    on('build:exit', (e: { buildId: string; accountId: string; code: number; wasUserStop?: boolean }) => {
      refreshBuilds()
      if (e.accountId === activeAccountId) {
        const next = { ...sessionStartedAtByBuild }
        delete next[e.buildId]
        sessionStartedAtByBuild = next
      }
      if (e.accountId === activeAccountId && e.code !== 0 && !e.wasUserStop) launchedPackId = e.buildId
    })
    on('game:crashed', (e: { packId: string; accountId: string }) => {
      if (!e?.packId || e.accountId !== activeAccountId || repairDialog) return
      launchedPackId = e.packId
      gameCrashed = true
      try {
        crashBannerHidden = localStorage.getItem('shaurma.crashBannerHidden') === '1'
      } catch (err) { crashBannerHidden = false }
    })
    on('repair:report', (e: import('./lib/types').RepairReportEvent) => {
      if (AUTO_REPAIR_OFF) return
      if (!e?.packId || !e.report?.issues?.length) return
      if (repairDialog) return
      repairDialog = { packId: e.packId, report: JSON.parse(JSON.stringify(e.report)) }
      gameCrashed = false
    })
    on('game:started', () => {
      gameRunning = true; gameCrashed = false
      launchOverlay = null
    })
    on('shortcut:launch', (sc: any) => {
      const pid = typeof sc === 'string' ? sc : sc?.packId
      if (pid) {
        launchFromShortcut(pid, {
          accountId: typeof sc === 'string' ? '' : sc?.accountId,
          autoJoinServer: typeof sc === 'string' ? '' : sc?.autoJoinServer,
          world: typeof sc === 'string' ? '' : sc?.world,
          mode: typeof sc === 'string' ? '' : sc?.mode,
        })
      }
    })
    on('launch:link', () => { void openLaunchLink() })
    on('friend:open', (url: any) => {
      openFriendLinkFromOS(typeof url === 'string' ? url : url?.url)
    })
    on('packfile:open', (path: any) => {
      const p = typeof path === 'string' ? path : path?.path
      if (p) void openPackFile(p)
    })
    on('shaurmbundle:export:progress', (p: any) => {
      if (folderBundleExport) {
        folderBundleExport.done = p?.done ?? folderBundleExport.done
        folderBundleExport.total = p?.total ?? folderBundleExport.total
      }
    })
    on('sync:quit-warning', (packIDs: string[]) => { confirmQuitWhileSyncing(packIDs) })
    on('share:quit-warning', () => { confirmQuitWhileSharing() })
    offerShareRecovery()
    on('app:quit-warning', async (w: { servers: boolean; p2p: boolean }) => {
      const msg = [w.servers ? t('quit.serversMsg') : '', w.p2p ? t('quit.p2pMsg') : ''].filter(Boolean).join(' ')
      const ok = await confirmDialog(t('quit.activeTitle'), msg, {
        confirmLabel: t('quit.activeConfirm'), cancelLabel: t('cancel'), danger: true
      })
      if (ok) await App.ConfirmQuitActive()
    })
    loadServerNames()
    on('shaurma-account:device-limit', (r: SignInResult) => {
      deviceLimit = { devices: r?.devices ?? [], max: r?.maxDevices ?? 10 }
    })
    on('account:device_added', async (e: { deviceId: string; name: string; os: string; country: string; clientName: string }) => {
      if (!e?.deviceId) return
      const nm = e.name || e.clientName || '?'
      const notMe = await confirmDialog(t('dev.new.title'),
        t('dev.new.text', { name: nm, os: e.os || '—', country: e.country || '?' }),
        { confirmLabel: t('dev.new.open'), cancelLabel: 'OK' })
      if (!notMe) return
      try { await App.RevokeShaurmaDevice(e.deviceId, true) }
      catch (err: any) { toast(String(err?.message ?? err), 'error') }
    })
    on('shaurma-account:autocreate', (ev: { status: string; message?: string }) => {
      if (!ev) return
      if (ev.status === 'start') toast('Підтвердіть вхід у Microsoft у браузері', 'info', 8000)
      else if (ev.status === 'ok') toast('Акаунт Шаурми створено', 'success', 4000)
      else if (ev.status === 'error') toast(`Акаунт Шаурми не створено: ${ev.message || 'помилка'}. Спробуйте тут: ${settingPathText('card:account/profile')}`, 'error', 9000)
    })
    on('server:player', (ev: ServerPlayerEvent) => {
      if (!ev || !ev.name || ev.action === 'reset') return
      if (!serverNamesCache[ev.serverId]) loadServerNames()
      const srvName = serverNamesCache[ev.serverId] || ''
      const where = srvName ? ` сервера «${srvName}»` : ' сервера'
      let id: number
      if (ev.action === 'join') {
        id = toast(`Гравець ${ev.name} приєднався до${where}`, 'success', 5000)
      } else {
        const reason = ev.reason ? ` (${ev.reason})` : ''
        id = toast(`Гравець ${ev.name} вийшов із${where}${reason}`, 'info', 5000)
      }
      playerHead(ev.name).then((h) => { if (h) setToastAvatar(id, h) })
    })
    const onStorageScan = (p: { done: number; total: number; label: string }) => { storage.storageScan = p }
    on('storage:usage-scan', onStorageScan)
    on('storage:packs-scan', onStorageScan)
    on('storage:java-scan', (p: { done: number; total: number; major: number }) => { storage.javaProgress = p })
    on('db:health', (h: DBHealth) => { if (h && (h.restoredFromBackup || h.erasedIntentionally || h.fallbackMemory)) dbHealthInfo = h })
  on('server:network-event', (e: { message: string }) => {
    if (e?.message) toast(e.message, 'error')
  })
  on('server:linked-error', (e: { serverName: string; message: string }) => {
    toast(t('packlink.startFailed', { name: e?.serverName ?? '', message: e?.message ?? '' }), 'error')
  })

  on('game:exit', async (code: number) => {
    launchOverlay = null
    gameRunning = await App.IsGameRunning().catch(() => false)
    if (!gameRunning) sessionStartedAtByBuild = {}
    loadPlaytimes()
    loadAnalytics()
  })

  // Голова гравця для тостів входу/виходу (кеш за ніком; порожній рядок — не вдалося).
  const playerHeads = new Map<string, Promise<string>>()
  function playerHead(name: string): Promise<string> {
    let p = playerHeads.get(name)
    if (!p) {
      p = App.GetAccountHead('', name, false)
        .then((h: string) => (typeof h === 'string' && h.startsWith('data:image/') ? h : ''))
        .catch(() => '')
      p.then((h) => { if (!h) playerHeads.delete(name) })
      playerHeads.set(name, p)
    }
    return p
  }

  async function loadPlaytimes() {
    try { playtimes = (await App.GetPlaytime()) ?? {} } catch (e) { console.error(e) }
  }

  async function loadAnalytics() {
    try { analytics = (await App.GetAnalytics(activeAccount()?.username ?? '')) ?? null } catch (e) { console.error(e) }
  }
  })
</script>

{#snippet packTile(bv: BuildView, gi: number, inFolder: boolean)}
  {@const pk = bv.build}
  {@const status = bv.status}
  {@const prog = bv.progress}
  {@const pcol = pk.color || 'var(--orange)'}
  {@const othersRunning = otherRunningAccounts(bv)}
  {@const icon = packAsset(pk.iconUrl, 128)}
  {@const iconSrc = packIconSrc(icon)}
  {@const lp = launchProgress[pk.id]}
  {@const sti = lp && !lp.done ? launchStageIcon(lp.stage) : null}
  {@const dsti = !sti ? syncStageIcon(bv) : null}
  {@const glow = glowClass(bv, lp)}
  {@const mig = migrateByPack[pk.id]}
  {@const cj = cloudJob(pk.id)}
  {@const isDragSrc = dragSrcId === pk.id}
  {@const isDropTarget = dropTargetId === pk.id}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="inst-tile rise-in" class:stolen={theft.ids.includes(pk.id)} class:running={status === 'running'} class:pin-badge={isPinned(pk.id)} class:glow-green={glow === 'glow-green'} class:glow-orange={glow === 'glow-orange'} class:glow-red={glow === 'glow-red'} class:glow-blue={glow === 'glow-blue'} class:glow-yellow={glow === 'glow-yellow'} class:glow-mig={!!mig && !lp} class:drag-src={isDragSrc} class:drop-before={isDropTarget && dropPos === 'before'} class:drop-after={isDropTarget && dropPos === 'after'} data-pack-id={pk.id} onpointerdown={(e) => packPointerDown(e, pk.id, pcol, inFolder)} onpointermove={packPointerMove} onpointerup={pointerDragEnd} oncontextmenu={(e) => openCtxMenu(e, pk.id)} onclick={() => { if (inFolder) { if (suppressPackClick) return; folderModalId = null } openPackPage(pk.id) }} style="--pcol:{pcol};--drop-c:{dragPackColor};animation-delay:{Math.min(gi,5)*12}ms">
    <div class="it-ic" class:has-icon={!!iconSrc} class:blink={status === 'downloading' || status === 'updating'} style="--pcol:{pcol}">
      {#if iconSrc}
        <AnimatedIcon src={iconSrc} paused={shouldPauseIcon(icon, inFolder ? 'folder' : 'grid', true)} alt="" />
      {:else}
        <i class="ti {pk.icon || 'ti-puzzle'}" style="color:var(--pcol)"></i>
      {/if}
      {#if cloud.badges[pk.id]?.state === 'update'}
        <span class="it-cloud-badge" use:launcherTip={t('cloud.badgeUpdate')}><i class="ti ti-cloud-down"></i></span>
      {/if}
      {#if mig && !lp}
        <span class="it-mig-badge" use:launcherTip={t('mods.migratingTitle')}><i class="ti ti-arrows-right-left"></i></span>
      {/if}
    </div>
    <div class="it-info">
      <div class="it-name">{pk.name}</div>
      <div class="it-sub" class:live={!!lp && !lp.done || status === 'downloading' || status === 'updating' || !!cj || !!aiBusyLabel(pk.id)}>
        {#if aiBusyLabel(pk.id)}
          <i class="ti ti-robot ai-state-ic"></i>
          <span class="ai-state-txt" use:launcherTip={t('ai.state.tip')}>{aiBusyLabel(pk.id)}</span>
        {:else if lp && !lp.done}
          <i class="ti ti-loader spin"></i>
          <span>{launchStageLabel(lp.stage)}</span>
        {:else if cj}
          <i class="ti {cloudJobIcon(cj)}"></i>
          <span>{cloudJobText(cj)}</span>
        {:else if mig && !lp}
          <span class="mig-chip" use:launcherTip={mig.currentFile}>
            <i class="ti ti-arrows-right-left spin-slow"></i>
            <span>{t('mods.migratingTitle')}</span>
          </span>
        {:else if status === 'downloading' || status === 'updating'}
          <i class="ti {prog?.mode === 'paused' ? 'ti-player-pause' : 'ti-download'}"></i>
          <span>{packSubText(bv, lp)}</span>
        {:else if othersRunning.length}
          <span class="it-heads" use:launcherTip={othersRunning.map(o => o.username).join(', ')}>
            {#each othersRunning as o (o.id)}
              <img src={headFor(o.uuid)} alt="" />
            {/each}
          </span>
        {:else}
          <span use:launcherTip={pk.originName ? originLabel(pk.originName, pk.originVariant) : ''}>{pk.loaderType} {pk.mcVersion}{pk.originName ? ` · ${originLabel(pk.originName, pk.originVariant)}` : ''}</span>
        {/if}
      </div>
      {#if mig && !lp && mig.name}
        <div class="it-mig-name" use:launcherTip={mig.currentFile}>
          {#if mig.iconUrl}<img src={mig.iconUrl} alt="" />{/if}
          <span>{mig.name}</span>
        </div>
      {/if}
      {#if lp && !lp.done}
        <div class="it-stage-wrap" transition:slide={{ duration: 200, easing: cubicOut }}>
          <div class="it-stage"><i class="ti ti-file"></i> {lp.message || '\u00A0'}</div>
        </div>
      {/if}
      {#if settings.showGameTime && playtimes[pk.id]}
        <div class="it-time"><i class="ti ti-clock"></i> {fmtPlaytime(playtimes[pk.id])}</div>
      {/if}
    </div>
    {#if sti}
      <button class="it-st st-{lp.stage} sp-stop" aria-label={launchStageLabel(lp.stage) + ' — ' + t('pack.stop')} onclick={(e: any) => { e.stopPropagation(); cancelGameInstall(pk.id) }} use:launcherTip={launchStageLabel(lp.stage) + ' — ' + t('pack.stop')}>
        <i class="ti {sti.icon}"></i>
      </button>
    {:else if dsti}
      <div class="it-st {dsti.cls}" use:launcherTip={downloadStageLabel(prog?.stage)}>
        <i class="ti {dsti.icon}"></i>
      </div>
    {:else if cj && status !== 'running'}
      <button aria-label={cloudJobText(cj)} class="it-btn it-mig" disabled use:launcherTip={t('cloud.job.locked')}>
        <i class="ti {cloudJobIcon(cj)}"></i>
      </button>
    {:else if mig && !lp}
      <button aria-label={t('mods.migratingTitle')} class="it-btn it-mig" disabled use:launcherTip={t('mods.migratingTitle')}>
        <i class="ti ti-arrows-right-left"></i>
      </button>
    {:else}
      <button class="it-btn it-{spBtnClass(bv)}" onclick={(e: any) => { e.stopPropagation(); packBtnAction(bv) }} use:launcherTip={spBtnTitle(bv)}>
        {#if status === 'running'}<i class="ti ti-player-stop"></i>
        {:else if status === 'ready'}<i class="ti ti-player-play"></i>
        {:else if status === 'needs-update'}<i class="ti ti-refresh"></i>
        {:else if status === 'not-installed'}<i class="ti ti-download"></i>
        {:else if prog?.mode === 'paused'}<i class="ti ti-player-pause"></i>
        {:else if status === 'downloading' || status === 'updating'}<i class="ti ti-player-pause"></i>
        {:else}<i class="ti ti-loader spin"></i>
        {/if}
      </button>
    {/if}
    {#if lp && !lp.done}
      <div class="it-prog" transition:fade={{ duration: 180 }}><div class="it-prog-fill" style="width:{launchStagePct(lp)}%;background:{launchStageColor(lp.stage)}"></div></div>
    {:else if prog && (status === 'downloading' || status === 'updating')}
      <div class="it-prog" transition:fade={{ duration: 180 }}><div class="it-prog-fill" style="width:{prog.percent}%;background:{downloadStageColor(prog.stage)}"></div></div>
    {:else if cj && cj.percent >= 0}
      <div class="it-prog" transition:fade={{ duration: 180 }}><div class="it-prog-fill" style="width:{cj.percent}%;background:var(--blue)"></div></div>
    {:else if mig && !lp}
      <div class="it-prog" transition:fade={{ duration: 180 }}><div class="it-prog-fill mig-fill" style="width:{mig.total ? Math.round(mig.done / mig.total * 100) : 0}%"></div></div>
    {/if}
  </div>

{/snippet}

{#if showWizard}
  <div class="wiz-wrap">
    {#if Wizard.current}<Wizard.current
      onFinished={wizardFinished}
      {accounts}
      msStep={loginMsStep}
      googleStep={googleShaurmaStep}
      skingate={skinsEnabled}
      onMsLogin={loginMsStart}
      onMsCancel={loginMsCancel}
      onGoogleLogin={loginGoogleStart}
      onGoogleCancel={loginGoogleCancel}
      onPirate={loginPirate}
      {activeAccountId}
      nickAsk={signInNick}
      onConfirmNick={confirmSignInNick}
      onCancelNick={cancelSignInNick}
    />{/if}
  </div>
{/if}

{#if showIntro}
  <LaunchIntro onDone={() => (showIntro = false)} />
{/if}

<div class="launcher-window" class:maximized={isMaximized} id="win">
  <BirthdayMode />
  {#if toastMsg}
    <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
    <div class="install-toast {toastMsg.kind}" role="alert" onclick={() => (toastMsg = null)}>
      <div class="it-icon">
        {#if toastMsg.kind === 'error'}
          <i class="ti ti-alert-triangle"></i>
        {:else}
          <i class="ti ti-check"></i>
        {/if}
      </div>
      <div class="it-body">
        <div class="it-title">{toastMsg.title}</div>
        <div class="it-text">{toastMsg.text}</div>
      </div>
      <button class="it-close" aria-label="close"><i class="ti ti-x"></i></button>
    </div>
  {/if}
  {#if multiDelete}
    <DeleteMultiModal id={multiDelete} onclose={() => (multiDelete = null)}
      ondone={() => { multiDelete = null; openPackId = null; void refreshBuilds() }} />
  {/if}
  <Sidebar
    bind:instanceTab={instanceTab}
    bind:openFolderIds={openFolderIds}
    bind:accDropdownOpen={accDropdownOpen}
    sidebarCollapsed={sidebarCollapsed}
    sidebarWidth={sidebarWidth}
    sidebarScale={sidebarScale}
    sbResizing={sbResizing}
    currentPage={currentPage}
    deactivatedNavPage={deactivatedNavPage}
    deactivatedPackId={deactivatedPackId}
    wardrobeVisible={wardrobeVisible}
    isShaurmaEdition={isShaurmaEdition}
    builds={listBuilds}
    autoPackIds={autoPackIds}
    tabPinned={tabPinned}
    tabUnpinned={tabUnpinned}
    sidebarOnlyPinned={sidebarOnlyPinned}
    sidebarHideCreate={sidebarHideCreate}
    sidebarHideSwitch={sidebarHideSwitch}
    folderViews={folderViews}
    layoutItems={sidebarLayoutItems}
    launchProgress={launchProgress}
    migrateByPack={migrateByPack}
    dragSrcId={dragSrcId}
    dropTargetId={dropTargetId}
    dropPos={dropPos}
    dragPackColor={dragPackColor}
    dragFolderId={dragFolderId}
    dragFolderTarget={dragFolderTarget}
    openPackId={listBuilds.some(b => b.build.id === openPackId) ? openPackId : builds.find(b => b.build.id === openPackId)?.build.group || openPackId}
    suppressPackClick={suppressPackClick}
    accounts={accounts}
    activeAccountId={activeAccountId}
    shaurmaFriendsVisible={shaurmaFriendsVisible}
    friendsBadge={socialBadge}
    networkOnline={networkOnline}
    pageIcons={pageIcons}
    pageTitles={pageTitles}
    {navigate}
    {openCreatePack}
    {openImportPack}
    {openCreateFolderModal}
    openPacksFolder={() => App.OpenInstancesFolder().catch((e: any) => toast(t('error.withMessage', { message: e }), 'error'))}
    {toggleSidebar}
    {startSidebarResize}
    {toggleAccDropdown}
    {switchAccount}
    {removeAccount}
    {openRenameAccount}
    {openCtxMenu}
    {openFolderCtxMenu}
    {packPointerDown}
    {packPointerMove}
    {folderPointerDown}
    {folderPointerMove}
    {pointerDragEnd}
    {cancelGameInstall}
    {packBtnAction}
    {openPackPage}
    {packIconSrc}
    {shouldPauseIcon}
    {loaderImgFor}
    {glowClass}
    {syncStageIcon}
    {launchStageIcon}
    {spBtnClass}
    {spBtnTitle}
    {packSubText}
    {otherRunningAccounts}
    {isPinned}
    {headFor}
    {activeAccount}
    onaddaccount={() => { accDropdownOpen = false; modalLogin = true; loginMsStep = 'idle' }}
  />

  <div class="main">
    {#if pad.bigPicture}
      <ControllerNav
        pages={navPages.map(id => ({ id, icon: pageIcons[id], label: t(pageTitles[id]) }))}
        current={currentPage}
        onselect={(id) => navigate(id, true)}
        onsearch={openGlobalSearch}
        onhelp={() => { pad.helpOpen = true }}
        onexit={() => toggleBigPicture(false)}
      />
    {/if}
    <Topbar
      icon={topbarIcon}
      title={topbarTitle}
      crumb={topbarCrumb}
      trail={browserTrail ?? sectionTrail}
      isMaximized={isMaximized}
      onsearch={openGlobalSearch}
      onmin={winMin}
      onmax={winMax}
      onclose={winClose}
      onopenmod={openModPageFromPack}
      onenablep2p={() => updateSetting('disableP2P', false)}
    />

    <div class="work">
    {#if !pad.bigPicture}<MascotLayer mini={currentPage !== 'instances' || !!openPack || showCreatePack || !!variantBase} world={mascotWorld} />{/if}
    <div class="content {currentPage === 'wardrobe' || currentPage === 'browser' || currentPage === 'friends' || currentPage === 'settings' || currentPage === 'world' || (currentPage === 'servers' && !showServerWizard) ? 'content-no-scroll' : ''} {currentPage === 'instances' && openPackId && !variantBase ? 'content-pack-open' : ''} {currentPage === 'friends' ? 'content-friends' : ''}">
      {#key pageKey}
      <div class="page-view" hidden={(currentPage === 'browser' && !browserProject && !browserAuthor) || currentPage === 'wardrobe' || currentPage === 'settings' || currentPage === 'analytics' || currentPage === 'friends'}>
      {#if pageReady}
      {#if currentPage === 'world' && worldNav.route}
        {#if WorldPage.current}<WorldPage.current route={worldNav.route} onback={closeWorld} />{/if}
      {:else if currentPage === 'cloudpack' && cloud.target}
        {#if CloudBuildPage.current}<CloudBuildPage.current target={cloud.target} onback={closeCloudPage} />{/if}
      {:else if currentPage === 'instances' && showCreatePack}
        {#if CreatePackPage.current}<CreatePackPage.current {settings} initialTab={createPackTab} onTabChange={(v) => (createPackTab = v)} folders={packFolders} onCancel={closeCreatePack} onCreated={onPackCreated} />{/if}
      {:else if variantBase}
        {#if CreateVariantPage.current}<CreateVariantPage.current base={variantBase} {settings}
          baseIcon={(id: string, kind: 'icon' | 'background') => { const b = builds.find(x => x.build.id === id)?.build; return packAsset(kind === 'icon' ? b?.iconUrl : b?.backgroundUrl) || '' }}
          onCancel={closeCreateVariant} onCreated={onVariantCreated} />{/if}
      {:else if currentPage === 'instances' && openPack}
        {#key openPackId}
          {#if PackInstancePage.current}<PackInstancePage.current
            pack={stablePack}
            canShare={shaurmaFriendsVisible}
            {settings}
            buildView={builds.find(b => b.build.id === stablePack.id) ?? null}
            allBuilds={orderedAllBuildViews}
            variantName={openVariant?.label ?? ''}
            packPicker={packPicker}
            runningAccounts={otherRunningAccounts(builds.find(b => b.build.id === stablePack.id))}
            aiRunning={(builds.find(b => b.build.id === stablePack.id)?.runningOn ?? []).some(r => r.accountId?.startsWith('ai-agent-'))}
            headOf={(a: Account) => headFor(a.uuid)}
            activeAccount={activeAccount()}
            launchProgress={launchProgress[stablePack.id] ?? null}
            playtimeSeconds={playtimes[stablePack.id] ?? 0}
            {gameRunning}
            sessionStartedAt={sessionStartedAtByBuild[stablePack.id] ?? null}
            {consoleSignal}
            {gallerySignal}
            {modsFocusSignal}
            installError={installError}
            onBack={() => openPackId = null}
            onCreateVariant={openCreateVariant}
            onCancelVariant={cancelVariant}
            onOpenVariant={(id: string) => { void refreshBuilds().then(() => openPackPage(id)) }}
            onLaunch={(id: string) => { const b = builds.find(x => x.build.id === id); if (pad.active && b) startLaunchFx({ id, name: b.build.name, color: b.build.color || 'var(--orange)', iconSrc: packIconSrc(packAsset(b.build.iconUrl, 256)), icon: b.build.icon || 'ti-puzzle' }); return launchWithHealthGuard(id) }}
            onLaunchOnServer={joinPinnedServer}
            onPlayWorld={(world: string) => playWorld(stablePack.id, world)}
            onStop={() => stopInstance(stablePack.id)}
            {cancelGameInstall}
            onDownload={downloadPack}
            onDelete={deletePack}
            onPackUpdated={refreshBuilds}
            onPackRenamed={onPackRenamed}
            onSearchMods={() => openBrowserForPack(stablePack.id)}
            onSearchContent={(pt: string, text?: string) => openBrowserForPack(stablePack.id, pt, text)}
            onOpenModPage={openModPageFromPack}
            migration={migrateByPack[stablePack.id] ?? null}
            {fmtPlaytime}
            {fmtSessionTime}
          />{/if}
        {/key}
      {:else if currentPage === 'instances'}
        {#if !pad.bigPicture}
        <div class="page-actions">
          <button class="btn btn-ghost" onclick={() => navigate('analytics')}><i class="ti ti-chart-bar"></i> {t('nav.analytics')}</button>
          <button class="btn btn-ghost" onclick={() => navigate('browser', true)}><i class="ti ti-world-search"></i> {t('search')}</button>
          <button class="btn btn-ghost" onclick={openImportPack}><i class="ti ti-download"></i> {t('createPack.tab.import')}</button>
          <button class="btn btn-ghost" onclick={openCloudPack}><i class="ti ti-cloud"></i> {t('cloud.fromCloud')}</button>
          {#if customBuildsCount > 0}
            <button class="btn btn-ghost" onclick={() => { instanceTab = 'custom'; openCreateFolderModal() }}><i class="ti ti-folder-plus"></i> {t('packs.folderCreate')}</button>
          {/if}
          <button class="btn btn-ghost" onclick={() => App.OpenInstancesFolder().catch((e: any) => toast(t('error.withMessage', { message: e }), 'error'))}><i class="ti ti-folder-open"></i> {t('packs.openInstancesFolder')}</button>
          <button class="btn btn-ghost" onclick={() => (mascotOpen = true)}><i class="ti ti-mood-smile"></i> {t('mascot.button')}</button>
          <button class="btn btn-primary" onclick={openCreatePack}><i class="ti ti-plus"></i> {t('instances.create')}</button>
        </div>

        {/if}
         {#if pinnedServers.list.length && !pad.bigPicture}
          <PinnedServersSection
            servers={pinnedServers.list}
            pings={pinnedServers.pings}
            pinging={pinnedServers.pinging}
            onCopy={(a) => copyAddress(a)}
            onOpenPack={(id) => openPackPage(id)}
            onPing={(a) => pingOnePinned(a)}
            onUnpin={(packId, addr) => unpinPinnedServer(packId, addr)}
            onPingAll={() => pingAllPinned()}
            onJoin={(packId, addr) => joinPinnedServer(packId, addr)}
            onReorder={reorderPinnedServers}
            compact={pinnedServersCompact}
            {builds}
            launchProgress={launchProgress}
          />
        {/if}

        <div class="tabbar tb-slide lib-tabs" role="tablist" use:slideTabs>
          {#if isShaurmaEdition && builds.length > 0}
            <button class="tab-btn" role="tab" aria-selected={instanceTab === 'shaurma'} class:active={instanceTab === 'shaurma'} onclick={() => instanceTab = 'shaurma'}>
              <i class="ti ti-flame"></i> {t('shaurma')} <span class="num">{shaurmaBuildsCount}</span>
            </button>
          {/if}
          <button class="tab-btn" role="tab" aria-selected={instanceTab === 'custom'} class:active={instanceTab === 'custom'} onclick={() => instanceTab = 'custom'}>
            <i class="ti ti-tools"></i> {t('custom')} <span class="num">{customBuildsCount}</span>
          </button>
        </div>

        {#if pad.bigPicture}
          <ControllerHome
            items={bpItems}
            onselect={bpSelect}
            offers={bpOffers}
            onoffer={bpOffer}
            onopen={(it) => it.kind === 'folder' ? (folderModalId = it.id) : openPackPage(it.id)}
            onmenu={(e, it) => it.kind === 'folder' ? openFolderCtxMenu(e, it.id) : openCtxMenu(e, it.id)}
            oncreate={openCreatePack}
          />
        {:else}
        <div class="tile-grid">
          {#each gridItems as item, gi (item.kind === 'folder' ? 'fld:' + item.id : 'pk:' + item.id)}
            {#if item.kind === 'folder'}
              {@const fv = folderViews.find(f => f.folder.id === item.id)}
              {#if fv}
                {@const folder = fv.folder}
                {@const fpcol = folder.color || 'var(--orange)'}
                {@const fIsDropTarget = dragFolderTarget === folder.id}
                {@const fIsDragSrc = dragFolderId === folder.id}
                {@const fIsDropTarget2 = dropTargetId === folder.id}
                {@const fIcons = fv.packs.slice(0, 3).map((p: BuildView) => {
                  const fic = packAsset(p.build.iconUrl, 128)
                  return { src: packIconSrc(fic), paused: shouldPauseIcon(fic, 'grid', false), pcol: p.build.color || fpcol, preset: p.build.icon || 'ti-puzzle' }
                })}
                <FolderTile class="rise-in {fIsDropTarget || (fIsDropTarget2 && (dropPos === 'before' || dropPos === 'after')) ? 'folder-drop' : ''} {fIsDropTarget2 && dropPos === 'before' ? 'drop-before' : ''} {fIsDropTarget2 && dropPos === 'after' ? 'drop-after' : ''} {fIsDragSrc ? 'drag-src' : ''}"
                            data-folder-id={folder.id} data-folder-drop={folder.id}
                            style="--drop-c:{dragPackColor};animation-delay:{Math.min(gi,5)*12}ms"
                            name={folder.name} color={fpcol} icon={folder.icon} icons={fIcons} total={fv.packs.length} animated
                            onpointerdown={(e: PointerEvent) => folderPointerDown(e, folder.id)} onpointermove={folderPointerMove} onpointerup={pointerDragEnd}
                            onclick={() => { if (suppressPackClick) return; folderModalId = folder.id }}
                            oncontextmenu={(e: MouseEvent) => { e.preventDefault(); openFolderCtxMenu(e, folder.id) }}>
                  {#snippet sub()}{fv.packs.length} {t('packs.folderCount')}{/snippet}
                </FolderTile>
              {/if}
            {:else}
              {@const bv = builds.find(b => b.build.id === item.id)}
              {#if bv}
              {@render packTile(bv, gi, false)}
              {/if}
            {/if}
          {/each}
          </div>

        {#if gridItems.length === 0}
          <div class="empty-packs">
            <div class="empty-packs-ic"><i class="ti ti-packages"></i></div>
            <div class="empty-packs-title">{t('instances.empty')}</div>
            <div class="empty-packs-acts">
              <button class="btn btn-primary" onclick={openCreatePack}><i class="ti ti-plus"></i> {t('instances.create')}</button>
              <button class="btn btn-ghost" onclick={openImportPack}><i class="ti ti-download"></i> {t('createPack.tab.import')}</button>
              <button class="btn btn-ghost" onclick={openCloudPack}><i class="ti ti-cloud"></i> {t('cloud.fromCloud')}</button>
            </div>
          </div>
        {/if}

        <HiddenPacks packs={hiddenBuilds} onOpen={openPackPage} onShow={(id) => void setPackHidden(id, false)} />

        {#if settings.showTotalGameTime}
          <div class="total-time-banner"><i class="ti ti-clock-hour-4"></i> {t('instances.totalTime')}: <b>{fmtPlaytime(Object.values(playtimes).reduce((a, b) => a + (b || 0), 0))}</b></div>
        {/if}
        {/if}
      {/if}
      {/if}

      {#if currentPage === 'browser' && browserAuthor}
        {#if AuthorPage.current}<AuthorPage.current
          source={browserAuthor.source}
          authorId={browserAuthor.authorId}
          authorName={browserAuthor.authorName}
          onBack={() => browserAuthor = null}
          openProject={(s, id) => { browserAuthor = null; openBrowserProject(s, id) }}
        />{/if}
      {:else if currentPage === 'browser' && browserProject}
        {#if ModpackPage.current}<ModpackPage.current
          source={browserProject.source}
          projectId={browserProject.projectId}
          versionId={browserProject.versionId}
          onVersion={(versionId) => { if (browserProject) browserProject = { ...browserProject, versionId } }}
          onRelatedProject={openRelatedBrowserProject}
          onCategory={(source, projectType, name) => {
            browserCategoryNavigation = { source, projectType, name }
            browserProject = null
            browserAuthor = null
          }}
          onBack={browserProjectBack}
          packContext={browserPackContext}
          packs={browserPacks}
          variants={browserVariants}
          packPicker={browserPicker}
          servers={browserServers}
          onOpenPack={(id) => { browserProject = null; openPackPage(id) }}
          onAuthor={(authorId, authorName) => { if (browserProject) openBrowserAuthor(browserProject.source, authorId, authorName) }}
          onChangePackContext={(ctx) => browserPackContext = ctx}
          onPickServerContext={pickProjectServer}
          bannerFull={!!settings.packBannerFull}
          canShare={shaurmaFriendsVisible}
          onGoFriends={() => navigate('friends')}
        />{/if}
      {/if}
      </div>
      {/key}
      {#if browserVisited}
        <div class="cb-page-holder" hidden={currentPage !== 'browser' || !!browserProject}>
          {#if ContentBrowser.current}<ContentBrowser.current
            packContext={browserProject?.from ? null : browserPackContext}
            queryNavigation={browserQueryNavigation}
            serverContext={browserServerContext}
            servers={browserServers}
            packs={browserPacks}
            variants={browserVariants}
            packPicker={browserPicker}
            openProject={openBrowserProject}
            categoryNavigation={browserCategoryNavigation}
            onOpenPack={(id) => { browserProject = null; openPackPage(id) }}
            onPickServer={pickBrowserServer}
            onClearServerContext={() => { browserServerContext = null }}
            visible={currentPage === 'browser' && !browserProject}
          />{/if}
        </div>
      {/if}

      {#if pageReady && currentPage === 'wardrobe'}
        {#if Wardrobe.current}<Wardrobe.current activeAccount={activeAccount()} shaurma={skinsEnabled} nickMismatch={wardrobeNickMismatch} skinAuthNick={skinAuth.ok ? skinAuth.nick : ''} />{/if}
      {/if}

      {#if pageReady && currentPage === 'friends'}
        {#if FriendsPage.current}<FriendsPage.current
          shaurmaAvailable={shaurmaFriendsVisible}
          openAccountId={socialChatTarget}
          bind:activeId={socialActiveId}
          onOpenMod={openModPageFromPack}
        />{/if}
      {/if}

      {#if pageReady && currentPage === 'analytics'}
        <div class="analytics-page">
          {#if AnalyticsPanel.current}<AnalyticsPanel.current summary={analytics} builds={builds} accounts={accounts} activeAccountName={activeAccount()?.username ?? ''} lang={settings.language} heads={heads} />{/if}
        </div>
      {/if}

      {#if pageReady && currentPage === 'settings'}
      {#if SettingsPage.current}<SettingsPage.current
        bind:settingsTab={settingsTab}
        {cloudOwners}
        onOpenOwner={(kind: string, id: string, world?: string) => openOwner(kind, id, !!world, world)}
        settings={settings}
        settingsSchema={settingsSchema}
        bind:dragAcc={dragAcc}
        bind:dragOverRow={dragOverRow}
        accounts={accounts}
        activeAccountId={activeAccountId}
        skinAuthNick={skinAuth.ok ? skinAuth.nick : ''}
        skinsEnabled={skinsEnabled}
        aboutSys={aboutSys}
        aboutVersion={aboutVersion}
        updateResult={updateResult}
        updatingCheck={updatingCheck}
        updateStarting={updateStarting}
        folderPaths={folderPaths}
        folderRows={folderRows}
        fontsDir={fontsDir}
        sidebarOnlyPinned={sidebarOnlyPinned}
        sidebarScale={sidebarScale}
        sidebarWidth={sidebarWidth}
        headFor={headFor}
        fmtPlaytime={fmtPlaytime}
        {updateSetting}
        {clearCache}
        {deletePackFromStorage}
        {loadFolderPaths}
        {setFolder}
        {resetBaseDir}
        {loadFontsDir}
        {checkUpdates}
        {updateNow}
        {toggleMinecraftDrawer}
        {moveAccountTo}
        onaccountschanged={async () => { accounts = (await App.GetAccounts()) ?? [] }}
        {reloginAccount}
        {switchAccount}
        {removeAccount}
        {openRenameAccount}
        {toggleSidebarOnlyPinned}
        {setSidebarScale}
        {saveSidebarWidth}
        {importLanguageFile}
        {exportLanguageFile}
        {exportLauncherErrors}
        exportingErrors={exportingErrors}
        onaddaccount={() => { modalLogin = true; loginMsStep = 'idle' }}
        autoPacks={autoPacksInfo}
        onAutoPacksToggle={autoPacksToggle}
        onAutoPacksDelete={autoPacksDelete}
        onAutoPacksOpen={(id) => openPackPage(id)}
      />{/if}
      {/if}

      {#if currentPage === 'servers' && showServerWizard}
        {#if ServerWizard.current}<ServerWizard.current initialTab={serverWizardTab}
          onclose={() => { showServerWizard = false }}
          onCreated={(id, launchNow) => { showServerWizard = false; openServerId = id; openServerAutoStart = launchNow }}
        />{/if}
      {:else if currentPage === 'servers' && openRemote}
        {#key `${openRemote.ownerId}:${openRemote.serverId}`}
        {#if ServerInstancePage.current}<ServerInstancePage.current
          serverId={openRemote.serverId}
          remoteOwnerId={openRemote.ownerId}
          onBack={() => { openRemote = null }}
        />{/if}
        {/key}
      {:else if currentPage === 'servers' && openServerId}
        {#key openServerId}
        {#if ServerInstancePage.current}<ServerInstancePage.current
          serverId={openServerId}
          autoStart={openServerAutoStart}
          onBack={() => { openServerId = ''; openServerAutoStart = false }}
          onSearchOnline={openBrowserForServer}
          onOpenModPage={openModPageFromPack}
          canShare={shaurmaFriendsVisible}
          onOpenServer={(id) => { openServerId = id; openServerAutoStart = false }}
        />{/if}
        {/key}
      {:else if currentPage === 'servers'}
        {#if ServersLibraryPage.current}<ServersLibraryPage.current
          onOpenServer={(id, autoStart) => { openServerId = id; openServerAutoStart = !!autoStart }}
          onCreateServer={() => { serverWizardTab = 'create'; showServerWizard = true }}
          onFromCloud={() => { serverWizardTab = 'cloud'; showServerWizard = true }}
          onOpenRemote={(ownerId, serverId) => { openRemote = { ownerId, serverId } }}
        />{/if}
      {/if}
    </div>
    </div>
  </div>
</div>

{#if mascotOpen && MascotSettings.current}<MascotSettings.current accountId={activeAccount()?.id ?? ''} onclose={() => (mascotOpen = false)} />{/if}

{#if notifyPlayAddr}
  <P2PJoinModal address={notifyPlayAddr} onclose={() => (notifyPlayAddr = '')} />
{/if}
{#if blockedModsDialog}
  <BlockedModsDialog
    mods={blockedModsDialog.mods}
    allowModrinth={blockedModsDialog.allowModrinth}
    onresolve={respondBlocked}
  />
{/if}

{#if preLaunchIssues}
  <PreLaunchModsWarning
    issues={preLaunchIssues}
    onproceed={launchAnyway}
    ondeletedup={deleteDuplicatesAndLaunch}
    onmods={openModsToFix}
  />
{/if}

{#if ramWarnings}
  {@const rw = ramWarnings}
  <RamWarningModal
    warnings={ramWarnings}
    packName={packIndex.find(p => p.id === rw.packId)?.name ?? rw.packId}
    bind:ramMb={ramWarningRamMb}
    bind:dismiss={ramWarningDismiss}
    onproceed={() => answerRamWarning(true)}
    oncancel={() => answerRamWarning(false)}
  />
{/if}

<ControllerHints />
<ControllerTransition />
{#if pad.launchFx}
  <ControllerLaunchFx />
{/if}
<ControllerHelp ontoggle={toggleBigPicture} />
{#if pad.oskTarget}
  <ControllerKeyboard />
{/if}

{#if controllerPrompt}
  <ControllerPromptModal
    installing={controllerInstalling}
    oninstall={() => answerControllerPrompt('install')}
    onno={() => answerControllerPrompt('no')}
    onlater={() => answerControllerPrompt('later')}
  />
{/if}

{#if healthModal}
  {@const _hpid = healthPackId}
  <UiModal open={true} onclose={() => { healthModal = false }} icon="ti-stethoscope" color="var(--orange)"
           title={t('health.modalTitle')} subtitle={healthPackName} width="540px" maxHeight="90vh">
    <PackHealthCheck
      packId={_hpid}
      modal={true}
      onClose={() => { healthModal = false }}
      onLaunchAnyway={() => {
      healthModal = false
      const addr = pendingLaunchServerAddress || undefined
      pendingLaunchServerAddress = ''
      launchInstance(_hpid, false, true, addr)
    }}
    />
  </UiModal>
{/if}

<CrashModal
  crashed={gameCrashed}
  dontShow={crashBannerHidden}
  onclose={crashBannerDismiss}
  onconsole={crashBannerOpenConsole}
  ondontshow={crashBannerDontShow}
/>

{#if repairDialog}
  <AutoRepairDialog
    packId={repairDialog.packId}
    packName={builds.find(b => b.build.id === repairDialog!.packId)?.build.name ?? ''}
    initial={repairDialog.report}
    onclose={closeRepairDialog}
    onconsole={() => { const id = repairDialog!.packId; repairDialog = null; consoleSignal++; openPackPage(id) }}
    onlogin={() => { repairDialog = null; window.dispatchEvent(new CustomEvent('open-login-modal')) }}
    onrelaunch={() => { const id = repairDialog!.packId; repairDialog = null; void launchWithHealthGuard(id) }}
  />
{/if}

{#if createPackTour && showCreatePack && !showIntro && !showWizard && !modalLogin && !signInNick}
  <CoachTour steps={packTourSteps} onDone={() => (createPackTour = false)} />
{/if}

{#if modalLogin && !showWizard && !showIntro && skinLoginStep !== 'need-nick' && !signInNick}
  <LoginModal
    open={modalLogin}
    gate={loginGate}
    step={loginMsStep}
    onclose={closeLoginModal}
    onlogin={loginMsStart}
    oncancelms={loginMsCancel}
    onpirate={loginPirate}
    skingate={skinsEnabled}
    skinstep={googleShaurmaStep}
    onskinlogin={loginGoogleStart}
    onskincancel={loginGoogleCancel}
  />
{/if}

<NickChoiceModal
  open={!!signInNick && !showWizard}
  provider={signInNick?.provider ?? 'google'}
  noLicense={signInNick?.noLicense ?? ''}
  onconfirm={confirmSignInNick}
  oncancel={cancelSignInNick}
/>
<DeviceLimitModal
  open={!!deviceLimit}
  devices={deviceLimit?.devices ?? []}
  max={deviceLimit?.max ?? 10}
  onpick={pickDeviceToReplace}
  oncancel={cancelDeviceLimit}
/>
<SkinOfferModal open={!!skinOfferNick} nickname={skinOfferNick} onwardrobe={skinOfferOpenWardrobe} onlater={skinOfferLater} />

<AddFriendModal link={friendInvite} onclose={closeFriendInvite} onadded={closeFriendInvite} />

<SkinNickModal
  open={modalLogin && skinLoginStep === 'need-nick'}
  busy={skinNickBusy}
  email={skinLoginEmail}
  identity={skinNickIdentity}
  onconfirm={confirmNewSkinNickname}
  oncancel={skinNickCancel}
/>

<MsReloginModal
  open={!!msRelogin && !modalLogin && !showWizard && !showIntro}
  waiting={loginMsStep === 'waiting'}
  username={msRelogin?.username ?? ''}
  onlogin={loginMsStart}
  oncancel={msReloginCancel}
  onlater={() => { msRelogin = null }}
/>

<SkinReloginModal
  open={skinReloginOpen && !modalLogin && !showWizard && !showIntro && skinLoginStep === 'idle'}
  waiting={skinReloginWaiting}
  email={skinAuth.email}
  link={skinLinkMode}
  onlogin={skinReloginStart}
  oncancel={skinReloginCancel}
  onlater={skinReloginLater}
/>

<RenameAccountModal
  open={renameAccountOpen}
  currentNick={renameAccountTarget?.nick ?? ''}
  accountId={renameAccountTarget?.id ?? ''}
  onrenamed={onAccountRenamed}
  oncancel={() => { renameAccountOpen = false; renameAccountTarget = null }}
/>

{#if shortcutDialogId}
  <ShortcutDialog
    packId={shortcutDialogId}
    packName={builds.find(b => b.build.id === shortcutDialogId)?.build.name ?? ''}
    accounts={accounts}
    open={true}
    onClose={() => shortcutDialogId = null}
    onCreate={() => {
      shortcutByPack = { ...shortcutByPack, [shortcutDialogId!]: true }
      toast(t('pack.shortcutCreated'), 'success')
    }}
  />
{/if}

{#if quickSetting}
  <QuickSettingModal keys={quickSetting.keys} invert={quickSetting.keys.filter((k) => k.startsWith('disable'))}
                     title={quickSetting.title ?? t(labelKeyOf(quickSetting.keys[0]))} icon={quickSetting.icon ?? 'ti-settings'}
                     onclose={() => (quickSetting = null)} />
{/if}

{#if migrationOpen && !showWizard && !showIntro && !modalLogin}
  <LauncherMigrationModal
    open={migrationOpen}
    dismissOnClose={true}
    initialLaunchers={migrationInitial}
    onClose={() => migrationOpen = false}
  />
{/if}

{#if dbHealthInfo}
  {@const dbh = dbHealthInfo}
  <UiModal open={true} onclose={() => dbHealthInfo = null} size="sm"
           icon={dbh.restoredFromBackup ? 'ti-shield-check' : dbh.erasedIntentionally ? 'ti-eraser' : 'ti-alert-triangle'}
           color={dbh.restoredFromBackup ? 'var(--green)' : dbh.erasedIntentionally ? 'var(--orange)' : 'var(--red)'}
           title={dbh.restoredFromBackup ? t('migrate.dbRestoredTitle')
             : dbh.erasedIntentionally ? t('migrate.dbErasedTitle')
             : t('migrate.dbMemoryTitle')}>
    <div class="dbh-desc">
      {dbh.restoredFromBackup ? t('migrate.dbRestoredDesc', { at: dbh.backupAt ?? '' })
        : dbh.erasedIntentionally ? t('migrate.dbErasedDesc', { at: dbh.erasedAt ?? '' })
        : t('migrate.dbMemoryDesc')}
    </div>
    {#snippet footer()}
      <button class="btn btn-primary" onclick={() => dbHealthInfo = null}><i class="ti ti-check"></i> {t('migrate.dbOk')}</button>
    {/snippet}
  </UiModal>
{/if}

<GlobalSearchModal
  open={searchOpen}
  bind:query={searchQuery}
  bind:scope={searchScope}
  actions={searchActions}
  onaction={searchRunAction}
  showWardrobe={wardrobeVisible}
  packs={searchPacks}
  packPicker={packPicker}
  presetResults={searchPresetResults}
  presetHeads={searchPresetHeads}
  presetCapes={searchPresetCapes}
  browser={searchBrowser}
  browserLoading={searchBrowserLoading}
  settingsResults={searchSettings}
  grpTitleKeys={grpTitleKeys}
  onclose={closeGlobalSearch}
  ongopack={searchGoPack}
  ongopreset={searchGoPreset}
  ongosettings={(sd) => searchGoSettings(sd.group, sd.key)}
  ongobrowser={searchGoBrowser}
/>

  {#if ctxMenu && ctxPack}
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="ctx-menu" style="left:{ctxMenu.x}px;top:{ctxMenu.y}px" oncontextmenu={(e) => e.preventDefault()}>
      <button type="button" class="ctx-item" class:pin-on={isPinned(ctxPack.build.id)} onclick={() => ctxAction('pin', ctxPack.build.id)}>
        <i class="ti ti-pin"></i> {isPinned(ctxPack.build.id) ? t('packs.unpin') : t('packs.pin')}
      </button>
      <button type="button" class="ctx-item" onclick={() => ctxAction('hide', ctxPack.build.id)}>
        <i class="ti {hiddenPacks.includes(ctxPack.build.id) ? 'ti-eye' : 'ti-eye-off'}"></i> {hiddenPacks.includes(ctxPack.build.id) ? t('hidden.show') : t('hidden.hide')}
      </button>
      {#if ctxPack.status === 'not-installed' || ctxPack.status === 'needs-update'}
        <button type="button" class="ctx-item" onclick={() => ctxAction('download', ctxPack.build.id)}>
          <i class="ti ti-download"></i> {ctxPack.status === 'needs-update' ? t('pack.update') : t('pack.download')}
        </button>
      {/if}
      {#if ctxPack.installed}
        <div class="ctx-sep"></div>
        <button type="button" class="ctx-item" onclick={() => ctxAction('folder', ctxPack.build.id)}>
          <i class="ti ti-folder-open"></i> {t('pack.openFolder')}
        </button>
        {#if ctxPack.build.kind === 'custom'}
          <div class="ctx-sep"></div>
          <button type="button" class="ctx-item" disabled={!!cloudJob(ctxPack.build.id) || ctxPack.status === 'running'}
                  onclick={() => { const b = ctxPack.build; ctxMenu = null; void syncCloud('pack', b.id, b.name) }}>
            <i class="ti ti-cloud-upload"></i> {t('cloud.sync')}
          </button>
          <button type="button" class="ctx-item" onclick={() => ctxAction('export', ctxPack.build.id)}>
            <i class="ti ti-package-export"></i> {t('pack.export')}
          </button>
        {/if}
        {#if ctxPack.build.source === 'modrinth' || ctxPack.build.source === 'curseforge'}
          <div class="ctx-sep"></div>
          <button type="button" class="ctx-item" onclick={() => ctxAction('updateSource', ctxPack.build.id)}>
            <i class="ti ti-refresh"></i> {t('browser.updateFromSource')}
          </button>
        {/if}
        {#if ctxPack.build.kind === 'custom'}
          <div class="ctx-sep"></div>
          <button type="button" class="ctx-item" onclick={() => ctxAction('duplicate', ctxPack.build.id)}>
            <i class="ti ti-copy"></i> {t('pack.duplicate')}
          </button>
        {/if}
        {#if ctxPack.status === 'running' && (profilerTools.visualVM || profilerTools.jprofiler)}
          <div class="ctx-sep"></div>
          {#if profilerTools.visualVM}
            <button type="button" class="ctx-item" onclick={() => ctxAction('profileVisualVM', ctxPack.build.id)}>
              <i class="ti ti-activity"></i> {t('pack.profileVisualVM')}
            </button>
          {/if}
          {#if profilerTools.jprofiler}
            <button type="button" class="ctx-item" onclick={() => ctxAction('profileJProfiler', ctxPack.build.id)}>
              <i class="ti ti-activity-heartbeat"></i> {t('pack.profileJProfiler')}
            </button>
          {/if}
        {/if}
        <div class="ctx-sep"></div>
        <button type="button" class="ctx-item" onclick={() => ctxAction('shortcut', ctxPack.build.id)}>
          <i class="ti ti-external-link"></i>
          {shortcutByPack[ctxPack.build.id] ? t('pack.shortcutEdit') : t('pack.shortcutCreate')}
        </button>
        {#if shortcutByPack[ctxPack.build.id]}
          <button type="button" class="ctx-item" onclick={() => ctxAction('shortcutRemove', ctxPack.build.id)}>
            <i class="ti ti-trash"></i> {t('pack.shortcutRemove')}
          </button>
        {/if}
      {/if}
      {#if ctxPack.build.kind === 'custom'}
        <div class="ctx-sep"></div>
        <button type="button" class="ctx-item" onclick={() => { const pid = ctxPack.build.id; ctxMenu = null; folderEditor = { id: '', name: t('packs.folderNewName'), color: '#ff8a00', icon: 'ti-folder', mode: 'create', selected: new Set([pid]) } }}>
          <i class="ti ti-folder-plus"></i> {t('packs.folderCreate')}
        </button>
      {/if}
      {#if ctxPack.build.kind === 'custom' || ctxPack.installed}
        <div class="ctx-sep"></div>
        <button type="button" class="ctx-item danger" data-testid="ctx-pack-delete" onclick={() => ctxAction('delete', ctxPack.build.id)}>
          <i class="ti ti-trash"></i> {t('pack.delete')}
        </button>
      {/if}
    </div>
  {/if}

  {#if ctxExportPackId}
    {@const bv = builds.find(b => b.build.id === ctxExportPackId)}
    <VariantTarget packId={ctxExportPackId} packName={bv?.build.name ?? ''} use="export">
      {#snippet children(id, name, picker)}
        {#if ExportPackModal.current}<ExportPackModal.current packId={id} packName={name} {picker} onClose={() => ctxExportPackId = null} />{/if}
      {/snippet}
    </VariantTarget>
  {/if}

  {#if ctxDuplicatePackId}
    {@const dup = builds.find(b => b.build.id === ctxDuplicatePackId)}
    {#if DuplicatePackModal.current}<DuplicatePackModal.current
      packId={ctxDuplicatePackId}
      packName={dup?.build.name ?? ''}
      packIconUrl={dup?.build.iconUrl ?? ''}
      packIcon={dup?.build.icon ?? ''}
      packColor={dup?.build.color ?? '#ff8a00'}
      onClose={() => ctxDuplicatePackId = null}
      onDone={(newId) => {
        loadData().then(() => openPackPage(newId))
      }}
    />{/if}
  {/if}

	  {#if folderCtxMenu}
	    {@const fv = folderCtxMenu ? folderViews.find(v => v.folder.id === folderCtxMenu?.id) : undefined}
    {#if fv}
      <!-- svelte-ignore a11y_no_static_element_interactions -->
      <div class="ctx-menu" style="left:{folderCtxMenu.x}px;top:{folderCtxMenu.y}px" oncontextmenu={(e) => e.preventDefault()}>
        <button type="button" class="ctx-item" onclick={() => folderCtxAction('open', fv.folder.id)}>
          <i class="ti ti-folder-open"></i> {t('packs.folderOpen')}
        </button>
        {#if !fv.folder.serverManaged}
          <button type="button" class="ctx-item" onclick={() => folderCtxAction('rename', fv.folder.id)}>
            <i class="ti ti-edit"></i> {t('packs.folderRename')}
          </button>
          <div class="ctx-sep"></div>
          <button type="button" class="ctx-item" onclick={() => { folderCtxMenu = null; openFolderBundleExport(fv.folder.id) }}>
            <i class="ti ti-archive"></i> {t('packs.folderExportBundle')}
          </button>
          <div class="ctx-sep"></div>
          <button type="button" class="ctx-item danger" onclick={() => folderCtxAction('delete', fv.folder.id)}>
            <i class="ti ti-trash"></i> {t('packs.folderDelete')}
          </button>
        {:else}
          <div class="ctx-hint">{t('packs.folderServerManaged')}</div>
        {/if}
      </div>	    {/if}
	  {/if}

	  {#if folderBundleExport}
	    {@const bse = folderBundleExport}
    <UiModal open={true} onclose={() => folderBundleExport = null} locked={bse.busy} zIndex="2100000" size="sm"
             icon="ti-archive" title={t('packs.bundleExportTitle')} subtitle={t('packs.bundleExportSub')}>
      <div class="bse-body">
        {#if bse.busy}
          <div class="fe-field">
            <div class="rl-sub" style="display:flex;align-items:center;gap:8px"><i class="ti ti-loader spin"></i> {t('packs.bundleExporting')}</div>
            {#if bse.total > 0}
              <div class="bundle-export-progress"><div class="bundle-export-fill" style="width:{Math.round((bse.done / bse.total) * 100)}%"></div></div>
              <div class="rl-sub mono" style="font-size:11px">{bse.done}/{bse.total}</div>
            {/if}
          </div>
        {:else}
          <div class="fe-field">
            <div class="fe-label">{t('packs.bundleExportName')}</div>
            <input class="st-input grow" bind:value={bse.name} placeholder={t('packs.bundleExportNamePlaceholder')} />
          </div>
          <div class="fe-field">
            <div class="fe-label">{t('packs.bundleExportDir')}</div>
            <div class="folder-row">
              <input class="st-input grow" bind:value={bse.outDir} placeholder={t('packs.bundleExportDirPlaceholder')} />
              <button aria-label={t('browse')} class="btn btn-ghost" onclick={pickBundleExportDir} use:launcherTip={t('browse')}><i class="ti ti-folder"></i></button>
            </div>
          </div>
        {/if}
      </div>
      {#snippet footer()}
        <button class="btn btn-ghost" disabled={bse.busy} onclick={() => folderBundleExport = null}>{t('cancel')}</button>
        <button class="btn btn-primary" disabled={bse.busy} onclick={startFolderBundleExport}>
          <i class="ti {bse.busy ? 'ti-loader spin' : 'ti-archive'}"></i> {t('packs.bundleExportStart')}
        </button>
      {/snippet}
    </UiModal>
	  {/if}

  {#if folderEditor}
    {@const fe = folderEditor}
    {@const feInFolders = new Set<string>(
      folderViews
        .filter(fv => fe.mode !== 'edit' || fv.folder.id !== fe.id)
        .flatMap(fv => fv.packs.map(p => p.build.id))
    )}
    {@const feCandidates = orderedBuildViews.filter(bv => bv.build.kind === 'custom' && !feInFolders.has(bv.build.id))}
    {@const feCandidatesRowById = new Map<string, PackRow>(
      feCandidates.map(bv => [bv.build.id, {
        name: bv.build.name,
        color: bv.build.color,
        iconUrl: bv.build.iconUrl,
        icon: bv.build.icon,
        loader: bv.build.loaderType,
        mcVersion: bv.build.mcVersion,
      }])
    )}
    <FolderEditorModal
      mode={fe.mode}
      bind:name={fe.name}
      bind:color={fe.color}
      bind:icon={fe.icon}
      count={fe.selected.size}
      countLabel={t('packs.folderCount')}
      pickerLabel={t('packs.folderAddPacks')}
      showPicker={fe.mode === 'create'}
      onsave={saveFolderEditor}
      oncancel={() => (folderEditor = null)}
    >
      {#if feCandidates.length === 0}
        <div class="fe-pack-empty">{t('packs.folderNoPacks')}</div>
      {:else}
        <PackPicker
          items={feCandidates.map(bv => ({ kind: 'pack' as const, id: bv.build.id }))}
          rowById={feCandidatesRowById}
          multi
          selectedIds={fe.selected}
          ontoggle={(pid) => {
            const next = new Set(fe.selected)
            if (next.has(pid)) next.delete(pid); else next.add(pid)
            folderEditor = { ...fe, selected: next }
          }}
          class="fe-pp"
        />
      {/if}
    </FolderEditorModal>
  {/if}

  {#if folderModalId}
    {@const fmv = folderViews.find(f => f.folder.id === folderModalId)}
    {#if fmv}
      {@const mf = fmv.folder}
      <FolderViewModal
        name={mf.name}
        color={mf.color || '#ff8a00'}
        icon={mf.icon}
        count={fmv.packs.length}
        countLabel={t('packs.folderCount')}
        managed={!!mf.serverManaged}
        managedHint={t('packs.folderServerManaged')}
        footHint={mf.serverManaged ? '' : t('packs.folderDragHint')}
        emptyText={t('packs.folderEmpty')}
        actions={mf.serverManaged ? [] : [
          { icon: 'ti-archive', label: t('packs.folderExportBundle'), onclick: () => openFolderBundleExport(mf.id) },
          { icon: 'ti-edit', label: t('packs.folderRename'), onclick: () => openFolderEditor(mf.id) },
          { icon: 'ti-trash', label: t('packs.folderDelete'), danger: true, onclick: () => { folderModalId = null; deleteFolder(mf.id); toast(t('packs.folderDeleted'), 'success') } },
        ]}
        onclose={() => (folderModalId = null)}
      >
                <div class="fm-grid">
                  {#each fmv.packs as bpk, fi (bpk.build.id)}
                    {@render packTile(bpk, fi, true)}
                  {/each}
                </div>
      </FolderViewModal>
    {/if}
  {/if}

  {#if updateSourceDialog}
    {@const d = updateSourceDialog}
    <UiModal open={true} onclose={() => updateSourceDialog = null} icon="ti-refresh" width="520px" maxHeight="80vh"
             title={t('browser.update.title', { name: d.name })}>
      {#if d.loading}
        <div class="upsrc-loading"><i class="ti ti-loader spin"></i> {t('browser.update.installing')}</div>
      {:else if (d.versions ?? []).length === 0}
        <div class="upsrc-empty"><i class="ti ti-versions"></i><div>{t('browser.update.noVersions')}</div></div>
      {:else}
        <div class="upsrc-list">
          {#each d.versions ?? [] as v (v.id)}
            {@const sel = v.id === d.selected}
            <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
            <div class="upsrc-row" class:sel onclick={() => d.selected = v.id}>
              <div class="upsrc-info">
                <div class="upsrc-name">
                  <b>{v.name || v.versionNumber}</b>
                  {#if v.versionType === 'release'}<span class="chip g">{t('browser.project.recommended')}</span>{/if}
                </div>
                <div class="upsrc-meta">
                  <span><i class="ti ti-cube"></i> {(v.gameVersions ?? []).join(', ')}</span>
                  {#if v.loaders?.length}<span><i class="ti ti-plug"></i> {(v.loaders ?? []).join(', ')}</span>{/if}
                  <span class="upsrc-date">{v.datePublished ? new Date(v.datePublished).toLocaleDateString() : ''}</span>
                </div>
              </div>
              <div class="upsrc-radio" class:on={sel}><i class="ti ti-check"></i></div>
            </div>
          {/each}
        </div>
      {/if}
      {#snippet footer()}
        <button class="btn btn-ghost" onclick={() => updateSourceDialog = null}>{t('cancel')}</button>
        {#if !d.loading && (d.versions ?? []).length > 0}
          <button
            class="btn btn-primary"
            disabled={!d.selected || d.running}
            onclick={runUpdateFromSource}
          >
            {#if d.running}<i class="ti ti-loader spin"></i>{:else}<i class="ti ti-refresh"></i>{/if}
            {t('browser.update.install', { v: d.versions.find(v => v.id === d.selected)?.versionNumber || '' })}
          </button>
        {/if}
      {/snippet}
    </UiModal>
  {/if}

  {#if dragGhostPos && dragGhostInfo}
    <div
      class="pack-drag-ghost"
      style="left:{dragGhostPos.x + 12}px;top:{dragGhostPos.y + 8}px;--pcol:{dragGhostInfo.color}"
      aria-hidden="true"
    >
      <div class="pdg-ic">
        {#if dragGhostInfo.icon}
          <img src={dragGhostInfo.icon} alt="" />
        {:else}
          <i class="ti {dragGhostInfo.ti}"></i>
        {/if}
      </div>
      <div class="pdg-name">{dragGhostInfo.name}</div>
    </div>
  {/if}

  <CloudHost />
  <Toasts />
  {#if winter && settings.animationsEnabled !== false && !settings.performanceMode && !settings.lowMemoryMode && !machineLoad.high}<Snowfall />{/if}
  <AIAgentIndicator />
  <ConfirmModal />
  <UnknownFilesModal />
  <QuitProgressModal />
  {#if launchIssues}
    <LaunchIssuesModal packName={builds.find((b) => b.build.id === launchIssues?.pack)?.build.name ?? ''} issues={launchIssues.list} onclose={() => (launchIssues = null)} />
  {/if}
  <NewScreenshotWidget onOpenGallery={openGalleryFor} />

<P2PNetworkDialog />
<NewCapesModal accountId={activeAccount()?.id ?? ''} {windowActive} onworn={() => { if (wardrobeVisible) navigate('wardrobe') }} />

<style>
  .dbh-desc { font-size: 12.5px; line-height: 1.5; color: var(--text-mute); }
  .bse-body { display: flex; flex-direction: column; gap: 14px; }
</style>
