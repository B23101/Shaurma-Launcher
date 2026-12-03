<script lang="ts">
  import { loaderImgFor } from '../packs/packTile'
  import { contentDirFor } from './contentDirs'
  import { formatCount } from '../ui/format'
  import { sanitizeSvg } from '../ui/sanitizeHtml'
  import { tip as launcherTip } from '../friends/tooltip'

  import UiModal from '../ui/UiModal.svelte'
  import ContentInstallProgress from './ContentInstallProgress.svelte'
  import { t } from '../i18n.svelte'
  import { tagLabel } from './browserTags'
  import { browserCatalogURL, browserProjectLink, browserReportURL } from './browserLinks'
  import { tick, untrack } from 'svelte'
  import { fly } from 'svelte/transition'
  import { cubicOut } from 'svelte/easing'
  import { App, on, withCallTimeout } from '../wails'
  import { toast, confirmDialog } from '../ui/toast.svelte'
  import { packAsset } from '../packs/packAssets.svelte'
  import type { BrowserEntry, BrowserSearchResult, BrowserCategory, BrowserInstalledItem, BrowserProgress, BrowserCompatEvent, BrowserCompatiblePack, BrowserVersionView, BrowserModpackInstallCheck, BrowserGameVersion, BrowserLoaderTag, BrowserCollection, CollectionItemVersion, CollectionInstallPlanItem, BrowserInstallResult, SearchHistoryItem, BrowserServerCompat } from '../types'
  import modrinthIcon from '../../assets/images/Modrinth_icon.png'
  import curseforgeIcon from '../../assets/images/curseforge_icon.png'
  import SelectField from '../ui/SelectField.svelte'
  import CatalogMultiSelect from './CatalogMultiSelect.svelte'
  import CatalogLinkActions from './CatalogLinkActions.svelte'
  import { smartImage } from '../ui/smartImage'
  import PackPicker from '../packs/PackPicker.svelte'
  import PresetIconPicker from '../ui/PresetIconPicker.svelte'
  import ServerTargetList from '../servers/ServerTargetList.svelte'
  import { kindForTab, serversForTab, serverVisual, coreName, loaderForServer, type BrowserServer } from '../servers/serverTargets'
  import { CORE_META } from '../servers/constants'
  import type { PackPickerItem, PackRow, PackFolderRow } from '../packs/PackPicker.svelte'
  import EmptyState from '../ui/EmptyState.svelte'
  import SearchField from '../ui/SearchField.svelte'

  const cbColorPresets = ['#7b4dff', '#ff8a00', '#10b981', '#3b82f6', '#ef4444', '#f59e0b', '#8fd3ff', '#ff6b9d']

  let {
    packContext = null,
    serverContext = null,
    servers = [],
    packs = [],
    packPicker = null,
    openProject,
    onOpenPack,
    onPickServer,
    onClearServerContext,
    categoryNavigation = null,
    visible = true,
  } = $props<{
    packContext?: { id: string; name: string; mcVersion: string; loader: string; projectType?: string } | null
    serverContext?: { id: string; name: string; mcVersion: string; loader: string; kind: 'mods' | 'plugins' } | null
    servers?: BrowserServer[]
    onPickServer?: (id: string, kind: 'mods' | 'plugins') => void
    onClearServerContext?: () => void
    packs?: { id: string; name: string; mcVersion: string; loader: string; iconUrl?: string; icon?: string; color?: string }[]
    packPicker?: {
      items: PackPickerItem[]
      rowById: Map<string, PackRow>
      folderById: Map<string, PackFolderRow>
    } | null
    openProject?: (source: string, projectId: string, packCtx?: { id: string; name: string; mcVersion: string; loader: string; isServer?: boolean } | null, versionId?: string) => void
    onOpenPack?: (packId: string) => void
    visible?: boolean
    categoryNavigation?: { source: string; projectType: string; name: string } | null
  }>()

  const allContentTypes = [
    { id: 'modpack', label: t('browser.tab.modpacks'), icon: 'ti-package', color: 'var(--orange)' },
    { id: 'mod', label: t('browser.tab.mods'), icon: 'ti-puzzle', color: 'var(--green)' },
    { id: 'plugin', label: t('browser.tab.plugins'), icon: 'ti-plug', color: '#14b8a6' },
    { id: 'resourcepack', label: t('browser.tab.resourcepacks'), icon: 'ti-photo', color: 'var(--violet)' },
    { id: 'shader', label: t('browser.tab.shaders'), icon: 'ti-brush', color: '#ff6b9d' },
    { id: 'datapack', label: t('browser.tab.datapacks'), icon: 'ti-database', color: 'var(--blue)' },
  ]
  const contentTypes = $derived(
    serverContext ? allContentTypes.filter(c => c.id === (serverContext.kind === 'plugins' ? 'plugin' : 'mod')) : allContentTypes
  )
  // svelte-ignore state_referenced_locally
  const initialProjectType = packContext?.projectType
  let activeType = $state(
    // svelte-ignore state_referenced_locally
    serverContext
      // svelte-ignore state_referenced_locally
      ? (serverContext.kind === 'plugins' ? 'plugin' : 'mod')
      : initialProjectType && ['mod', 'resourcepack', 'shader', 'datapack'].includes(initialProjectType)
      ? initialProjectType
      // svelte-ignore state_referenced_locally
      : (packContext ? 'mod' : 'modpack')
  )

  let viewMode = $state<'search' | 'saved'>('search')
  let savedTab = $state<'bookmarks' | 'collections'>('bookmarks')
  let bookmarkedEntries = $state<BrowserEntry[]>([])
  let bookmarkedKeys = $state<Set<string>>(new Set())
  let loadingBookmarks = $state(false)
  let savedTypeFilter = $state('')
  const savedFilteredEntries = $derived(
    savedTypeFilter ? bookmarkedEntries.filter(e => e.type === savedTypeFilter) : bookmarkedEntries
  )
  const savedTypesPresent = $derived(new Set(bookmarkedEntries.map(e => e.type)))
  let collectionsList = $state<BrowserCollection[]>([])
  let loadingCollections = $state(false)
  let openCollectionId = $state('')
  let openCollectionItems = $state<BrowserEntry[]>([])
  let openCollectionVersions = $state<Record<string, CollectionItemVersion>>({})
  let loadingCollectionItems = $state(false)

  let searchHistory = $state<SearchHistoryItem[]>([])
  let showSearchHistory = $state(false)
  let filtersOpen = $state(false)
  let searchHistoryLoaded = false
  async function loadSearchHistory() {
    try {
      searchHistory = (await App.GetSearchHistory()) ?? []
    } catch (e) { console.error(e) }
  }
  const searchHistoryForType = $derived(searchHistory.filter(h => h.projectType === activeType))
  function openSearchHistoryDropdown() {
    showSearchHistory = true
    if (!searchHistoryLoaded) {
      searchHistoryLoaded = true
      loadSearchHistory()
    }
  }
  function useSearchHistoryItem(item: SearchHistoryItem) {
    query = item.query
    showSearchHistory = false
    doSearch(1)
  }
  async function removeSearchHistoryItem(item: SearchHistoryItem, e: Event) {
    e.stopPropagation()
    searchHistory = searchHistory.filter(h => !(h.query === item.query && h.projectType === item.projectType))
    try {
      await App.RemoveSearchHistoryEntry(item.query, item.projectType)
    } catch (err) { console.error(err) }
  }
  async function clearSearchHistoryAll() {
    searchHistory = []
    try {
      await App.ClearSearchHistory()
    } catch (err) { console.error(err) }
  }

  // Множина ключів закладок завантажується раз при відкритті браузера (і оновлюється локально на кожен toggle) — картки звичайного.
  async function loadBookmarkedKeys() {
    try {
      const keys = (await App.GetBookmarkedKeys()) ?? []
      bookmarkedKeys = new Set(keys)
    } catch (e) { console.error(e) }
  }

  async function loadBookmarkedEntries() {
    loadingBookmarks = true
    try {
      bookmarkedEntries = (await App.GetBookmarkedEntries()) ?? []
    } catch (e) {
      console.error(e)
      bookmarkedEntries = []
    } finally {
      loadingBookmarks = false
    }
  }

  async function loadCollectionsList() {
    loadingCollections = true
    try {
      collectionsList = (await App.GetCollections()) ?? []
    } catch (e) {
      console.error(e)
      collectionsList = []
    } finally {
      loadingCollections = false
    }
  }

  async function openCollection(id: string) {
    openCollectionId = id
    loadingCollectionItems = true
    try {
      const [items, versions] = await Promise.all([
        App.GetCollectionItems(id),
        App.GetCollectionVersionInfo(id),
      ])
      openCollectionItems = items ?? []
      openCollectionVersions = versions ?? {}
    } catch (e) {
      console.error(e)
      openCollectionItems = []
      openCollectionVersions = {}
    } finally {
      loadingCollectionItems = false
    }
  }

  function closeCollection() {
    openCollectionId = ''
    openCollectionItems = []
    openCollectionVersions = {}
  }

  let bookmarksLoadedOnce = false
  let collectionsLoadedOnce = false
  function openSavedView() {
    viewMode = 'saved'
    closeCollection()
    if (savedTab === 'bookmarks' && !bookmarksLoadedOnce) {
      bookmarksLoadedOnce = true
      loadBookmarkedEntries()
    } else if (savedTab === 'collections' && !collectionsLoadedOnce) {
      collectionsLoadedOnce = true
      loadCollectionsList()
    }
  }
  function switchSavedTab(tab: 'bookmarks' | 'collections') {
    savedTab = tab
    closeCollection()
    if (tab === 'bookmarks' && !bookmarksLoadedOnce) {
      bookmarksLoadedOnce = true
      loadBookmarkedEntries()
    } else if (tab === 'collections' && !collectionsLoadedOnce) {
      collectionsLoadedOnce = true
      loadCollectionsList()
    }
  }
  function backToSearch() {
    viewMode = 'search'
    closeCollection()
  }

  // Тумблер зірочки на картці — доступний і зі звичайного пошуку, і з розділу «Збережено».
  async function toggleBookmark(entry: BrowserEntry) {
    const key = entry.source + '|' + (entry.projectId || entry.id)
    const wasBookmarked = bookmarkedKeys.has(key)
    const optimistic = new Set(bookmarkedKeys)
    if (wasBookmarked) optimistic.delete(key); else optimistic.add(key)
    bookmarkedKeys = optimistic
    try {
      const nowBookmarked = await App.ToggleBookmark(entry)
      if (nowBookmarked !== !wasBookmarked) {
        const corrected = new Set(bookmarkedKeys)
        if (nowBookmarked) corrected.add(key); else corrected.delete(key)
        bookmarkedKeys = corrected
      }
      if (viewMode === 'saved' && savedTab === 'bookmarks' && !nowBookmarked) {
        bookmarkedEntries = bookmarkedEntries.filter(e => (e.source + '|' + (e.projectId || e.id)) !== key)
      }
    } catch (e: any) {
      const reverted = new Set(bookmarkedKeys)
      if (wasBookmarked) reverted.add(key); else reverted.delete(key)
      bookmarkedKeys = reverted
      toast(t('error.withMessage', { message: e }), 'error')
    }
  }

  let addToCollectionMenu = $state<{ entry: BrowserEntry; x: number; y: number } | null>(null)
  let entryCollectionIds = $state<Set<string>>(new Set())

  function openAddToCollectionMenu(e: MouseEvent, entry: BrowserEntry) {
    e.stopPropagation()
    const rect = (e.currentTarget as HTMLElement).getBoundingClientRect()
    addToCollectionMenu = { entry, x: rect.left, y: rect.bottom + 6 }
    entryCollectionIds = new Set()
    if (!collectionsLoadedOnce) {
      collectionsLoadedOnce = true
      loadCollectionsList()
    }
    const pid = entry.projectId || entry.id
    App.GetEntryCollectionIDs(entry.source, pid).then((ids: string[]) => {
      if (addToCollectionMenu && addToCollectionMenu.entry === entry) {
        entryCollectionIds = new Set(ids ?? [])
      }
    }).catch(() => {})
  }

  async function addEntryToCollection(collectionId: string) {
    if (!addToCollectionMenu) return
    if (entryCollectionIds.has(collectionId)) {
      toast(t('browser.saved.alreadyInCollection'), 'info')
      return
    }
    const entry = addToCollectionMenu.entry
    addToCollectionMenu = null
    try {
      await App.AddToCollection(collectionId, entry, '', '')
      collectionsList = collectionsList.map(c => c.id === collectionId ? { ...c, itemCount: c.itemCount + 1 } : c)
      toast(t('browser.saved.addedToCollection'), 'success')
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    }
  }

  async function createCollectionAndAdd() {
    if (!addToCollectionMenu) return
    const entry = addToCollectionMenu.entry
    addToCollectionMenu = null
    const name = t('browser.saved.newCollection')
    try {
      const c = await App.CreateCollection(name, '', '', '')
      collectionsList = [...collectionsList, c]
      await App.AddToCollection(c.id, entry, '', '')
      collectionsList = collectionsList.map(x => x.id === c.id ? { ...x, itemCount: 1 } : x)
      toast(t('browser.saved.addedToCollection'), 'success')
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    }
  }

  $effect(() => {
    if (!addToCollectionMenu) return
    const close = () => { addToCollectionMenu = null }
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') addToCollectionMenu = null }
    window.addEventListener('click', close)
    window.addEventListener('blur', close)
    window.addEventListener('keydown', onKey)
    return () => {
      window.removeEventListener('click', close)
      window.removeEventListener('blur', close)
      window.removeEventListener('keydown', onKey)
    }
  })


  let collectionEditDialog = $state<{ id: string; name: string; icon: string; color: string } | null>(null)
  function createCollectionPrompt() {
    collectionEditDialog = { id: '', name: '', icon: 'ti-folder', color: '#7b4dff' }
  }
  function renameCollectionPrompt(c: BrowserCollection) {
    collectionEditDialog = { id: c.id, name: c.name, icon: c.icon || 'ti-folder', color: c.color || '#7b4dff' }
  }
  async function submitCollectionEdit() {
    if (!collectionEditDialog) return
    const name = collectionEditDialog.name.trim()
    if (!name) return
    const icon = collectionEditDialog.icon === 'ti-folder' ? '' : collectionEditDialog.icon
    try {
      if (collectionEditDialog.id) {
        await App.RenameCollection(collectionEditDialog.id, name, '', icon, collectionEditDialog.color)
      } else {
        await App.CreateCollection(name, '', icon, collectionEditDialog.color)
      }
      collectionEditDialog = null
      collectionsLoadedOnce = true
      await loadCollectionsList()
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    }
  }

  // Видалення колекції (підтвердження — деструктивна дія).
  async function deleteCollectionPrompt(c: BrowserCollection) {
    const proceed = await confirmDialog(
      t('browser.saved.deleteCollectionTitle', { name: c.name }),
      t('browser.saved.deleteCollectionMessage'),
      { confirmLabel: t('browser.saved.deleteCollectionBtn'), cancelLabel: t('browser.installConfirm.cancel'), danger: true },
    )
    if (!proceed) return
    try {
      await App.DeleteCollection(c.id)
      collectionsList = collectionsList.filter(x => x.id !== c.id)
      if (openCollectionId === c.id) closeCollection()
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    }
  }

  // Прибрати один запис з відкритої колекції.
  async function removeFromOpenCollection(item: BrowserEntry) {
    if (!openCollectionId) return
    try {
      await App.RemoveFromCollection(openCollectionId, item.source, item.projectId || item.id)
      const key = item.source + '|' + (item.projectId || item.id)
      openCollectionItems = openCollectionItems.filter(e => (e.source + '|' + (e.projectId || e.id)) !== key)
      collectionsList = collectionsList.map(c => c.id === openCollectionId ? { ...c, itemCount: Math.max(0, c.itemCount - 1) } : c)
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    }
  }

  let collectionInstallDialog = $state<{
    collectionId: string
    step: 'pick-pack' | 'plan' | 'installing' | 'done'
    target: 'pack' | 'server'
    packId: string
    plan: CollectionInstallPlanItem[]
    loading: boolean
    results: BrowserInstallResult[]
  } | null>(null)

  function openCollectionInstallDialog(collectionId: string) {
    collectionInstallDialog = {
      collectionId, step: 'pick-pack', target: serverContext ? 'server' : 'pack',
      packId: serverContext ? serverContext.id : (packFilterId || (packs[0]?.id ?? '')),
      plan: [], loading: false, results: [],
    }
  }

  async function collectionInstallPickPack() {
    if (!collectionInstallDialog || !collectionInstallDialog.packId) return
    collectionInstallDialog = { ...collectionInstallDialog, loading: true }
    try {
      const plan = (collectionInstallDialog.target === 'server'
        ? await App.PlanCollectionInstallToServer(collectionInstallDialog.collectionId, collectionInstallDialog.packId)
        : await App.PlanCollectionInstall(collectionInstallDialog.collectionId, collectionInstallDialog.packId)) ?? []
      collectionInstallDialog = { ...collectionInstallDialog, step: 'plan', plan, loading: false }
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
      collectionInstallDialog = { ...collectionInstallDialog, loading: false }
    }
  }

  async function collectionInstallConfirm() {
    if (!collectionInstallDialog) return
    const dlg = collectionInstallDialog
    const skip = dlg.plan.filter(p => p.status === 'incompatible').map(p => p.projectId)
    collectionInstallDialog = { ...dlg, step: 'installing', loading: true }
    try {
      const results = (dlg.target === 'server'
        ? await App.InstallCollectionToServer(dlg.collectionId, dlg.packId, skip)
        : await App.InstallCollectionToPack(dlg.collectionId, dlg.packId, skip)) ?? []
      collectionInstallDialog = { ...dlg, step: 'done', loading: false, results }
      loadInstalledMap()
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
      collectionInstallDialog = { ...dlg, step: 'plan', loading: false }
    }
  }

  let query = $state('')
  $effect(() => {
    const onGS = (e: Event) => {
      const q = (e as CustomEvent<string>).detail
      if (!q) return
      query = q
      packFilterId = ''
      if (activeType !== 'mod') activeType = 'mod'
      sort = 'relevance'
      doSearch(1)
    }
    window.addEventListener('global-search-query', onGS)
    return () => window.removeEventListener('global-search-query', onGS)
  })
  let sort = $state('featured')

  // Режим відображення результатів.
  type DisplayMode = 'detailed' | 'grid' | 'compact'
  const DISPLAY_MODE_KEY = 'shaurma.cbDisplayMode.v1'
  let displayMode = $state<DisplayMode>('detailed')
  try {
    const dm = localStorage.getItem(DISPLAY_MODE_KEY)
    if (dm === 'detailed' || dm === 'grid' || dm === 'compact') displayMode = dm
  } catch (e) { }
  $effect(() => {
    try { localStorage.setItem(DISPLAY_MODE_KEY, displayMode) } catch (e) { }
    try { window.dispatchEvent(new CustomEvent('cb-display-mode:changed', { detail: displayMode })) } catch (e) { }
  })
  $effect(() => {
    function onExternalChange(e: Event) {
      const dm = (e as CustomEvent).detail
      if ((dm === 'detailed' || dm === 'grid' || dm === 'compact') && dm !== displayMode) displayMode = dm
    }
    window.addEventListener('cb-display-mode:changed', onExternalChange)
    return () => window.removeEventListener('cb-display-mode:changed', onExternalChange)
  })
  const displayModes: { id: DisplayMode; icon: string; label: string }[] = [
    { id: 'detailed', icon: 'ti-layout-list', label: t('browser.view.detailed') },
    { id: 'grid', icon: 'ti-layout-grid', label: t('browser.view.grid') },
    { id: 'compact', icon: 'ti-list', label: t('browser.view.compact') },
  ]
  let sourceFilter = $state('all')
  let selectedGameVersions = $state<string[]>([])
  let selectedLoaders = $state<string[]>([])
  let excludedLoaders = $state<string[]>([])
  let excludedTypes = $state<string[]>([])
  let closedSource = $state(false)
  let envClient = $state(false)
  let envServer = $state(false)
  let openSourceOnly = $state(false)

  const COLLAPSE_STORAGE_KEY = 'shaurma.cbCollapsedFilters.v1'
  let collapsedFilters = $state<Record<string, boolean>>({})
  try {
    const raw = localStorage.getItem(COLLAPSE_STORAGE_KEY)
    if (raw) collapsedFilters = JSON.parse(raw) || {}
  } catch (e) { }
  $effect(() => {
    try { localStorage.setItem(COLLAPSE_STORAGE_KEY, JSON.stringify(collapsedFilters)) } catch (e) { }
  })
  function toggleFilterGroup(key: string) {
    collapsedFilters = { ...collapsedFilters, [key]: !isCollapsed(key) }
  }
  function isCollapsed(key: string): boolean {
    return collapsedFilters[key] ?? (key === 'advanced' || key === 'dependency')
  }
  // svelte-ignore state_referenced_locally
  let packFilterId = $state(packContext?.id ?? '')
  // svelte-ignore state_referenced_locally
  let pickMode = $state<'packs' | 'servers'>(serverContext ? 'servers' : 'packs')
  const hasTargetServers = $derived(serversForTab(servers, activeType).length > 0)
  let selectedCategories = $state<BrowserCategory[]>([])
  let categories = $state<BrowserCategory[]>([])
  let excludedCategories = $state<BrowserCategory[]>([])
  let includedDisclosures = $state<string[]>([])
  let excludedDisclosures = $state<string[]>([])
  let dependencyDraft = $state('')
  let dependencies = $state<{ id: string; name: string; kinds: string[] }[]>([])
  let dependencyHits = $state<BrowserEntry[]>([])
  let dependencySearchLoading = $state(false)
  const dependencyKinds = ['required', 'optional', 'embedded']
  let resolvingDependency = $state(false)
  const disclosureOptions = ['ai_content', 'ai_content_code', 'ai_content_assets', 'ai_content_text', 'ai_functionality', 'advertisements', 'epilepsy_triggers', 'system_interactions', 'telemetry', 'telemetry_opt_in', 'telemetry_opt_out', 'telemetry_always_active', 'paid_features', 'archived']
  const relatedTypes: Record<string, string[]> = { mod: ['plugin', 'datapack'], plugin: ['mod', 'datapack'], datapack: ['mod', 'plugin'] }
  const selectedMRCategoryGroups = $derived.by(() => {
    const groups = new Map<string, string[]>()
    for (const cat of selectedCategories) {
      if (cat.source !== 'modrinth') continue
      const key = normalizeCategoryHeader(cat.header) === 'resolutions' ? 'resolutions' : cat.name
      const group = groups.get(key) ?? []
      group.push(cat.name)
      groups.set(key, group)
    }
    return Array.from(groups.values())
  })
  const selectedCFCategoryIds = $derived(
    selectedCategories.filter(c => c.source === 'curseforge' && c.cfId > 0).map(c => c.cfId).join(',')
  )

  let results = $state<BrowserSearchResult>({ modrinth: [], curseforge: [], cfDisabled: false, totalHits: 0, hasMore: false })
  let searchingModrinth = $state(false)
  let searchingCurseForge = $state(false)
  const hasAnyResult = $derived((results.modrinth?.length ?? 0) > 0 || (results.curseforge?.length ?? 0) > 0)
  const searching = $derived((searchingModrinth || searchingCurseForge) && !hasAnyResult)
  let searched = $state(false)
  let pageSize = $state(30)
  const pageSizes = [5, 10, 15, 20, 30, 50, 100]
  const effectivePageSize = $derived(sourceFilter === 'modrinth' ? pageSize : Math.min(pageSize, 50))
  const SEARCH_TIMEOUT_MS = 45000
  let offset = $state(0)
  let currentPage = $state(1)
  const totalPages = $derived.by(() => {
    const useMr = sourceFilter !== 'curseforge'
    const useCf = sourceFilter !== 'modrinth'
    const hits = Math.max(useMr ? results.totalHits : 0, useCf ? (results.cfTotalHits ?? 0) : 0)
    const hasMore = (useMr && results.hasMore) || (useCf && results.cfHasMore)
    return Math.max(currentPage + (hasMore ? 1 : 0), Math.ceil(hits / effectivePageSize))
  })

  let installedMap = $state<Record<string, BrowserInstalledItem>>({})
  let installedMapLoading = $state(false)
  let installProgress = $state<Record<string, number>>({})
  let quickInstalling = $state<Record<string, boolean>>({})
  let packPickDialog = $state<{ entry: BrowserEntry; packs: BrowserCompatiblePack[]; versions: BrowserVersionView[]; loading: boolean; install?: { targetId: string; progress?: BrowserProgress }; selectedVersionId: string; serverCompat: BrowserServerCompat | null; serverChecking: boolean } | null>(null)
  let packPickFilter = $state('')
  let packPickTab = $state<'packs' | 'servers'>('packs')
  const collectionServers = $derived(
    servers.filter((s: BrowserServer) => serversForTab([s], 'mod').length > 0 || serversForTab([s], 'plugin').length > 0)
  )
  const packPickType = $derived(
    activeType === 'plugin' || activeType === 'mod' ? activeType : (packPickDialog?.entry.type ?? '')
  )
  const packPickServerKind = $derived(kindForTab(packPickType))
  const packPickServers = $derived(serversForTab(servers, packPickType).filter(server =>
    targetFitsCatalogFilters(server.mcVersion, loaderForServer(server.core, packPickServerKind ?? 'mods'), packPickType),
  ))
  const packOrderIndex = $derived.by(() => {
    const m = new Map<string, number>()
    packs.forEach((p: { id: string; name: string; mcVersion: string; loader: string; iconUrl?: string; icon?: string; color?: string }, i: number) => m.set(p.id, i))
    return m
  })
  const filteredPackPickPacks = $derived.by(() => {
    if (!packPickDialog) return []
    const q = packPickFilter.trim().toLowerCase()
    const list = packPickDialog.packs.filter(p => !p.whitelisted && (!q || p.name.toLowerCase().includes(q)))
    return list.slice().sort((a, b) => {
      const inst = Number(a.alreadyInstalled) - Number(b.alreadyInstalled)
      if (inst !== 0) return inst
      const ia = packOrderIndex.get(a.packId) ?? Number.MAX_SAFE_INTEGER
      const ib = packOrderIndex.get(b.packId) ?? Number.MAX_SAFE_INTEGER
      return ia - ib
    })
  })

  const packPickWhitelistedPacks = $derived.by(() => {
    if (!packPickDialog) return []
    const q = packPickFilter.trim().toLowerCase()
    const list = packPickDialog.packs.filter(p => p.whitelisted && (!q || p.name.toLowerCase().includes(q)))
    return list.slice().sort((a, b) => Number(a.alreadyInstalled) - Number(b.alreadyInstalled))
  })

  let modpackDialog = $state<{
    entry: BrowserEntry
    versions: BrowserVersionView[]
    loading: boolean
    selectedVersionId: string
    check: BrowserModpackInstallCheck | null
  } | null>(null)

   let worldDialog = $state<{
     entry: BrowserEntry
     packId: string
     packName: string
     worlds: string[]
     loading: boolean
     selectedWorlds: string[]
     versionId: string
   } | null>(null)
   let worldInstalling = $state(false)
   let worldGlobal = $state(false)

  let cbScrolled = $state(false)

  let cbW = $state(1200)

  let mcVersionEntries = $state<BrowserGameVersion[]>([])
  let versionsLoaded = $state(false)
  let showAllVersions = $state(false)

  const visibleVersions = $derived(
    (showAllVersions
      ? mcVersionEntries
      : mcVersionEntries.filter(v => v.versionType === 'release')
    )
  )

  const sortOptions = $derived([
    { id: 'featured', label: t('browser.sort.featured') },
    { id: 'relevance', label: t('browser.sort.relevance') },
    { id: 'downloads', label: t('browser.sort.downloads') },
    { id: 'follows', label: t('browser.sort.follows') },
    { id: 'newest', label: t('browser.sort.newest') },
    { id: 'updated', label: t('browser.sort.updated') },
  ].filter(option => sourceFilter !== 'curseforge' || option.id !== 'follows'))

  let loaderTags = $state<BrowserLoaderTag[]>([])
  let loadersLoaded = $state(false)

  const fallbackLoaderTags: BrowserLoaderTag[] = [
    { name: 'fabric', icon: '', types: ['mod', 'modpack'] },
    { name: 'forge', icon: '', types: ['mod', 'modpack'] },
    { name: 'neoforge', icon: '', types: ['mod', 'modpack'] },
    { name: 'quilt', icon: '', types: ['mod', 'modpack'] },
    { name: 'iris', icon: '', types: ['shader'] },
    { name: 'optifine', icon: '', types: ['shader'] },
    { name: 'vanilla', icon: '', types: ['mod', 'shader', 'datapack'] },
    { name: 'paper', icon: '', types: ['plugin'] },
    { name: 'purpur', icon: '', types: ['plugin'] },
    { name: 'velocity', icon: '', types: ['plugin'] },
  ]

  // Локальна іконка за ім'ям лоадера; невідомі — загальний плуг-стиль.
  function loaderIcon(name: string) {
    if (name === 'paper' || name === 'purpur' || name === 'velocity') return CORE_META[name]?.icon ?? null
    return loaderImgFor(name) ?? null
  }

  function capitalizeLoader(name: string) {
    if (name === 'optifine') return 'OptiFine'
    if (name === 'neoforge') return 'NeoForge'
    return name.charAt(0).toUpperCase() + name.slice(1)
  }

  function curseForgeSupportsFilterLoader(name: string) {
    if (activeType === 'plugin') return ['paper', 'purpur', 'spigot', 'bukkit'].includes(name)
    return ['fabric', 'forge', 'neoforge', 'quilt'].includes(name)
  }

  const loaders = $derived.by(() => {
    const tags = loaderTags.length ? loaderTags : fallbackLoaderTags
    const priority = ['fabric', 'forge', 'neoforge', 'quilt', 'paper', 'purpur', 'velocity', 'spigot', 'bukkit', 'iris', 'optifine']
    const relevant = tags
      .filter(l => l.types.includes(activeType) && (sourceFilter !== 'curseforge' || curseForgeSupportsFilterLoader(l.name)))
      .map(l => ({
        id: l.name,
        label: capitalizeLoader(l.name),
        icon: loaderIcon(l.name),
      }))
      .sort((a, b) => {
        const pa = priority.indexOf(a.id)
        const pb = priority.indexOf(b.id)
        return (pa === -1 ? 99 : pa) - (pb === -1 ? 99 : pb) || a.label.localeCompare(b.label)
      })
    return [{ id: '', label: t('browser.loader.all'), icon: null }, ...relevant]
  })
  $effect(() => {
    void activeType
    const valid = new Set(loaders.map(l => l.id))
    if (selectedLoaders.some(loader => !valid.has(loader))) selectedLoaders = selectedLoaders.filter(loader => valid.has(loader))
    if (excludedLoaders.some(loader => !valid.has(loader))) excludedLoaders = excludedLoaders.filter(loader => valid.has(loader))
  })

  const activePack = $derived(
    serverContext
      ? { id: serverContext.id, name: serverContext.name, mcVersion: serverContext.mcVersion, loader: serverContext.loader, isServer: true }
      : packFilterId ? (packs.find((p: { id: string }) => p.id === packFilterId) ?? null) : null
  )

  const filteredPackPicker = $derived.by(() => {
    if (!packPicker) return null
    if (activeType !== 'mod') return packPicker
    const excludedLoaders = new Set(['', 'vanilla', 'datapack'])
    const filteredRowById = new Map<string, any>()
    const filteredFolderById = new Map<string, any>()
    const allowedPackIds = new Set<string>()
    for (const [id, row] of packPicker.rowById) {
      const loader = (row.loader ?? '').toLowerCase()
      if (!excludedLoaders.has(loader)) {
        filteredRowById.set(id, row)
        allowedPackIds.add(id)
      }
    }
    for (const [id, folder] of packPicker.folderById) {
      const packIds = folder.packIds.filter((pid: string) => allowedPackIds.has(pid))
      if (packIds.length > 0) {
        filteredFolderById.set(id, { ...folder, packIds })
      }
    }
    const filteredItems = packPicker.items.filter((it: PackPickerItem) =>
      it.kind === 'folder' ? filteredFolderById.has(it.id) : filteredRowById.has(it.id)
    )
    return { items: filteredItems, rowById: filteredRowById, folderById: filteredFolderById }
  })

  const searchVersion = $derived(
    activePack && activeType !== 'modpack' ? activePack.mcVersion : selectedGameVersions.join(',')
  )
  const searchLoader = $derived(
    activePack && activeType !== 'modpack' ? (activeType === 'shader' ? '' : activePack.loader) : selectedLoaders.join(',')
  )
  const searchPackID = $derived(
    activePack && activeType !== 'modpack' ? activePack.id : ''
  )

  const serverTargetMods = $derived(!!serverContext && activeType === 'mod')
  const mrOnlyFilters = $derived(sort === 'follows' || dependencies.length > 0 || includedDisclosures.length > 0 || excludedDisclosures.length > 0 ||
    excludedCategories.length > 0 || excludedTypes.length > 0 || (!activePack && excludedLoaders.length > 0) ||
    ((!activePack || activeType === 'modpack') && (selectedGameVersions.length > 4 || selectedLoaders.length > 5 ||
      selectedLoaders.some(loader => !curseForgeSupportsFilterLoader(loader)))) ||
    openSourceOnly || closedSource || (!serverTargetMods && (envClient || envServer)))
  const searchEnvClient = $derived(serverTargetMods ? false : envClient)
  const searchEnvServer = $derived(serverTargetMods ? true : envServer)

  let lastCtxId = ''
  $effect(() => {
    const ctxId = packContext?.id ?? ''
    if (ctxId && ctxId !== lastCtxId) {
      lastCtxId = ctxId
      const pt = packContext?.projectType ?? ''
      const want = ['mod', 'resourcepack', 'shader', 'datapack'].includes(pt) ? pt : 'mod'
      if (activeType !== want) activeType = want
      setPackFilter(ctxId)
    }
  })

  $effect(() => {
    if (serverContext) pickMode = 'servers'
  })
  $effect(() => {
    if (activeType === 'plugin' && pickMode !== 'servers') pickMode = 'servers'
  })
  $effect(() => {
    if (activeType !== 'plugin' && !hasTargetServers && pickMode === 'servers') pickMode = 'packs'
  })

  let lastServerCtxId = ''
  $effect(() => {
    const ctxId = serverContext?.id ?? ''
    if (ctxId && ctxId !== lastServerCtxId) {
      lastServerCtxId = ctxId
      const want = serverContext?.kind === 'plugins' ? 'plugin' : 'mod'
      if (activeType !== want) activeType = want
      offset = 0
      currentPage = 1
      installedMap = {}
      searched = false
      doSearch(1)
      loadInstalledMap()
    }
  })

  $effect(() => {
    if (!visible) {
      packPickDialog = null
      modpackDialog = null
      worldDialog = null
    }
  })

  $effect(() => {
    if (activePack) {
      loadInstalledMap()
    }
  })

  async function loadInstalledMap() {
    const isServer = !!serverContext
    const filterId = isServer ? (activePack?.id ?? '') : packFilterId
    const request = ++installedMapRequest
    if (!filterId) { installedMap = {}; installedMapLoading = false; return }
    installedMapLoading = true
    try {
      const installed = isServer
        ? (await App.GetServerBrowserInstalledMap(filterId)) ?? {}
        : (await App.GetBrowserInstalledMap(filterId)) ?? {}
      if (request === installedMapRequest) installedMap = installed
    } catch (e) { console.error(e) } finally {
      if (request === installedMapRequest) installedMapLoading = false
    }
  }
  let installedMapRequest = 0

  // Завантаження категорій для активного типу (з іконками).
  async function loadCategories() {
    const type = activeType
    try {
      const list = (await App.GetBrowserCategories(type)) ?? []
      if (activeType === type) categories = list
    } catch (e) { console.error(e) }
  }

  async function loadMCVersions() {
    if (versionsLoaded) return
    versionsLoaded = true
    try {
      const list = await App.GetBrowserGameVersions()
      mcVersionEntries = (list ?? []).filter(v => v && v.id)
    } catch (e) { console.error(e) }
  }

  async function loadLoaders() {
    if (loadersLoaded) return
    loadersLoaded = true
    try {
      loaderTags = (await App.GetBrowserLoaders()) ?? []
    } catch (e) { console.error(e) }
  }

  let offProgress: (() => void) | null = null
  $effect(() => {
    if (!offProgress) {
      offProgress = on('browser:progress', (p: BrowserProgress) => {
        if (p && p.projectId) {
          installProgress[p.projectId] = p.percent ?? 0
          installProgress = { ...installProgress }
          const dialog = packPickDialog
          if (dialog?.install?.targetId === p.packId && entryKey(dialog.entry) === p.projectId) {
            dialog.install.progress = p
          }
        }
      })
    }
  })

  let offCompat: (() => void) | null = null
  $effect(() => {
    if (!offCompat) {
      offCompat = on('browser:compat', (ev: BrowserCompatEvent) => {
        if (!ev || !ev.projectId) return
        const applyTo = (list: BrowserEntry[]): { changed: boolean; next: BrowserEntry[] } => {
          const idx = list.findIndex(e => e.source === ev.source && entryKey(e) === ev.projectId)
          if (idx === -1) return { changed: false, next: list }
          if (!ev.compatible) {
            const next = list.slice()
            next.splice(idx, 1)
            return { changed: true, next }
          }
          const next = list.slice()
          next[idx] = { ...next[idx], compatibilityChecking: false, compatibilityUnconfirmed: false }
          return { changed: true, next }
        }
        const mr = applyTo(results.modrinth ?? [])
        const cf = applyTo(results.curseforge ?? [])
        if (mr.changed || cf.changed) {
          results = { ...results, modrinth: mr.next, curseforge: cf.next }
        }
      })
    }
  })

  let bookmarksInited = false
  $effect(() => {
    if (!bookmarksInited) {
      bookmarksInited = true
      loadBookmarkedKeys()
    }
  })

  let searchSeq = 0
  let lastSearchedQuery = $state('')
  let lastRecordedKey = ''
  // opts.record === false — пошук «на льоту» під час введення: проміжні запити («sod», «sodi»…) не повинні потрапляти в історію.
  type CurseForgeSearchCache = {
    key: string
    items: BrowserEntry[]
    seen: Set<string>
    offset: number
    done: boolean
    pending?: Promise<void>
    terms?: string[]
    disabled?: boolean
  }
  let curseForgeSearchCache: CurseForgeSearchCache | undefined
  let searchedInstalled = ''

  function installedSearchKey() {
    return JSON.stringify([[...hiddenProjectsFor('modrinth')].sort(), [...hiddenProjectsFor('curseforge')].sort()])
  }

  async function searchCurseForgePage(
    args: Parameters<typeof App.BrowserSearchCurseForge>, excluded: string[], server: boolean, seq: number,
  ): Promise<BrowserSearchResult> {
    const search = server ? App.BrowserSearchCurseForgeForServer : App.BrowserSearchCurseForge
    const [q, type, version, loader, category, order, limit, start, packId] = args
    if (!excluded.length) return search(...args)

    const key = JSON.stringify([q, type, version, loader, category, order, limit, packId, server, [...excluded].sort()])
    if (curseForgeSearchCache?.key !== key) {
      curseForgeSearchCache = { key, items: [], seen: new Set(excluded), offset: 0, done: false }
    }
    const cache = curseForgeSearchCache
    const end = start + limit
    const batchSize = 50
    const deadline = performance.now() + SEARCH_TIMEOUT_MS
    while (!cache.done && cache.items.length <= end && seq === searchSeq) {
      if (performance.now() >= deadline) throw new Error(t('browser.timeout'))
      cache.pending ??= search(q, type, version, loader, category, order, batchSize, cache.offset, packId).then(res => {
        if (res.cfError) throw new Error(res.cfError)
        cache.offset += batchSize
        cache.done = !res.cfHasMore
        cache.disabled = res.cfDisabled
        cache.terms = res.smartSearchTerms ?? cache.terms
        for (const item of res.curseforge ?? []) {
          const id = entryKey(item)
          if (cache.seen.has(id)) continue
          cache.seen.add(id)
          cache.items.push(item)
        }
      }).finally(() => { cache.pending = undefined })
      await cache.pending
    }
    return {
      modrinth: [], totalHits: 0, hasMore: false,
      curseforge: cache.items.slice(start, end),
      cfDisabled: !!cache.disabled, cfHasMore: cache.items.length > end,
      cfTotalHits: cache.done ? cache.items.length : 0, smartSearchTerms: cache.terms,
    }
  }

  async function doSearch(page: number = 1, opts: { record?: boolean } = {}) {
    const seq = ++searchSeq
    searchedInstalled = hideInstalled ? installedSearchKey() : ''
    currentPage = page
    offset = (page - 1) * effectivePageSize
    searched = true
    const q = query.trim()
    lastSearchedQuery = q
    const isFreshQuerySearch = page === 1 && q !== '' && opts.record !== false

    const filterByCategorySource = sourceFilter === 'all' && selectedCategories.length > 0 && !mrOnlyFilters
    const wantModrinth = sourceFilter !== 'curseforge' && (!filterByCategorySource || selectedMRCategoryGroups.length > 0)
    const wantCurseForge = sourceFilter !== 'modrinth' && !mrOnlyFilters &&
      (!filterByCategorySource || !!selectedCFCategoryIds)

    searchingModrinth = wantModrinth
    searchingCurseForge = wantCurseForge
	    results = {
	      modrinth: [], curseforge: [], cfDisabled: false,
	      totalHits: 0, hasMore: false,
	    }

    let modrinthCount = 0
    let curseforgeCount = 0

    const modrinthPromise = !wantModrinth ? null :
      withCallTimeout(App.BrowserSearchModrinthFiltered(
        query.trim(), activeType,
        searchVersion, searchLoader,
        sort,
        searchEnvClient, searchEnvServer, openSourceOnly,
        effectivePageSize, offset,
        searchPackID,
        {
          categoryGroups: selectedMRCategoryGroups,
          excludedCategories: excludedCategories.map(c => c.name),
          includedDisclosures,
          excludedDisclosures,
          dependencies: dependencies.map(({ id, kinds }) => ({ id, kinds })),
          excludedLoaders: activePack ? [] : excludedLoaders,
          excludedTypes,
          excludedProjects: hideInstalled ? hiddenProjectsFor('modrinth') : [],
          closedSource,
        },
      ), SEARCH_TIMEOUT_MS, t('browser.timeout')).then((res) => {
        if (seq !== searchSeq) return
        modrinthCount = res?.modrinth?.length ?? 0
        results = {
          ...results,
          modrinth: res?.modrinth ?? [],
          modrinthError: res?.modrinthError,
          totalHits: res?.totalHits ?? results.totalHits,
          hasMore: res?.hasMore ?? results.hasMore,
          smartSearchTerms: res?.smartSearchTerms?.length ? res.smartSearchTerms : results.smartSearchTerms,
        }
      }).catch((e: any) => {
        if (seq !== searchSeq) return
        results = { ...results, modrinthError: String(e) }
      }).finally(() => {
        if (seq === searchSeq) searchingModrinth = false
      })

    const curseforgePromise = !wantCurseForge ? null :
      withCallTimeout(searchCurseForgePage([
        query.trim(), activeType,
        searchVersion, searchLoader,
        selectedCFCategoryIds, sort,
        effectivePageSize, offset,
        searchPackID,
      ], hideInstalled ? hiddenProjectsFor('curseforge') : [], serverTargetMods, seq), SEARCH_TIMEOUT_MS, t('browser.timeout')).then((res) => {
        if (seq !== searchSeq) return
        curseforgeCount = res?.curseforge?.length ?? 0
        results = {
          ...results,
          curseforge: res?.curseforge ?? [],
          cfTotalHits: res?.cfTotalHits ?? 0,
          cfHasMore: res?.cfHasMore ?? false,
          cfDisabled: res?.cfDisabled ?? false,
          cfError: res?.cfError,
          smartSearchTerms: res?.smartSearchTerms?.length ? res.smartSearchTerms : results.smartSearchTerms,
        }
      }).catch((e: any) => {
        if (seq !== searchSeq) return
        results = { ...results, curseforge: [], cfError: String(e) }
      }).finally(() => {
        if (seq === searchSeq) searchingCurseForge = false
      })

    if (isFreshQuerySearch) {
      Promise.allSettled([modrinthPromise, curseforgePromise]).then(() => {
        if (seq !== searchSeq) return
        pushSearchHistory(q, modrinthCount + curseforgeCount)
      })
    }
  }

  // Запис запиту в історію («останні, що дали результат»).
  function pushSearchHistory(q: string, total: number) {
    if (!q || total <= 0) return
    lastRecordedKey = activeType + '|' + q.toLowerCase()
    App.AddSearchHistory(q, activeType, total).catch((e: any) => console.error(e))
    const qLower = q.toLowerCase()
    searchHistory = [
      { query: q, projectType: activeType, resultCount: total, searchedAt: new Date().toISOString() },
      ...searchHistory.filter(h => !(h.query.toLowerCase() === qLower && h.projectType === activeType)),
    ]
    searchHistoryLoaded = true
  }

  // Запит, що йшов «на льоту», потрапляє в історію, коли людина закінчила вводити: пішла з поля пошуку або відкрила проєкт.
  function commitSearchToHistory() {
    const q = query.trim()
    if (!q || q !== lastSearchedQuery) return
    if (lastRecordedKey === activeType + '|' + q.toLowerCase()) return
    if (searchingModrinth || searchingCurseForge) return
    pushSearchHistory(q, (results.modrinth?.length ?? 0) + (results.curseforge?.length ?? 0))
  }

  const LIVE_SEARCH_DELAY_MS = 450
  let liveSearchTimer: ReturnType<typeof setTimeout> | null = null
  function cancelLiveSearch() {
    if (liveSearchTimer) { clearTimeout(liveSearchTimer); liveSearchTimer = null }
  }
  function onQueryInput() {
    cancelLiveSearch()
    liveSearchTimer = setTimeout(() => {
      liveSearchTimer = null
      if (query.trim() === lastSearchedQuery || browserProjectLink(query.trim())) return
      doSearch(1, { record: false })
    }, LIVE_SEARCH_DELAY_MS)
  }
  $effect(() => () => cancelLiveSearch())

  // Перехід між сторінками (кнопки зверху і знизу списку) замість «Показати ще» — кожна сторінка замінює попередню видачу, а не.
  function goToPage(page: number) {
    if (page < 1 || page === currentPage || searchingModrinth || searchingCurseForge) return
    doSearch(page)
    document.querySelector('.cb-wrap .cb-main')?.scrollTo({ top: 0 })
  }

  let tabsEl = $state<HTMLElement | null>(null)
  let ind = $state({ x: 0, w: 0, c: '', saved: false, anim: false })
  function measureTabInd() {
    const el = tabsEl?.querySelector<HTMLElement>('.cb-tab.active')
    if (!el) { ind = { ...ind, w: 0 }; return }
    const c = getComputedStyle(el).getPropertyValue('--tb-c').trim()
    const first = ind.w === 0 && !ind.anim
    ind = { x: el.offsetLeft, w: el.offsetWidth, c, saved: el.classList.contains('cb-tab-saved'), anim: ind.anim }
    if (first) requestAnimationFrame(() => { ind = { ...ind, anim: true } })
  }
  $effect(() => {
    void viewMode; void activeType; void contentTypes.length
    tick().then(measureTabInd)
  })
  let tabLevel = $state(0)
  let fitRun = 0
  async function fitTabs() {
    const run = ++fitRun
    tabLevel = 0
    await tick()
    while (tabsEl && run === fitRun && tabLevel < 2 && tabsEl.scrollWidth > tabsEl.clientWidth + 1) {
      tabLevel++
      await tick()
    }
    if (run === fitRun) measureTabInd()
  }
  $effect(() => {
    if (!tabsEl) return
    let lastW = -1
    const ro = new ResizeObserver(() => {
      if (tabsEl && tabsEl.clientWidth !== lastW) { lastW = tabsEl.clientWidth; fitTabs() } else measureTabInd()
    })
    ro.observe(tabsEl)
    document.fonts?.ready.then(() => fitTabs())
    return () => ro.disconnect()
  })
  $effect(() => { void contentTypes.length; void viewMode; tick().then(fitTabs) })

  // Перемикання типу контенту (таби зверху і чіпи в сайдбарі — одна логіка).
  function selectContentType(id: string) {
    backToSearch()
    if (activeType !== id) {
      selectedCategories = []
      excludedCategories = []
      selectedLoaders = []
      excludedLoaders = []
      excludedTypes = []
      dependencies = []
      dependencyDraft = ''
    }
    activeType = id
    if (id === 'mod' && packFilterId) {
      const loader = (packs.find((p: { id: string; loader?: string }) => p.id === packFilterId)?.loader ?? '').toLowerCase()
      if (['', 'vanilla', 'datapack'].includes(loader)) {
        packFilterId = ''
      }
    }
    if (serverContext) {
      const want = kindForTab(id)
      if (!want) {
        onClearServerContext?.()
        pickMode = 'packs'
      } else if (serverContext.kind !== want) {
        const srv = servers.find((x: BrowserServer) => x.id === serverContext.id)
        if (srv && serversForTab([srv], id).length > 0) {
          onPickServer?.(serverContext.id, want)
        } else {
          onClearServerContext?.()
        }
      }
    }
  }

  // Обробники нового сайдбара (кожна зміна фільтра одразу оновлює пошук).
  function pickGameVersions(values: string[]) { selectedGameVersions = values; doSearch(1) }
  function toggleValue(values: string[], id: string) {
    return values.includes(id) ? values.filter(value => value !== id) : [...values, id]
  }
  function pickLoader(id: string, exclude = false) {
    if (exclude) {
      excludedLoaders = toggleValue(excludedLoaders, id)
      selectedLoaders = selectedLoaders.filter(loader => loader !== id)
    } else {
      if (sourceFilter === 'curseforge' && !selectedLoaders.includes(id) && selectedLoaders.length >= 5) return
      selectedLoaders = toggleValue(selectedLoaders, id)
      excludedLoaders = excludedLoaders.filter(loader => loader !== id)
    }
    doSearch(1)
  }
  function pickSource(v: string) {
    const previous = sourceFilter
    sourceFilter = v
    if (v !== 'all') selectedCategories = selectedCategories.filter(c => c.source === v)
    if (v === 'curseforge') resetModrinthFilters()
    else if (previous === 'curseforge') loadAdvancedPrefs()
    doSearch(1)
  }
  function resetModrinthFilters() {
    envClient = false
    envServer = false
    openSourceOnly = false
    closedSource = false
    excludedCategories = []
    excludedLoaders = []
    excludedTypes = []
    includedDisclosures = []
    excludedDisclosures = []
    dependencies = []
    dependencyDraft = ''
    selectedGameVersions = selectedGameVersions.slice(0, 4)
    selectedLoaders = selectedLoaders.filter(curseForgeSupportsFilterLoader).slice(0, 5)
    if (sort === 'follows') sort = 'featured'
  }
  function toggleEnv(which: 'client' | 'server') {
    if (which === 'client') envClient = !envClient; else envServer = !envServer
    doSearch(1)
  }
  function toggleOpenSource() { openSourceOnly = !openSourceOnly; closedSource = false; doSearch(1) }
  function toggleClosedSource() { closedSource = !closedSource; openSourceOnly = false; doSearch(1) }
  const gameVersionOptions = $derived.by(() => {
    const opts = visibleVersions.map(v => ({ value: v.id, label: v.id }))
    for (const version of selectedGameVersions) {
      if (!opts.some(o => o.value === version)) opts.unshift({ value: version, label: version })
    }
    return opts
  })

  // Видно, що саме застосовано, навіть коли панель фільтрів закрита (у вузькому вікні вона висувна), і кожен фільтр знімається одним кліком.
  type FilterChip = { key: string; label: string; icon?: string; img?: string; onRemove: () => void }
  const activeFilterChips = $derived.by((): FilterChip[] => {
    const chips: FilterChip[] = []
    if (sourceFilter === 'modrinth' || sourceFilter === 'curseforge') {
      chips.push({
        key: 'source',
        label: sourceFilter === 'curseforge' ? 'CurseForge' : 'Modrinth',
        img: sourceFilter === 'curseforge' ? curseforgeIcon : modrinthIcon,
        onRemove: () => pickSource('all'),
      })
    }
    if (!activePack || activeType === 'modpack') {
      for (const version of selectedGameVersions) {
        chips.push({ key: 'version:' + version, label: version, icon: 'ti-cube', onRemove: () => pickGameVersions(toggleValue(selectedGameVersions, version)) })
      }
    }
    if (!activePack && !packContext) {
      for (const loader of selectedLoaders) {
        const option = loaders.find(item => item.id === loader)
        chips.push({ key: 'loader:' + loader, label: option?.label ?? capitalizeLoader(loader), img: option?.icon ?? undefined, icon: 'ti-apps', onRemove: () => pickLoader(loader) })
      }
      for (const loader of excludedLoaders) {
        chips.push({ key: 'exclude-loader:' + loader, label: t('browser.advanced.excludeCategory', { name: capitalizeLoader(loader) }), icon: 'ti-minus', onRemove: () => pickLoader(loader, true) })
      }
    }
    if (sourceFilter !== 'curseforge' && !serverTargetMods) {
      if (envClient) chips.push({ key: 'env-client', label: t('browser.environment.client'), icon: 'ti-device-desktop', onRemove: () => toggleEnv('client') })
      if (envServer) chips.push({ key: 'env-server', label: t('browser.environment.server'), icon: 'ti-server', onRemove: () => toggleEnv('server') })
    }
    if (openSourceOnly) chips.push({ key: 'open-source', label: t('browser.license.openSource'), icon: 'ti-code', onRemove: toggleOpenSource })
    if (closedSource) chips.push({ key: 'closed-source', label: t('browser.catalog.closedSource'), icon: 'ti-lock', onRemove: toggleClosedSource })
    for (const c of selectedCategories) {
      if (mrOnlyFilters && c.source === 'curseforge') continue
      chips.push({ key: 'cat:' + c.source + ':' + c.name, label: tagLabel(c.name), onRemove: () => { toggleCategory(c); doSearch(1) } })
    }
    for (const c of excludedCategories) {
      chips.push({ key: 'exclude:' + c.name, label: t('browser.advanced.excludeCategory', { name: tagLabel(c.name) }), icon: 'ti-minus', onRemove: () => toggleExcludedCategory(c) })
    }
    for (const d of includedDisclosures) {
      chips.push({ key: 'include-disclosure:' + d, label: t('browser.advanced.' + d), icon: 'ti-plus', onRemove: () => toggleDisclosure(d, 'include') })
    }
    for (const d of excludedDisclosures) {
      chips.push({ key: 'exclude-disclosure:' + d, label: t('browser.advanced.excludeCategory', { name: t('browser.advanced.' + d) }), icon: 'ti-minus', onRemove: () => toggleDisclosure(d, 'exclude') })
    }
    for (const dep of dependencies) chips.push({
      key: 'dependency:' + dep.id, label: dep.name, icon: 'ti-puzzle',
      onRemove: () => removeDependency(dep.id),
    })
    for (const kind of excludedTypes) chips.push({
      key: 'exclude-type:' + kind, label: t('browser.advanced.excludeCategory', { name: t('browser.type.' + kind) }),
      icon: 'ti-minus', onRemove: () => toggleExcludedType(kind),
    })
    return chips
  })
  // Скидає лише фільтри (текст запиту й вибрана збірка лишаються).
  function clearFilterChips() {
    selectedGameVersions = []
    selectedLoaders = []
    excludedLoaders = []
    excludedTypes = []
    selectedCategories = []
    excludedCategories = []
    includedDisclosures = []
    excludedDisclosures = []
    dependencies = []
    dependencyDraft = ''
    envClient = false
    envServer = false
    openSourceOnly = false
    closedSource = false
    sourceFilter = 'all'
    doSearch(1)
  }
  $effect(() => {
    if (!filtersOpen) return
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') filtersOpen = false }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  })

  function resetFilters() {
    query = ''
    selectedGameVersions = []
    selectedLoaders = []
    excludedLoaders = []
    excludedTypes = []
    sort = 'featured'
    selectedCategories = []
    excludedCategories = []
    includedDisclosures = []
    excludedDisclosures = []
    dependencies = []
    dependencyDraft = ''
    envClient = false
    envServer = false
    openSourceOnly = false
    closedSource = false
    if (serverContext) onClearServerContext?.()
    pickMode = 'packs'
    packFilterId = ''
    installedMap = {}
    offset = 0
    currentPage = 1
    results = { modrinth: [], curseforge: [], cfDisabled: false, totalHits: 0, hasMore: false }
    searched = false
    collapsedFilters = {}
  }

  // setPackFilter — єдина точка зміни фільтра збірки: скидає все, що успадковане/залежне від попередньої збірки.
  function setPackFilter(id: string) {
    if (serverContext) onClearServerContext?.()
    packFilterId = id
    offset = 0
    currentPage = 1
    installedMap = {}
    searched = false
    doSearch(1)
    loadInstalledMap()
  }


  function entryKey(entry: BrowserEntry): string {
    return entry.projectId || entry.id
  }

  // Стан кнопки на картці, коли обрано фільтр збірки: none → нічого не встановлено: «Встановити» update → у збірці вже є цей мод.
  function packButtonState(entry: BrowserEntry): 'none' | 'update' {
    if (!activePack) return 'none'
    return installedMap[entryKey(entry)] ? 'update' : 'none'
  }

  let selectedProjects = $state.raw(new Map<string, BrowserEntry>())
  let batchMode = $state(false)
  let batchRunning = $state(false)
  let batchDone = $state(0)
  let hideInstalled = $state(false)
  let installedModpacks = $state<Record<string, string[]>>({})
  let hideSelected = $state(false)
  const canSelectProjects = $derived(!!activePack && ['mod', 'plugin', 'resourcepack', 'shader'].includes(activeType))
  const canHideInstalled = $derived(activeType === 'modpack' || Boolean(activePack))

  function hiddenProjectsFor(source: string): string[] {
    if (activeType === 'modpack') return installedModpacks[source] ?? []
    if (!activePack) return []
    return Object.entries(installedMap).filter(([, item]) => item.source === source).map(([id]) => id)
  }

  async function toggleHideInstalled() {
    if (hideInstalled && activeType === 'modpack') {
      try { installedModpacks = (await App.GetInstalledBrowserModpacks()) ?? {} }
      catch (error) {
        hideInstalled = false
        toast(t('error.withMessage', { message: String(error) }), 'error')
      }
    }
    if (!hideInstalled) curseForgeSearchCache = undefined
    doSearch(1, { record: false })
  }

  $effect(() => {
    if (!visible || !hideInstalled || viewMode !== 'search') return
    if (activeType === 'modpack') {
      App.GetInstalledBrowserModpacks().then(packs => { installedModpacks = packs ?? {} }).catch(() => {})
    } else if (activePack) {
      untrack(() => { void loadInstalledMap() })
    }
  })
  $effect(() => {
    if (!visible || !hideInstalled || !searched || viewMode !== 'search') return
    const key = installedSearchKey()
    if (key !== searchedInstalled) untrack(() => { void doSearch(1, { record: false }) })
  })
  let selectedTarget = ''
  $effect(() => {
    const key = (serverContext ? 'server' : 'pack') + '|' + (activePack?.id ?? '') + '|' + activeType
    if (key === selectedTarget) return
    selectedTarget = key
    selectedProjects = new Map()
    batchMode = false
    hideInstalled = false
    hideSelected = false
  })

  function toggleBatchMode() {
    batchMode = !batchMode
    if (!batchMode) {
      selectedProjects = new Map()
      hideSelected = false
    }
  }

  function toggleBatchProject(item: BrowserEntry) {
    const key = item.source + '|' + entryKey(item)
    const next = new Map(selectedProjects)
    if (next.has(key)) next.delete(key)
    else next.set(key, item)
    selectedProjects = next
  }

  async function installSelectedProjects() {
    const target = activePack
    if (!target || batchRunning || selectedProjects.size === 0) return
    const targetKey = selectedTarget
    const server = !!serverContext
    const serverKind = kindForTab(activeType)
    const pending = [...selectedProjects]
    const filters = catalogInstallFilters()
    if (!(await confirmDialog(t('browser.batch.install', { count: pending.length }), target.name, {
      confirmLabel: t('browser.install'), cancelLabel: t('browser.installConfirm.cancel'),
    })) || targetKey !== selectedTarget) return
    batchRunning = true
    batchDone = 0
    const failed = new Map<string, BrowserEntry>()
    try {
      for (const [key, item] of pending) {
        if (!(await installQuick(target.id, item, false, '', server, true, serverKind, { ...target, filters }))) failed.set(key, item)
        batchDone++
      }
      if (selectedTarget === targetKey) {
        await loadInstalledMap()
        if (selectedTarget === targetKey) {
          for (const [key, item] of failed) {
            if (isInstalled(item)) failed.delete(key)
          }
          selectedProjects = failed
        }
      }
      const count = pending.length - failed.size
      if (failed.size > 0) toast(t('browser.batch.partial', { count, failed: failed.size }), 'error')
      else toast(t('browser.batch.complete', { count }), 'success')
    } finally {
      batchRunning = false
    }
  }

  // Клік по кнопці на картці (не по картці загалом): - є фільтр збірки → підтвердити (install/update) і встановити одразу в неї.
  async function quickInstallClick(e: MouseEvent, entry: BrowserEntry) {
    e.stopPropagation()
    if (entry.type === 'modpack') {
      await openModpackDialog(entry)
      return
    }
    if (entry.type === 'datapack') {
      if (activePack) {
        await openCatalogWorldDialog(activePack, entry)
        return
      }
      await openPackPickDialog(entry)
      return
    }
    if (activePack) {
      const target = activePack
      const server = !!serverContext
      const serverKind = kindForTab(activeType)
      const key = entryKey(entry)
      const installed = installedMap[key]?.source === entry.source ? installedMap[key] : undefined
      try {
        const version = await resolveCatalogVersion(entry, { ...target, packId: server ? '' : target.id, filters: catalogInstallFilters() })
        if (target.id !== activePack?.id) return
        const ok = await confirmInstallOrUpdate(entry.name, version, installed)
        if (ok && target.id === activePack?.id) await installQuick(target.id, entry, !!installed, version.id, server, false, serverKind)
      } catch (error) {
        toast(t('error.withMessage', { message: String(error) }), 'error')
      }
      return
    }
    await openPackPickDialog(entry)
  }

  function catalogInstallFilters() {
    if (viewMode !== 'search' || activePack) return { games: [], loaders: [], excludedLoaders: [] }
    return { games: [...selectedGameVersions], loaders: [...selectedLoaders], excludedLoaders: [...excludedLoaders] }
  }

  function targetFitsCatalogFilters(mcVersion: string, loader: string, type: string): boolean {
    const { games, loaders, excludedLoaders } = catalogInstallFilters()
    return (!games.length || games.includes(mcVersion)) &&
      (!kindForTab(type) || ((!loaders.length || loaders.includes(loader)) && !excludedLoaders.includes(loader)))
  }

  type CatalogInstallTarget = { packId?: string; mcVersion: string; loader: string; filters: ReturnType<typeof catalogInstallFilters> }

  async function resolveCatalogVersion(entry: BrowserEntry, target: CatalogInstallTarget): Promise<BrowserVersionView> {
    const { games, loaders, excludedLoaders } = target.filters
    const version = await App.GetBrowserCatalogVersion(entry.source, entryKey(entry), entry.type,
      target.packId ?? '', target.mcVersion, target.loader, games, loaders, excludedLoaders)
    if (!version) throw new Error(t('browser.catalog.noMatchingVersion', { name: entry.name }))
    return version
  }

  async function openCatalogWorldDialog(
    target: { id: string; name: string; mcVersion: string; loader: string }, entry: BrowserEntry, versionId = '',
  ) {
    try {
      const version = versionId || (await resolveCatalogVersion(entry, { ...target, packId: target.id, filters: catalogInstallFilters() })).id
      await openWorldDialog(target.id, target.name, entry, version)
    } catch (error) {
      toast(t('error.withMessage', { message: String(error) }), 'error')
    }
  }

  // Відкриває модалку вибору світів для датапака (світи цієї збірки).
  async function openWorldDialog(packId: string, packName: string, entry: BrowserEntry, versionId = '') {
    worldGlobal = false
    worldDialog = { entry, packId, packName, worlds: [], loading: true, selectedWorlds: [], versionId }
    try {
      const worlds = (await App.ListInstanceWorlds(packId)) ?? []
      if (worldDialog && worldDialog.packId === packId) {
        worldDialog.worlds = worlds
      }
    } catch (e: any) {
      if (worldDialog && worldDialog.packId === packId) worldDialog.worlds = []
      toast(t('error.withMessage', { message: e }), 'error')
    } finally {
      if (worldDialog && worldDialog.packId === packId) worldDialog.loading = false
    }
  }

  function toggleWorld(w: string) {
    if (!worldDialog) return
    worldDialog.selectedWorlds = worldDialog.selectedWorlds.includes(w)
      ? worldDialog.selectedWorlds.filter(x => x !== w)
      : [...worldDialog.selectedWorlds, w]
  }

  function selectAllWorlds(on: boolean) {
    if (!worldDialog) return
    worldDialog.selectedWorlds = on ? [...worldDialog.worlds] : []
  }

  async function installDatapackToWorlds() {
    const d = worldDialog
    if (!d || (!d.selectedWorlds.length && !worldGlobal) || worldInstalling) return
    worldInstalling = true
    try {
      if (worldGlobal) {
        await App.InstallBrowserContentVersion(d.packId, d.entry.source, entryKey(d.entry), d.versionId, 'datapacks', false)
      }
      if (d.selectedWorlds.length > 0) {
        const res = await App.InstallDatapackToWorlds(d.packId, d.selectedWorlds, d.entry.source, entryKey(d.entry), d.versionId)
        toast(res?.message || t('browser.installed'), 'success')
      } else {
        toast(t('browser.installed'), 'success')
      }
      worldDialog = null
      if (d.packId === packFilterId) await loadInstalledMap()
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    } finally {
      worldInstalling = false
    }
  }

  // Кнопка «Встановити» у packPickDialog: для датапака після вибору збірки одразу відкриваємо вибір світів цієї збірки.
  async function installToPickedServer(srv: BrowserServer) {
    const dialog = packPickDialog
    if (!dialog || dialog.install) return
    dialog.install = { targetId: `server:${srv.id}` }
    try {
      const kind = packPickServerKind ?? 'mods'
      const loader = loaderForServer(srv.core, kind)
      const installed = await installQuick(srv.id, dialog.entry, false, dialog.selectedVersionId, true, false,
        kind, { mcVersion: srv.mcVersion, loader, filters: catalogInstallFilters() })
      if (installed && packPickDialog === dialog) packPickDialog = null
    } finally {
      dialog.install = undefined
    }
  }

  async function installToPickedPack(packId: string) {
    const dialog = packPickDialog
    if (!dialog || dialog.install) return
    const versionId = dialog.selectedVersionId
    const p = dialog.packs.find(x => x.packId === packId)
    if (!p) return
    if (dialog.entry.type === 'datapack') {
      packPickDialog = null
      await openCatalogWorldDialog({ id: packId, name: p.name, mcVersion: p.mcVersion, loader: p.loader }, dialog.entry, versionId)
      return
    }
    dialog.install = { targetId: packId }
    try {
      const installed = await installQuick(packId, dialog.entry, false, versionId, false, false,
        undefined, { ...p, filters: catalogInstallFilters() })
      if (installed && packPickDialog === dialog) packPickDialog = null
    } finally {
      dialog.install = undefined
    }
  }

  // Модалка встановлення модпака (клік по кнопці на картці модпака): завантажує версії + перевірку «уже в Моїх збірках», показує.
  async function openModpackDialog(entry: BrowserEntry) {
    modpackDialog = { entry, versions: [], loading: true, selectedVersionId: '', check: null }
    const dialog = modpackDialog
    const wantedGames = viewMode === 'search' ? selectedGameVersions : []
    const wantedLoaders = viewMode === 'search' ? selectedLoaders : []
    const unwantedLoaders = viewMode === 'search' ? excludedLoaders : []
    try {
      const [versions, check] = await Promise.all([
        App.GetBrowserProjectVersions(entry.source, entryKey(entry), 'modpack', '', ''),
        App.CheckBrowserModpackInstalled(entry.source, entryKey(entry)),
      ])
      if (modpackDialog !== dialog) return
      const matches = (versions ?? []).filter(v =>
        (!wantedGames.length || (v.gameVersions ?? []).some(game => wantedGames.includes(game))) &&
        (!wantedLoaders.length || (v.loaders ?? []).some(loader => wantedLoaders.includes(loader))) &&
        !(v.loaders ?? []).some(loader => unwantedLoaders.includes(loader)),
      )
      dialog.versions = matches
      dialog.check = check || null
      const preferred = ['release', 'beta', 'alpha'].map(kind => matches.find(v => v.versionType === kind)).find(Boolean)
      dialog.selectedVersionId = (preferred ?? matches[0])?.id ?? ''
    } catch (e: any) {
      if (modpackDialog !== dialog) return
      toast(t('error.withMessage', { message: e }), 'error')
      modpackDialog = null
    } finally {
      if (modpackDialog === dialog) dialog.loading = false
    }
  }

  function modpackSelectedVersion(): BrowserVersionView | null {
    if (!modpackDialog) return null
    return modpackDialog.versions.find(v => v.id === modpackDialog!.selectedVersionId) ?? null
  }

  function modpackVersionLabel(v: BrowserVersionView): string {
    const mc = (v.gameVersions ?? []).join(', ')
    const ld = (v.loaders ?? [])[0] ?? ''
    return `${v.name || v.versionNumber}${mc ? ' · ' + mc : ''}${ld ? ' · ' + ld : ''}`
  }

  // «Встановити» модпак: створює картку «не завантажено» і качає архів.
  async function installModpack(entry: BrowserEntry, updateExisting: boolean) {
    const d = modpackDialog
    if (!d || !d.selectedVersionId) return
    d.loading = true
    try {
      const key = entryKey(entry)
      if (updateExisting && d.check?.existingPackId) {
        await App.UpdatePackFromSource(d.check.existingPackId, d.selectedVersionId)
        toast(t('browser.modpackDialog.updated', { name: d.check.existingPackName || entry.name }), 'success')
        modpackDialog = null
      } else {
        const force = !!d.check?.alreadyInstalled
        const created = await App.CreateBrowserModpack(entry.source, key, d.selectedVersionId, force)
        await App.DownloadBrowserModpack(created.id)
        toast(t('browser.project.installedAs', { name: entry.name }), 'success')
        modpackDialog = null
        onOpenPack?.(created.id)
        return
      }
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    } finally {
      if (modpackDialog) modpackDialog.loading = false
    }
  }

  // confirmInstallOrUpdate — модалка підтвердження перед встановленням/ оновленням мода з картки/сторінки.
  async function confirmInstallOrUpdate(
    name: string, version: BrowserVersionView, installed: BrowserInstalledItem | undefined,
  ): Promise<boolean> {
    if (!installed) {
      return confirmDialog(
        t('browser.installConfirm.installTitle', { name }), '',
        { confirmLabel: t('browser.installConfirm.installBtn'), cancelLabel: t('browser.installConfirm.cancel'), danger: false },
      )
    }
    const latestVersionNumber = version.versionNumber
    if (version.id === installed.versionId || (latestVersionNumber && latestVersionNumber === installed.versionNumber)) {
      toast(t('browser.installConfirm.alreadyUpToDate'), 'info')
      return false
    }
    return confirmDialog(
      t('browser.installConfirm.updateTitle', { name }),
      t('browser.installConfirm.updateMessage', { from: installed.versionNumber || '—', to: latestVersionNumber || '?' }),
      { confirmLabel: t('browser.installConfirm.updateBtn'), cancelLabel: t('browser.installConfirm.cancel'), danger: false },
    )
  }

  // isServer — див. serverContext вище: та сама картка, інший бекенд-метод.
  async function installQuick(packId: string, entry: BrowserEntry, replace: boolean, versionId = '', isServer = false, batch = false, serverKind = kindForTab(activeType), target?: CatalogInstallTarget) {
    const key = entryKey(entry)
    quickInstalling = { ...quickInstalling, [key]: true }
    try {
      if (!versionId && target) versionId = (await resolveCatalogVersion(entry, { ...target, packId: isServer ? '' : packId })).id
      const res = isServer
        ? await App.InstallServerBrowserVersion(
            packId, entry.source, key, versionId, serverKind ?? (entry.type === 'plugin' ? 'plugins' : 'mods'), replace,
          )
        : await App.InstallBrowserContentVersion(
            packId, entry.source, key, versionId, contentDirFor(entry.type), replace,
          )
      if (!batch) {
        toast(res?.message || t('browser.installed'), 'success')
        if (serverContext ? packId === serverContext.id : packId === packFilterId) {
          await loadInstalledMap()
        }
      }
      return true
    } catch (e: any) {
      if (!batch) toast(t('error.withMessage', { message: e }), 'error')
      return false
    } finally {
      const next = { ...quickInstalling }
      delete next[key]
      quickInstalling = next
    }
  }

  // Відкриває модалку вибору збірки (без фільтра збірки).
  async function openPackPickDialog(entry: BrowserEntry) {
    packPickFilter = ''
    packPickTab = (activeType === 'plugin' || entry.type === 'plugin') ? 'servers' : 'packs'
    packPickDialog = { entry, packs: [], versions: [], loading: true, selectedVersionId: '', serverCompat: null, serverChecking: false }
    const dialog = packPickDialog
    const srvType = (activeType === 'plugin' || entry.type === 'plugin') ? 'plugin' : entry.type
    if (kindForTab(srvType)) {
      dialog.serverChecking = true
      App.GetBrowserServerCompat(entry.source, entryKey(entry), srvType)
        .then((r) => { if (packPickDialog === dialog) packPickDialog.serverCompat = r })
        .catch(() => { })
        .finally(() => { if (packPickDialog === dialog) packPickDialog.serverChecking = false })
    }
    try {
      const list = (await App.GetBrowserCompatiblePacks(entry.source, entryKey(entry), entry.type, contentDirFor(entry.type), '')) ?? []
      if (packPickDialog === dialog) {
        packPickDialog.packs = list.filter(pack => targetFitsCatalogFilters(pack.mcVersion, pack.loader, entry.type))
      }
    } catch (e: any) {
      if (packPickDialog === dialog) {
        toast(t('error.withMessage', { message: e }), 'error')
        packPickDialog = null
      }
    } finally {
      if (packPickDialog === dialog) packPickDialog.loading = false
    }
  }

  function typeIcon(type: string): string {
    return contentTypes.find(c => c.id === type)?.icon || 'ti-cube'
  }


  function isInstalled(entry: BrowserEntry): boolean {
    const hasFilter = serverContext ? !!activePack : packFilterId !== ''
    return hasFilter && !!installedMap[entry.projectId || entry.id]
  }

  function progressFor(entry: BrowserEntry): number | null {
    const p = installProgress[entry.projectId || entry.id]
    return p === undefined || p >= 100 ? null : p
  }

  const mergedResults = $derived.by(() => {
    const mr = results.modrinth ?? []
    const cf = results.curseforge ?? []
    const merged: BrowserEntry[] = []
    for (let i = 0; i < Math.max(mr.length, cf.length); i++) {
      if (mr[i]) merged.push(mr[i])
      if (cf[i]) merged.push(cf[i])
    }
    const seen = new Set<string>()
    const uniq: BrowserEntry[] = []
    for (const e of merged) {
      const k = e.source + '|' + entryKey(e)
      if (seen.has(k)) continue
      seen.add(k)
      uniq.push(e)
    }
    if (mr.length && cf.length) {
      if (sort === 'downloads') uniq.sort((a, b) => (b.downloads ?? 0) - (a.downloads ?? 0))
      const date = sort === 'newest' ? 'dateCreated' : sort === 'updated' ? 'dateModified' : null
      if (date) uniq.sort((a, b) => (Date.parse(b[date]) || 0) - (Date.parse(a[date]) || 0))
    }
    return uniq
  })

  const resultsTotal = $derived(
    ((sourceFilter !== 'curseforge' ? results.totalHits : 0) + (sourceFilter !== 'modrinth' ? (results.cfTotalHits ?? 0) : 0)) || mergedResults.length
  )
  const hiddenModrinth = $derived(new Set(hideInstalled ? hiddenProjectsFor('modrinth') : []))
  const hiddenCurseForge = $derived(new Set(hideInstalled ? hiddenProjectsFor('curseforge') : []))
  const shownResults = $derived(mergedResults.filter(item =>
    !(item.source === 'modrinth' ? hiddenModrinth : hiddenCurseForge).has(entryKey(item)) &&
    (!hideSelected || !selectedProjects.has(item.source + '|' + entryKey(item))),
  ))

  function toggleCategory(cat: BrowserCategory) {
    if (cat.source === 'modrinth') excludedCategories = excludedCategories.filter(c => c.name !== cat.name)
    const idx = selectedCategories.findIndex(c => c.source === cat.source && c.name === cat.name)
    if (idx !== -1) {
      selectedCategories = selectedCategories.filter((_, i) => i !== idx)
    } else {
      selectedCategories = [...selectedCategories, cat]
    }
  }

  function toggleExcludedCategory(cat: BrowserCategory) {
    const match = excludedCategories.some(c => c.name === cat.name)
    excludedCategories = match ? excludedCategories.filter(c => c.name !== cat.name) : [...excludedCategories, cat]
    selectedCategories = selectedCategories.filter(c => c.source !== cat.source || c.name !== cat.name)
    doSearch(1)
  }

  function toggleDisclosure(name: string, mode: 'include' | 'exclude') {
    const included = includedDisclosures.includes(name)
    const excluded = excludedDisclosures.includes(name)
    includedDisclosures = mode === 'include' && !included ? [...includedDisclosures, name] : includedDisclosures.filter(d => d !== name)
    excludedDisclosures = mode === 'exclude' && !excluded ? [...excludedDisclosures, name] : excludedDisclosures.filter(d => d !== name)
    doSearch(1)
  }

  function addDependency(id: string, name: string) {
    if (!dependencies.some(dep => dep.id === id)) {
      dependencies = [...dependencies, { id, name, kinds: [...dependencyKinds] }]
      doSearch(1)
    }
    dependencyDraft = ''
  }

  function removeDependency(id: string) {
    dependencies = dependencies.filter(dep => dep.id !== id)
    doSearch(1)
  }

  function setDependencyKinds(id: string, kinds: string[]) {
    dependencies = dependencies.map(dep => dep.id === id ? { ...dep, kinds: kinds.length ? kinds : [...dependencyKinds] } : dep)
    doSearch(1)
  }

  function toggleExcludedType(kind: string) {
    excludedTypes = toggleValue(excludedTypes, kind)
    doSearch(1)
  }

  $effect(() => {
    const draft = dependencyDraft.trim()
    dependencyHits = []
    dependencySearchLoading = false
    if (sourceFilter === 'curseforge' || draft.length < 2 || draft.includes('://')) return
    let active = true
    const timer = setTimeout(() => {
      dependencySearchLoading = true
      withCallTimeout(App.BrowserSearchModrinth(draft, '', '', '', '', 'relevance', false, false, false, 6, 0, ''), SEARCH_TIMEOUT_MS, t('browser.timeout'))
        .then(result => {
          if (active) dependencyHits = (result.modrinth ?? []).filter(hit => ['mod', 'plugin', 'datapack', 'resourcepack', 'shader'].includes(hit.type))
        })
        .catch(() => {})
        .finally(() => { if (active) dependencySearchLoading = false })
    }, 280)
    return () => { active = false; clearTimeout(timer) }
  })

  async function applyDependency() {
    const draft = dependencyDraft.trim()
    if (!draft || resolvingDependency) return
    const matchingHit = dependencyHits.find(hit => hit.name.toLowerCase() === draft.toLowerCase())
    if (matchingHit) {
      addDependency(entryKey(matchingHit), matchingHit.name)
      return
    }
    const parsed = browserProjectLink(draft)
    const id = parsed?.source === 'modrinth' ? parsed.id : draft
    if (!/^[\w.-]+$/.test(id)) {
      toast(t('browser.advanced.dependencyFailed'), 'error')
      return
    }
    resolvingDependency = true
    try {
      const project = await withCallTimeout(App.GetBrowserProjectDetail('modrinth', id), SEARCH_TIMEOUT_MS, t('browser.timeout'))
      if (dependencyDraft.trim() !== draft || sourceFilter === 'curseforge') return
      addDependency(project.projectId, project.name)
    } catch {
      toast(t('browser.advanced.dependencyFailed'), 'error')
    } finally {
      resolvingDependency = false
    }
  }

  function isCategorySelected(cat: BrowserCategory): boolean {
    return selectedCategories.some(c => c.source === cat.source && c.name === cat.name)
  }


  function categoryIcon(c: BrowserCategory): string {
    return c.icon || ''
  }

  // Іконки категорій Modrinth приходять як SVG-розмітка.

  const categoryHeaderOrder = ['category', 'feature', 'performance-impact', 'resolutions']
  // Modrinth віддає header як «categories» / «features» / «performance impact» (множина, пробіли), а ключі перекладів — «category» /.
  function normalizeCategoryHeader(header: string | undefined | null): string {
    const k = (header || 'category').trim().toLowerCase().replace(/[\s_]+/g, '-')
    if (k === 'categories') return 'category'
    if (k === 'features') return 'feature'
    return k
  }
  // t() повертає сам ключ, коли перекладу немає — тож `|| header` ніколи не спрацьовував і в UI з'являвся сирий ключ.
  function categoryHeaderLabel(header: string): string {
    const key = 'browser.categoryHeader.' + header
    const v = t(key)
    if (v !== key) return v
    const pretty = header.replace(/[-_]+/g, ' ')
    return pretty.charAt(0).toUpperCase() + pretty.slice(1)
  }

  const groupedCategories = $derived.by(() => {
    const groups = new Map<string, BrowserCategory[]>()
    for (const c of categories) {
      if ((sourceFilter !== 'all' && c.source !== sourceFilter) || (mrOnlyFilters && c.source === 'curseforge')) continue
      const h = normalizeCategoryHeader(c.header)
      if (!groups.has(h)) groups.set(h, [])
      groups.get(h)!.push(c)
    }
    for (const list of groups.values()) {
      list.sort((a, b) => a.name.localeCompare(b.name) || (a.source < b.source ? -1 : 1))
    }
    const orderedKeys = [
      ...categoryHeaderOrder.filter(h => groups.has(h)),
      ...[...groups.keys()].filter(h => !categoryHeaderOrder.includes(h)),
    ]
    return orderedKeys.map(h => ({ header: h, items: groups.get(h)! }))
  })

  function doSearchWithEnter(e: KeyboardEvent) {
    if (e.key === 'Enter') submitSearch()
  }

  let openingLink = $state(false)
  async function submitSearch() {
    cancelLiveSearch()
    const href = query.trim()
    const link = browserProjectLink(href)
    if (!link || !openProject) {
      doSearch(1)
      return
    }
    if (openingLink) return
    openingLink = true
    try {
      const id = link.source === 'curseforge'
        ? await withCallTimeout(App.ResolveBrowserCurseForgeProject(link.type, link.id), SEARCH_TIMEOUT_MS, t('browser.timeout'))
        : link.id
      if (visible && href === query.trim() && viewMode === 'search') {
        const target = entryTarget()
        const wrongTarget = target && (link.type === 'plugin'
          ? !('isServer' in target && target.isServer)
          : ['datapack', 'resourcepack', 'shader'].includes(link.type) && 'isServer' in target && target.isServer)
        openProject(link.source, id, wrongTarget ? null : target, link.versionId)
      }
    } catch {
      if (visible && href === query.trim() && viewMode === 'search') App.OpenExternal(href)
    } finally {
      openingLink = false
    }
  }

  // Відкрити сторінку проєкту — для всіх типів контенту (клік по картці ніколи не встановлює одразу; встановлення — зі сторінки проєкту).
  function openEntry(entry: BrowserEntry) {
    commitSearchToHistory()
    openProject?.(entry.source, entry.projectId || entry.id, entryTarget())
  }

  function entryTarget() {
    return serverContext
      ? { id: serverContext.id, name: serverContext.name, mcVersion: serverContext.mcVersion, loader: serverContext.loader, isServer: true }
      : packContext ?? (activePack
        ? { id: activePack.id, name: activePack.name, mcVersion: activePack.mcVersion, loader: activePack.loader }
        : null)
  }

  const catalogHash = '#catalog?'
  const advancedPrefsKey = 'shaurma.catalogAdvancedFilters.v1'

  function advancedPrefs() {
    return { includedDisclosures, excludedDisclosures, openSourceOnly, closedSource }
  }

  function catalogFilters() {
    return {
      selectedGameVersions, selectedLoaders, excludedLoaders, excludedTypes, envClient, envServer, dependencies,
      selectedCategories: selectedCategories.map(({ source, name, header, cfId }) => ({ source, name, header, cfId })),
      excludedCategories: excludedCategories.map(({ source, name, header, cfId }) => ({ source, name, header, cfId })),
      ...advancedPrefs(),
    }
  }

  function readStrings(value: unknown): string[] {
    return Array.isArray(value) ? value.filter((item): item is string => typeof item === 'string' && item.length <= 120).slice(0, 48) : []
  }

  function readCategoryFilters(value: unknown): BrowserCategory[] {
    if (!Array.isArray(value)) return []
    return value.slice(0, 48).flatMap(cat => {
      if (!cat || !['modrinth', 'curseforge'].includes(cat.source) || typeof cat.name !== 'string' ||
          typeof cat.header !== 'string' || !Number.isSafeInteger(cat.cfId) || cat.cfId < 0) return []
      return [{ source: cat.source, name: cat.name.slice(0, 120), header: cat.header.slice(0, 80), cfId: cat.cfId, icon: '' }]
    })
  }

  function restoreAdvancedPrefs(prefs: Partial<ReturnType<typeof advancedPrefs>>) {
    includedDisclosures = readStrings(prefs.includedDisclosures).filter(value => disclosureOptions.includes(value))
    excludedDisclosures = readStrings(prefs.excludedDisclosures).filter(value => disclosureOptions.includes(value) && !includedDisclosures.includes(value))
    openSourceOnly = prefs.openSourceOnly === true
    closedSource = !openSourceOnly && prefs.closedSource === true
  }

  function restoreCatalogLocation(): number {
    const params = new URLSearchParams(location.hash.slice(catalogHash.length))
    const type = params.get('type')
    if (type && !packContext && !serverContext && allContentTypes.some(item => item.id === type)) activeType = type
    const source = params.get('source')
    sourceFilter = source === 'modrinth' || source === 'curseforge' ? source : 'all'
    query = params.get('q')?.slice(0, 512) ?? ''
    const order = params.get('sort') ?? 'featured'
    sort = ['featured', 'relevance', 'downloads', 'follows', 'updated', 'newest'].includes(order) ? order : 'featured'
    const size = Number(params.get('size'))
    pageSize = pageSizes.includes(size) ? size : 30
    const filters: Partial<ReturnType<typeof catalogFilters>> = JSON.parse(params.get('filters') || '{}') ?? {}
    selectedGameVersions = readStrings(filters.selectedGameVersions)
    selectedLoaders = readStrings(filters.selectedLoaders)
    excludedLoaders = readStrings(filters.excludedLoaders)
    excludedTypes = readStrings(filters.excludedTypes).filter(value => relatedTypes[activeType]?.includes(value))
    selectedCategories = readCategoryFilters(filters.selectedCategories)
    excludedCategories = readCategoryFilters(filters.excludedCategories).filter(cat => cat.source === 'modrinth')
    envClient = filters.envClient === true
    envServer = filters.envServer === true
    dependencies = Array.isArray(filters.dependencies) ? filters.dependencies.slice(0, 12).flatMap(dep => {
      if (!dep || typeof dep.id !== 'string' || !/^[a-zA-Z0-9]{1,32}$/.test(dep.id) || typeof dep.name !== 'string') return []
      return [{ id: dep.id, name: dep.name.slice(0, 120), kinds: readStrings(dep.kinds).filter(kind => dependencyKinds.includes(kind)) }]
    }) : []
    restoreAdvancedPrefs(filters)
    const page = Number(params.get('page'))
    return Number.isSafeInteger(page) && page >= 1 && page <= 2000 ? page : 1
  }

  function loadAdvancedPrefs() {
    try { restoreAdvancedPrefs(JSON.parse(localStorage.getItem(advancedPrefsKey) || '{}') ?? {}) } catch { }
  }

  let initialCatalogPage = untrack(() => {
    if (!packContext && !serverContext && location.hash.startsWith(catalogHash)) {
      try { return restoreCatalogLocation() } catch { }
    }
    loadAdvancedPrefs()
    return 1
  })

  $effect(() => {
    if (sourceFilter === 'curseforge') return
    try { localStorage.setItem(advancedPrefsKey, JSON.stringify(advancedPrefs())) } catch { }
  })

  $effect(() => {
    if (!visible || viewMode !== 'search' || !searched) return
    const params = new URLSearchParams({
      type: activeType, q: lastSearchedQuery, sort, source: sourceFilter, page: String(currentPage),
      size: String(pageSize), filters: JSON.stringify(catalogFilters()),
    })
    const hash = catalogHash + params.toString()
    if (location.hash !== hash) history.replaceState(history.state, '', hash)
  })

  $effect(() => {
    if (!visible) return
    const restore = () => {
      if (!location.hash.startsWith(catalogHash)) return
      try {
        const previousType = activeType
        const page = restoreCatalogLocation()
        backToSearch()
        if (activeType === previousType) doSearch(page, { record: false })
        else initialCatalogPage = page
      } catch { }
    }
    window.addEventListener('hashchange', restore)
    return () => window.removeEventListener('hashchange', restore)
  })

  let handledCategoryNavigation: typeof categoryNavigation
  $effect(() => {
    const request = categoryNavigation
    if (!request || request === handledCategoryNavigation || !visible) return
    handledCategoryNavigation = request
    const previousType = untrack(() => activeType)
    untrack(() => { void searchProjectCategory(request, previousType) })
  })

  async function searchProjectCategory(request: NonNullable<typeof categoryNavigation>, previousType: string) {
    const type = request.projectType
    selectContentType(type)
    cancelLiveSearch()
    query = ''
    selectedCategories = []
    excludedCategories = []
    sourceFilter = request.source
    if (request.source === 'curseforge') resetModrinthFilters()
    const list = previousType === type && categories.length ? categories : await App.GetBrowserCategories(type).catch(() => [])
    if (categoryNavigation !== request || activeType !== type) return
    const category = list.find(cat => cat.source === request.source && cat.name === request.name)
    if (category) selectedCategories = [category]
    else if (request.source === 'modrinth') selectedCategories = [{ ...request, header: 'category', cfId: 0, icon: '' }]
    else {
      query = request.name
      sort = 'relevance'
    }
    doSearch(1, { record: false })
  }

  $effect(() => {
    loadMCVersions()
    loadLoaders()
    loadCategories()
    searched = false
    currentPage = 1
    const id = setTimeout(() => {
      const page = initialCatalogPage
      initialCatalogPage = 1
      doSearch(page, { record: false })
    }, 0)
    return () => clearTimeout(id)
  })

  $effect(() => {
    const ct = contentTypes.find(c => c.id === activeType)
    const saved = viewMode === 'saved'
    const pack = activePack && activeType !== 'modpack'
      ? { id: activePack.id, name: activePack.name, img: packAsset(activePack.iconUrl) || '', icon: activePack.icon || 'ti-puzzle', color: activePack.color || '', isServer: !!activePack.isServer }
      : null
    window.dispatchEvent(new CustomEvent('browser:state', { detail: {
      section: saved
        ? { id: 'saved', label: t('browser.saved.tab'), icon: 'ti-star', color: 'var(--yellow)' }
        : { id: activeType, label: ct?.label ?? '', icon: ct?.icon ?? 'ti-cube', color: ct?.color ?? '' },
      pack,
    } }))
  })
  $effect(() => {
    const onGoto = (e: Event) => {
      const id = (e as CustomEvent<{ id: string }>).detail?.id
      if (!id) return
      if (id === 'saved') openSavedView()
      else if (contentTypes.some(c => c.id === id)) selectContentType(id)
      else backToSearch()
    }
    window.addEventListener('browser:goto', onGoto)
    return () => window.removeEventListener('browser:goto', onGoto)
  })

  $effect(() => {
    const v = visible
    const main = document.querySelector('.cb-wrap .cb-main') as HTMLElement | null
    if (!main) return
    const onScr = () => {
      const s = main.scrollTop > 24
      if (s !== cbScrolled) {
        cbScrolled = s
        window.dispatchEvent(new CustomEvent('browser:scroll', { detail: { scrolled: s } }))
      }
    }
    main.addEventListener('scroll', onScr, { passive: true })
    onScr()
    return () => main.removeEventListener('scroll', onScr)
  })
  let cardMenu = $state<{ entry: BrowserEntry; x: number; y: number; origin: HTMLElement } | null>(null)
  function openCardMenu(event: MouseEvent, entry: BrowserEntry) {
    event.preventDefault()
    event.stopPropagation()
    if (!browserCatalogURL(entry)) return
    const origin = event.currentTarget as HTMLElement
    const bounds = origin.getBoundingClientRect()
    cardMenu = { entry, origin, x: event.clientX || bounds.left, y: event.clientY || bounds.bottom }
  }
</script>

{#snippet cbCard(item: BrowserEntry, opts?: { removable?: boolean; versionBadge?: string })}
  {@const state = packButtonState(item)}
  {@const busy = !!quickInstalling[entryKey(item)]}
  {@const bmKey = item.source + '|' + (item.projectId || item.id)}
  {@const mode = displayMode}
  {@const srcName = item.source === 'curseforge' ? 'CurseForge' : 'Modrinth'}
  {@const srcIcon = item.source === 'curseforge' ? curseforgeIcon : modrinthIcon}
  {@const projectURL = browserCatalogURL(item)}
  <div class="cb-card" onclick={() => openEntry(item)} oncontextmenu={event => openCardMenu(event, item)} role="button" tabindex="0"
       onkeydown={(e) => {
         if (e.target !== e.currentTarget || (e.key !== 'Enter' && e.key !== ' ')) return
         e.preventDefault()
         openEntry(item)
       }}>
    {#if mode === 'grid'}
      <div class="cb-card-banner">
        {#if item.bannerUrl}
          <img class="cb-card-banner-img" src={item.bannerUrl} alt="" loading="lazy" decoding="async" use:smartImage />
        {/if}
        <span class="cb-srcbadge" use:launcherTip={srcName}><img src={srcIcon} alt={srcName} loading="lazy" /></span>
      </div>
    {/if}
    {#if item.iconUrl}
      <img class="cb-card-ic" src={item.iconUrl} alt="" loading="lazy" use:smartImage />
    {:else}
      <div class="cb-card-ic cb-card-ic-fallback"><i class="ti {typeIcon(item.type)}"></i></div>
    {/if}
    <div class="cb-card-body">
      <div class="cb-card-name">
        <span class="cb-card-title">{item.name}</span>
        {#if mode === 'detailed' && item.author}
          <span class="cb-card-by"><i class="ti ti-user"></i> {item.author}</span>
        {/if}
        {#if mode !== 'detailed' && state === 'update'}
          <i class="ti ti-circle-check-filled cb-card-installed" use:launcherTip={t('browser.installed.short')}></i>
        {/if}
        {#if mode === 'compact'}
          <span class="cb-srcbadge" use:launcherTip={srcName}><img src={srcIcon} alt={srcName} loading="lazy" /></span>
        {:else if mode === 'grid'}
          <span class="cb-card-dl"><i class="ti ti-download"></i> {formatCount(item.downloads)}</span>
        {/if}
      </div>
      <div class="cb-card-desc">{item.description}</div>
      {#if mode === 'detailed'}
        <div class="cb-card-meta">
          <span class="cb-card-src {item.source === 'curseforge' ? 'cf' : 'mr'}" use:launcherTip={srcName}>
            <img src={srcIcon} alt="" loading="lazy" />
            {srcName}
          </span>
          {#if viewMode === 'saved'}<span class="cb-card-type">{item.type}</span>{/if}
          {#if opts?.versionBadge}<span class="chip"><i class="ti ti-tag"></i> {opts.versionBadge}</span>{/if}
          {#if item.loader}<span class="chip chip-l"><i class="ti ti-brand-git"></i> {item.loader}</span>{/if}
          {#if item.mcVersion}<span class="chip"><i class="ti ti-cube"></i> {item.mcVersion}</span>{/if}
          {#if activePack && installedMapLoading}
            <span class="chip cb-chip-skeleton"><i class="ti ti-loader spin"></i> …</span>
          {:else if state === 'update'}
            <span class="chip g"><i class="ti ti-check"></i> {t('browser.installed.short')}</span>
          {/if}
        </div>
      {:else if mode === 'compact'}
        <div class="cb-card-sub">
          {#if item.author}<span><i class="ti ti-user"></i> {item.author}</span>{/if}
          <span><i class="ti ti-download"></i> {formatCount(item.downloads)}</span>
          {#if opts?.versionBadge}<span><i class="ti ti-tag"></i> {opts.versionBadge}</span>{/if}
        </div>
      {/if}
    </div>
    <div class="cb-card-side">
      {#if mode === 'grid'}
        <span class="cb-card-author">
          {#if item.author}<i class="ti ti-user"></i> {item.author}{/if}
          {#if opts?.versionBadge}<i class="ti ti-tag"></i> {opts.versionBadge}{/if}
        </span>
      {/if}
      <div class="cb-card-actions">
        {#if viewMode === 'search' && batchMode && canSelectProjects && state !== 'update'}
          <button type="button" class="cb-bookmark-btn" class:on={selectedProjects.has(bmKey)}
            aria-label={t('browser.batch.toggleProject', { name: item.name })}
            aria-pressed={selectedProjects.has(bmKey)} disabled={batchRunning || installedMapLoading || busy}
            onclick={(e) => { e.stopPropagation(); toggleBatchProject(item) }}>
            <i class="ti {selectedProjects.has(bmKey) ? 'ti-square-check' : 'ti-square'}"></i>
          </button>
        {/if}
        {#if projectURL}
          <button type="button" class="cb-bookmark-btn" aria-label={t('browser.catalog.actions')}
            use:launcherTip={t('browser.catalog.actions')}
            onclick={(e) => openCardMenu(e, item)}>
            <i class="ti ti-dots"></i>
          </button>
        {/if}
        <button aria-label={bookmarkedKeys.has(bmKey) ? t('browser.saved.removeBookmark') : t('browser.saved.addBookmark')}
          class="cb-bookmark-btn"
          class:on={bookmarkedKeys.has(bmKey)}
          use:launcherTip={bookmarkedKeys.has(bmKey) ? t('browser.saved.removeBookmark') : t('browser.saved.addBookmark')}
          onclick={(e) => { e.stopPropagation(); toggleBookmark(item) }}
        >
          <i class="ti {bookmarkedKeys.has(bmKey) ? 'ti-star-filled' : 'ti-star'}"></i>
        </button>
        {#if item.type !== 'modpack'}
          <button aria-label={t('browser.saved.addToCollection')}
            class="cb-bookmark-btn"
            use:launcherTip={t('browser.saved.addToCollection')}
            onclick={(e) => openAddToCollectionMenu(e, item)}
          >
            <i class="ti ti-folder-plus"></i>
          </button>
        {/if}
        {#if opts?.removable}
          <button aria-label={t('browser.saved.removeFromCollection')}
            class="cb-bookmark-btn"
            use:launcherTip={t('browser.saved.removeFromCollection')}
            onclick={(e) => { e.stopPropagation(); removeFromOpenCollection(item) }}
          >
            <i class="ti ti-x"></i>
          </button>
        {/if}
      </div>
      {#if mode === 'detailed'}
        <div class="cb-downloads"><i class="ti ti-download"></i> {formatCount(item.downloads)}</div>
      {/if}
      {#if progressFor(item) !== null}
        <div class="cb-progress-mini"><div class="cb-progress-bar"><i style={`width:${progressFor(item)}%`}></i></div></div>
      {/if}
      <button
        class="btn btn-primary btn-sm cb-install-btn"
        disabled={busy || batchRunning || (!!activePack && installedMapLoading)}
        onclick={(e) => quickInstallClick(e, item)}
      >
        {#if busy}
          <i class="ti ti-loader spin"></i> {t('browser.install.installing')}
        {:else if activePack && installedMapLoading}
          <i class="ti ti-loader spin"></i>
        {:else if state === 'update'}
          <i class="ti ti-refresh"></i> {t('browser.install.reinstall')}
        {:else}
          <i class="ti ti-download"></i> {t('browser.install')}
        {/if}
      </button>
    </div>
  </div>
{/snippet}


<div class="cb-wrap" data-view={displayMode} bind:clientWidth={cbW}
     class:cb-lt900={cbW < 900} class:cb-lt620={cbW < 620}>
  {#if packContext}
    <div class="cb-context-bar">
      <i class="ti ti-box"></i>
      <span>{t('browser.contextFor', { pack: packContext.name })}</span>
      <span class="cb-ctx-meta">{packContext.loader} {packContext.mcVersion}</span>
    </div>
  {:else if serverContext}
    <div class="cb-context-bar">
      <i class="ti ti-server-2"></i>
      <span>{t('browser.contextForServer', { server: serverContext.name })}</span>
      <span class="cb-ctx-meta">{serverContext.loader} {serverContext.mcVersion}</span>
    </div>
  {/if}

  <div class="cb-tabs" class:has-ind={ind.w > 0} class:lvl1={tabLevel === 1} class:lvl2={tabLevel === 2} bind:this={tabsEl}>
    <span class="cb-tab-ind" class:anim={ind.anim} class:saved={ind.saved} aria-hidden="true"
          style="transform:translateX({ind.x}px);width:{ind.w}px;--ind-c:{ind.c || 'var(--orange)'};opacity:{ind.w > 0 ? 1 : 0}"></span>
    <button type="button"
      class="cb-tab cb-tab-saved"
      class:active={viewMode === 'saved'}
      aria-pressed={viewMode === 'saved'}
      onclick={openSavedView}
    >
      <i class="ti ti-star"></i>
      <span>{t('browser.saved.tab')}</span>
    </button>
    {#if contentTypes.length > 1}
      <div class="cb-tabs-sep" aria-hidden="true"></div>
      {#each contentTypes as ct}
        <button type="button"
          class="cb-tab"
          class:active={viewMode === 'search' && activeType === ct.id}
          aria-pressed={viewMode === 'search' && activeType === ct.id}
          aria-label={ct.label}
          style="--tb-c:{ct.color}"
          use:launcherTip={ct.label}
          onclick={() => selectContentType(ct.id)}
        >
          <i class="ti {ct.icon}"></i>
          <span>{ct.label}</span>
        </button>
      {/each}
    {/if}
  </div>

  {#if viewMode === 'saved'}
    <div class="cb-saved" in:fly={{ y: 12, duration: 260, easing: cubicOut }}>
      <div class="cb-saved-subtabs">
        <button class="pill" class:on={savedTab === 'bookmarks'} onclick={() => switchSavedTab('bookmarks')}>
          <i class="ti ti-star"></i> {t('browser.saved.bookmarks')}
        </button>
        <button class="pill" class:on={savedTab === 'collections'} onclick={() => switchSavedTab('collections')}>
          <i class="ti ti-folder"></i> {t('browser.saved.collections')}
        </button>
        <button class="btn btn-ghost btn-sm cb-saved-back" onclick={backToSearch}>
          <i class="ti ti-arrow-left"></i> {t('browser.saved.backToSearch')}
        </button>
      </div>

      {#if savedTab === 'bookmarks'}
        {#if loadingBookmarks}
          <div class="cb-saved-loading"><i class="ti ti-loader spin"></i> {t('loading')}</div>
        {:else if bookmarkedEntries.length === 0}
          <EmptyState icon="ti-star" title={t('browser.saved.emptyBookmarks')} />
        {:else}
          {#if savedTypesPresent.size > 1}
            <div class="cb-saved-type-pills">
              <button class="pill" class:on={savedTypeFilter === ''} onclick={() => savedTypeFilter = ''}>
                {t('browser.saved.allTypes')}
              </button>
              {#each contentTypes as ct (ct.id)}
                {#if savedTypesPresent.has(ct.id)}
                  <button class="pill" class:on={savedTypeFilter === ct.id} onclick={() => savedTypeFilter = ct.id}>
                    <i class="ti {ct.icon}"></i> {ct.label}
                  </button>
                {/if}
              {/each}
            </div>
          {/if}
          {#if savedFilteredEntries.length === 0}
            <div class="cb-empty sm"><i class="ti ti-search-off"></i><div>{t('browser.noPackMatch')}</div></div>
          {:else}
            <div class="cb-grid">
              {#each savedFilteredEntries as item (item.source + '|' + item.id)}
                {@render cbCard(item)}
              {/each}
            </div>
          {/if}
        {/if}
      {:else if openCollectionId}
        <div class="cb-collection-header">
          <button class="btn btn-ghost btn-sm" onclick={closeCollection}><i class="ti ti-arrow-left"></i> {t('browser.saved.collections')}</button>
          <h3>{collectionsList.find(c => c.id === openCollectionId)?.name ?? ''}</h3>
          <button class="btn btn-primary btn-sm" onclick={() => openCollectionInstallDialog(openCollectionId)} disabled={openCollectionItems.length === 0}>
            <i class="ti ti-download"></i> {t('browser.saved.installCollection')}
          </button>
        </div>
        {#if loadingCollectionItems}
          <div class="cb-saved-loading"><i class="ti ti-loader spin"></i> {t('loading')}</div>
        {:else if openCollectionItems.length === 0}
          <EmptyState icon="ti-folder" title={t('browser.saved.emptyCollection')} />
        {:else}
          <div class="cb-grid">
            {#each openCollectionItems as item (item.source + '|' + item.id)}
              {@render cbCard(item, { removable: true, versionBadge: openCollectionVersions[item.source + '|' + (item.projectId || item.id)]?.versionNumber })}
            {/each}
          </div>
        {/if}
      {:else}
        <div class="cb-collections-toolbar">
          <button class="btn btn-primary btn-sm" onclick={createCollectionPrompt}>
            <i class="ti ti-plus"></i> {t('browser.saved.newCollection')}
          </button>
        </div>
        {#if loadingCollections}
          <div class="cb-saved-loading"><i class="ti ti-loader spin"></i> {t('loading')}</div>
        {:else if collectionsList.length === 0}
          <EmptyState icon="ti-folder" title={t('browser.saved.emptyCollections')} />
        {:else}
          <div class="cb-collections-grid">
            {#each collectionsList as c (c.id)}
              {@const cIcon = c.icon || 'ti-folder'}
              <!-- svelte-ignore a11y_click_events_have_key_events -->
              <div class="cb-collection-card" style="--pcol:{c.color || '#7b4dff'}" onclick={() => openCollection(c.id)} role="button" tabindex="0">
                <div class="cb-collection-icon">
                  <i class="ti {cIcon}"></i>
                </div>
                <div class="cb-collection-name">{c.name}</div>
                <div class="cb-collection-count">{t('browser.saved.itemCount', { count: c.itemCount })}</div>
                <div class="cb-collection-actions">
                  <button aria-label={t('browser.saved.renameCollection')} class="btn btn-ghost btn-xs" onclick={(e: Event) => { e.stopPropagation(); renameCollectionPrompt(c) }} use:launcherTip={t('browser.saved.renameCollection')}>
                    <i class="ti ti-pencil"></i>
                  </button>
                  <button aria-label={t('browser.saved.deleteCollectionBtn')} class="btn btn-ghost btn-xs cb-collection-delete" onclick={(e: Event) => { e.stopPropagation(); deleteCollectionPrompt(c) }} use:launcherTip={t('browser.saved.deleteCollectionBtn')}>
                    <i class="ti ti-trash"></i>
                  </button>
                </div>
              </div>
            {/each}
          </div>
        {/if}
      {/if}
    </div>
  {:else}

  <div class="cb-layout" class:filters-open={filtersOpen} in:fly={{ y: 12, duration: 260, easing: cubicOut }}>
    <div class="cb-head">
      <div class="cb-search-row">
        <div class="cb-search">
          <i class="ti ti-search"></i>
          <input
            placeholder={t('browser.searchPlaceholderType', { type: contentTypes.find(c => c.id === activeType)?.label ?? '' })}
            bind:value={query}
            oninput={onQueryInput}
            onkeydown={doSearchWithEnter}
            onfocus={openSearchHistoryDropdown}
            onblur={() => { commitSearchToHistory(); setTimeout(() => { showSearchHistory = false }, 160) }}
          />
          {#if query}
            <button aria-label={t('browser.clearSearch')} class="cb-search-clear" use:launcherTip={t('browser.clearSearch')} onclick={() => { cancelLiveSearch(); query = ''; doSearch(1) }}><i class="ti ti-x"></i></button>
          {/if}
          {#if showSearchHistory && !query && searchHistoryForType.length > 0}
            <div class="cb-search-history">
              <div class="cb-search-history-head">
                <span>{t('browser.history.title')}</span>
                <button class="cb-search-history-clear" onmousedown={(e: Event) => e.preventDefault()} onclick={clearSearchHistoryAll}>
                  {t('browser.history.clear')}
                </button>
              </div>
              {#each searchHistoryForType as item (item.query + '|' + item.projectType)}
                <!-- svelte-ignore a11y_click_events_have_key_events -->
                <div
                  class="cb-search-history-item"
                  onmousedown={(e: Event) => e.preventDefault()}
                  onclick={() => useSearchHistoryItem(item)}
                  role="button"
                  tabindex="0"
                >
                  <i class="ti ti-history"></i>
                  <span class="cb-search-history-q">{item.query}</span>
                  <span class="cb-search-history-count">{item.resultCount}</span>
                  <button class="cb-search-history-remove" aria-label={t('delete')} onmousedown={(e: Event) => e.preventDefault()} onclick={(e: Event) => removeSearchHistoryItem(item, e)}>
                    <i class="ti ti-x"></i>
                  </button>
                </div>
              {/each}
            </div>
          {/if}
        </div>
        <button class="btn btn-primary cb-search-btn" onclick={submitSearch} disabled={openingLink}>
          {#if openingLink || searching || searchingModrinth || searchingCurseForge}<i class="ti ti-loader spin"></i>{:else}<i class="ti ti-search"></i>{/if}
          <span>{t('search')}</span>
        </button>
      </div>

      <div class="cb-controls">
        <div class="cb-controls-start">
        <div class="cb-sort">
          <i class="ti ti-arrows-sort"></i>
          <SelectField
            value={sort}
            options={sortOptions.map(so => ({ value: so.id, label: so.label }))}
            onchange={(v) => { sort = v; doSearch(1) }}
            minWidth="0"
            ariaLabel={t('browser.sort')}
          />
        </div>
        <div class="cb-view-toggle" role="radiogroup" aria-label={t('browser.view.title')}>
          {#each displayModes as m (m.id)}
            <button type="button" class="cb-view-btn" class:on={displayMode === m.id}
                    role="radio" aria-checked={displayMode === m.id}
                    use:launcherTip={m.label} aria-label={m.label} onclick={() => (displayMode = m.id)}>
              <i class="ti {m.icon}"></i>
            </button>
          {/each}
        </div>
        <button type="button" class="cb-filters-toggle" class:on={filtersOpen}
                aria-expanded={filtersOpen} aria-label={t('browser.filters')} use:launcherTip={t('browser.filters')}
                onclick={() => (filtersOpen = !filtersOpen)}>
          <i class="ti ti-filter"></i><span>{t('browser.filters')}</span>
          {#if activeFilterChips.length > 0}<b class="cb-filters-badge">{activeFilterChips.length}</b>{/if}
        </button>
        </div>
        <div class="cb-controls-end">
          <SelectField value={String(effectivePageSize)}
            options={pageSizes.filter(size => size <= 50 || sourceFilter === 'modrinth').map(size => ({ value: String(size), label: t('browser.catalog.pageSize', { count: size }) }))}
            onchange={value => { pageSize = Number(value); doSearch(1, { record: false }) }}
            minWidth="0"
            ariaLabel={t('browser.catalog.pageSizeLabel')} />
          {#if mergedResults.length > 0}
            <span class="cb-count">{hideInstalled && results.cfHasMore && !results.cfTotalHits
              ? t('browser.catalog.visibleCount', { count: shownResults.length })
              : t('browser.resultsCount', { count: shownResults.length, total: resultsTotal })}</span>
          {/if}
          {@render pagerTop()}
        </div>
      </div>

      {#if canHideInstalled}
        <div class="cb-batch-toolbar">
          <label class="cb-batch-hide"><input type="checkbox" bind:checked={hideInstalled} disabled={activeType !== 'modpack' && installedMapLoading} onchange={toggleHideInstalled} />{t(activeType === 'modpack' ? 'browser.catalog.hideModpacks' : 'browser.batch.hideInstalled')}</label>
          {#if canSelectProjects}
          <button type="button" class="btn btn-ghost btn-sm" aria-pressed={batchMode} disabled={batchRunning} onclick={toggleBatchMode}>
            <i class="ti {batchMode ? 'ti-x' : 'ti-checklist'}"></i>
            {t(batchMode ? 'browser.batch.cancel' : 'browser.batch.select')}
          </button>
          {#if batchMode}
            <label class="cb-batch-hide"><input type="checkbox" bind:checked={hideSelected} />{t('browser.catalog.hideSelected')}</label>
            <button type="button" class="btn btn-primary btn-sm" disabled={batchRunning || selectedProjects.size === 0 || installedMapLoading} onclick={installSelectedProjects}>
              <i class="ti {batchRunning ? 'ti-loader spin' : 'ti-download'}"></i>
              {batchRunning ? t('browser.batch.progress', { done: batchDone, total: selectedProjects.size }) : t('browser.batch.install', { count: selectedProjects.size })}
            </button>
          {/if}
          {/if}
        </div>
      {/if}

      {#if activeFilterChips.length > 0}
        <div class="cb-chips">
          {#if mrOnlyFilters && sourceFilter === 'all'}
            <span class="cb-chip"><img src={modrinthIcon} alt="" />{t('browser.catalog.modrinthOnly')}</span>
          {/if}
          {#each activeFilterChips as ch (ch.key)}
            <span class="cb-chip">
              {#if ch.img}<img src={ch.img} alt="" />{:else if ch.icon}<i class="ti {ch.icon}"></i>{/if}
              <span class="cb-chip-label">{ch.label}</span>
              <button type="button" class="cb-chip-x" use:launcherTip={t('browser.chips.remove')} aria-label={t('browser.chips.remove')} onclick={ch.onRemove}><i class="ti ti-x"></i></button>
            </span>
          {/each}
          <button type="button" class="cb-chips-clear" onclick={clearFilterChips}><i class="ti ti-refresh"></i> {t('browser.reset')}</button>
        </div>
      {/if}

      {#if activePack && activeType !== 'modpack'}
        <div class="cb-active-pack">
          {#if packAsset(activePack.iconUrl)}
            <img class="cb-pack-mini" src={packAsset(activePack.iconUrl)} alt="" />
          {:else}
            <i class="ti {activePack.icon || 'ti-puzzle'} cb-pack-mini-fallback" style="--pcol:{activePack.color || 'var(--orange)'}"></i>
          {/if}
          <span>{t('browser.filterByPack', { pack: activePack.name })}</span>
          <span class="cb-ctx-meta">{activePack.loader} {activePack.mcVersion}</span>
          <button class="btn btn-ghost btn-sm" onclick={() => { resetFilters(); doSearch() }}>
            <i class="ti ti-x"></i> {t('browser.removePackFilter')}
          </button>
        </div>
      {/if}
    </div>

    <div class="cb-main">
      {#if searching}
        <div class="cb-grid cb-grid-skeleton">
          {#each Array(8) as _, i}
            <div class="cb-card cb-card-skel" style="animation-delay:{i * 40}ms">
              <div class="cb-skel cb-skel-ic"></div>
              <div class="cb-card-body">
                <div class="cb-skel cb-skel-line" style="width:60%"></div>
                <div class="cb-skel cb-skel-line" style="width:35%;margin-top:8px"></div>
                <div class="cb-skel cb-skel-line" style="width:90%;margin-top:10px"></div>
                <div class="cb-skel cb-skel-line" style="width:75%;margin-top:5px"></div>
              </div>
            </div>
          {/each}
        </div>
      {:else if mergedResults.length === 0 && !results.cfDisabled}
        {#if results.modrinthError || results.cfError}
          <EmptyState icon="ti-wifi-off" color="var(--red)" title={results.modrinthError || t('browser.cfError', { message: results.cfError ?? '' })}>
            {#snippet actions()}
              <button class="btn btn-ghost btn-sm" onclick={() => doSearch(currentPage)}>
                <i class="ti ti-refresh"></i> {t('browser.retry')}
              </button>
            {/snippet}
          </EmptyState>
        {:else}
          <EmptyState icon="ti-mood-sad" title={t('browser.noResults')} />
        {/if}
      {:else}
        {#if results.modrinthError}
          <div class="cb-cf-note cb-cf-error"><i class="ti ti-alert-octagon"></i> {results.modrinthError}</div>
        {/if}
        {#if searchingCurseForge}
          <div class="cb-cf-note cb-cf-loading"><i class="ti ti-loader spin"></i> {t('browser.cfSearching')}</div>
        {:else if results.cfError}
          <div class="cb-cf-note cb-cf-error"><i class="ti ti-alert-octagon"></i> {t('browser.cfError', { message: results.cfError })}</div>
        {:else if results.cfDisabled}
          <div class="cb-cf-note"><i class="ti ti-alert-triangle"></i> {t('browser.cfDisabled')}</div>
        {/if}

        {#if mergedResults.length > 0}
          <div class="cb-section">
            {#if results.smartSearchTerms?.length}
              <div class="cb-smart-hint">
                <i class="ti ti-bulb"></i>
                {t('browser.smartSearch.hint', { terms: results.smartSearchTerms.join(', ') })}
              </div>
            {/if}
            {#if shownResults.length === 0}
              <EmptyState icon="ti-filter-off" title={t('browser.catalog.noVisibleResults')} />
            {/if}
            <div class="cb-grid" class:cb-refreshing={searchingModrinth || searchingCurseForge}>
              {#each shownResults as item (item.source + '|' + item.id)}
                {@render cbCard(item)}
              {/each}
            </div>
          </div>
        {/if}

        {@render pager()}
      {/if}
    </div>

    {#if filtersOpen}
      <button type="button" class="cb-sidebar-backdrop" aria-label={t('close')} onclick={() => (filtersOpen = false)}></button>
    {/if}
    <aside class="cb-sidebar">
      <div class="cbs-panel">
        <div class="cbs-title"><i class="ti ti-filter"></i> {t('browser.filters')}
          <button type="button" class="cbs-close" aria-label={t('close')} use:launcherTip={t('close')} onclick={() => (filtersOpen = false)}><i class="ti ti-x"></i></button>
        </div>

        <section class="cbs-sec" class:collapsed={isCollapsed('source')}>
          <button type="button" class="cbs-head" onclick={() => toggleFilterGroup('source')} aria-expanded={!isCollapsed('source')}>
            <span>{t('browser.source.title')}</span>
            <i class="ti ti-chevron-down cbs-caret"></i>
          </button>
          <div class="cbs-fold"><div class="cbs-body">
            <div class="cbs-seg" role="radiogroup" aria-label={t('browser.source.title')}>
              <button type="button" role="radio" aria-checked={sourceFilter === 'all'} class:on={sourceFilter === 'all'} onclick={() => pickSource('all')}>{t('browser.source.all')}</button>
              <button type="button" role="radio" aria-checked={sourceFilter === 'modrinth'} class:on={sourceFilter === 'modrinth'} onclick={() => pickSource('modrinth')}><img src={modrinthIcon} alt="" />Modrinth</button>
              <button type="button" role="radio" aria-checked={sourceFilter === 'curseforge'} class:on={sourceFilter === 'curseforge'} onclick={() => pickSource('curseforge')}><img src={curseforgeIcon} alt="" />CurseForge</button>
            </div>
          </div></div>
        </section>

      {#if activeType !== 'modpack'}
      <section class="cbs-sec" class:collapsed={isCollapsed('pack')}>
        <button type="button" class="cbs-head" onclick={() => toggleFilterGroup('pack')} aria-expanded={!isCollapsed('pack')}>
          <span>{t('browser.installTarget')}</span>
          <i class="ti ti-chevron-down cbs-caret"></i>
        </button>
        <div class="cbs-fold"><div class="cbs-body cbs-body-list">
          {#if hasTargetServers}
          <div class="cb-target-tabs" role="tablist">
            {#if activeType !== 'plugin'}
            <button
              type="button"
              role="tab"
              aria-selected={pickMode === 'packs'}
              class="cb-target-tab"
              class:on={pickMode === 'packs'}
              onclick={() => { pickMode = 'packs'; onClearServerContext?.() }}
            >
              <i class="ti ti-box"></i> {t('browser.target.packs')}
            </button>
            {/if}
            <button
              type="button"
              role="tab"
              aria-selected={pickMode === 'servers'}
              class="cb-target-tab"
              class:on={pickMode === 'servers'}
              onclick={() => {
                pickMode = 'servers'
                // Сервер тримає лише моди/плагіни.
                if (activeType !== 'mod' && activeType !== 'plugin') activeType = 'mod'
              }}
            >
              <i class="ti ti-server"></i> {t('browser.target.servers')}
            </button>
          </div>
          {/if}

          {#if pickMode === 'servers'}
            <ServerTargetList
              servers={servers}
              tab={activeType}
              selectedId={serverContext?.id ?? ''}
              onpick={(srv) => onPickServer?.(srv.id, kindForTab(activeType) ?? 'mods')}
              variant="radio"
              name="cb-target"
            />
          {:else}
          <label class="cb-opt">
            <input type="radio" name="cb-pack" checked={packFilterId === ''} onchange={() => { resetFilters(); doSearch() }} />
            <span>{t('browser.noPackFilter')}</span>
          </label>
          {#if filteredPackPicker && filteredPackPicker.items.length > 0}
            <PackPicker
              items={filteredPackPicker.items}
              rowById={filteredPackPicker.rowById}
              folderById={filteredPackPicker.folderById}
              selected={packFilterId}
              onselect={(id) => setPackFilter(id)}
              class="cb-pp"
            />
          {:else}
            {#each packs.filter((p: { id: string; name: string; mcVersion: string; loader: string; iconUrl?: string; icon?: string; color?: string }) => activeType !== 'mod' || !['', 'vanilla', 'datapack'].includes((p.loader ?? '').toLowerCase())) as p (p.id)}
              <label class="cb-opt cb-opt-pack" style="--pcol:{p.color || 'var(--orange)'}">
                <input type="radio" name="cb-pack" checked={packFilterId === p.id} onchange={() => setPackFilter(p.id)} />
                {#if packAsset(p.iconUrl)}
                  <img class="cb-pack-mini" src={packAsset(p.iconUrl)} alt="" />
                {:else}
                  <i class="ti {p.icon || 'ti-puzzle'} cb-pack-mini-fallback" style="--pcol:{p.color || 'var(--orange)'}"></i>
                {/if}
                <span class="cb-pack-opt-name">{p.name}</span>
                <span class="cb-ctx-meta">{p.loader} {p.mcVersion}</span>
              </label>
            {/each}
          {/if}
          {/if}
        </div></div>
      </section>
      {/if}

        {#if !activePack || activeType === 'modpack'}
          <section class="cbs-sec" class:collapsed={isCollapsed('version')}>
            <button type="button" class="cbs-head" onclick={() => toggleFilterGroup('version')} aria-expanded={!isCollapsed('version')}>
              <span>{t('browser.gameVersion')}</span>
              <i class="ti ti-chevron-down cbs-caret"></i>
            </button>
            <div class="cbs-fold"><div class="cbs-body">
              <CatalogMultiSelect label={t('browser.gameVersion')} values={selectedGameVersions}
                options={gameVersionOptions} onchange={pickGameVersions} searchable max={sourceFilter === 'curseforge' ? 4 : undefined} />
              {#if mcVersionEntries.some(e => e.versionType !== 'release')}
                <button type="button" class="cbs-link" onclick={() => (showAllVersions = !showAllVersions)}>
                  <i class="ti {showAllVersions ? 'ti-chevron-up' : 'ti-chevron-down'}"></i>
                  {showAllVersions ? t('browser.versionsOnlyReleases') : t('browser.versionsShowAll')}
                </button>
              {/if}
            </div></div>
          </section>
        {/if}

        {#if loaders.length > 1 && !activePack && !packContext && (sourceFilter !== 'curseforge' || activeType !== 'shader')}
          <section class="cbs-sec" class:collapsed={isCollapsed('loader')}>
            <button type="button" class="cbs-head" onclick={() => toggleFilterGroup('loader')} aria-expanded={!isCollapsed('loader')}>
              <span>{t('browser.loader.title')}</span>
              <i class="ti ti-chevron-down cbs-caret"></i>
            </button>
            <div class="cbs-fold"><div class="cbs-body">
              <div class="cbs-opts">
                {#each loaders.filter(l => l.id !== '') as l (l.id)}
                  {@const inc = selectedLoaders.includes(l.id)}
                  {@const exc = excludedLoaders.includes(l.id)}
                  {@const canExclude = sourceFilter !== 'curseforge'}
                  {@const label = t('browser.advanced.excludeCategory', { name: l.label })}
                  <div class="cbs-opt" class:inc class:exc>
                    <button type="button" class="cbs-opt-main" aria-pressed={inc || exc}
                            disabled={sourceFilter === 'curseforge' && selectedLoaders.length >= 5 && !inc}
                            onclick={() => pickLoader(l.id, exc)}>
                      {#if l.icon}<img class="cbs-chip-ic" src={l.icon} alt="" />{:else}<i class="ti ti-apps cbs-opt-ic-i"></i>{/if}
                      <span class="cbs-opt-lbl">{l.label}</span>
                      {#if exc}<i class="ti ti-ban cbs-opt-state bad"></i>
                      {:else}<i class="ti ti-check cbs-opt-state ok"></i>{/if}
                    </button>
                    {#if canExclude && !exc}
                      <div class="cbs-opt-sep"></div>
                      <button type="button" class="cbs-opt-ban" aria-label={label} use:launcherTip={label}
                              onclick={() => pickLoader(l.id, true)}>
                        <i class="ti ti-ban"></i>
                      </button>
                    {/if}
                  </div>
                {/each}
              </div>
            </div></div>
          </section>
        {/if}

        {#if sourceFilter !== 'curseforge'}
          <section class="cbs-sec" class:collapsed={isCollapsed('environment')}>
            <button type="button" class="cbs-head" onclick={() => toggleFilterGroup('environment')} aria-expanded={!isCollapsed('environment')}>
              <span>{t('browser.environment.title')}</span>
              <i class="ti ti-chevron-down cbs-caret"></i>
            </button>
            <div class="cbs-fold"><div class="cbs-body">
              {#if serverTargetMods}
                <div class="cb-env-locked">
                  <i class="ti ti-server"></i>
                  <span>{t('browser.environment.serverTargetLocked')}</span>
                </div>
              {:else}
                <div class="cbs-opts">
                  <div class="cbs-opt" class:inc={envClient}>
                    <button type="button" class="cbs-opt-main" aria-pressed={envClient} onclick={() => toggleEnv('client')}>
                      <i class="ti ti-device-desktop cbs-opt-ic-i"></i><span class="cbs-opt-lbl">{t('browser.environment.client')}</span>
                      <i class="ti ti-check cbs-opt-state ok"></i>
                    </button>
                  </div>
                  <div class="cbs-opt" class:inc={envServer}>
                    <button type="button" class="cbs-opt-main" aria-pressed={envServer} onclick={() => toggleEnv('server')}>
                      <i class="ti ti-server cbs-opt-ic-i"></i><span class="cbs-opt-lbl">{t('browser.environment.server')}</span>
                      <i class="ti ti-check cbs-opt-state ok"></i>
                    </button>
                  </div>
                </div>
              {/if}
            </div></div>
          </section>
          <section class="cbs-sec" class:collapsed={isCollapsed('license')}>
            <button type="button" class="cbs-head" onclick={() => toggleFilterGroup('license')} aria-expanded={!isCollapsed('license')}>
              <span>{t('browser.license.title')}</span><i class="ti ti-chevron-down cbs-caret"></i>
            </button>
            <div class="cbs-fold"><div class="cbs-body">
              <div class="cbs-opts">
                  <div class="cbs-opt" class:inc={openSourceOnly}>
                    <button type="button" class="cbs-opt-main" aria-pressed={openSourceOnly} onclick={toggleOpenSource}>
                      <span class="cbs-opt-lbl">{t('browser.license.openSource')}</span>
                      <i class="ti ti-check cbs-opt-state ok"></i>
                    </button>
                  </div>
                  <div class="cbs-opt" class:inc={closedSource}>
                    <button type="button" class="cbs-opt-main" aria-pressed={closedSource} onclick={toggleClosedSource}>
                      <span class="cbs-opt-lbl">{t('browser.catalog.closedSource')}</span>
                      <i class="ti ti-check cbs-opt-state ok"></i>
                    </button>
                  </div>
              </div>
            </div></div>
          </section>
        {/if}

        {#if sourceFilter !== 'curseforge'}
          <section class="cbs-sec" class:collapsed={isCollapsed('dependency')}>
            <button type="button" class="cbs-head" onclick={() => toggleFilterGroup('dependency')} aria-expanded={!isCollapsed('dependency')}>
              <span>{t(activeType === 'modpack' ? 'browser.catalog.includedContent' : 'browser.advanced.dependency')}</span><i class="ti ti-chevron-down cbs-caret"></i>
            </button>
            <div class="cbs-fold"><div class="cbs-body">
                <form class="cb-dependency-filter" onsubmit={(e) => { e.preventDefault(); applyDependency() }}>
                  <div class="cb-dependency-input">
                    <input class="input" aria-label={t(activeType === 'modpack' ? 'browser.catalog.includedContent' : 'browser.advanced.dependency')} bind:value={dependencyDraft} placeholder={t('browser.catalog.dependencySearch')} />
                    <button class="btn btn-ghost btn-sm" type="submit" disabled={resolvingDependency || !dependencyDraft.trim()}
                      aria-label={t('search')} use:launcherTip={t('search')}>
                      <i class="ti {resolvingDependency ? 'ti-loader spin' : 'ti-search'}"></i>
                    </button>
                  </div>
                </form>
                {#if dependencySearchLoading}
                  <span class="cb-dependency-status" role="status">{t('loading')}</span>
                {/if}
                <div class="cb-dependency-results">
                  {#each dependencyHits.filter(hit => !dependencies.some(dep => dep.id === entryKey(hit))) as hit (entryKey(hit))}
                    <button class="btn btn-ghost btn-sm" type="button" onclick={() => addDependency(entryKey(hit), hit.name)}><i class="ti ti-plus"></i>{hit.name}</button>
                  {/each}
                </div>
                {#each dependencies as dep (dep.id)}
                  <div class="cb-dependency-result">
                    <span>{dep.name}</span>
                    <button class="btn btn-ghost btn-sm" type="button" aria-label={t('browser.chips.remove')} onclick={() => removeDependency(dep.id)}><i class="ti ti-x"></i></button>
                  </div>
                  {#if activeType !== 'modpack'}
                    <CatalogMultiSelect label={t('browser.catalog.dependencyType')} values={dep.kinds}
                      options={dependencyKinds.map(kind => ({ value: kind, label: t('browser.version.relation.' + kind) }))}
                      onchange={kinds => setDependencyKinds(dep.id, kinds)} />
                  {/if}
                {/each}
            </div></div>
          </section>
          <section class="cbs-sec" class:collapsed={isCollapsed('advanced')}>
            <button type="button" class="cbs-head" onclick={() => toggleFilterGroup('advanced')} aria-expanded={!isCollapsed('advanced')}>
              <span>{t('browser.advanced.title')}</span>
              <i class="ti ti-chevron-down cbs-caret"></i>
            </button>
            <div class="cbs-fold"><div class="cbs-body">
              <div class="cbs-opts">
                {#each disclosureOptions as option (option)}
                  {@const name = t('browser.advanced.' + option)}
                  {@const inc = includedDisclosures.includes(option)}
                  {@const exc = excludedDisclosures.includes(option)}
                  {@const excludeLabel = t('browser.advanced.excludeCategory', { name })}
                  <div class="cbs-opt" class:inc class:exc>
                    <button type="button" class="cbs-opt-main" aria-pressed={inc || exc}
                            onclick={() => toggleDisclosure(option, exc ? 'exclude' : 'include')}>
                      <span class="cbs-opt-lbl">{name}</span>
                      {#if exc}<i class="ti ti-ban cbs-opt-state bad"></i>
                      {:else}<i class="ti ti-check cbs-opt-state ok"></i>{/if}
                    </button>
                    {#if !exc}
                      <div class="cbs-opt-sep"></div>
                      <button type="button" class="cbs-opt-ban" aria-label={excludeLabel} use:launcherTip={excludeLabel}
                              onclick={() => toggleDisclosure(option, 'exclude')}>
                        <i class="ti ti-ban"></i>
                      </button>
                    {/if}
                  </div>
                {/each}
                {#each relatedTypes[activeType] ?? [] as kind (kind)}
                  {@const exc = excludedTypes.includes(kind)}
                  <div class="cbs-opt" class:exc>
                    <button type="button" class="cbs-opt-main cbs-opt-xonly" aria-pressed={exc} onclick={() => toggleExcludedType(kind)}>
                      <span class="cbs-opt-lbl">{t('browser.type.' + kind)}</span>
                      <i class="ti ti-ban cbs-opt-state bad"></i>
                    </button>
                  </div>
                {/each}
              </div>
            </div></div>
          </section>
        {/if}

        {#each groupedCategories as grp (grp.header)}
          <section class="cbs-sec" class:collapsed={isCollapsed('cat:' + grp.header)}>
            <button type="button" class="cbs-head" onclick={() => toggleFilterGroup('cat:' + grp.header)} aria-expanded={!isCollapsed('cat:' + grp.header)}>
              <span>{categoryHeaderLabel(grp.header)}</span>
              <i class="ti ti-chevron-down cbs-caret"></i>
            </button>
            {#if isCollapsed('cat:' + grp.header)}
              {@const sumInc = grp.items.filter(isCategorySelected)}
              {@const sumExc = grp.items.filter(c => excludedCategories.some(e => e.name === c.name))}
              {#if sumInc.length || sumExc.length}
                <div class="cbs-sum">
                  {#each sumInc as c (c.source + c.name)}<span>{tagLabel(c.name)}</span>{/each}
                  {#each sumExc as c (c.source + c.name)}<span><i class="ti ti-ban"></i>{tagLabel(c.name)}</span>{/each}
                </div>
              {/if}
            {/if}
            <div class="cbs-fold"><div class="cbs-body">
              <div class="cbs-opts">
                {#each grp.items as cat (cat.source + cat.name)}
                  {@const included = isCategorySelected(cat)}
                  {@const excluded = excludedCategories.some(c => c.name === cat.name)}
                  {@const canExclude = cat.source === 'modrinth'}
                  {@const exLabel = t('browser.advanced.excludeCategory', { name: tagLabel(cat.name) })}
                  <div class="cbs-opt" class:inc={included} class:exc={excluded}>
                    <button type="button" class="cbs-opt-main" aria-pressed={included || excluded}
                            onclick={() => { if (excluded) toggleExcludedCategory(cat); else { toggleCategory(cat); doSearch(1) } }}>
                      {#if cat.icon}<span class="cbs-opt-ic" aria-hidden="true">{@html sanitizeSvg(cat.icon)}</span>{/if}
                      <span class="cbs-opt-lbl">{tagLabel(cat.name)}</span>
                      {#if cat.source === 'curseforge'}<span class="cbs-src" use:launcherTip={"CurseForge"}>CF</span>{/if}
                      {#if excluded}<i class="ti ti-ban cbs-opt-state bad"></i>
                      {:else}<i class="ti ti-check cbs-opt-state ok"></i>{/if}
                    </button>
                    {#if canExclude && !excluded}
                      <div class="cbs-opt-sep"></div>
                      <button type="button" class="cbs-opt-ban" aria-label={exLabel} use:launcherTip={exLabel}
                              onclick={() => toggleExcludedCategory(cat)}>
                        <i class="ti ti-ban"></i>
                      </button>
                    {/if}
                  </div>
                {/each}
              </div>
            </div></div>
          </section>
        {/each}

        <div class="cbs-foot">
          <button class="cbs-reset" onclick={() => { resetFilters(); doSearch() }}><i class="ti ti-refresh"></i> {t('browser.reset')}</button>
        </div>
      </div>
    </aside>
  </div>
  {/if}
</div>

{#snippet pagerTop()}
  {#if totalPages > 1}
    <div class="cb-pager cb-pager-top">
      <button class="cb-pg-btn" use:launcherTip={t('browser.page.prev')} aria-label={t('browser.page.prev')} onclick={() => goToPage(currentPage - 1)} disabled={currentPage <= 1 || searching}><i class="ti ti-chevron-left"></i></button>
      <span class="cb-pager-count">{currentPage} / {totalPages}</span>
      <button class="cb-pg-btn" use:launcherTip={t('browser.page.next')} aria-label={t('browser.page.next')} onclick={() => goToPage(currentPage + 1)} disabled={currentPage >= totalPages || searching}><i class="ti ti-chevron-right"></i></button>
    </div>
  {/if}
{/snippet}

{#snippet pager()}
  {#if totalPages > 1}
    <div class="cb-pager">
      <button class="btn btn-ghost btn-sm" onclick={() => goToPage(currentPage - 1)} disabled={currentPage <= 1 || searching}>
        <i class="ti ti-chevron-left"></i> {t('browser.page.prev')}
      </button>
      <span class="cb-pager-count">{t('browser.page', { page: currentPage, total: totalPages })}</span>
      <button class="btn btn-ghost btn-sm" onclick={() => goToPage(currentPage + 1)} disabled={currentPage >= totalPages || searching}>
        {t('browser.page.next')} <i class="ti ti-chevron-right"></i>
      </button>
    </div>
  {/if}
{/snippet}

{#if packPickDialog}
  {@const dlg = packPickDialog}
  <UiModal
    open={true}
    title={dlg.entry.name}
    subtitle={dlg.install ? '' : t('browser.install.pickPackTitle')}
    icon="ti-package"
    color="var(--tb-c, var(--orange))"
    width="520px"
    onclose={() => (packPickDialog = null)}
  >
    {#if dlg.install}
      <ContentInstallProgress progress={dlg.install.progress} />
    {:else}
      {#if packPickServers.length > 0 || packPickType === 'plugin'}
        <div class="cb-target-tabs cb-dlg-target-tabs" role="tablist">
          {#if packPickType !== 'plugin'}
            <button type="button" role="tab" aria-selected={packPickTab === 'packs'} class="cb-target-tab" class:on={packPickTab === 'packs'} onclick={() => (packPickTab = 'packs')}>
              <i class="ti ti-box"></i> {t('browser.target.packs')}
            </button>
          {/if}
          <button type="button" role="tab" aria-selected={packPickTab === 'servers'} class="cb-target-tab" class:on={packPickTab === 'servers'} onclick={() => (packPickTab = 'servers')}>
            <i class="ti ti-server"></i> {t('browser.target.servers')}
          </button>
        </div>
      {/if}
      {#if packPickTab === 'servers' && (packPickServers.length > 0 || packPickType === 'plugin')}
        {#if dlg.serverCompat?.clientOnly}
          <div class="cb-side-note bad"><i class="ti ti-device-desktop"></i> {t('browser.target.clientOnlyMod')}</div>
        {/if}
        <ServerTargetList
          servers={packPickServers}
          tab={packPickType}
          selectedId=""
          onpick={installToPickedServer}
          variant="row"
          name="cb-dlg-target"
          compat={dlg.serverCompat?.servers ?? null}
          checking={dlg.serverChecking}
          installButton={true}
          class="cb-pp cb-pp-install"
        />
      {:else}
      {#if dlg.serverCompat?.serverOnly && packPickType === 'mod'}
        <div class="cb-side-note"><i class="ti ti-server"></i> {t('browser.target.serverOnlyMod')}</div>
      {/if}
      {#if !packPickDialog.loading && packPickDialog.packs.length > 0}
        <SearchField variant="strip" placeholder={t('browser.searchPack')} bind:value={packPickFilter} />
      {/if}
        {#if packPickDialog.loading}
          <div class="cb-loading sm"><i class="ti ti-loader spin"></i> {t('browser.compatChecking')}</div>
        {:else}
          {#if packPickWhitelistedPacks.length > 0}
            <div class="cb-pp-shaurma-head">
              <i class="ti ti-shield-check"></i>
              <span>{t('browser.install.shaurmaAllowed')}</span>
            </div>
            <div class="cb-pack-list cb-pack-list-shaurma">
              {#each packPickWhitelistedPacks as p}
                {@const picon = packAsset(p.iconUrl)}
                <div class="cb-pack-row cb-pack-row-shaurma" class:installed={p.alreadyInstalled} style="--pcol:{p.color || 'var(--violet)'}">
                  <div class="cb-pack-info">
                    <span class="cb-pack-ic" class:has-icon={!!picon}>
                      {#if picon}<img src={picon} alt="" loading="lazy" />{:else}<i class="ti {p.icon || 'ti-puzzle'}"></i>{/if}
                    </span>
                    <div>
                      <div class="cb-pack-name">{p.name}</div>
                      <div class="cb-pack-meta">{p.loader} · {p.mcVersion}</div>
                      {#if p.alreadyInstalled}
                        <div class="cb-warn"><i class="ti ti-alert-triangle"></i> {t('browser.alreadyInstalled', { file: p.installedFileName ?? p.name })}</div>
                      {/if}
                    </div>
                  </div>
                  <button class="btn btn-primary btn-sm" onclick={() => installToPickedPack(p.packId)} disabled={packPickDialog.loading}>
                    {#if p.alreadyInstalled}
                      <i class="ti ti-refresh"></i> {t('browser.install.reinstall')}
                    {:else}
                      <i class="ti ti-download"></i> {t('browser.install')}
                    {/if}
                  </button>
                </div>
              {/each}
            </div>
            {#if filteredPackPickPacks.length > 0 || (filteredPackPicker && filteredPackPicker.items.length > 0)}
              <div class="cb-pp-shaurma-sep"></div>
            {/if}
          {/if}
          {#if packPickDialog.packs.length === 0}
            <div class="cb-empty sm"><i class="ti ti-mood-sad"></i><div>{t('browser.noCompatiblePacks')}</div></div>
          {:else if !filteredPackPicker || filteredPackPicker.items.length === 0}
            {#if filteredPackPickPacks.length === 0}
              {#if packPickWhitelistedPacks.length === 0}
                <div class="cb-empty sm"><i class="ti ti-search-off"></i><div>{t('browser.noPackMatch')}</div></div>
              {/if}
            {:else}
              <div class="cb-pack-list">
                {#each filteredPackPickPacks as p}
                  {@const picon = packAsset(p.iconUrl)}
                  <div class="cb-pack-row" class:installed={p.alreadyInstalled} style="--pcol:{p.color || 'var(--orange)'}">
                    <div class="cb-pack-info">
                      <span class="cb-pack-ic" class:has-icon={!!picon}>
                        {#if picon}<img src={picon} alt="" loading="lazy" />{:else}<i class="ti {p.icon || 'ti-puzzle'}"></i>{/if}
                      </span>
                      <div>
                        <div class="cb-pack-name">{p.name}</div>
                        <div class="cb-pack-meta">{p.loader} · {p.mcVersion}</div>
                        {#if p.alreadyInstalled}
                          <div class="cb-warn"><i class="ti ti-alert-triangle"></i> {t('browser.alreadyInstalled', { file: p.installedFileName ?? p.name })}</div>
                        {/if}
                      </div>
                    </div>
                    <button class="btn btn-primary btn-sm" onclick={() => installToPickedPack(p.packId)} disabled={packPickDialog.loading}>
                      {#if p.alreadyInstalled}
                        <i class="ti ti-refresh"></i> {t('browser.install.reinstall')}
                      {:else}
                        <i class="ti ti-download"></i> {t('browser.install')}
                      {/if}
                    </button>
                  </div>
                {/each}
              </div>
            {/if}
          {:else}
            {@const allowedIds = new Set(filteredPackPickPacks.map(p => p.packId))}
            {@const infoById = new Map(filteredPackPickPacks.map(p => [p.packId, p]))}
            <PackPicker
              items={filteredPackPicker.items}
              rowById={filteredPackPicker.rowById}
              folderById={filteredPackPicker.folderById}
              allowedIds={allowedIds}
              query={packPickFilter}
              selectable={false}
              emptyText={t('browser.noPackMatch')}
              class="cb-pp cb-pp-install"
            >
              {#snippet rowActions(packId)}
                {@const p = infoById.get(packId)}
                {#if p}
                  {#if p.alreadyInstalled}
                    <span class="cb-pp-installed-badge" use:launcherTip={t('browser.alreadyInstalled', { file: p.installedFileName ?? p.name })}>
                      <i class="ti ti-circle-check"></i>
                    </span>
                  {/if}
                  <button class="btn btn-primary btn-sm" onclick={() => installToPickedPack(packId)} disabled={dlg.loading}>
                    {#if p.alreadyInstalled}
                      <i class="ti ti-refresh"></i> {t('browser.install.reinstall')}
                    {:else}
                      <i class="ti ti-download"></i> {t('browser.install')}
                    {/if}
                  </button>
                {/if}
              {/snippet}
            </PackPicker>
          {/if}
        {/if}
      {/if}
    {/if}
  </UiModal>
{/if}

{#if modpackDialog}
  {@const dlg = modpackDialog}
  <UiModal
    open={true}
    title={dlg.entry.name}
    subtitle={t('browser.modpackDialog.title')}
    icon="ti-package"
    color="var(--tb-c, var(--orange))"
    width="480px"
    onclose={() => (modpackDialog = null)}
  >
    {#if modpackDialog.loading}
      <div class="cb-loading sm"><i class="ti ti-loader spin"></i> {t('browser.compatChecking')}</div>
    {:else if modpackDialog.versions.length === 0}
      <div class="cb-empty sm"><i class="ti ti-mood-sad"></i><div>{t('browser.update.noVersions')}</div></div>
    {:else}
      <!-- svelte-ignore a11y_label_has_associated_control -->
      <label class="cb-dlg-label">{t('browser.project.tab.versions')}</label>
      <SelectField
        value={modpackDialog.selectedVersionId}
        options={modpackDialog.versions.map(v => ({ value: v.id, label: modpackVersionLabel(v) }))}
        onchange={(v) => { if (modpackDialog) modpackDialog.selectedVersionId = v }}
        minWidth="100%"
        ariaLabel={t('browser.project.tab.versions')}
      />
      {#if modpackDialog.check?.alreadyInstalled}
        <div class="cb-hint cb-dlg-hint">
          <i class="ti ti-alert-triangle"></i>
          <span>{t('browser.modpackDialog.alreadyInstalled', { name: modpackDialog.check.existingPackName ?? '' })}</span>
        </div>
      {/if}
    {/if}
    {#snippet footer()}
      {#if !dlg.loading && dlg.versions.length > 0}
        {#if dlg.check?.alreadyInstalled}
          <button class="btn btn-primary" onclick={() => installModpack(dlg.entry, true)} disabled={dlg.loading}>
            <i class="ti ti-refresh"></i> {t('browser.modpackDialog.update')}
          </button>
          <button class="btn btn-secondary" onclick={() => installModpack(dlg.entry, false)} disabled={dlg.loading}>
            <i class="ti ti-plus"></i> {t('browser.modpackDialog.copy')}
          </button>
          <button class="btn btn-ghost" onclick={() => modpackDialog = null}>
            <i class="ti ti-x"></i> {t('browser.alreadyInstalled.cancel')}
          </button>
        {:else}
          <button class="btn btn-ghost" onclick={() => modpackDialog = null}>{t('browser.alreadyInstalled.cancel')}</button>
          <button class="btn btn-primary" onclick={() => installModpack(dlg.entry, false)} disabled={!dlg.selectedVersionId || dlg.loading}>
            <i class="ti ti-download"></i> {t('browser.install')}
          </button>
        {/if}
      {/if}
    {/snippet}
  </UiModal>
{/if}

{#if worldDialog}
  {@const dlg = worldDialog}
  <UiModal
    open={true}
    title={dlg.packName}
    subtitle={t('browser.world.chooseFor', { pack: dlg.entry.name })}
    icon="ti-world"
    color="var(--tb-c, var(--orange))"
    width="480px"
    onclose={() => (worldDialog = null)}
  >
    {#if worldDialog.loading}
      <div class="cb-loading sm"><i class="ti ti-loader spin"></i> {t('browser.compatChecking')}</div>
    {:else if worldDialog.worlds.length === 0}
      <div class="cb-empty sm"><i class="ti ti-mood-sad"></i><div>{t('browser.world.noWorlds')}</div></div>
      <div class="cb-hint" style="margin-top:8px"><i class="ti ti-info-circle"></i><span>{t('browser.world.noWorldsHint')}</span></div>
    {:else}
      <div class="cb-world-tools">
        <button class="btn btn-ghost btn-sm" onclick={() => selectAllWorlds(true)}><i class="ti ti-checkbox"></i> {t('browser.world.selectAll')}</button>
        <button class="btn btn-ghost btn-sm" onclick={() => selectAllWorlds(false)}><i class="ti ti-square"></i> {t('browser.world.selectNone')}</button>
      </div>
      <div class="cb-world-list">
        {#each worldDialog.worlds as w (w)}
          <label class="cb-world-row">
            <input type="checkbox" checked={worldDialog.selectedWorlds.includes(w)} onchange={() => toggleWorld(w)} />
            <i class="ti ti-world"></i>
            <span>{w}</span>
          </label>
        {/each}
      </div>
    {/if}
    <label class="cb-world-global">
      <input type="checkbox" checked={worldGlobal} onchange={() => (worldGlobal = !worldGlobal)} />
      <i class="ti ti-folder-data"></i>
      <span>{t('browser.world.installGlobal')}</span>
    </label>
    {#snippet footer()}
      <div style="display:flex; align-items:center; justify-content:space-between; gap:10px; width:100%">
      <span class="cb-world-count">{t('browser.world.selected', { n: dlg.selectedWorlds.length, total: dlg.worlds.length })}</span>
      <button class="btn btn-primary" onclick={installDatapackToWorlds} disabled={(!dlg.selectedWorlds.length && !worldGlobal) || worldInstalling}>
        <i class="ti ti-download"></i>
        {worldGlobal
          ? (dlg.selectedWorlds.length ? t('browser.world.installGlobalAndWorlds') : t('browser.world.installGlobalBtn'))
          : dlg.selectedWorlds.length === 0
            ? t('browser.world.installBtn')
            : dlg.selectedWorlds.length < 5
              ? t('browser.world.installBtnPlural2', { n: dlg.selectedWorlds.length })
              : t('browser.world.installBtnPlural5', { n: dlg.selectedWorlds.length })}
      </button>
      </div>
    {/snippet}
  </UiModal>
{/if}

{#if collectionEditDialog}
  <UiModal
    open={true}
    title={collectionEditDialog.id ? t('browser.saved.renameCollection') : t('browser.saved.newCollection')}
    icon={collectionEditDialog.icon}
    color={collectionEditDialog.color}
    width="480px"
    onclose={() => (collectionEditDialog = null)}
  >
    <!-- svelte-ignore a11y_label_has_associated_control -->
    <label class="cb-col-label">{t('browser.saved.collectionNamePlaceholder')}</label>
    <input
      class="cb-collection-name-input"
      type="text"
      value={collectionEditDialog.name}
      placeholder={t('browser.saved.collectionNamePlaceholder')}
      oninput={(e: Event) => { if (collectionEditDialog) collectionEditDialog.name = (e.target as HTMLInputElement).value }}
      onkeydown={(e: KeyboardEvent) => { if (e.key === 'Enter') submitCollectionEdit() }}
    />

    <!-- svelte-ignore a11y_label_has_associated_control -->
    <label class="cb-col-label">{t('browser.saved.color')}</label>
    <div class="cb-col-colors">
      {#each cbColorPresets as col (col)}
        <button
          type="button"
          class="cb-col-dot"
          class:sel={collectionEditDialog.color === col}
          style="background:{col}"
          aria-label={col}
          onclick={() => { if (collectionEditDialog) collectionEditDialog.color = col }}
        ></button>
      {/each}
      <label class="cb-col-custom" use:launcherTip={t('browser.saved.customColor')} style="--pcol:{collectionEditDialog.color}">
        <i class="ti ti-color-picker"></i>
        <input type="color" value={collectionEditDialog.color} oninput={(e: Event) => { if (collectionEditDialog) collectionEditDialog.color = (e.target as HTMLInputElement).value }} />
      </label>
    </div>

    <!-- svelte-ignore a11y_label_has_associated_control -->
    <label class="cb-col-label">{t('browser.saved.icon')}</label>
    <div class="cb-col-picker">
      <PresetIconPicker
        value={collectionEditDialog.icon}
        color={collectionEditDialog.color}
        onSelect={(name: string) => { if (collectionEditDialog) collectionEditDialog.icon = name }}
      />
    </div>

    {#snippet footer()}
      <button class="btn btn-ghost" onclick={() => (collectionEditDialog = null)}>{t('browser.installConfirm.cancel')}</button>
      <button class="btn btn-primary" onclick={submitCollectionEdit} disabled={!collectionEditDialog?.name.trim()}>
        <i class="ti ti-check"></i> {t('save')}
      </button>
    {/snippet}
  </UiModal>
{/if}

{#if addToCollectionMenu}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="ctx-menu" style="left:{addToCollectionMenu.x}px;top:{addToCollectionMenu.y}px" onclick={(e) => e.stopPropagation()}>
    {#if loadingCollections}
      <div class="ctx-hint"><i class="ti ti-loader spin"></i> {t('loading')}</div>
    {:else if collectionsList.length === 0}
      <div class="ctx-hint">{t('browser.saved.emptyCollections')}</div>
    {:else}
      {#each collectionsList as c (c.id)}
        <button class="ctx-item" class:ctx-item-in={entryCollectionIds.has(c.id)} onclick={() => addEntryToCollection(c.id)}>
          <i class="ti {entryCollectionIds.has(c.id) ? 'ti-folder-check' : 'ti-folder'}"></i> <span style="flex:1">{c.name}</span>
          {#if entryCollectionIds.has(c.id)}
            <span class="cb-add-col-in">{t('browser.saved.alreadyIn')}</span>
          {:else}
            <span class="cb-add-col-count">{c.itemCount}</span>
          {/if}
        </button>
      {/each}
      <div class="ctx-sep"></div>
    {/if}
    <button class="ctx-item" onclick={createCollectionAndAdd}>
      <i class="ti ti-folder-plus"></i> <span>{t('browser.saved.newCollection')}</span>
    </button>
  </div>
{/if}

{#if collectionInstallDialog}
  {@const dlg = collectionInstallDialog}
  <UiModal
    open={true}
    title={t('browser.saved.installCollection')}
    icon="ti-download"
    width="520px"
    onclose={() => (collectionInstallDialog = null)}
  >	    {#if dlg.step === 'pick-pack'}
	      {#if servers.length > 0}
	        <div class="cb-target-tabs cb-dlg-target-tabs" role="tablist">
	          <button type="button" role="tab" aria-selected={dlg.target === 'pack'} class="cb-target-tab" class:on={dlg.target === 'pack'}
	            onclick={() => { if (collectionInstallDialog) collectionInstallDialog = { ...collectionInstallDialog, target: 'pack', packId: packFilterId || (packs[0]?.id ?? '') } }}>
	            <i class="ti ti-box"></i> {t('browser.target.packs')}
	          </button>
	          <button type="button" role="tab" aria-selected={dlg.target === 'server'} class="cb-target-tab" class:on={dlg.target === 'server'}
	            onclick={() => { if (collectionInstallDialog) collectionInstallDialog = { ...collectionInstallDialog, target: 'server', packId: '' } }}>
	            <i class="ti ti-server"></i> {t('browser.target.servers')}
	          </button>
	        </div>
	      {/if}
	      {#if dlg.target === 'server'}
	        <!-- svelte-ignore a11y_label_has_associated_control -->
	        <label class="cb-dlg-label">{t('browser.target.pickServerForCollection')}</label>
	        <ServerTargetList
	          servers={collectionServers}
	          tab="mod"
	          allKinds={true}
	          selectedId={dlg.packId}
	          onpick={(srv) => { if (collectionInstallDialog) collectionInstallDialog = { ...collectionInstallDialog, packId: srv.id } }}
	          variant="row"
	          name="cb-coll-target"
	        />
	      {:else}

	      <!-- svelte-ignore a11y_label_has_associated_control -->
	      <label class="cb-dlg-label">{t('browser.saved.pickPackForCollection')}</label>
	      {#if packPicker && packPicker.items.length > 0}
	        <div class="cb-collection-picker">
	          <PackPicker
	            items={packPicker.items}
	            rowById={packPicker.rowById}
	            folderById={packPicker.folderById}
	            selected={dlg.packId}
	            onselect={(id: string) => { if (collectionInstallDialog) collectionInstallDialog.packId = id }}
	            query={''}
	            emptyText={t('browser.noCompatiblePacks')}
	          />
	        </div>
	      {:else}
	        <SelectField
	          value={dlg.packId}
	          options={packs.map((p: { id: string; name: string; mcVersion: string; loader: string; iconUrl?: string; icon?: string; color?: string }) => ({ value: p.id, label: `${p.name} (${p.mcVersion} ${p.loader})` }))}
	          onchange={(v) => { if (collectionInstallDialog) collectionInstallDialog.packId = v }}
	          minWidth="100%"
	          ariaLabel={t('browser.saved.pickPackForCollection')}
	        />
	      {/if}
	      {/if}
    {:else if dlg.step === 'plan'}
      {#if dlg.plan.length === 0}
        <div class="cb-empty sm"><i class="ti ti-mood-sad"></i><div>{t('browser.saved.emptyCollection')}</div></div>
      {:else}
        <div class="cb-collection-plan">
          {#each dlg.plan as p (p.source + '|' + p.projectId)}
            <div class="cb-plan-row cb-plan-{p.status}">
              <i class="ti {p.status === 'incompatible' ? 'ti-alert-triangle' : p.status === 'update' ? 'ti-refresh' : p.status === 'already' ? 'ti-check' : 'ti-download'}"></i>
              <span class="cb-plan-name">{p.name}</span>
              <span class="cb-plan-status">
                {#if p.status === 'incompatible'}{t('browser.saved.planIncompatible')}
                {:else if p.status === 'update'}{t('browser.saved.planUpdate')}
                {:else if p.status === 'already'}{t('browser.saved.planAlready')}
                {:else}{t('browser.saved.planInstall')}{/if}
              </span>
            </div>
          {/each}
        </div>
        {#if dlg.plan.some(p => p.status === 'incompatible')}
          <div class="cb-hint cb-dlg-hint">
            <i class="ti ti-alert-triangle"></i>
            <span>{t('browser.saved.planIncompatibleHint')}</span>
          </div>
        {/if}
      {/if}
    {:else if dlg.step === 'installing'}
      <div class="cb-loading sm"><i class="ti ti-loader spin"></i> {t('browser.saved.installingCollection')}</div>
    {:else if dlg.step === 'done'}
      <div class="cb-collection-plan">
        {#each dlg.results as r}
          <div class="cb-plan-row {r.message && !r.installedTo ? 'cb-plan-incompatible' : 'cb-plan-already'}">
            <i class="ti {r.installedTo ? 'ti-check' : 'ti-alert-triangle'}"></i>
            <span class="cb-plan-name">{r.fileName || r.message}</span>
          </div>
        {/each}
      </div>
    {/if}
    {#snippet footer()}
      {#if dlg.step === 'pick-pack'}
        <button class="btn btn-ghost" onclick={() => (collectionInstallDialog = null)}>{t('browser.installConfirm.cancel')}</button>
        <button class="btn btn-primary" onclick={collectionInstallPickPack} disabled={!dlg.packId || dlg.loading}>
          {#if dlg.loading}<i class="ti ti-loader spin"></i>{:else}<i class="ti ti-arrow-right"></i>{/if} {t('browser.saved.viewPlan')}
        </button>
      {:else if dlg.step === 'plan'}
        <button class="btn btn-ghost" onclick={() => (collectionInstallDialog = null)}>{t('browser.installConfirm.cancel')}</button>
        <button class="btn btn-primary" onclick={collectionInstallConfirm} disabled={dlg.loading || dlg.plan.every(p => p.status === 'incompatible' || p.status === 'already')}>
          <i class="ti ti-download"></i> {t('browser.saved.installCollection')}
        </button>
      {:else if dlg.step === 'done'}
        <button class="btn btn-primary" onclick={() => (collectionInstallDialog = null)}>{t('close')}</button>
      {/if}
    {/snippet}
  </UiModal>
{/if}

{#if cardMenu}
  {@const url = browserCatalogURL(cardMenu.entry)}
  <CatalogLinkActions {url} reportUrl={browserReportURL(cardMenu.entry.source, entryKey(cardMenu.entry), url)}
    point={cardMenu} onclose={() => cardMenu = null} />
{/if}

<style>
  .cb-batch-toolbar, .cb-batch-hide { display: flex; align-items: center; gap: 8px; }
  .cb-batch-toolbar { flex-wrap: wrap; padding-block: 4px; }
  .cb-batch-hide { font-size: 12px; color: var(--text-mute); }
  .cb-dependency-filter { display: grid; gap: 6px; margin-top: 10px; font-size: 12px; }
  .cb-dependency-input, .cbs-category-choice { display: flex; align-items: center; gap: 3px; }
  .cb-dependency-input .input { min-width: 0; flex: 1; }
  .cb-dependency-result { display: flex; justify-content: space-between; align-items: center; gap: 6px; }
  .cb-dependency-result span { overflow-wrap: anywhere; }
  .cb-dependency-results { display: grid; }
  .cb-dependency-results button { justify-content: flex-start; white-space: normal; }
  .cb-dependency-status { color: var(--text-mute); }
  .cbs-opts { display: flex; flex-direction: column; gap: 4px; margin: 0 -8px; }
  .cbs-opt { display: flex; align-items: center; gap: 4px; }
  .cbs-opt-main {
    display: flex; align-items: center; gap: 8px; flex: 1; min-width: 0;
    padding: 8px; border: 0; border-radius: 12px; cursor: pointer;
    background: transparent; color: var(--text-mute);
    font: 600 13px/1.25 var(--font-ui); text-align: left;
    transition: background-color .15s ease, color .15s ease, transform .1s ease, filter .15s ease;
  }
  .cbs-opt-main:hover, .cbs-opt-main:focus-visible { background: var(--hover-strong); color: var(--text); }
  .cbs-opt-main:active { transform: scale(.98); }
  .cbs-opt-ic { display: inline-flex; align-items: center; justify-content: center; width: 16px; height: 16px; flex-shrink: 0; }
  .cbs-opt-ic :global(svg) { width: 16px; height: 16px; }
  .cbs-opt-main:disabled { opacity: .45; cursor: not-allowed; }
  .cbs-opt-ic-i { font-size: 16px; width: 16px; text-align: center; flex-shrink: 0; }
  .cbs-opt-lbl { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .cbs-opt-state { font-size: 16px; margin-left: auto; flex-shrink: 0; transition: opacity .15s ease, color .15s ease; }
  .cbs-opt-state.bad { color: var(--red); }
  .cbs-opt.inc .cbs-opt-main { color: var(--text); background: color-mix(in srgb, var(--green) 18%, transparent); }
  .cbs-opt.exc .cbs-opt-main { color: var(--text); background: color-mix(in srgb, var(--red) 18%, transparent); }
  .cbs-opt.inc .cbs-opt-main:hover, .cbs-opt.exc .cbs-opt-main:hover { filter: brightness(1.25); }
  .cbs-opt.inc .cbs-opt-state.ok { color: var(--green); }
  .cbs-opt-sep { width: 1px; height: 28px; flex-shrink: 0; background: var(--hover-strong); }
  .cbs-opt.inc .cbs-opt-sep { opacity: 0; }
  .cbs-opt-ban {
    display: flex; align-items: center; justify-content: center; flex-shrink: 0;
    padding: 8px; border: 0; border-radius: 12px; cursor: pointer;
    background: transparent; color: var(--text-mute); font-size: 16px;
    transition: background-color .15s ease, color .15s ease, opacity .15s ease, transform .1s ease;
  }
  .cbs-opt-ban:hover, .cbs-opt-ban:focus-visible { background: var(--hover-strong); color: var(--red); }
  .cbs-opt-ban:active { transform: scale(.96); }
  .cbs-opt.inc .cbs-opt-ban { opacity: 0; pointer-events: none; }
  @media (hover: hover) {
    .cbs-opt-main { padding-block: 4px; }
    .cbs-opt-ban { padding-block: 4px; opacity: 0; }
    .cbs-opt-sep { display: none; }
    .cbs-opt-state.ok { opacity: 0; }
    .cbs-opt:hover .cbs-opt-ban, .cbs-opt:focus-within .cbs-opt-ban { opacity: 1; }
    .cbs-opt:hover .cbs-opt-state, .cbs-opt:focus-within .cbs-opt-state { opacity: 1; }
    .cbs-opt:not(.inc):not(.exc) .cbs-opt-main:hover .cbs-opt-state.ok { color: var(--green); }
    .cbs-opt.inc .cbs-opt-ban { opacity: 0; }
    .cbs-opt.inc .cbs-opt-state { opacity: 1; }
  }
  .cbs-opt.exc .cbs-opt-state { opacity: 1; }
  .cbs-opt-xonly .cbs-opt-state { opacity: 0; }
  .cbs-opt-xonly:hover .cbs-opt-state, .cbs-opt-xonly:focus-visible .cbs-opt-state { opacity: 1; }
  .cbs-opt.exc .cbs-opt-xonly .cbs-opt-state { opacity: 1; }
  .cbs-sum { display: flex; flex-wrap: wrap; gap: 4px; padding: 0 16px 12px; }
  .cbs-sum span {
    display: inline-flex; align-items: center; gap: 4px; padding: 2px 8px; border-radius: 999px;
    background: var(--hover); color: var(--text-mute); font: 700 12px/1.4 var(--font-ui);
  }
  .cbs-sum span i { color: var(--red); font-size: 13px; }

  .cb-wrap {
    --cb-gap: 16px;
    --cb-radius-lg: 18px;
    --cb-radius-md: 12px;
    --cb-radius-sm: 8px;
    --cb-shadow-card: 0 8px 22px -14px rgba(0, 0, 0, .55);
    --cb-shadow-strong: 0 20px 50px -20px rgba(0, 0, 0, .7);
    --cb-ease: cubic-bezier(.22, 1, .36, 1);
    --cb-ease-spring: cubic-bezier(.34, 1.56, .64, 1);
    --cb-accent: var(--tb-c, var(--orange));

    display: flex; flex-direction: column; gap: 10px;
    flex: 1; min-height: 0;
    position: relative; overflow: hidden;
    animation: cb-page-in .35s var(--cb-ease) both;
  }
  @keyframes cb-page-in { from { opacity: 0; } to { opacity: 1; } }

  .cb-context-bar {
    display: flex; align-items: center; gap: 10px;
    padding: 11px 14px 11px 15px;
    background: linear-gradient(90deg, rgba(var(--orange-rgb), .12), transparent 80%);
    border: 1px solid rgba(var(--orange-rgb), .28);
    border-left: 3px solid var(--orange);
    border-radius: var(--cb-radius-md);
    color: var(--text); font-size: 13px; font-weight: 600;
  }
  .cb-context-bar > i:first-child { color: var(--orange); font-size: 16px; }
  .cb-context-bar .cb-ctx-meta { color: var(--orange); font-size: 11px; font-family: var(--font-mono); }
  .cb-context-bar :global(.btn) { margin-left: auto; }

  .cb-tabs {
    position: sticky; top: 0; z-index: 20;
    display: flex; align-items: center; gap: 4px; flex-wrap: nowrap;
    overflow-x: auto; overflow-y: hidden;
    padding: 4px;
    scrollbar-width: none;
    background: color-mix(in srgb, var(--bg-panel) 88%, transparent);
    backdrop-filter: blur(14px);
    -webkit-backdrop-filter: blur(14px);
    border: 1px solid var(--border);
    border-radius: 13px;
  }
  .cb-tabs::-webkit-scrollbar { display: none; }
  .cb-tab {
    --tb-c: var(--orange);
    flex: 0 0 auto;
    display: inline-flex; align-items: center; gap: 7px;
    height: 36px; padding: 0 14px;
    background: transparent;
    border: 1px solid transparent;
    border-radius: 9px;
    color: var(--text-mute); cursor: pointer;
    font: 650 12.5px/1 var(--font-ui);
    white-space: nowrap;
    transition: color .15s ease, background-color .15s ease, border-color .15s ease;
    position: relative; z-index: 1;
  }
  .cb-tab i { font-size: 15px; transition: color .15s ease; }
  .cb-tab:hover { color: var(--text); background: var(--hover); }
  .cb-tab:active { transform: scale(.97); }
  .cb-tab.active {
    color: var(--text);
    background: var(--bg-card);
    border-color: color-mix(in srgb, var(--tb-c) 40%, transparent);
    box-shadow: 0 4px 12px -6px rgba(0, 0, 0, .6);
  }
  .cb-tab.active i { color: var(--tb-c); }
  .cb-tab-saved {
    --tb-c: #f5c542;
    color: color-mix(in srgb, var(--tb-c) 75%, var(--text));
  }
  .cb-tab-saved.active { background: rgba(245, 197, 66, .14); border-color: rgba(245, 197, 66, .4); }
  .cb-tab-saved i { color: var(--tb-c); }
  .cb-tab-ind {
    position: absolute; top: 4px; left: 0; height: 36px; z-index: 0; pointer-events: none;
    border-radius: 9px; box-sizing: border-box;
    background: var(--bg-card);
    border: 1px solid color-mix(in srgb, var(--ind-c, var(--orange)) 40%, transparent);
    box-shadow: 0 4px 12px -6px rgba(0, 0, 0, .6);
  }
  .cb-tab-ind.anim {
    transition: transform .34s var(--cb-ease), width .34s var(--cb-ease), border-color .2s ease, background-color .2s ease, opacity .15s ease;
  }
  .cb-tab-ind.saved { background: rgba(245, 197, 66, .14); border-color: rgba(245, 197, 66, .4); }
  .cb-tabs.has-ind .cb-tab.active,
  .cb-tabs.has-ind .cb-tab-saved.active { background: transparent; border-color: transparent; box-shadow: none; }
  .cb-tabs.lvl1 .cb-tab { padding: 0 9px; gap: 5px; }
  .cb-tabs.lvl1 .cb-tab:not(.cb-tab-saved) i { display: none; }
  .cb-tabs.lvl2 .cb-tab { padding: 0 9px; gap: 5px; }
  .cb-tabs.lvl2 .cb-tab:not(.active):not(.cb-tab-saved) span { display: none; }
  .cb-tabs.lvl2 .cb-tab:not(.active):not(.cb-tab-saved) { padding: 0 11px; }
  .cb-tabs-sep { width: 1px; align-self: stretch; margin: 4px 2px; background: var(--border-hi); }

  .cb-layout {
    flex: 1; min-height: 0;
    display: grid; grid-template-columns: minmax(0, 1fr) 288px;
    grid-template-rows: auto minmax(0, 1fr);
    column-gap: var(--cb-gap);
  }
  .cb-head { grid-column: 1; grid-row: 1; display: flex; flex-direction: column; gap: 8px; padding-bottom: 10px; min-width: 0; position: relative; z-index: 25; container: catalog-head / inline-size; }
  .cb-main {
    grid-column: 1; grid-row: 2;
    min-height: 0; overflow-y: auto; overflow-x: hidden;
    padding-right: 8px;
  }
  .cb-main::-webkit-scrollbar { width: 6px; }
  .cb-main::-webkit-scrollbar-thumb { background: var(--hover-strong); border-radius: 3px; }
  .cb-main::-webkit-scrollbar-thumb:hover { background: var(--border-hi); }
  .cb-main::-webkit-scrollbar-track { background: transparent; }

  .cb-search-row { display: flex; gap: 8px; align-items: center; }
  .cb-search {
    flex: 1 1 auto; min-width: 0;
    display: flex; align-items: center; gap: 8px;
    height: 44px;
    background: var(--bg-input);
    border: 1px solid var(--border-hi);
    border-radius: 12px;
    padding: 0 14px;
    position: relative;
    transition: border-color .18s ease, box-shadow .18s ease;
  }
  .cb-search > i { color: var(--text-mute); font-size: 17px; }
  .cb-search input {
    flex: 1; min-width: 0; background: transparent; border: none; outline: none;
    color: var(--text); font: 500 14px/1.3 var(--font-ui);
  }
  .cb-search input::placeholder { color: var(--text-dim); }
  .cb-search:focus-within {
    border-color: rgba(var(--orange-rgb), .6);
    box-shadow: 0 0 0 3px rgba(var(--orange-rgb), .14);
  }
  .cb-search:focus-within > i { color: var(--orange); }
  .cb-search-btn { height: 44px; flex-shrink: 0; display: inline-flex; align-items: center; gap: 7px; }
  .cb-search-clear {
    width: 22px; height: 22px; flex-shrink: 0;
    border: none; border-radius: 50%; cursor: pointer;
    background: var(--hover-strong); color: var(--text-mute);
    display: flex; align-items: center; justify-content: center;
    font-size: 11px;
    transition: background-color .15s ease, color .15s ease;
  }
  .cb-search-clear:hover { background: var(--orange); color: #fff; }

  .cb-controls, .cb-controls-start, .cb-controls-end {
    display: flex; align-items: center; flex-wrap: wrap; gap: 8px; min-width: 0;
  }
  .cb-controls { justify-content: space-between; }
  .cb-controls-end { justify-content: flex-end; }
  @container catalog-head (max-width: 660px) {
    .cb-controls-end { justify-content: flex-start; }
    .cb-controls-end .cb-count { display: none; }
  }
  @container catalog-head (max-width: 520px) {
    .cb-controls-start, .cb-controls-end { flex-basis: 100%; }
    .cb-controls-end { justify-content: space-between; }
  }
  @container catalog-head (max-width: 370px) {
    .cb-search-btn span { display: none; }
    .cb-sort > i { display: none; }
  }
  .cb-pager-top { gap: 6px; }
  .cb-pg-btn {
    width: 32px; height: 32px; display: inline-flex; align-items: center; justify-content: center;
    border-radius: 9px; border: 1px solid var(--border-hi); background: var(--hover);
    color: var(--text); cursor: pointer; font-size: 15px; padding: 0;
    transition: background-color .15s ease, opacity .15s ease;
  }
  .cb-pg-btn:hover:not(:disabled) { background: var(--hover-strong); }
  .cb-pg-btn:disabled { opacity: .4; cursor: default; }
  .cb-filters-badge {
    min-width: 18px; height: 18px; padding: 0 5px; border-radius: 999px;
    display: inline-flex; align-items: center; justify-content: center;
    background: var(--orange); color: #fff; font: 700 11px/1 var(--font-ui);
  }

  .cb-chips { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; max-height: 68px; overflow-y: auto; }
  .cb-chip {
    display: inline-flex; align-items: center; gap: 6px; height: 28px;
    padding: 0 4px 0 10px; border-radius: 999px;
    background: rgba(var(--orange-rgb), .13); border: 1px solid rgba(var(--orange-rgb), .4);
    color: var(--text); font: 600 12px/1 var(--font-ui);
  }
  .cb-chip > i { font-size: 13px; color: var(--orange); }
  .cb-chip > img { width: 14px; height: 14px; object-fit: contain; }
  .cb-chip-label { white-space: nowrap; }
  .cb-chip-x {
    width: 20px; height: 20px; border: none; border-radius: 50%; cursor: pointer;
    display: inline-flex; align-items: center; justify-content: center;
    background: transparent; color: var(--text-mute); font-size: 12px; padding: 0;
  }
  .cb-chip-x:hover { background: var(--orange); color: #fff; }
  .cb-chips-clear {
    display: inline-flex; align-items: center; gap: 5px; height: 28px; padding: 0 8px;
    background: none; border: none; cursor: pointer; color: var(--text-mute); font: 600 12px/1 var(--font-ui);
  }
  .cb-chips-clear:hover { color: var(--orange); }

  .cb-search-history {
    position: absolute; left: 0; right: 0; top: calc(100% + 8px);
    background: var(--bg-window);
    border: 1px solid var(--border-hi);
    border-radius: var(--cb-radius-md);
    box-shadow: var(--cb-shadow-strong);
    padding: 6px;
    z-index: 40;
    max-height: 280px; overflow-y: auto;
    animation: cb-pop .18s var(--cb-ease) both;
  }
  @keyframes cb-pop { from { opacity: 0; transform: translateY(-4px); } to { opacity: 1; transform: none; } }
  .cb-search-history-head {
    display: flex; align-items: center; justify-content: space-between;
    padding: 6px 8px 8px;
    font: 700 var(--fs-min)/1 var(--font-ui); letter-spacing: .06em; text-transform: uppercase;
    color: var(--text-dim);
  }
  .cb-search-history-clear {
    background: none; border: none; cursor: pointer;
    font: 600 11px/1 var(--font-ui); color: var(--text-mute); padding: 2px 4px;
  }
  .cb-search-history-clear:hover { color: var(--orange); }
  .cb-search-history-item {
    display: flex; align-items: center; gap: 10px;
    padding: 8px; border-radius: 8px; cursor: pointer;
    transition: background-color .15s ease;
  }
  .cb-search-history-item:hover { background: var(--hover); }
  .cb-search-history-item > i.ti-history { color: var(--text-mute); font-size: 14px; flex-shrink: 0; }
  .cb-search-history-q {
    flex: 1; min-width: 0; font: 500 12.5px/1.3 var(--font-ui); color: var(--text);
    overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  }
  .cb-search-history-count { font: 600 11px/1 var(--font-mono); color: var(--text-dim); flex-shrink: 0; }
  .cb-search-history-remove {
    width: 20px; height: 20px; flex-shrink: 0;
    border: none; border-radius: 50%; cursor: pointer;
    background: transparent; color: var(--text-mute);
    display: flex; align-items: center; justify-content: center; font-size: var(--fs-min);
    transition: background-color .15s ease, color .15s ease;
  }
  .cb-search-history-remove:hover { background: var(--orange); color: #fff; }

  .cb-sort { display: flex; align-items: center; gap: 8px; flex-shrink: 0; }
  .cb-sort > i { color: var(--text-mute); font-size: 15px; }

  .cb-active-pack {
    display: flex; align-items: center; gap: 9px;
    padding: 10px 13px; margin-bottom: 12px;
    background: color-mix(in srgb, var(--green) 9%, var(--bg-card));
    border: 1px solid color-mix(in srgb, var(--green) 32%, transparent);
    border-radius: var(--cb-radius-md);
    color: var(--text); font-size: 12.5px; font-weight: 600;
  }
  .cb-active-pack .btn { margin-left: auto; }
  .cb-active-pack .cb-ctx-meta { color: var(--green); font-size: var(--fs-min); font-family: var(--font-mono); white-space: nowrap; }

  .cb-section { margin-bottom: 22px; }
  .cb-section-head {
    display: flex; align-items: center; justify-content: space-between;
    gap: 10px; margin-bottom: 12px;
  }
  .cb-count {
    padding: 4px 12px; border-radius: 999px;
    background: var(--bg-input); border: 1px solid var(--border);
    font: 700 var(--fs-min)/1 var(--font-mono);
    color: var(--text-mute); white-space: nowrap;
  }

  .cb-grid.cb-refreshing { opacity: .55; transition: opacity .15s ease; pointer-events: none; }
  .cb-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(480px, 100%), 1fr));
    gap: 10px;
  }

  .cb-card {
    position: relative; overflow: hidden;
    display: flex; gap: 12px; padding: 14px;
    background: var(--bg-card);
    border: 1px solid var(--border);
    border-radius: var(--cb-radius-md);
    cursor: pointer;
    box-shadow: var(--cb-shadow-card);
    transition: border-color .15s ease, background-color .15s ease, box-shadow .2s ease;
    animation: cb-card-in .3s var(--cb-ease) both;
  }
  @keyframes cb-card-in { from { opacity: 0; } to { opacity: 1; } }
  .cb-card:hover {
    border-color: var(--border-hi);
    background: color-mix(in srgb, var(--bg-card) 100%, var(--hover) 20%);
    box-shadow: var(--cb-shadow-strong);
  }
  .cb-card:focus-visible { outline: 2px solid var(--orange); outline-offset: 2px; }

  .cb-card-ic {
    width: 52px; height: 52px; min-width: 52px;
    border-radius: var(--cb-radius-sm);
    object-fit: cover;
    background: var(--bg-input);
  }
  .cb-card-ic-fallback {
    display: flex; align-items: center; justify-content: center;
    font-size: 22px; color: var(--cb-accent);
    background: color-mix(in srgb, var(--cb-accent) 14%, var(--bg-input));
  }
  .cb-card-body { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 4px; }
  .cb-card-by {
    display: inline-flex; align-items: center; gap: 4px; flex: 0 1 auto; min-width: 0;
    font: 500 11.5px/1 var(--font-ui); color: var(--text-dim);
    white-space: nowrap; overflow: hidden; text-overflow: ellipsis;
  }
  .cb-wrap[data-view='detailed'] .cb-card-title { flex: 0 1 auto; }
  .cb-wrap[data-view='detailed'] .cb-card-ic { width: 56px; height: 56px; min-width: 56px; }
  .cb-wrap[data-view='detailed'] .cb-card-side {
    display: grid; grid-template-columns: auto 1fr; align-items: center; row-gap: 8px; column-gap: 8px; min-width: 140px;
  }
  .cb-wrap[data-view='detailed'] .cb-downloads { grid-column: 1; grid-row: 1; align-self: center; }
  .cb-wrap[data-view='detailed'] .cb-card-actions { grid-column: 2; grid-row: 1; width: auto; justify-self: end; }
  .cb-wrap[data-view='detailed'] .cb-progress-mini { grid-column: 1 / -1; width: 100%; }
  .cb-wrap[data-view='detailed'] .cb-install-btn { grid-column: 1 / -1; }
  .cb-card-meta .cb-card-src { padding: 3px 8px; }
  .cb-card-name { display: flex; align-items: center; gap: 7px; min-width: 0; }
  .cb-card-title {
    flex: 1; min-width: 0;
    font: 700 13.5px/1.2 var(--font-ui); color: var(--text);
    white-space: nowrap; overflow: hidden; text-overflow: ellipsis;
  }
  .cb-src-logo { width: 14px; height: 14px; min-width: 14px; border-radius: 4px; object-fit: contain; }

  .cb-card-tags { display: flex; align-items: center; gap: 6px; margin-top: 2px; flex-wrap: wrap; }
  .cb-card-type {
    font: 700 var(--fs-min)/1 var(--font-ui);
    text-transform: uppercase; letter-spacing: .5px;
    color: var(--text-mute);
    border: 1px solid var(--border);
    border-radius: 4px; padding: 3px 6px;
    white-space: nowrap;
  }
  .cb-card-src {
    display: inline-flex; align-items: center; gap: 5px;
    font: 700 var(--fs-min)/1 var(--font-ui);
    padding: 3px 7px; border-radius: 999px;
    white-space: nowrap;
  }
  .cb-card-src img { width: 11px; height: 11px; border-radius: 3px; object-fit: contain; }
  .cb-card-src.mr { color: var(--green); background: rgba(16, 185, 129, .12); }
  .cb-card-src.cf { color: var(--orange); background: rgba(var(--orange-rgb), .12); }
  .cb-side-note {
    display: flex; align-items: center; gap: 8px; margin-bottom: 8px; padding: 8px 10px;
    border-radius: 9px; border: 1px solid var(--border);
    font: 500 12px/1.4 var(--font-ui); color: var(--text-mute);
  }
  .cb-side-note.bad { color: var(--red); border-color: color-mix(in srgb, var(--red) 40%, var(--border)); }
  .cb-card-desc {
    font-size: 11.5px; line-height: 1.5;
    color: var(--text-mute);
    margin-top: 4px;
    display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical;
    overflow: hidden;
  }
  .cb-card-meta { display: flex; gap: 5px; margin-top: 7px; flex-wrap: wrap; }
  .cb-card-meta .chip { padding: 2px 8px; font-size: var(--fs-min); }
  .cb-chip-skeleton { opacity: .6; }

  .cb-card-side {
    display: flex; flex-direction: column;
    align-items: stretch; justify-content: flex-start;
    gap: 8px; min-width: 122px; flex-shrink: 0;
  }
  .cb-downloads {
    font: 600 11px/1 var(--font-ui); color: var(--text-mute);
    display: inline-flex; align-items: center; gap: 5px;
    align-self: flex-end;
  }
  .cb-install-btn {
    white-space: nowrap; width: 100%;
    display: inline-flex; align-items: center; justify-content: center; gap: 5px;
  }
  .cb-progress-mini { width: 90px; }
  .cb-progress-bar {
    height: 5px; border-radius: 999px;
    background: var(--hover-strong); overflow: hidden;
  }
  .cb-progress-bar i {
    display: block; height: 100%;
    background: var(--accent-grad);
    border-radius: 999px;
    transition: width .25s ease;
  }

  .cb-card-skel { cursor: default; pointer-events: none; }
  .cb-card-skel:hover { border-color: var(--border); box-shadow: var(--cb-shadow-card); background: var(--bg-card); }
  .cb-skel {
    border-radius: 6px;
    background: linear-gradient(90deg, var(--hover) 25%, var(--hover-strong) 50%, var(--hover) 75%);
    background-size: 200% 100%;
    animation: cb-shimmer 1.3s linear infinite;
  }
  .cb-skel-ic { width: 52px; height: 52px; min-width: 52px; border-radius: var(--cb-radius-sm); }
  .cb-skel-line { height: 10px; }
  @keyframes cb-shimmer { from { background-position: 200% 0; } to { background-position: -200% 0; } }

  .cb-empty {
    display: flex; flex-direction: column; align-items: center; gap: 10px;
    padding: 56px 20px; color: var(--text-mute); font-size: 13px; text-align: center;
    border: 1px dashed var(--border-hi); border-radius: var(--cb-radius-lg);
  }
  .cb-empty i { font-size: 34px; opacity: .6; }
  .cb-empty-error i { color: var(--red); opacity: .9; }
  .cb-empty-error { max-width: 460px; margin: 0 auto; padding: 40px 16px; line-height: 1.5; }
  .cb-loading {
    display: flex; align-items: center; justify-content: center; gap: 10px;
    padding: 56px 0; color: var(--text-mute); font-size: 13.5px;
  }
  .cb-loading i { font-size: 18px; color: var(--orange); }
  .cb-cf-note {
    display: flex; align-items: center; gap: 8px;
    padding: 8px 14px; margin-bottom: 12px;
    background: var(--hover); border: 1px solid var(--border);
    border-radius: var(--cb-radius-md);
    color: var(--text-mute); font-size: 12px;
  }
  .cb-cf-note i { color: var(--yellow); flex-shrink: 0; }
  .cb-cf-note.cb-cf-error { background: rgba(239, 68, 68, .08); border-color: rgba(239, 68, 68, .3); color: var(--text); }
  .cb-cf-note.cb-cf-error i { color: var(--red); }
  .cb-cf-note.cb-cf-loading i { color: var(--text-mute); }

  .cb-smart-hint {
    display: flex; align-items: center; gap: 8px;
    padding: 8px 14px; margin-bottom: 10px;
    background: rgba(88, 166, 255, .08); border: 1px solid rgba(88, 166, 255, .25);
    border-radius: var(--cb-radius-md);
    color: var(--text-mute); font-size: 12px;
  }
  .cb-smart-hint i { color: #58a6ff; flex-shrink: 0; }
  .cb-pager { display: flex; align-items: center; gap: 12px; }
  .cb-main > .cb-pager { justify-content: center; padding: 18px 0 6px; }
  .cb-pager-count {
    font: 700 11px/1 var(--font-mono); color: var(--text-dim); white-space: nowrap;
    padding: 4px 12px; border-radius: 999px;
    background: var(--bg-input); border: 1px solid var(--border);
  }

  .cb-sidebar {
    grid-column: 2; grid-row: 1 / span 2;
    min-height: 0; overflow-y: auto;
    overscroll-behavior: contain;
    padding: 0 4px 16px 0;
  }
  .cb-sidebar::-webkit-scrollbar { width: 6px; }
  .cb-sidebar::-webkit-scrollbar-thumb { background: var(--hover-strong); border-radius: 3px; }
  .cb-sidebar::-webkit-scrollbar-thumb:hover { background: var(--border-hi); }
  .cb-sidebar::-webkit-scrollbar-track { background: transparent; }

  .cbs-panel {
    background: var(--bg-card); border: 1px solid var(--border);
    border-radius: var(--cb-radius-lg); overflow: hidden;
    box-shadow: var(--cb-shadow-card);
  }
  .cbs-title {
    display: flex; align-items: center; gap: 9px;
    padding: 14px 16px; font: 700 14px/1 var(--font-ui); color: var(--text);
    border-bottom: 1px solid var(--border);
  }
  .cbs-title i { font-size: 16px; color: var(--orange); }
  .cbs-sec { border-top: 1px solid var(--border); }
  .cbs-sec:first-of-type { border-top: none; }
  .cbs-head {
    display: flex; align-items: center; justify-content: space-between; width: 100%;
    padding: 14px 16px 10px; background: transparent; border: none; cursor: pointer;
    font: 700 11px/1 var(--font-ui); letter-spacing: .08em; text-transform: uppercase;
    color: var(--text-mute); text-align: left; transition: color .15s ease;
  }
  .cbs-head:hover { color: var(--text); }
  .cbs-head:focus-visible { outline: 2px solid var(--orange); outline-offset: -2px; }
  .cbs-caret { font-size: 14px; transition: transform .2s var(--cb-ease); }
  .cbs-sec.collapsed .cbs-caret { transform: rotate(-90deg); }
  .cbs-fold { display: grid; grid-template-rows: 1fr; overflow: hidden; transition: grid-template-rows .22s var(--cb-ease); }
  .cbs-sec.collapsed .cbs-fold { grid-template-rows: 0fr; }
  .cbs-fold > .cbs-body { overflow: hidden; min-height: 0; }
  .cbs-body { padding: 0 16px 16px; display: flex; flex-direction: column; gap: 10px; }
  .cbs-fold > .cbs-body.cbs-body-list { gap: 2px; padding: 0 8px 12px; max-height: 300px; overflow-y: auto; }
  .cbs-body { transition: padding-bottom .22s var(--cb-ease); }
  .cbs-sec.collapsed .cbs-fold > .cbs-body { padding-bottom: 0; }

  .cbs-chips { display: flex; flex-wrap: wrap; gap: 6px; }
  .cbs-chip {
    display: inline-flex; align-items: center; gap: 6px;
    padding: 5px 11px; border-radius: 999px; cursor: pointer;
    background: var(--hover); border: 1px solid var(--border);
    font: 600 12px/1.1 var(--font-ui); color: var(--text-mute);
    transition: background-color .15s ease, color .15s ease, border-color .15s ease;
  }
  .cbs-chip:hover { color: var(--text); border-color: var(--border-hi); background: var(--hover-strong); }
  .cbs-chip:active { transform: scale(.96); }
  .cbs-chip i { font-size: 13px; color: var(--chip-c, currentColor); }
  .cbs-chip-ic { width: 14px; height: 14px; object-fit: contain; flex-shrink: 0; }
  .cbs-chip.on { color: var(--orange); border-color: rgba(var(--orange-rgb), .45); background: rgba(var(--orange-rgb), .15); }
  .cbs-chip.on i { color: var(--orange); }
  .cbs-src {
    font: 800 var(--fs-min)/1 var(--font-mono); padding: 2px 4px; border-radius: 4px; letter-spacing: .3px;
    color: var(--orange); background: rgba(var(--orange-rgb), .14);
  }

  .cbs-seg {
    display: flex; gap: 3px; padding: 3px; border-radius: 11px;
    background: var(--bg-input); border: 1px solid var(--border);
  }
  .cbs-seg button {
    flex: 1 1 auto; min-width: 0; display: inline-flex; align-items: center; justify-content: center; gap: 5px;
    padding: 0 6px; min-height: 32px; border-radius: 8px; border: 1px solid transparent; cursor: pointer;
    background: transparent; color: var(--text-mute);
    font: 650 11.5px/1 var(--font-ui); white-space: nowrap; overflow: hidden; text-overflow: ellipsis;
    transition: background-color .15s ease, color .15s ease, border-color .15s ease;
  }
  .cbs-seg button img { width: 14px; height: 14px; object-fit: contain; flex-shrink: 0; }
  .cbs-seg button:hover { color: var(--text); }
  .cbs-seg button.on {
    color: var(--text); background: var(--bg-card);
    border-color: rgba(var(--orange-rgb), .4); box-shadow: 0 4px 12px -6px rgba(0, 0, 0, .6);
  }

  .cbs-select { width: 100%; }
  .cbs-link {
    display: inline-flex; align-items: center; gap: 5px; align-self: flex-start; margin-top: 8px;
    background: none; border: none; cursor: pointer; padding: 4px 0;
    font: 600 11.5px/1 var(--font-ui); color: var(--text-mute); transition: color .15s ease;
  }
  .cbs-link:hover { color: var(--text); }

  .cbs-foot { border-top: 1px solid var(--border); padding: 12px 16px; }
  .cbs-reset {
    width: 100%; display: inline-flex; align-items: center; justify-content: center; gap: 6px;
    height: 36px; border-radius: 10px; cursor: pointer;
    background: var(--hover); border: 1px solid var(--border);
    font: 600 12px/1 var(--font-ui); color: var(--text-mute);
    transition: background-color .15s ease, color .15s ease;
  }
  .cbs-reset:hover { color: var(--text); border-color: var(--border-hi); background: var(--hover-strong); }

  .cb-target-tabs {
    display: flex; gap: 4px; padding: 3px; margin-bottom: 8px;
    background: var(--bg-input); border: 1px solid var(--border);
    border-radius: 11px; flex-shrink: 0;
  }
  .cb-target-tab {
    flex: 1; min-width: 0;
    display: inline-flex; align-items: center; justify-content: center; gap: 6px;
    min-height: 32px; padding: 0 8px;
    font: 650 11.5px/1 var(--font-ui); color: var(--text-mute);
    background: transparent; border: 1px solid transparent; border-radius: 8px;
    cursor: pointer;
    transition: color .15s ease, background-color .15s ease;
  }
  .cb-target-tab:hover { color: var(--text); }
  .cb-target-tab.on { background: var(--bg-card); color: var(--text); border-color: rgba(var(--orange-rgb), .4); }
  .cb-target-tab i { font-size: 13px; }
  .cb-target-tab span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .cb-dlg-target-tabs { margin-bottom: 10px; }
  .cb-target-empty { padding: 10px 8px; font: 500 11.5px/1.45 var(--font-ui); color: var(--text-dim); text-align: center; }

  .cb-opt {
    display: flex; align-items: center; gap: 9px;
    min-height: 38px; padding: 6px 8px; border-radius: 9px; cursor: pointer;
    color: var(--text); font-size: 12.5px; border: 1px solid transparent;
    transition: border-color .15s ease, background-color .15s ease;
  }
  .cb-opt:hover { background: var(--hover); }
  .cb-opt:has(input:checked) { border-color: rgba(var(--orange-rgb), .5); background: color-mix(in srgb, var(--orange) 6%, transparent); }
  .cb-opt input { accent-color: var(--orange); flex-shrink: 0; }
  .cb-opt > i { color: var(--text-mute); flex-shrink: 0; }
  .cb-env-locked {
    display: flex; align-items: center; gap: 8px; padding: 10px 12px;
    background: var(--hover); border-radius: 10px; color: var(--text-mute); font-size: 12px;
  }
  .cb-env-locked i { color: var(--orange); font-size: 14px; flex-shrink: 0; }
  .cb-pack-mini { width: 26px; height: 26px; min-width: 26px; border-radius: 7px; object-fit: cover; }
  .cb-pack-mini-fallback {
    width: 26px; height: 26px; min-width: 26px; border-radius: 7px;
    display: flex; align-items: center; justify-content: center; font-size: 14px;
    color: var(--pcol); background: color-mix(in srgb, var(--pcol) 18%, transparent);
  }
  .cb-pack-opt-name { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: 600; }
  .cb-sidebar :global(.cb-pp .pp-row) { padding: 6px 10px; font-size: 12px; border-radius: 9px; }
  .cb-sidebar :global(.cb-pp .pp-row.sel) { background: rgba(var(--orange-rgb), .12); }
  :global(.cb-pp-install .pp-row) { cursor: default; padding: 8px 10px; }
  :global(.cb-pp-install .pp-ic) { width: 34px; height: 34px; }
  .cb-pp-installed-badge { display: inline-flex; align-items: center; justify-content: center; color: var(--green); font-size: 15px; }

  .cb-saved-subtabs .pill,
  .cb-saved-type-pills .pill {
    display: inline-flex; align-items: center; gap: 6px;
    height: 34px; padding: 0 14px; border-radius: 999px;
    background: var(--hover); border: 1px solid var(--border);
    color: var(--text-mute); font: 650 12.5px/1 var(--font-ui); cursor: pointer;
    transition: background-color .15s ease, color .15s ease, border-color .15s ease;
  }
  .cb-saved-subtabs .pill:hover,
  .cb-saved-type-pills .pill:hover { color: var(--text); border-color: var(--border-hi); }
  .cb-saved-subtabs .pill.on,
  .cb-saved-type-pills .pill.on { color: var(--orange); border-color: rgba(var(--orange-rgb), .45); background: rgba(var(--orange-rgb), .14); }
  .cb-saved-type-pills { display: flex; gap: 6px; flex-wrap: wrap; margin-top: -4px; }

  .cb-pack-list { display: flex; flex-direction: column; gap: 8px; }
  .cb-pack-row {
    display: flex; align-items: center; justify-content: space-between;
    gap: 10px; padding: 10px 12px;
    background: var(--bg-input); border: 1px solid var(--border);
    border-radius: var(--cb-radius-md);
    transition: border-color .15s ease, background-color .15s ease;
  }
  .cb-pack-row:hover {
    border-color: color-mix(in srgb, var(--pcol, var(--orange)) 50%, var(--border));
    background: color-mix(in srgb, var(--pcol, var(--orange)) 5%, var(--bg-input));
  }
  .cb-pack-row.installed { opacity: .55; }
  .cb-pp-shaurma-head {
    display: flex; align-items: center; gap: 7px;
    padding: 2px 2px 8px;
    font-size: 11.5px; font-weight: 700; text-transform: uppercase; letter-spacing: .02em;
    color: var(--violet-l, #b9a4ff);
  }
  .cb-pp-shaurma-head i { font-size: 13px; }
  .cb-pack-list-shaurma { margin-bottom: 4px; }
  .cb-pack-row-shaurma {
    background: color-mix(in srgb, var(--pcol, var(--violet)) 6%, var(--bg-input));
    border-color: color-mix(in srgb, var(--pcol, var(--violet)) 22%, var(--border));
  }
  .cb-pp-shaurma-sep { height: 1px; background: var(--border); margin: 12px 0; }
  .cb-pack-info { display: flex; gap: 11px; align-items: center; min-width: 0; }
  .cb-pack-ic {
    width: 32px; height: 32px; min-width: 32px; border-radius: 8px;
    display: flex; align-items: center; justify-content: center; flex-shrink: 0;
    background: color-mix(in srgb, var(--pcol, var(--orange)) 18%, var(--bg-input));
    color: var(--pcol, var(--orange)); font-size: 14px;
    overflow: hidden; position: relative;
  }
  .cb-pack-ic.has-icon { background: transparent; }
  .cb-pack-ic img { width: 100%; height: 100%; object-fit: cover; border-radius: 8px; }
  .cb-pack-name { font: 700 13px/1.2 var(--font-ui); color: var(--text); }
  .cb-pack-meta { font: 500 11px/1.2 var(--font-mono); color: var(--text-mute); margin-top: 3px; }
  .cb-warn { display: flex; align-items: center; gap: 6px; font-size: var(--fs-min); color: var(--orange); margin-top: 4px; }
  .cb-hint {
    display: flex; gap: 8px; align-items: flex-start;
    padding: 10px 12px;
    background: var(--hover); border: 1px solid var(--border);
    border-radius: var(--cb-radius-md);
    font-size: 12px; line-height: 1.5; color: var(--text-mute);
  }
  .cb-hint > i { color: var(--orange); margin-top: 1px; flex-shrink: 0; }
  .cb-dlg-label {
    display: block; font: 700 var(--fs-min)/1 var(--font-ui); color: var(--text-mute);
    text-transform: uppercase; letter-spacing: .05em; margin-bottom: 8px;
  }
  .cb-loading.sm, .cb-empty.sm { padding: 28px 16px; }
  .cb-empty.sm i { font-size: 26px; }

  .cb-dlg-hint { margin-top: 10px; }
  .cb-dlg-actions {
    display: flex; justify-content: flex-end; align-items: center;
    gap: 8px; margin-top: 14px;
  }
  .cb-dlg-actions-stacked { flex-direction: column; align-items: stretch; justify-content: flex-start; margin-top: 10px; }
  .cb-dlg-actions-stacked :global(.btn) { width: 100%; justify-content: center; }

  .cb-world-tools { display: flex; gap: 6px; margin-bottom: 10px; }
  .cb-world-list {
    display: flex; flex-direction: column; gap: 6px;
    max-height: 300px; overflow-y: auto;
    border: 1px solid var(--border); border-radius: var(--cb-radius-md); padding: 6px;
  }
  .cb-world-row {
    display: flex; align-items: center; gap: 9px;
    padding: 9px 11px;
    background: var(--bg-input); border: 1px solid transparent;
    border-radius: var(--cb-radius-sm); cursor: pointer;
    font-size: 12.5px;
    transition: border-color .15s ease, background-color .15s ease;
  }
  .cb-world-row:hover { border-color: var(--border-hi); }
  .cb-world-row:has(input:checked) { border-color: rgba(var(--orange-rgb), .5); background: rgba(var(--orange-rgb), .07); }
  .cb-world-row input { accent-color: var(--orange); cursor: pointer; }
  .cb-world-row i { color: var(--text-mute); font-size: 15px; }
  .cb-world-row span { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .cb-world-global {
    display: flex; align-items: center; gap: 9px;
    margin-top: 12px; padding: 10px 12px;
    background: var(--hover); border: 1px dashed var(--border-hi);
    border-radius: var(--cb-radius-md); cursor: pointer;
    font: 700 12px/1.3 var(--font-ui); color: var(--text-mute);
    transition: border-color .15s ease, background-color .15s ease;
  }
  .cb-world-global:hover { border-color: rgba(var(--orange-rgb), .5); background: rgba(var(--orange-rgb), .04); }
  .cb-world-global input { accent-color: var(--orange); cursor: pointer; margin: 0; }
  .cb-world-global i { color: var(--orange); font-size: 14px; }
  .cb-world-foot { display: flex; align-items: center; justify-content: space-between; gap: 10px; margin-top: 12px; }
  .cb-world-count { font: 600 11.5px/1 var(--font-mono); color: var(--text-mute); }
  .btn-sm { padding: 6px 12px; font-size: 11.5px; }

  .cb-add-col-count { font-size: var(--fs-min); color: var(--text-mute); background: var(--bg); padding: 1px 7px; border-radius: 999px; }
  .ctx-item-in { opacity: .6; }
  .ctx-item-in i { color: var(--green); }
  .cb-add-col-in { font-size: var(--fs-min); font-weight: 700; color: var(--green); text-transform: uppercase; letter-spacing: .03em; }
  .cb-saved {
    display: flex; flex-direction: column; gap: 14px;
    padding: 4px 2px 28px;
    min-height: 0; flex: 1; overflow-y: auto; overflow-x: hidden;
    padding-right: 8px;
    scroll-behavior: smooth;
  }
  .cb-saved::-webkit-scrollbar { width: 6px; }
  .cb-saved::-webkit-scrollbar-thumb { background: var(--hover-strong); border-radius: 3px; }
  .cb-saved::-webkit-scrollbar-thumb:hover { background: var(--border-hi); }
  .cb-saved::-webkit-scrollbar-track { background: transparent; }
  .cb-saved-subtabs { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
  .cb-saved-back { margin-left: auto; }
  .cb-saved-loading {
    display: flex; align-items: center; justify-content: center; gap: 10px;
    padding: 50px 0; color: var(--text-mute); font-size: 13px;
  }

  .cb-card-actions { display: flex; align-items: center; justify-content: flex-end; gap: 6px; width: 100%; flex-shrink: 0; }
  .cb-bookmark-btn {
    display: inline-flex; align-items: center; justify-content: center;
    width: 26px; height: 26px; flex-shrink: 0;
    border: 1px solid var(--border); border-radius: 999px;
    background: var(--hover);
    color: var(--text-mute); cursor: pointer; font-size: 13px; padding: 0;
    transition: color .15s ease, border-color .15s ease, background-color .15s ease;
  }
  .cb-bookmark-btn:hover { color: var(--text); background: var(--hover-strong); border-color: var(--border-hi); }
  .cb-bookmark-btn.on { color: #f5c542; border-color: color-mix(in srgb, #f5c542 55%, var(--border)); background: rgba(245, 197, 66, .12); }

  .cb-view-toggle {
    display: flex; gap: 2px; padding: 3px; flex-shrink: 0; height: 38px;
    background: var(--hover); border: 1px solid var(--border); border-radius: 10px;
  }
  .cb-view-btn {
    width: 32px; display: inline-flex; align-items: center; justify-content: center;
    border-radius: 8px; border: none; background: transparent;
    color: var(--text-mute); cursor: pointer; font-size: 16px; padding: 0;
    transition: color .15s ease, background-color .15s ease;
  }
  .cb-view-btn:hover { color: var(--text); background: var(--hover); }
  .cb-view-btn.on { color: var(--orange); background: rgba(var(--orange-rgb), .16); }

  .cb-srcbadge {
    display: inline-flex; align-items: center; justify-content: center; flex-shrink: 0;
    width: 24px; height: 24px; border-radius: 7px; background: rgba(0, 0, 0, .55);
    backdrop-filter: blur(6px);
  }
  .cb-srcbadge img { width: 14px; height: 14px; object-fit: contain; }
  .cb-card-installed { color: var(--green); font-size: 15px; flex-shrink: 0; }

  .cb-wrap[data-view='grid'] .cb-grid { grid-template-columns: repeat(auto-fill, minmax(250px, 1fr)); gap: 12px; }
  .cb-wrap[data-view='grid'] .cb-card { flex-direction: column; gap: 0; padding: 0; }
  .cb-card-banner {
    position: relative; height: 96px; flex-shrink: 0; overflow: hidden;
    background: color-mix(in srgb, var(--orange) 10%, var(--bg-card));
  }
  .cb-card-banner::after {
    content: ''; position: absolute; inset: 0;
    background:
      linear-gradient(180deg, rgba(0, 0, 0, .1) 0%, color-mix(in srgb, var(--bg-card) 88%, transparent) 70%, var(--bg-card) 100%),
      radial-gradient(120% 90% at 0% 0%, rgba(var(--orange-rgb), .18), transparent 60%);
  }
  .cb-card-banner-img { position: relative; display: block; width: 100%; height: 100%; object-fit: cover; }
  .cb-card-banner .cb-srcbadge { position: absolute; top: 10px; right: 10px; z-index: 1; }
  .cb-wrap[data-view='grid'] .cb-card-ic {
    position: absolute; top: 68px; left: 14px; z-index: 2;
    width: 56px; height: 56px; min-width: 56px; box-sizing: border-box;
    border: 3px solid var(--bg-card); border-radius: var(--cb-radius-sm);
  }
  .cb-wrap[data-view='grid'] .cb-card-body { padding: 34px 14px 0; gap: 6px; }
  .cb-wrap[data-view='grid'] .cb-card-title { font-size: 14px; }
  .cb-card-dl {
    display: inline-flex; align-items: center; gap: 4px; flex-shrink: 0;
    font: 600 11.5px/1 var(--font-ui); color: var(--text-mute); white-space: nowrap;
  }
  .cb-wrap[data-view='grid'] .cb-card-desc { margin-top: 0; min-height: 3em; }
  .cb-wrap[data-view='grid'] .cb-card-side {
    flex-direction: row; flex-wrap: wrap; align-items: center; justify-content: space-between;
    gap: 8px; min-width: 0; padding: 12px 14px 14px;
  }
  .cb-card-author {
    flex: 1 1 0; min-width: 0; display: inline-flex; align-items: center; gap: 5px;
    font: 500 12px/1 var(--font-ui); color: var(--text-mute);
    white-space: nowrap; overflow: hidden; text-overflow: ellipsis;
  }
  .cb-wrap[data-view='grid'] .cb-install-btn { width: auto; flex-shrink: 0; }
  .cb-wrap[data-view='grid'] .cb-progress-mini { order: 3; width: 100%; }
  .cb-wrap[data-view='grid'] .cb-card-actions { position: absolute; top: 10px; left: 10px; width: auto; z-index: 3; }
  .cb-wrap[data-view='grid'] .cb-card-actions .cb-bookmark-btn {
    background: rgba(0, 0, 0, .58); color: #fff; border-color: transparent; opacity: 0;
  }
  .cb-wrap[data-view='grid'] .cb-card:hover .cb-card-actions .cb-bookmark-btn,
  .cb-wrap[data-view='grid'] .cb-card:focus-within .cb-card-actions .cb-bookmark-btn,
  .cb-wrap[data-view='grid'] .cb-card-actions .cb-bookmark-btn.on { opacity: 1; }

  .cb-wrap[data-view='compact'] .cb-grid { grid-template-columns: 1fr; gap: 6px; }
  .cb-wrap[data-view='compact'] .cb-card {
    align-items: center; gap: 12px; padding: 10px 14px; border-radius: var(--cb-radius-sm);
  }
  .cb-wrap[data-view='compact'] .cb-card-ic { width: 44px; height: 44px; min-width: 44px; }
  .cb-wrap[data-view='compact'] .cb-card-name { gap: 8px; }
  .cb-wrap[data-view='compact'] .cb-card-title { flex: 0 1 auto; font-size: 13.5px; }
  .cb-wrap[data-view='compact'] .cb-card-desc { margin-top: 0; font-size: 12px; -webkit-line-clamp: 1; line-clamp: 1; }
  .cb-card-sub {
    display: flex; align-items: center; gap: 12px; margin-top: 2px;
    font: 500 11.5px/1 var(--font-ui); color: var(--text-dim);
  }
  .cb-card-sub span { display: inline-flex; align-items: center; gap: 5px; }
  .cb-wrap[data-view='compact'] .cb-card-side { flex-direction: row; align-items: center; justify-content: flex-end; gap: 10px; min-width: 0; }
  .cb-wrap[data-view='compact'] .cb-card-actions { width: auto; }
  .cb-wrap[data-view='compact'] .cb-install-btn { width: auto; min-width: 100px; }
  .cb-wrap[data-view='compact'] .cb-progress-mini { width: 70px; }

  .cb-collections-toolbar { display: flex; justify-content: flex-end; }
  .cb-collections-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(180px, 1fr)); gap: 10px; }
  .cb-collection-card {
    position: relative;
    display: flex; flex-direction: column; align-items: center; gap: 6px;
    padding: 22px 14px 16px;
    background: var(--bg-card); border: 1px solid var(--border); border-radius: var(--cb-radius-md);
    box-shadow: var(--cb-shadow-card);
    cursor: pointer; text-align: center;
    transition: border-color .15s ease, background-color .15s ease;
  }
  .cb-collection-card:hover { border-color: color-mix(in srgb, var(--pcol) 50%, var(--border)); background: color-mix(in srgb, var(--bg-card) 100%, var(--hover) 20%); }
  .cb-collection-icon {
    width: 48px; height: 48px; border-radius: var(--cb-radius-sm);
    display: flex; align-items: center; justify-content: center; font-size: 24px;
    background: color-mix(in srgb, var(--pcol, var(--violet)) 16%, var(--bg-input));
    color: var(--pcol, var(--violet));
  }
  .cb-collection-name {
    font: 700 13px/1.3 var(--font-ui); color: var(--text);
    max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  }
  .cb-collection-count { font: 600 11px/1 var(--font-ui); color: var(--text-dim); }
  .cb-collection-actions { position: absolute; top: 8px; right: 8px; display: flex; gap: 4px; opacity: 0; transition: opacity .15s ease; }
  .cb-collection-card:hover .cb-collection-actions { opacity: 1; }
  .cb-collection-delete:hover { color: var(--red); }

  .cb-collection-header {
    display: flex; align-items: center; gap: 12px; margin-bottom: 4px;
    position: sticky; top: 0; z-index: 5;
    padding: 4px 4px 10px; margin: -4px -4px 0;
    background: color-mix(in srgb, var(--bg-panel) 85%, transparent);
    backdrop-filter: blur(14px); -webkit-backdrop-filter: blur(14px);
  }
  .cb-collection-header h3 {
    flex: 1; margin: 0; font: 700 15px/1.3 var(--font-ui); color: var(--text);
    overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  }

  .cb-collection-name-input {
    width: 100%; padding: 10px 12px;
    background: var(--bg-input); border: 1px solid var(--border); border-radius: 10px;
    color: var(--text); font: 500 13px/1.4 var(--font-ui);
  }
  .cb-collection-name-input:focus { outline: none; border-color: rgba(var(--orange-rgb), .5); }

  .cb-col-label {
    display: block; margin: 12px 0 6px;
    font: 700 var(--fs-min)/1 var(--font-ui); color: var(--text-mute);
    text-transform: uppercase; letter-spacing: .05em;
  }
  .cb-col-colors { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
  .cb-col-dot {
    width: 26px; height: 26px; border-radius: 50%;
    border: 2px solid transparent; cursor: pointer;
    transition: transform .12s ease, border-color .12s ease;
  }
  .cb-col-dot:hover { transform: scale(1.1); }
  .cb-col-dot.sel { border-color: var(--text); box-shadow: 0 0 0 2px color-mix(in srgb, var(--text) 30%, transparent); }
  .cb-col-custom {
    position: relative; width: 30px; height: 30px; border-radius: 9px;
    display: flex; align-items: center; justify-content: center;
    border: 1.5px dashed color-mix(in srgb, var(--pcol, var(--violet)) 60%, var(--border));
    color: var(--pcol, var(--violet)); cursor: pointer; overflow: hidden;
  }
  .cb-col-custom input[type='color'] { position: absolute; inset: -6px; width: 44px; height: 44px; opacity: 0; cursor: pointer; }
  .cb-col-picker { margin-top: 2px; }
  .cb-collection-picker { max-height: 46vh; overflow-y: auto; margin-top: 2px; }

  .cb-collection-plan { display: flex; flex-direction: column; gap: 6px; max-height: 340px; overflow-y: auto; }
  .cb-plan-row {
    display: flex; align-items: center; gap: 10px;
    padding: 8px 10px; border-radius: 8px;
    background: var(--hover); border: 1px solid var(--border);
    font-size: 12.5px;
  }
  .cb-plan-row i { font-size: 15px; flex-shrink: 0; }
  .cb-plan-name { flex: 1; font-weight: 600; color: var(--text); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .cb-plan-status { font: 600 11px/1 var(--font-ui); color: var(--text-dim); flex-shrink: 0; }
  .cb-plan-install i { color: var(--green); }
  .cb-plan-update i { color: var(--blue, #3498db); }
  .cb-plan-already { opacity: .6; }
  .cb-plan-already i { color: var(--text-dim); }
  .cb-plan-incompatible { border-color: color-mix(in srgb, var(--orange) 40%, var(--border)); }
  .cb-plan-incompatible i { color: var(--orange); }

  .cb-filters-toggle { display: none; }
  .cb-sidebar-backdrop { display: none; }
  .cbs-close { display: none; }

  .cb-lt900 .cb-layout { grid-template-columns: minmax(0, 1fr); position: relative; }
  .cb-lt900 .cb-main { padding-right: 4px; }
  .cb-lt900 .cb-filters-toggle {
    display: inline-flex; align-items: center; gap: 7px; flex-shrink: 0;
    height: 38px; padding: 0 12px;
    background: var(--bg-input); border: 1px solid var(--border-hi); border-radius: 10px;
    color: var(--text-mute); cursor: pointer;
    font: 650 12.5px/1 var(--font-ui);
    transition: color .15s ease, border-color .15s ease, background-color .15s ease;
  }
  .cb-lt900 .cb-filters-toggle i { font-size: 15px; }
  .cb-lt900 .cb-filters-toggle:hover { color: var(--text); background: var(--hover); }
  .cb-lt900 .cb-filters-toggle.on { color: var(--orange); border-color: rgba(var(--orange-rgb), .55); background: rgba(var(--orange-rgb), .12); }
  .cb-lt900 .cb-sidebar {
    display: none;
    grid-column: 1; grid-row: 2; justify-self: end; z-index: 30;
    width: min(340px, 100%); height: 100%;
    padding: 0 4px 0 0;
    box-shadow: var(--cb-shadow-strong);
    border-radius: var(--cb-radius-lg);
    background: var(--bg-window);
  }
  .cb-lt900 .cb-layout.filters-open .cb-sidebar { display: block; animation: cb-pop .18s var(--cb-ease) both; }
  .cb-lt900 .cb-sidebar-backdrop {
    display: block; grid-column: 1; grid-row: 2; z-index: 29;
    border: none; padding: 0; cursor: default; background: rgba(0, 0, 0, .35);
  }
  .cb-lt900 .cbs-close {
    display: inline-flex; margin-left: auto; width: 26px; height: 26px; border: none; border-radius: 50%;
    align-items: center; justify-content: center; background: var(--hover); color: var(--text-mute); cursor: pointer; padding: 0;
  }
  .cb-lt900 .cbs-close:hover { background: var(--orange); color: #fff; }
  .cb-lt900 .cb-sidebar { overflow-y: auto; }

  .cb-lt620 .cb-card { flex-wrap: wrap; }
  .cb-wrap.cb-lt620[data-view='detailed'] .cb-card-side { grid-template-columns: auto 1fr auto; }
  .cb-wrap.cb-lt620[data-view='detailed'] .cb-card-side { min-width: 100%; }
  .cb-lt620 .cb-install-btn { width: auto; min-width: 140px; }
  .cb-lt620 .cb-filters-toggle span { display: none; }
  .cb-lt620 .cb-tabs { flex-wrap: wrap; overflow: visible; }
  .cb-lt620 .cb-tab { padding-inline: 9px; }
  .cb-lt620 .cb-tabs .cb-tab-ind { display: none; }
  .cb-lt620 .cb-tabs.has-ind .cb-tab.active {
    background: var(--bg-card);
    border-color: color-mix(in srgb, var(--tb-c) 40%, transparent);
  }
  .cb-lt620 .cb-tabs-sep { display: none; }

  @media (prefers-reduced-motion: reduce) {
    .cb-wrap, .cb-card, .cb-search-history { animation: none !important; transition: none !important; }
  }
</style>
