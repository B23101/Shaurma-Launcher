<script lang="ts">
  import { fitMenu } from '../ui/dropdown'
  import { confirmMods } from './unknownFiles.svelte'
  import ModGroupsBar from './ModGroupsBar.svelte'
  import { modKey as groupKey } from './modGroups'
  import { formatDate } from '../ui/format'
  import { tip as launcherTip } from '../friends/tooltip'

  import UiModal from '../ui/UiModal.svelte'
  import { onMount, untrack } from 'svelte'
  import { t } from '../i18n.svelte'
  import EmptyState from '../ui/EmptyState.svelte'
  import { App, on } from '../wails'
  import { modIcon } from './modIcon'
  import { VirtualWindow } from '../ui/virtualWindow.svelte'
  import SkeletonRows from '../ui/SkeletonRows.svelte'
  import { recallCount, recallList, rememberList } from '../ui/listMemory'
  import { toast, confirmDialog } from '../ui/toast.svelte'
  import ModMigrationDialog from './ModMigrationDialog.svelte'
  import PackCompareDialog from './PackCompareDialog.svelte'
  import ModListExportDialog from './ModListExportDialog.svelte'
  import ModSourcesDialog from './ModSourcesDialog.svelte'
  import ModDependencyDialog from './ModDependencyDialog.svelte'
  import { isServerModTarget, isPluginModTarget, withMigrationTargets } from './modTarget'
  import SelectField from '../ui/SelectField.svelte'
  import modrinthIcon from '../../assets/images/Modrinth_icon.png'
  import curseforgeIcon from '../../assets/images/curseforge_icon.png'
  import type { ModEntry, ModGroup, ModVersionOption, ModBackupEntry, SuggestedMod, TempModInfo, MigrationPack } from '../types'
  import type { PackPickerItem, PackRow, PackFolderRow } from './PackPicker.svelte'
  import SearchField from '../ui/SearchField.svelte'
  import { fileDrop } from '../ui/fileDrop'

  let {
    packId,
    packName = '',
    mcVersion = '',
    loader = '',
    iconUrl = '',
    icon = '',
    color = '',
    onSearchMods = null as null | ((text?: string) => void),
    onOpenModPage = null as null | ((source: string, projectId: string) => void),
    dupFocusSignal = 0,
    running = false,
    stickyTop = 0,
    packPicker = null as null | {
      items: PackPickerItem[]
      rowById: Map<string, PackRow>
      folderById: Map<string, PackFolderRow>
    }
  }: {
    packId: string
    packName?: string
    mcVersion?: string
    loader?: string
    iconUrl?: string
    icon?: string
    color?: string
    onSearchMods?: null | ((text?: string) => void)
    onOpenModPage?: null | ((source: string, projectId: string) => void)
    dupFocusSignal?: number
    running?: boolean
    stickyTop?: number
    packPicker?: null | {
      items: PackPickerItem[]
      rowById: Map<string, PackRow>
      folderById: Map<string, PackFolderRow>
    }
  } = $props()

  let runningLocked = $state(false)
  // touched — моди, яких торкається дія.
  function guardNotRunning(touched: ModEntry[] = []): boolean {
    if (!running) return true
    if (isServer && touched.length > 0 && touched.every(m => !m.enabled)) return true
    runningLocked = true
    return false
  }

  // Файли, відкриті грою чи сервером, видаляються після зупинки.
  function deletedToast(files: string[]) {
    const queued = running && mods.some(m => m.enabled && files.includes(m.fileName))
    toast(t(queued ? 'mods.deleteQueued' : 'mods.deleted'), 'success')
  }

  async function undoDelete(m: ModEntry) {
    try {
      await App.CancelPendingMod(packId, m.fileName)
      await loadMods()
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    }
  }

  const isServer = $derived(isServerModTarget(packId))
  const isPlugins = $derived(isPluginModTarget(packId))
  // Проксі Velocity не має версії гри, але плагіни в нього оновлюються так само.
  const canCheckUpdates = $derived(!!loader && (!!mcVersion || loader === 'velocity'))

  let mods = $state.raw<ModEntry[]>([])
  let tempMods = $state<Record<string, TempModInfo>>({})
  let settingsTempModsDeleteByDefault = $state(false)
  async function loadTempMods() {
    if (isServer) return
    try {
      const list = (await App.GetTempMods(packId)) ?? []
      const map: Record<string, TempModInfo> = {}
      for (const t of list) map[t.fileName] = t
      tempMods = map
    } catch (e) { console.error(e) }
  }
  async function loadTempModsDefaultAction() {
    try {
      const s = await App.GetSettings()
      settingsTempModsDeleteByDefault = !!s?.tempModsDeleteByDefault
    } catch (e) { console.error(e) }
  }

  let scanning = $state(true)
  let expected = $state(5) // рядків, поки список читається
  let err = $state('')
  let search = $state('')
  let filter = $state<'all' | 'updates' | 'enabled' | 'disabled'>('all')
  let sort = $state<'name' | 'date' | 'update'>('date')

  let updateChecking = $state(false)
  let checkDone = $state(0)
  let checkTotal = $state(0)

  let versionMod = $state<ModEntry | null>(null)
  let versionOpts = $state<ModVersionOption[]>([])
  let versionLoading = $state(false)
  let installingVersion = $state(false)
  let selectedVersionKey = $state('')


  let updateAllOpen = $state(false)
  let updateAllBackup = $state(true)
  let updateAllRunning = $state(false)
  let updateAllProgress = $state('')

  let backupsOpen = $state(false)
  let backups = $state<ModBackupEntry[]>([])
  let restoringId = $state('')

  let updateOneMod = $state<ModEntry | null>(null)
  let updateOneBackup = $state(true)
  let updateOneRunning = $state(false)
  // Етап і байти оновлення одного мода (з подій mods:update-progress, phase "one-*").
  let updateOneStage = $state<{ phase: string; bytes: number; size: number }>({ phase: 'prepare', bytes: 0, size: -1 })
  let updateAllBytes = $state<{ bytes: number; size: number } | null>(null)
  const fmtMB = (n: number) => (n / 1048576).toFixed(n >= 10485760 ? 0 : 1)

  let deleting = $state('')

  let selected = $state<Set<string>>(new Set())
  const selectMode = $derived(selected.size > 0)
  let bulkWorking = $state(false)

  let modGroups = $state<ModGroup[]>([])
  let activeGroup = $state('')
  let groupsBar = $state<ReturnType<typeof ModGroupsBar> | undefined>()
  const groupOf = $derived(new Map(modGroups.flatMap((g) => g.mods.map((k) => [k, g] as const))))
  async function toggleGroup(files: string[], enable: boolean) {
    const touched = mods.filter((m) => files.includes(m.fileName) && m.enabled !== enable)
    if (bulkWorking || touched.length === 0) return
    bulkWorking = true
    try {
      for (const m of touched) await App.ToggleMod(packId, m.fileName, enable)
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    } finally {
      bulkWorking = false
      await loadMods()
    }
  }

  function toggleSelect(fileName: string, e?: Event) {
    e?.stopPropagation()
    const next = new Set(selected)
    if (next.has(fileName)) next.delete(fileName)
    else next.add(fileName)
    selected = next
  }
  function clearSelection() { selected = new Set() }
  function selectAllVisible() { selected = new Set(visibleMods.map(m => m.fileName)) }

  const selectedModsPreview = $derived.by(() => {
    if (selected.size === 0) return []
    const list: ModEntry[] = []
    for (const f of selected) {
      const m = mods.find(x => x.fileName === f)
      if (m) list.push(m)
      if (list.length >= 3) break
    }
    return list
  })

  async function bulkEnable(enable: boolean) {
    if (bulkWorking || selected.size === 0) return
    bulkWorking = true
    try {
      const files = [...selected]
      for (const f of files) {
        const m = mods.find(x => x.fileName === f)
        if (m && m.enabled !== enable) await App.ToggleMod(packId, f, enable)
      }
      clearSelection()
      await loadMods()
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    } finally {
      bulkWorking = false
    }
  }

  async function bulkDelete() {
    if (bulkWorking || selected.size === 0) return
    const names = [...selected].filter(f => mods.find(x => x.fileName === f)?.sourceKind !== 'folder')
    if (names.length === 0) { toast(t('modsrc.lockedHint'), 'info'); return }
    const ok = await confirmDialog(t('mods.bulkDeleteConfirm', { n: names.length }), names.join(', '), {
      confirmLabel: t('mods.delete'), cancelLabel: t('cancel'), danger: true
    })
    if (!ok) return
    bulkWorking = true
    try {
      const inherited = names.filter(f => mods.find(x => x.fileName === f)?.inheritedFrom)
      if (inherited.length) await App.SkipInheritedMods(packId, inherited)
      for (const f of names) if (!inherited.includes(f)) await App.DeleteMod(packId, f)
      deletedToast(names)
      clearSelection()
      await loadMods()
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    } finally {
      bulkWorking = false
    }
  }

  let menuFor = $state('')
  let groupPickOpen = $state(false)
  function toggleRowMenu(fileName: string, e?: Event) {
    e?.stopPropagation()
    menuFor = menuFor === fileName ? '' : fileName
    groupPickOpen = false
  }
  function closeRowMenu() { menuFor = '' }

  // Меню «Ще» з рідше потрібними інструментами.
  let toolsOpen = $state(false)
  let toolsEl = $state<HTMLElement | null>(null)
  $effect(() => {
    if (!toolsOpen) return
    const away = (e: PointerEvent) => { if (!toolsEl?.contains(e.target as Node)) toolsOpen = false }
    const esc = (e: KeyboardEvent) => { if (e.key === 'Escape') { e.stopPropagation(); toolsOpen = false } }
    window.addEventListener('pointerdown', away, true)
    window.addEventListener('keydown', esc, true)
    return () => { window.removeEventListener('pointerdown', away, true); window.removeEventListener('keydown', esc, true) }
  })

  // Клік по іконці/назві мода → сторінка мода в Браузері контенту. Якщо фонова перевірка ще не знайшла проєкт — шукаємо його зараз (як «Отримати посилання»).
  let openingPage = $state('')
  async function revealModFile(path: string) {
    try { await App.RevealPath(path) } catch (e: any) { toast(t('error.withMessage', { message: e }), 'error') }
  }
  async function openModPage(m: ModEntry) {
    // Мод з файла-джерела: показуємо, звідки він копіюється.
    if (m.sourceKind === 'file' && m.sourcePath) return revealModFile(m.sourcePath)
    if (m.originExact && m.originPath) return revealModFile(m.originPath)
    if (!onOpenModPage || openingPage) return
    if (m.projectId && m.source && m.source !== 'unknown') {
      onOpenModPage(m.source, m.projectId)
      return
    }
    openingPage = m.fileName
    try {
      const ref = await App.GetModProjectRef(packId, m.fileName, mcVersion, loader)
      if (ref?.projectId && ref.source) onOpenModPage(ref.source, ref.projectId)
      else if (m.originPath) await revealModFile(m.originPath)
      else toast(t('mods.pageNotFound'), 'info', 7000, onSearchMods ? { label: t('mods.findByName'), onClick: () => onSearchMods?.(m.name) } : undefined)
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    } finally {
      openingPage = ''
    }
  }
  function isModPageClickable(m: ModEntry): boolean {
    if (m.sourceKind === 'file') return !!m.sourcePath && !m.sourceMissing
    return !!onOpenModPage || !!m.originPath
  }

  let importing = $state(false)

  // Новий jar не займає жодного відкритого файлу, тож додавати можна й під час гри: він запрацює після перезапуску.
  async function pickAndImportFiles() {
    if (importing) return
    try {
      const paths = await App.PickModFiles()
      if (!paths || paths.length === 0) return
      await importFiles(paths)
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    }
  }

  async function importFiles(paths: string[]) {
    importing = true
    try {
      if (!(await confirmMods(paths))) return
      const res = await App.ImportModFiles(packId, paths)
      const imported = res?.imported ?? []
      const skipped = res?.skipped ?? []
      const failed = res?.failed ?? []
      if (imported.length > 0) toast(t('mods.importedCount', { n: imported.length }), 'success')
      if (skipped.length > 0) toast(t('mods.importSkipped', { n: skipped.length }), 'info')
      if (failed.length > 0) toast(t('mods.importFailed', { n: failed.length }), 'error')
      await loadMods()
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    } finally {
      importing = false
    }
  }

  function onModsDrop(paths: string[]) {
    const jars = paths.filter((p) => p.toLowerCase().endsWith('.jar'))
    if (jars.length > 0) importFiles(jars)
    else toast(t('mods.dropOnlyJar'), 'info')
  }

  const updatesCount = $derived(mods.filter(m => m.hasUpdate).length)
  const disabledCount = $derived(mods.filter(m => !m.enabled).length)
  const incompatibleCount = $derived(mods.filter(m => m.incompatible).length)

  // Дублікати й потрібні моди відкриває сам гравець: самі вони з'являються лише кнопкою в рядку стану й нічого не зсувають.
  let notice = $state<'' | 'dups' | 'missing'>('')
  const toggleNotice = (what: 'dups' | 'missing') => { notice = notice === what ? '' : what }
  const dupGroups = $derived.by(() => {
    const byId = new Map<string, ModEntry[]>()
    for (const m of mods) {
      if (!m.id) continue
      const arr = byId.get(m.id)
      if (arr) arr.push(m)
      else byId.set(m.id, [m])
    }
    return [...byId.values()]
      .filter(g => g.length > 1)
      .sort((a, b) => a[0].name.localeCompare(b[0].name))
  })
  const dupGroupCount = $derived(dupGroups.reduce((n, g) => n + g.length, 0))
  const dupGroupExtra = $derived(dupGroups.reduce((n, g) => n + g.length - 1, 0))

  let dupSearch = $state('')
  function dupFileMatches(f: ModEntry, q: string): boolean {
    if (!q) return true
    return f.name.toLowerCase().includes(q) ||
      f.fileName.toLowerCase().includes(q) ||
      (f.version || '').toLowerCase().includes(q) ||
      (f.author || '').toLowerCase().includes(q)
  }
  const filteredDupGroups = $derived.by(() => {
    const q = dupSearch.trim().toLowerCase()
    if (!q) return dupGroups
    return dupGroups.filter(g => g.some(m => dupFileMatches(m, q)))
  })
  const filteredDupCount = $derived(filteredDupGroups.reduce((n, g) => n + g.length, 0))
  $effect(() => {
    if (dupFocusSignal <= 0) return
    notice = 'dups'
    dupSearch = ''
    setTimeout(() => {
      const el = document.querySelector('.dup-widget') as HTMLElement | null
      el?.scrollIntoView({ behavior: 'smooth', block: 'start' })
      el?.animate(
        [
          { boxShadow: '0 0 0 0 rgba(239,68,68,0)' },
          { boxShadow: '0 0 0 6px rgba(239,68,68,.28)' },
          { boxShadow: '0 0 0 0 rgba(239,68,68,0)' }
        ],
        { duration: 900, easing: 'ease-out' }
      )
    }, 350)
  })

  let dupKeep = $state<Record<string, string>>({})
  function setDupKeep(groupId: string, fileName: string) {
    dupKeep = { ...dupKeep, [groupId]: fileName }
  }
  function keepNameFor(g: ModEntry[]): string {
    const chosen = dupKeep[g[0].id]
    if (chosen && g.some(m => m.fileName === chosen)) return chosen
    return [...g].sort((a, b) => (b.installedDate || '').localeCompare(a.installedDate || ''))[0].fileName
  }

  // Видалити один файл з групи дублікатів (кнопка на рядку копії).
  async function deleteDupFile(group: ModEntry[], f: ModEntry) {
    const ok = await confirmDialog(
      t('mods.deleteConfirm', { name: f.name }),
      f.fileName,
      { confirmLabel: t('mods.delete'), cancelLabel: t('cancel'), danger: true }
    )
    if (!ok) return
    bulkWorking = true
    try {
      await App.DeleteMod(packId, f.fileName)
      deletedToast([f.fileName])
      await loadMods()
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    } finally {
      bulkWorking = false
    }
  }

  // Видалити всі файли групи, окрім обраного (keepNameFor) — лишаємо один «правильний» екземпляр і прибираємо копії одним кліком.
  async function deleteDupGroup(group: ModEntry[]) {
    if (group.length < 2) return
    const keep = keepNameFor(group)
    const toDelete = group.filter(m => m.fileName !== keep)
    const ok = await confirmDialog(
      t('mods.dupGroupDeleteConfirm', { n: toDelete.length, name: keep }),
      toDelete.map(m => m.fileName).join('\n'),
      { confirmLabel: t('mods.delete'), cancelLabel: t('cancel'), danger: true }
    )
    if (!ok) return
    bulkWorking = true
    try {
      for (const f of toDelete) await App.DeleteMod(packId, f.fileName)
      deletedToast(toDelete.map(m => m.fileName))
      await loadMods()
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    } finally {
      bulkWorking = false
    }
  }

  const dateMemo = new Map<string, string>()
  function modKey(m: ModEntry): string {
    return ((m.projectId || m.name || m.fileName) + '').toLowerCase()
  }
  function stableDate(m: ModEntry): string {
    const k = modKey(m)
    let d = dateMemo.get(k)
    if (d === undefined) { d = m.installedDate || ''; dateMemo.set(k, d) }
    return d
  }

  // Чи однакові два записи мода: незмінені рядки списку не перемальовуються.
  function sameMod(a: ModEntry, b: ModEntry): boolean {
    const ka = Object.keys(a) as (keyof ModEntry)[]
    if (ka.length !== Object.keys(b).length) return false
    for (const k of ka) {
      const x = a[k], y = b[k]
      if (x !== y && JSON.stringify(x) !== JSON.stringify(y)) return false
    }
    return true
  }
  function setModsQuiet(next: ModEntry[]) {
    const prev = new Map(mods.map(m => [m.fileName, m]))
    let changed = next.length !== mods.length
    const merged = next.map((m, i) => {
      const p = prev.get(m.fileName)
      if (p && sameMod(p, m)) { if (mods[i] !== p) changed = true; return p }
      changed = true
      return m
    })
    if (changed) mods = merged
  }

  let animateRows = $state(true)
  let animateTimer: ReturnType<typeof setTimeout> | undefined
  $effect(() => {
    if (mods.length > 0 && animateRows && !animateTimer) {
      animateTimer = setTimeout(() => { animateRows = false }, 700)
    }
  })

  // Порядок рядків після першого показу міняє лише гравець: відповіді каталогів не пересувають їх під курсором.
  let heldOrder = $state.raw<Map<string, number> | null>(null)
  const orderKeys = (m: ModEntry) => (m.id ? ['id:' + m.id, m.fileName] : [m.fileName])
  function heldAt(m: ModEntry): number {
    // Оновлений мод має нову назву файлу, тож його місце шукаємо ще й за id; щойно доданий стає першим.
    return heldOrder!.get(m.fileName) ?? (m.id ? heldOrder!.get('id:' + m.id) : undefined) ?? -1
  }
  const visibleMods = $derived.by(() => {
    let list = mods
    if (search.trim()) {
      const q = search.trim().toLowerCase()
      list = list.filter(m =>
        m.name.toLowerCase().includes(q) ||
        (m.author || '').toLowerCase().includes(q) ||
        m.fileName.toLowerCase().includes(q)
      )
    }
    switch (filter) {
      case 'updates': list = list.filter(m => m.hasUpdate); break
      case 'enabled': list = list.filter(m => m.enabled); break
      case 'disabled': list = list.filter(m => !m.enabled); break
    }
    if (activeGroup === '-') list = list.filter(m => !groupOf.has(groupKey(m)))
    else if (activeGroup) list = list.filter(m => groupOf.get(groupKey(m))?.id === activeGroup)
    const arr = [...list]
    if (heldOrder) return arr.sort((a, b) => heldAt(a) - heldAt(b))
    if (sort === 'name') arr.sort((a, b) => a.name.localeCompare(b.name))
    else if (sort === 'update') arr.sort((a, b) => Number(b.hasUpdate) - Number(a.hasUpdate) || a.name.localeCompare(b.name))
    else arr.sort((a, b) => stableDate(b).localeCompare(stableDate(a)))
    arr.sort((a, b) => Number(!!b.incompatible) - Number(!!a.incompatible))
    return arr
  })

  const vw = new VirtualWindow({ min: 60, buffer: 6, gap: 8, rowSelector: '.mod-row', estimate: 70 })
  let listEl = $state<HTMLElement | undefined>()
  $effect(() => {
    const el = listEl
    if (!el) return
    vw.attach(el)
    return () => vw.detach()
  })
  $effect(() => { vw.setKeys(visibleMods.map((m) => m.fileName)) })
  $effect(() => {
    void sort; void search; void filter; void activeGroup; void packId // новий порядок просить сам гравець
    const ready = mods.length > 0
    // «Спершу оновлення» має сенс лише тоді, коли перевірка закінчилась.
    if (sort === 'update') void updateChecking
    untrack(() => {
      heldOrder = null
      if (!ready) return
      const order = new Map<string, number>()
      visibleMods.forEach((m, i) => { for (const k of orderKeys(m)) if (!order.has(k)) order.set(k, i) })
      heldOrder = order
    })
  })
  const virtual = $derived(vw.active)
  const renderedMods = $derived(virtual ? visibleMods.slice(vw.start, vw.end) : visibleMods)

  let haveCheckedOnce = $state(false)

  let suggestedMods = $state<SuggestedMod[]>([])
  let suggestedLoading = $state(false)
  let installingSuggested = $state<string | null>(null)
  let dismissedSuggestIds = $state<Set<string>>(new Set())

  async function loadSuggestedMods(scanId = packId) {
    if (!mcVersion || !loader || isPlugins) { suggestedMods = []; return }
    suggestedLoading = true
    try {
      const list = (await App.GetSuggestedMods(scanId, mcVersion, loader)) || []
      if (scanId === packId) suggestedMods = list
    } catch {
      if (scanId === packId) suggestedMods = []
    } finally {
      if (scanId === packId) suggestedLoading = false
    }
  }

  async function installSuggested(s: SuggestedMod) {
    if (installingSuggested) return
    if (!guardNotRunning()) return
    installingSuggested = s.depId
    try {
      const res = await App.InstallSuggestedMod(packId, s.depId, mcVersion, loader)
      if (res?.success) {
        toast(t('mods.suggested.installed', { name: s.name || s.depId }), 'success')
        suggestedMods = suggestedMods.filter(x => x.depId !== s.depId)
        await loadMods()
      } else {
        toast(res?.message || t('error.generic'), 'error')
      }
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    } finally {
      installingSuggested = null
    }
  }

  function dismissSuggested(depId: string) {
    dismissedSuggestIds = new Set([...dismissedSuggestIds, depId])
  }

  const visibleSuggestedMods = $derived(suggestedMods.filter(s => !dismissedSuggestIds.has(s.depId)))

  // scanId — за замовчуванням поточний packId.
  async function loadMods(scanId = packId): Promise<ModEntry[]> {
    const forThisPack = scanId === packId
    if (forThisPack) { if (mods.length === 0) scanning = true; err = '' }
    try {
      const raw = canCheckUpdates
        ? await App.ScanModsWithCachedUpdates(scanId, mcVersion, loader)
        : await App.ScanModsFull(scanId)
      const list = raw ?? []
      if (scanId === currentScanId || scanId === packId) setModsQuiet(list)
      return list
    } catch (e: any) {
      if (scanId === packId) err = String(e?.message ?? e)
      return []
    } finally {
      if (scanId === packId) scanning = false
    }
  }

  // Друга, мережева хвиля перевірки сумісності: питає Modrinth/CurseForge лише для модів, які локальний скан щойно позначив.
  async function verifyIncompatible(scanId = packId) {
    if (!mcVersion || !loader) return
    const hasIncompatible = mods.some(m => m.incompatible)
    if (!hasIncompatible) return
    try {
      const changed = await App.VerifyIncompatibleMods(scanId, mcVersion, loader)
      if (scanId !== packId || !changed || changed.length === 0) return
      const byFile = new Map(changed.map(m => [m.fileName, m]))
      mods = mods.map(m => byFile.get(m.fileName) ?? m)
    } catch { }
  }

  let lastScrollTop = 0
  let userScrollAt = 0
  let rootEl = $state<HTMLElement | undefined>()
  function scrollParentOf(el: HTMLElement | undefined): HTMLElement | null {
    let p = el?.parentElement ?? null
    while (p && p !== document.body) {
      const oy = getComputedStyle(p).overflowY
      if (oy === 'auto' || oy === 'scroll' || oy === 'overlay') return p
      p = p.parentElement
    }
    return document.querySelector('.content') as HTMLElement | null
  }
  $effect(() => {
    const el = scrollParentOf(rootEl)
    if (!el) return
    const markUser = () => { userScrollAt = Date.now() }
    const onScr = () => {
      if (el.scrollTop < 4 && lastScrollTop > 40 && Date.now() - userScrollAt > 600) {
        const want = lastScrollTop
        requestAnimationFrame(() => { if (el.scrollTop < 4) el.scrollTop = want })
        return
      }
      lastScrollTop = el.scrollTop
    }
    el.addEventListener('scroll', onScr, { passive: true })
    window.addEventListener('wheel', markUser, { passive: true })
    window.addEventListener('touchmove', markUser, { passive: true })
    window.addEventListener('keydown', markUser)
    window.addEventListener('pointerdown', markUser)
    return () => {
      el.removeEventListener('scroll', onScr)
      window.removeEventListener('wheel', markUser)
      window.removeEventListener('touchmove', markUser)
      window.removeEventListener('keydown', markUser)
      window.removeEventListener('pointerdown', markUser)
    }
  })

  async function checkUpdates(force = false, scanId = packId) {
    if (!canCheckUpdates || updateChecking) return
    if (!force && haveCheckedOnce) return
    if (mods.length === 0) {
      haveCheckedOnce = true
      return
    }
    updateChecking = true
    checkDone = 0
    checkTotal = 0
    try {
      const list = await App.RefreshModUpdates(scanId, mcVersion, loader)
      if (scanId === currentScanId || scanId === packId) {
        setModsQuiet(list)
        haveCheckedOnce = true
      }
    } catch (e: any) {
      if (scanId === packId) toast(t('error.withMessage', { message: e }), 'error')
    } finally {
      if (scanId === packId) updateChecking = false
    }
  }

  let currentScanId = ''

  $effect(() => {
    const id = packId
    void mcVersion
    void loader
    untrack(() => startScanCycle(id))
  })

  let lastCyclePack = ''
  $effect(() => { if (mods.length || !scanning) rememberList('mods:' + lastCyclePack, mods) })
  function startScanCycle(id: string) {
    currentScanId = id
    const samePack = id === lastCyclePack
    lastCyclePack = id
    if (!samePack) {
      const known = recallList<ModEntry>('mods:' + id)
      mods = known ?? []
      if (!known) {
        expected = recallCount('mods:' + id)
        App.CountContent(id, 'mods').then((n) => { if (currentScanId === id) expected = n }).catch(() => {})
      }
      dateMemo.clear()
      animateRows = true
      clearTimeout(animateTimer); animateTimer = undefined
      dismissedSuggestIds = new Set()
      suggestedMods = []
      notice = ''
    }
    haveCheckedOnce = false
    tempMods = {}
    loadTempMods()
    loadMods(id).then(list => {
      if (currentScanId !== id) return
      const allKnown = list.length === 0 || list.every(m => m.status === 'done')
      if (canCheckUpdates && !allKnown) checkUpdates(true, id)
      verifyIncompatible(id)
    })
    loadSuggestedMods(id)
  }

  onMount(() => {
    loadTempModsDefaultAction()
    function applyProgress(p: any) {
      if (p?.packId !== packId) return
      checkDone = p.done ?? checkDone
      checkTotal = p.total ?? checkTotal
      if (p.phase === 'update') {
        updateAllProgress = `${p.current ?? 0}/${p.total ?? 0}`
        updateAllBytes = p.bytes !== undefined ? { bytes: p.bytes, size: p.size ?? -1 } : null
      } else if (typeof p.phase === 'string' && p.phase.startsWith('one-')
                 && updateOneRunning && p.fileName === updateOneMod?.fileName) {
        updateOneStage = { phase: p.phase.slice(4), bytes: p.bytes ?? 0, size: p.size ?? -1 }
      }
    }
    const off = on('mods:update-progress:batch', (batch: any[]) => {
      if (!Array.isArray(batch)) return
      for (const p of batch) applyProgress(p)
    })
    const offOne = on('mods:update-one:batch', (batch: any[]) => {
      if (!Array.isArray(batch) || batch.length === 0) return
      let next: ModEntry[] | null = null
      let index: Map<string, number> | null = null
      for (const p of batch) {
        if (p?.packId !== packId || !p?.fileName || !p?.mod) continue
        const upd = p.mod as Partial<ModEntry>
        if (!index) {
          index = new Map()
          mods.forEach((x, i) => index!.set(x.fileName, i))
        }
        const idx = index.get(p.fileName)
        if (idx === undefined) continue
        if (!next) next = mods.slice()
        const m: ModEntry = { ...next[idx] }
        if (upd.status) m.status = upd.status
        if (upd.hasUpdate !== undefined) m.hasUpdate = upd.hasUpdate
        if (upd.latestVersion !== undefined) m.latestVersion = upd.latestVersion
        if (upd.latestUrl !== undefined) m.latestUrl = upd.latestUrl
        if (upd.source !== undefined) m.source = upd.source
        if (upd.projectId !== undefined) m.projectId = upd.projectId
        if (upd.projectSlug !== undefined) m.projectSlug = upd.projectSlug
        if (upd.iconUrl !== undefined) m.iconUrl = upd.iconUrl
        // Назва/автор/версія з Modrinth — для модів, у jar яких цього немає.
        if (upd.name) m.name = upd.name
        if (upd.author) m.author = upd.author
        if (upd.version) m.version = upd.version
        next[idx] = m
      }
      if (next) mods = next
    })
    const offDir = on('mods:dir-changed', async (p: any) => {
      if (p?.packId !== packId) return
      const prevFiles = new Set(mods.map(m => m.fileName))
      const list = await loadMods()
      const added = list.filter(m => !prevFiles.has(m.fileName))
      if (added.length > 0 && canCheckUpdates) {
        checkUpdates(true)
      }
    })
    const offChanged = on('mods:changed', (changedPackId: string) => {
      if (changedPackId !== packId) return
      loadMods()
      loadTempMods()
    })
    return () => { off(); offOne(); offDir(); offChanged() }
  })

  let sourcesOpen = $state(false)
  let graphOpen = $state(false)
  const folderLocked = $derived(mods.length > 0 && mods.every(m => m.sourceKind === 'folder'))

  async function toggleMod(m: ModEntry) {
    try {
      await App.ToggleMod(packId, m.fileName, !m.enabled)
      await loadMods()
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    }
  }

  async function openVersion(m: ModEntry) {
    if (!guardNotRunning([m])) return
    versionMod = m
    versionOpts = []
    selectedVersionKey = ''
    versionLoading = true
    try {
      versionOpts = (await App.GetModVersions(packId, m.fileName, mcVersion, loader)) || []
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
      versionMod = null
    } finally {
      versionLoading = false
    }
  }

  async function installVersion(opt: ModVersionOption) {
    if (!versionMod || installingVersion) return
    if (!guardNotRunning([versionMod])) return
    installingVersion = true
    try {
      await App.InstallModVersion(packId, versionMod.fileName, opt)
      toast(t('mods.versionInstalled'), 'success')
      versionMod = null
      await loadMods()
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    } finally {
      installingVersion = false
    }
  }

  // Клік по кнопці «оновити» на картці мода — НЕ оновлює одразу, а відкриває підтвердження з опцією створити резервну копію поточного.
  function updateOne(m: ModEntry) {
    if (!guardNotRunning([m])) return
    updateOneMod = m
    updateOneBackup = true
  }

  async function confirmUpdateOne() {
    if (!updateOneMod || updateOneRunning) return
    if (!guardNotRunning([updateOneMod])) return
    const m = updateOneMod
    updateOneStage = { phase: 'prepare', bytes: 0, size: -1 }
    updateOneRunning = true
    try {
      await App.UpdateOneMod(packId, m, updateOneBackup)
      toast(t('mods.updated'), 'success')
      if (updateOneBackup) toast(t('mods.backupCreated'), 'info')
      updateOneMod = null
      await loadMods()
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    } finally {
      updateOneRunning = false
    }
  }

  async function inheritedAction(m: ModEntry) {
    try {
      await App.SetInheritedMod(packId, m.fileName, 'mine')
      await loadMods()
    } catch (e: any) { toast(String(e?.message ?? e), 'error', 6000) }
  }

  // Мод основи не видаляється, а перестає братися саме в цей варіант.
  async function skipInherited(m: ModEntry) {
    deleting = m.fileName
    try {
      await App.SkipInheritedMods(packId, [m.fileName])
      toast(t('multi.modSkipped', { name: m.name }), 'success')
      await loadMods()
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    } finally {
      deleting = ''
    }
  }

  async function deleteMod(m: ModEntry) {
    if (m.inheritedFrom) return skipInherited(m)
    if (m.sourceKind === 'folder') { toast(t('modsrc.lockedHint'), 'info'); return }
    const unlink = m.sourceKind === 'file'
    const ok = await confirmDialog(unlink ? t('modsrc.detachTitle') : t('mods.deleteConfirm', { name: m.name }),
      unlink ? t(running ? 'modsrc.detachBodyLive' : 'modsrc.detachBodyFile') : m.fileName, {
      confirmLabel: unlink ? t('modsrc.detach') : t('mods.delete'), cancelLabel: t('cancel'), danger: true
    })
    if (!ok) return
    deleting = m.fileName
    try {
      await App.DeleteMod(packId, m.fileName)
      deletedToast([m.fileName])
      await loadMods()
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    } finally {
      deleting = ''
    }
  }

  let tempModDialog = $state<{ mod: ModEntry; date: string; action: 'delete' | 'disable'; includeDeps: boolean; saving: boolean } | null>(null)

  function openTempModDialog(m: ModEntry) {
    const existing = tempModFor(m.fileName)
    const defaultDate = existing
      ? new Date(existing.expiresAt)
      : new Date(Date.now() + 7 * 86400 * 1000)
    tempModDialog = {
      mod: m,
      date: defaultDate.toISOString().slice(0, 10),
      action: (existing?.action as 'delete' | 'disable') ?? (settingsTempModsDeleteByDefault ? 'delete' : 'disable'),
      includeDeps: false,
      saving: false,
    }
  }

  async function submitTempModDialog() {
    if (!tempModDialog) return
    const { mod, date, action, includeDeps } = tempModDialog
    if (!date) return
    const expiresAt = new Date(date + 'T00:00:00')
    if (isNaN(expiresAt.getTime())) return
    tempModDialog = { ...tempModDialog, saving: true }
    try {
      await App.SetModExpiry(packId, mod.fileName, expiresAt.toISOString(), action, includeDeps)
      tempModDialog = null
      await loadTempMods()
      toast(t('mods.temp.saved'), 'success')
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
      tempModDialog = tempModDialog ? { ...tempModDialog, saving: false } : tempModDialog
    }
  }

  async function removeTempMod(m: ModEntry) {
    try {
      await App.RemoveModExpiry(packId, m.fileName)
      await loadTempMods()
      toast(t('mods.temp.removed'), 'success')
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    }
  }

  async function openModsFolder() {
    try {
      await App.OpenModsFolder(packId)
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    }
  }

  async function revealMod(fileName: string) {
    try {
      await App.RevealModFile(packId, fileName)
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    }
  }

  let copyingLink = $state('')
  async function copyModLink(m: ModEntry) {
    if (copyingLink === m.fileName) return
    copyingLink = m.fileName
    try {
      const url = await App.GetModPageLink(packId, m.fileName, mcVersion, loader)
      if (!url) {
        toast(t('mods.copyLinkFailed'), 'error')
        return
      }
      await App.CopyToClipboard(url)
      toast(t('mods.copyLinkDone'), 'success')
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    } finally {
      copyingLink = ''
    }
  }

  async function runUpdateAll() {
    if (updateAllRunning) return
    if (!guardNotRunning()) return
    updateAllRunning = true
    updateAllProgress = ''
    updateAllBytes = null
    try {
      const res = await App.UpdateAllMods(packId, mcVersion, loader, updateAllBackup)
      const updated = res?.updated ?? []
      const failed = res?.failed ?? []
      if (updated.length) toast(t('mods.updatedCount', { n: updated.length }), 'success')
      if (failed.length) toast(t('mods.updateFailed', { n: failed.length }), 'error')
      if (res?.backedUp) toast(t('mods.backupCreated'), 'info')
      updateAllOpen = false
      await loadMods()
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
      App.AppendLauncherError('runUpdateAll', String(e), '')
    } finally {
      updateAllRunning = false
    }
  }

  async function openBackups() {
    backupsOpen = true
    try {
      backups = (await App.ListModBackups(packId)) || []
    } catch {
      backups = []
    }
  }

  let migrateOpen = $state(false)
  let portOpen = $state(false)
  let compareOpen = $state(false)
  let migrationTargets = $state<MigrationPack[]>([])
  const comparePicker = $derived(withMigrationTargets(packPicker, migrationTargets.filter(p => packPicker ? p.kind === 'server' : true)))
  onMount(() => {
    App.GetMigrationPacks(packId).then(list => { migrationTargets = list ?? [] }).catch(() => {})
  })
  let exportOpen = $state(false)
  let exportSelectedFiles = $state<string[]>([])

  // Копіювання посилання на сторінку мода з запису бек-апу (якщо вона збереглась на момент створення копії — див. SourceURL у бекенді).
  async function copyBackupSource(b: ModBackupEntry) {
    if (!b.sourceUrl) return
    try {
      await App.CopyToClipboard(b.sourceUrl)
      toast(t('mods.copyLinkDone'), 'success')
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    }
  }

  async function restoreBackup(b: ModBackupEntry) {
    if (!guardNotRunning()) return
    const ok = await confirmDialog(t('mods.restoreConfirm', { name: b.name }), t('mods.restoreHint'), {
      confirmLabel: t('mods.restore'), cancelLabel: t('cancel'), danger: true
    })
    if (!ok) return
    restoringId = b.id
    try {
      await App.RestoreModBackup(packId, b)
      toast(t('mods.restored'), 'success')
      await loadMods()
      backups = (await App.ListModBackups(packId)) || []
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    } finally {
      restoringId = ''
    }
  }

  // Ім'я файлу для показу в UI: без технічного суфікса ".disabled" — стан вимкнення показує окремий бейдж, тож дублювати його довгим.
  function displayFileName(fileName: string): string {
    return fileName.endsWith('.disabled') ? fileName.slice(0, -'.disabled'.length) : fileName
  }


  // Ключ мода тут — та сама FileName, за якою фронтенд звіряється зі сканованим списком.
  function tempModFor(fileName: string): TempModInfo | undefined {
    return tempMods[fileName]
  }

  // Людський формат «часу до видалення»: днів достатньо для типового випадку (дата на кшталт «1 вересня»), години/хвилини — коли.
  function fmtTimeRemaining(seconds: number): string {
    if (seconds <= 0) return t('mods.temp.soon')
    const days = Math.floor(seconds / 86400)
    if (days >= 1) return t('mods.temp.inDays', { days })
    const hours = Math.floor(seconds / 3600)
    if (hours >= 1) return t('mods.temp.inHours', { hours })
    const minutes = Math.max(1, Math.floor(seconds / 60))
    return t('mods.temp.inMinutes', { minutes })
  }

  function versionTypeLabel(vt?: string): string {
    switch (vt) {
      case 'beta': return t('mods.versionBeta')
      case 'alpha': return t('mods.versionAlpha')
      default: return t('mods.versionRelease')
    }
  }
</script>

<div class="mods" bind:this={rootEl}>
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="mods-toolbar" onclick={closeRowMenu} style={`--mt-top:${stickyTop}px`}>
    <div class="mt-group mt-group-main">
      <SearchField bind:value={search} placeholder={t('mods.search')} />
      <SelectField
        value={filter}
        options={[
          { value: 'all', label: t('mods.filterAll') },
          { value: 'updates', label: t('mods.filterUpdates') },
          { value: 'enabled', label: t('mods.filterEnabled') },
          { value: 'disabled', label: t('mods.filterDisabled') },
        ]}
        onchange={(v: string) => { filter = v as 'all' | 'updates' | 'enabled' | 'disabled' }}
        minWidth="130px"
        ariaLabel={t('mods.filter')}
      />
      <SelectField
        value={sort}
        options={[
          { value: 'date', label: t('mods.sortDate') },
          { value: 'name', label: t('mods.sortName') },
          { value: 'update', label: t('mods.sortUpdate') },
        ]}
        onchange={(v: string) => { sort = v as 'name' | 'date' | 'update' }}
        minWidth="130px"
        ariaLabel={t('mods.sort')}
      />
    </div>
    <div class="mt-group mt-group-actions">
      {#if onSearchMods}
        <button class="btn btn-ghost btn-sm" onclick={() => onSearchMods?.()} use:launcherTip={t('mods.searchOnline')}>
          <i class="ti ti-world-search"></i> {t('mods.searchOnline')}
        </button>
      {/if}
      <button class="btn btn-ghost btn-sm" onclick={pickAndImportFiles} disabled={importing} use:launcherTip={t('mods.addMod')}>
        {#if importing}<i class="ti ti-loader spin"></i>{:else}<i class="ti ti-file-plus"></i>{/if} {t('mods.addMod')}
      </button>
      <span class="mt-spacer"></span>
      <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
      <div class="row-menu-wrap" bind:this={toolsEl} onclick={(e) => { if ((e.target as Element).closest('.row-menu button')) toolsOpen = false }}>
        <button class="btn btn-ghost btn-sm" aria-haspopup="true" aria-expanded={toolsOpen} onclick={() => (toolsOpen = !toolsOpen)}>
          <i class="ti ti-tools"></i> {t('mods.tools')} <i class="ti ti-chevron-{toolsOpen ? 'up' : 'down'}"></i>
        </button>
        {#if toolsOpen}
          <div use:fitMenu class="row-menu tools-menu">
            <button onclick={() => loadMods()}><i class="ti ti-refresh"></i> {t('mods.rescan')}</button>
            <button onclick={openModsFolder}><i class="ti ti-folder"></i> {t('mods.openFolder')}</button>
            <button onclick={() => sourcesOpen = true}><i class="ti ti-link"></i> {t('modsrc.title')}</button>
            {#if !isPlugins}
              <button onclick={() => graphOpen = true}><i class="ti ti-hierarchy-3"></i> {t('modgraph.title')}</button>
            {/if}
            <button onclick={openBackups}><i class="ti ti-archive"></i> {t('mods.backups')}</button>
            <button onclick={() => migrateOpen = true}><i class="ti ti-arrows-right-left"></i> {t('mods.migrate')}</button>
            {#if isServer && !isPlugins}
              <button onclick={() => portOpen = true}><i class="ti ti-server-bolt"></i> {t('mods.port.title')}</button>
            {/if}
            {#if comparePicker.items.length > 0}
              <button onclick={() => compareOpen = true}><i class="ti ti-git-compare"></i> {t('mods.compare')}</button>
            {/if}
            <button onclick={() => { exportSelectedFiles = [...selected]; exportOpen = true }}><i class="ti ti-list-details"></i> {t('mods.export.title')}</button>
          </div>
        {/if}
      </div>
      <button class="btn btn-primary btn-sm" onclick={() => updateAllOpen = true}
              disabled={updatesCount === 0 || updateChecking || updateAllRunning}
              use:launcherTip={t('mods.updateAll')}>
        <i class="ti ti-refresh"></i> {t('mods.updateAll')}
        {#if updatesCount > 0}<span class="upd-badge">{updatesCount}</span>{/if}
      </button>
    </div>
  </div>

  <div class="mods-status">
    {#if scanning}
      <span class="ms-item"><i class="ti ti-loader spin"></i> {t('mods.scanning')}</span>
    {:else}
      <span class="ms-item">{isPlugins ? t('servers.content.countPlugins', { n: mods.length }) : t('mods.count', { n: mods.length })}</span>
      {#if updatesCount > 0}<span class="ms-item acc"><i class="ti ti-arrow-up"></i> {t('mods.withUpdates', { n: updatesCount })}</span>{/if}
      {#if disabledCount > 0}<span class="ms-item dim">{t('mods.disabledCount', { n: disabledCount })}</span>{/if}
      {#if dupGroups.length > 0}
        <button type="button" class="ms-chip err" aria-expanded={notice === 'dups'} onclick={() => toggleNotice('dups')}
          use:launcherTip={t('mods.dupGroupsExtra', { n: dupGroupExtra })}>
          <i class="ti ti-copy"></i> {t('mods.dupGroupsTitle', { n: dupGroups.length, m: dupGroupCount })} <i class="ti {notice === 'dups' ? 'ti-chevron-up' : 'ti-chevron-down'}"></i>
        </button>
      {/if}
      {#if visibleSuggestedMods.length > 0}
        <button type="button" class="ms-chip" aria-expanded={notice === 'missing'} onclick={() => toggleNotice('missing')}>
          <i class="ti ti-sparkles"></i> {t('mods.suggested.title')}: {visibleSuggestedMods.length} <i class="ti {notice === 'missing' ? 'ti-chevron-up' : 'ti-chevron-down'}"></i>
        </button>
      {/if}
      {#if incompatibleCount > 0}<span class="ms-item err"><i class="ti ti-alert-triangle"></i> {t('mods.incompatibleCount', { n: incompatibleCount })}</span>{/if}
    {/if}
    {#if updateChecking}
      <span class="ms-item acc"><i class="ti ti-loader spin"></i> {t('mods.checking', { done: checkDone, total: checkTotal })}</span>
    {/if}
    {#if err}<span class="ms-item err">{err}</span>{/if}
  </div>

  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="mods-dropzone" use:fileDrop={{ onfiles: onModsDrop }}
       onclick={closeRowMenu}>
    {#if scanning || mods.length > 0}
      <ModGroupsBar bind:this={groupsBar} {packId} {mods} bind:groups={modGroups} bind:active={activeGroup} {selected}
                    onAssigned={clearSelection} onToggle={toggleGroup} busy={bulkWorking} />
    {/if}
    {#if scanning && mods.length === 0}
      <SkeletonRows count={expected} label={t('mods.scanning')} />
    {:else if mods.length === 0}
      <EmptyState icon="ti-box" title={t('mods.emptyFolderTitle')} hint={t('mods.emptyFolderHint')}>
        {#snippet actions()}
          <button class="btn btn-primary" onclick={pickAndImportFiles} disabled={importing}>
            {#if importing}<i class="ti ti-loader spin"></i>{:else}<i class="ti ti-file-plus"></i>{/if} {t('mods.addMod')}
          </button>
          <button class="btn btn-ghost" onclick={openModsFolder}><i class="ti ti-folder"></i> {t('mods.openFolder')}</button>
          {#if onSearchMods}
            <button class="btn btn-ghost" onclick={() => onSearchMods?.()}><i class="ti ti-world-search"></i> {t('mods.searchOnline')}</button>
          {/if}
        {/snippet}
        {#snippet footnote()}<i class="ti ti-download"></i> {t('mods.emptyDropHint')}{/snippet}
      </EmptyState>
    {:else}
      {#if notice === 'dups' && dupGroups.length > 0}
        <div class="dup-widget">
            <div class="dup-search">
              <i class="ti ti-search"></i>
              <input value={dupSearch} placeholder={t('mods.dupSearch')}
                     oninput={(e: any) => dupSearch = e.target.value} />
              {#if dupSearch}<button aria-label={t('mods.dupSearchClear')} class="dup-search-clear" onclick={() => dupSearch = ''} use:launcherTip={t('mods.dupSearchClear')}><i class="ti ti-x"></i></button>{/if}
            </div>
            {#if filteredDupGroups.length === 0}
              <div class="dup-empty">
                <i class="ti ti-search-off"></i>
                <span>{t('mods.dupSearchEmpty', { q: dupSearch.trim() })}</span>
              </div>
            {:else}
            <div class="dup-groups">
              {#each filteredDupGroups as g (g[0].id)}
                {@const q = dupSearch.trim().toLowerCase()}
                {@const matched = q ? g.filter(m => dupFileMatches(m, q)) : g}
                {@const sorted = [...matched].sort((a, b) => (b.installedDate || '').localeCompare(a.installedDate || ''))}
                {@const keepName = keepNameFor(g)}
                <div class="dup-group">
                  <div class="dup-group-head">
                    <div class="dup-group-ic">
                      {#if g[0].hasIcon}<img use:modIcon={{ packId, fileName: g[0].fileName, rev: g[0].fileSize }} alt="" />
                      {:else if g[0].iconUrl}<img src={g[0].iconUrl} alt="" loading="lazy" />
                      {:else}<i class="ti ti-puzzle"></i>{/if}
                    </div>
                    <div class="dup-group-meta">
                      <div class="dup-group-name" use:launcherTip={g[0].name}>{g[0].name}</div>
                      <div class="dup-group-sub">{t('mods.dupGroupSub', { n: g.length, version: g[0].version || '' })}</div>
                    </div>
                    <span class="dup-group-count">{matched.length}×{#if matched.length < g.length} <i class="ti ti-filter" use:launcherTip={t('mods.dupGroupFiltered', { n: g.length })}></i>{/if}</span>
                    <button aria-label={t('mods.dupGroupDelete')} class="icon-btn del dup-group-del" onclick={() => deleteDupGroup(g)}
                            disabled={bulkWorking} use:launcherTip={t('mods.dupGroupDelete')}>
                      <i class="ti ti-trash"></i>
                    </button>
                  </div>
                  <div class="dup-group-files">
                    {#each sorted as f, fi (f.fileName)}
                      {@const isKeep = f.fileName === keepName}
                      <div class="dup-file rise-in" class:keep={isKeep} style="animation-delay:{Math.min(fi,6)*25}ms">
                        <button aria-label={t('mods.dupKeepThis')} class="dup-file-keep" class:on={isKeep}
                                onclick={() => setDupKeep(g[0].id, f.fileName)}
                                use:launcherTip={t('mods.dupKeepThis')}>
                          <i class="ti {isKeep ? 'ti-circle-check' : 'ti-circle'}"></i>
                        </button>
                        <i class="ti ti-file"></i>
                        <span class="dup-file-name" use:launcherTip={f.fileName}>{f.fileName}</span>
                        <span class="dup-file-meta">{f.version || f.installedDate || ''}</span>
                        {#if isKeep}<span class="dup-keep-badge">{t('mods.dupKeep')}</span>{/if}
                        <button aria-label={t('mods.delete')} class="dup-file-del" onclick={() => deleteDupFile(g, f)} disabled={bulkWorking}
                                use:launcherTip={t('mods.delete')}><i class="ti ti-trash"></i></button>
                      </div>
                    {/each}
                  </div>
                </div>
              {/each}
            </div>
            {/if}
        </div>
      {/if}

      {#if notice === 'missing' && visibleSuggestedMods.length > 0}
        <div class="suggest-mods">
          <div class="suggest-mods-list">
            {#each visibleSuggestedMods as s (s.depId)}
              <div class="suggest-mod-card rise-in">
                {#if s.iconUrl}
                  <img class="suggest-mod-icon" src={s.iconUrl} alt="" />
                {:else}
                  <div class="suggest-mod-icon suggest-mod-icon-fallback"><i class="ti ti-puzzle"></i></div>
                {/if}
                <div class="suggest-mod-info">
                  <span class="suggest-mod-name">{s.name || s.depId}</span>
                  {#if s.requiredBy?.length}
                    <span class="suggest-mod-req">{t('mods.suggested.requiredBy', { names: s.requiredBy.join(', ') })}</span>
                  {/if}
                </div>
                <button class="suggest-mod-install" disabled={installingSuggested === s.depId}
                        onclick={() => installSuggested(s)} use:launcherTip={t('mods.suggested.install')}>
                  {#if installingSuggested === s.depId}
                    <i class="ti ti-loader spin"></i>
                  {:else}
                    <i class="ti ti-download"></i>
                  {/if}
                </button>
                <button aria-label={t('mods.suggested.dismiss')} class="suggest-mod-dismiss" onclick={() => dismissSuggested(s.depId)} use:launcherTip={t('mods.suggested.dismiss')}>
                  <i class="ti ti-x"></i>
                </button>
              </div>
            {/each}
          </div>
        </div>
      {/if}

      {#if visibleMods.length === 0}
        <div class="mods-empty">
          <i class="ti ti-puzzle"></i>
          {t('mods.noMatches')}
        </div>
      {:else}
      <div class="mods-list" class:virt={virtual} bind:this={listEl} style={vw.style}>
        {#each renderedMods as m, i (m.fileName)}
          {@const tint = groupOf.get(groupKey(m))}
          <div class="mod-row" class:grouped={!!tint} style:--gc={tint ? tint.color || 'var(--orange)' : null} class:rise-in={!virtual && animateRows} class:disabled={!m.enabled} class:upd={m.hasUpdate} class:dup={m.isDuplicate}
               class:incompat={m.incompatible} class:selected={selected.has(m.fileName)} class:menu-open={menuFor === m.fileName}
               style={virtual ? '' : `animation-delay:${Math.min(i,14)*24}ms`}>
            <button type="button" role="checkbox" aria-checked={selected.has(m.fileName)}
                    class="mod-check" class:checked={selected.has(m.fileName)}
                    onclick={(e: any) => toggleSelect(m.fileName, e)} aria-label={t('mods.select')}>
              <i class="ti ti-check"></i>
            </button>
            {#if isModPageClickable(m)}
              <button type="button" class="mod-ic clickable" use:launcherTip={m.sourceKind === 'file' ? t('modsrc.openSourceFolder') : t('mods.openPage')}
                      onclick={(e: any) => { e.stopPropagation(); openModPage(m) }}>
                {#if m.hasIcon}<img use:modIcon={{ packId, fileName: m.fileName, rev: m.fileSize }} alt="" />
                {:else if m.iconUrl}<img src={m.iconUrl} alt="" loading="lazy" />
                {:else}<i class="ti ti-puzzle"></i>{/if}
                {#if m.source === 'modrinth'}
                  <span class="mod-src" use:launcherTip={"Modrinth"}><img src={modrinthIcon} alt="Modrinth" loading="lazy" /></span>
                {:else if m.source === 'curseforge'}
                  <span class="mod-src" use:launcherTip={"CurseForge"}><img src={curseforgeIcon} alt="CurseForge" loading="lazy" /></span>
                {/if}
              </button>
            {:else}
              <div class="mod-ic">
                {#if m.hasIcon}<img use:modIcon={{ packId, fileName: m.fileName, rev: m.fileSize }} alt="" />
                {:else if m.iconUrl}<img src={m.iconUrl} alt="" loading="lazy" />
                {:else}<i class="ti ti-puzzle"></i>{/if}
                {#if m.source === 'modrinth'}
                  <span class="mod-src" use:launcherTip={"Modrinth"}><img src={modrinthIcon} alt="Modrinth" loading="lazy" /></span>
                {:else if m.source === 'curseforge'}
                  <span class="mod-src" use:launcherTip={"CurseForge"}><img src={curseforgeIcon} alt="CurseForge" loading="lazy" /></span>
                {/if}
              </div>
            {/if}

            <div class="mod-info">
              <div class="mod-name">
                {#if isModPageClickable(m)}
                  <button type="button" class="mod-name-btn" use:launcherTip={m.sourceKind === 'file' ? t('modsrc.openSourceFolder') : t('mods.openPage')}
                          onclick={(e: any) => { e.stopPropagation(); openModPage(m) }}>{m.name}</button>
                {:else}
                  <span use:launcherTip={m.description || m.name}>{m.name}</span>
                {/if}
                {#if m.inheritedFrom}
                  <span class="src-badge" use:launcherTip={t('multi.modLockedHint')}>
                    <i class="ti ti-lock"></i> {t('multi.from', { name: m.inheritedFrom })}
                  </span>
                  <button type="button" class="icon-btn" aria-label={t('multi.modMine')} use:launcherTip={t('multi.modMine')}
                          onclick={() => inheritedAction(m)}><i class="ti ti-lock-open"></i></button>
                {/if}
                {#if m.sourceKind}
                  <span class="src-badge" class:gone={m.sourceMissing}
                        use:launcherTip={m.sourceMissing ? t('modsrc.sourceGone') : m.sourcePath}>
                    <i class="ti ti-link"></i> {m.sourceKind === 'folder' ? t('modsrc.fromFolder') : t('modsrc.fromFile')}
                  </span>
                {/if}
                {#if !activeGroup && groupOf.get(groupKey(m))}
                  {@const g = groupOf.get(groupKey(m))!}
                  <span class="mod-group" style="--gc:{g.color || 'var(--orange)'}">{g.name}</span>
                {/if}
                {#if m.status === 'checking'}
                  <i class="ti ti-loader spin mod-checking" use:launcherTip={t('mods.checkingOne')}></i>
                {:else if m.hasUpdate}
                  <span class="badge upd" use:launcherTip={t('mods.updateRangeHint', { from: m.version || '?', to: m.latestVersion || '?' })}>
                    <i class="ti ti-arrow-up"></i> {m.version ? m.version + ' → ' : ''}{m.latestVersion}
                  </span>
                {/if}
                {#if m.pendingAction}
                  <span class="badge temp"><i class="ti ti-clock"></i> {t(m.pendingAction === 'remove' ? 'mods.deleteQueued' : 'mods.disableQueued')}</span>
                {:else if !m.enabled}
                  <span class="badge off">{t('mods.off')}</span>
                {/if}
                {#if m.isDuplicate}
                  <span class="badge dup" use:launcherTip={t('mods.duplicateHint')}>
                    <i class="ti ti-copy"></i> {t('mods.duplicate')}
                  </span>
                {/if}
                {#if m.hashed}
                  <span class="badge hashed" use:launcherTip={t('mods.hashedHint')}>
                    <i class="ti ti-fingerprint"></i> {t('mods.hashed')}
                  </span>
                {/if}
                {#if m.incompatible}
                  <span class="badge incompat" use:launcherTip={t('mods.incompatibleHint', { loader: m.incompatibleReason ?? '' })}>
                    <i class="ti ti-plug-x"></i> {t('mods.incompatible')}
                  </span>
                {/if}
                {#if m.viaConnector && !m.incompatible}
                  <span class="badge connector" use:launcherTip={t('mods.viaConnectorHint', { loader: m.loader ?? 'fabric' })}>
                    <i class="ti ti-plug-connected"></i> {t('mods.viaConnector')}
                  </span>
                {/if}
                {#if isServer && m.environment === 'client'}
                  <span class="badge client" use:launcherTip={t('servers.content.clientOnlyHint')}>
                    <i class="ti ti-device-desktop"></i> {t('servers.content.clientOnly')}
                  </span>
                {/if}
                {#if tempModFor(m.fileName)}
                  {@const tm = tempModFor(m.fileName)!}
                  <span class="badge temp" use:launcherTip={t(tm.action === 'delete' ? 'mods.temp.willDeleteAt' : 'mods.temp.willDisableAt', { date: formatDate(tm.expiresAt) })}>
                    <i class="ti ti-clock-hour-4"></i> {fmtTimeRemaining(tm.secondsRemaining)}
                  </span>
                {/if}
              </div>
              <div class="mod-meta">
                {displayFileName(m.fileName)}
                {#if m.author} · {m.author}{/if}
                {#if m.version} · {m.version}{/if}
              </div>
            </div>

            <div class="mod-acts">
              {#if m.hasUpdate && !m.sourceKind}
                <button aria-label={t('mods.updateOne')} class="icon-btn upd" onclick={() => updateOne(m)} use:launcherTip={t('mods.updateOne')}><i class="ti ti-refresh"></i></button>
              {/if}
              <div class="toggle" class:on={m.enabled} role="switch" aria-checked={m.enabled} tabindex="0"
                   onclick={() => toggleMod(m)}
                   onkeydown={(e: any) => { if (e.key === 'Enter' || e.key === ' ') toggleMod(m) }}
                   use:launcherTip={m.enabled ? t('mods.disable') : t('mods.enable')}></div>
              <button aria-label={t('mods.changeVersion')} class="icon-btn" onclick={() => openVersion(m)} disabled={!!m.sourceKind || !!m.inheritedFrom} use:launcherTip={t(m.inheritedFrom ? 'multi.modLockedHint' : 'mods.changeVersion')}>
                <i class="ti ti-versions"></i>
              </button>
              {#if m.pendingAction === 'remove'}
              <button class="icon-btn" aria-label={t('mods.deleteUndo')} onclick={() => undoDelete(m)} use:launcherTip={t('mods.deleteUndo')}><i class="ti ti-arrow-back-up"></i></button>
              {:else}
              <button class="icon-btn del" onclick={() => deleteMod(m)} disabled={deleting === m.fileName || m.sourceKind === 'folder'} use:launcherTip={t(m.inheritedFrom ? 'multi.modSkip' : m.sourceKind === 'file' ? 'modsrc.detach' : 'mods.delete')}>
                {#if deleting === m.fileName}<i class="ti ti-loader spin"></i>{:else}<i class="ti ti-trash"></i>{/if}
              </button>
              {/if}
                <div class="row-menu-wrap">
                <button aria-label={t('mods.moreActions')} class="icon-btn" onclick={(e: any) => toggleRowMenu(m.fileName, e)} use:launcherTip={t('mods.moreActions')}>
                  <i class="ti ti-dots-vertical"></i>
                </button>
                {#if menuFor === m.fileName}
                  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
                  <div use:fitMenu class="row-menu" onclick={(e: any) => e.stopPropagation()}>
                    <button onclick={() => { closeRowMenu(); revealMod(m.fileName) }}>
                      <i class="ti ti-folder"></i> {t('mods.revealInFolder')}
                    </button>
                    <button onclick={() => { closeRowMenu(); copyModLink(m) }} disabled={copyingLink === m.fileName}>
                      {#if copyingLink === m.fileName}<i class="ti ti-loader spin"></i>{:else}<i class="ti ti-link"></i>{/if} {t('mods.copyLink')}
                    </button>
                    <button aria-expanded={groupPickOpen} onclick={() => (groupPickOpen = !groupPickOpen)}>
                      <i class="ti ti-tags"></i> {t('mg.addTo')}
                      <i class="ti ti-chevron-{groupPickOpen ? 'up' : 'down'} rm-end"></i>
                    </button>
                    {#if groupPickOpen}
                      {@const cur = groupOf.get(groupKey(m))}
                      <div class="rm-groups">
                        {#each modGroups as g (g.id)}
                          <button aria-pressed={cur?.id === g.id} onclick={() => { closeRowMenu(); void groupsBar?.assign(g.id, [groupKey(m)]) }}>
                            <span class="rm-dot" style="background:{g.color || 'var(--orange)'}"></span>
                            <span class="rm-name">{g.name}</span>
                            {#if cur?.id === g.id}<i class="ti ti-check rm-end"></i>{/if}
                          </button>
                        {/each}
                        {#if cur}
                          <button onclick={() => { closeRowMenu(); void groupsBar?.assign('-', [groupKey(m)]) }}>
                            <i class="ti ti-x"></i> {t('mg.none')}
                          </button>
                        {/if}
                        <button onclick={() => { closeRowMenu(); groupsBar?.createWith([groupKey(m)]) }}>
                          <i class="ti ti-plus"></i> {t('mg.new')}
                        </button>
                      </div>
                    {/if}
                    {#if tempModFor(m.fileName)}
                      <button onclick={() => { closeRowMenu(); openTempModDialog(m) }}>
                        <i class="ti ti-clock-edit"></i> {t('mods.temp.editMenu')}
                      </button>
                      <button onclick={() => { closeRowMenu(); removeTempMod(m) }}>
                        <i class="ti ti-clock-off"></i> {t('mods.temp.removeMenu')}
                      </button>
                    {:else if !isServer}
                      <button onclick={() => { closeRowMenu(); openTempModDialog(m) }}>
                        <i class="ti ti-clock-plus"></i> {t('mods.temp.setMenu')}
                      </button>
                    {/if}
                  </div>
                {/if}
              </div>
            </div>
          </div>
        {/each}
      </div>
      {/if}
    {/if}
  </div>

  {#if selectMode}
    <div class="bulk-bar">
      <div class="bulk-icons">
        {#each selectedModsPreview as m (m.fileName)}
          <div class="bulk-ic">
            {#if m.hasIcon}<img use:modIcon={{ packId, fileName: m.fileName, rev: m.fileSize }} alt="" />
            {:else if m.iconUrl}<img src={m.iconUrl} alt="" />
            {:else}<i class="ti ti-puzzle"></i>{/if}
          </div>
        {/each}
      </div>
      <span class="bulk-count">{t('mods.selectedCount', { n: selected.size })}</span>
      <div class="mt-spacer"></div>
      <button class="btn btn-ghost btn-sm" onclick={() => bulkEnable(true)} disabled={bulkWorking}>
        <i class="ti ti-power"></i> {t('mods.enable')}
      </button>
      <button class="btn btn-ghost btn-sm" onclick={() => bulkEnable(false)} disabled={bulkWorking}>
        <i class="ti ti-power"></i> {t('mods.disable')}
      </button>
      <SelectField value="" minWidth="130px" ariaLabel={t('mg.move')}
        options={[{ value: '', label: t('mg.move') }, ...modGroups.map((g) => ({ value: g.id, label: g.name })), { value: '-', label: t('mg.none') }, { value: '+', label: t('mg.new') }]}
        onchange={(v: string) => { if (v === '+') groupsBar?.createFromSelection(); else if (v) void groupsBar?.assign(v) }} />
      <button class="btn btn-ghost btn-sm" onclick={selectAllVisible} disabled={bulkWorking} use:launcherTip={t('mods.selectAllVisible')}>
        <i class="ti ti-square-check"></i> {t('mods.selectAllVisible')}
      </button>
      <button class="btn btn-ghost btn-sm bulk-del" onclick={bulkDelete} disabled={bulkWorking}>
        <i class="ti ti-trash"></i> {t('mods.delete')}
      </button>
      <button aria-label={t('mods.clearSelection')} class="bulk-clear" onclick={clearSelection} use:launcherTip={t('mods.clearSelection')}><i class="ti ti-x"></i></button>
    </div>
  {/if}
</div>

{#if sourcesOpen}
  <ModSourcesDialog {packId} {running} onclose={() => sourcesOpen = false} onchanged={() => loadMods()} />
{/if}

{#if graphOpen}
  <ModDependencyDialog {packId} {packName} {mcVersion} {loader} {mods} {onOpenModPage} onclose={() => graphOpen = false} onchanged={() => loadMods()} />
{/if}

{#if runningLocked}
  <UiModal
    open={true}
    size="sm"
    title={isServer ? t('servers.content.lockedTitle') : t('content.lockedWhileRunning')}
    icon="ti-lock"
    color="var(--orange)"
    onclose={() => runningLocked = false}
  >
    <p class="mods-empty" style="text-align:left;padding:0 4px">{t('mods.lockedBody')}</p>
    {#snippet footer()}
      <button class="btn btn-primary" onclick={() => runningLocked = false}>{t('content.lockedOk')}</button>
    {/snippet}
  </UiModal>
{/if}

{#if versionMod}
  {@const vm = versionMod}
  {@const activeOpt = versionOpts.find(v => (v.id || v.url) === (selectedVersionKey || versionOpts[0]?.id || versionOpts[0]?.url))}
  <UiModal open title={t('mods.versionTitle', { name: vm.name })} icon="ti-versions" color="var(--orange)" width="720px" onclose={() => { if (!installingVersion) versionMod = null }} locked={installingVersion} bodyClass="ver-modal-body">
      <div class="ver-modal-inner">
        {#if versionLoading}
          <SkeletonRows count={6} height={56} icon={0} label={t('mods.loadingVersions')} />
        {:else if versionOpts.length === 0}
          <div class="mods-empty"><i class="ti ti-puzzle"></i> {t('mods.noVersions')}</div>
        {:else}
          <div class="ver-split">
            <div class="ver-list">
              {#each versionOpts as v, i (v.id || v.url)}
                {@const key = v.id || v.url}
                {@const isCurrent = v.isCurrent || v.versionNumber === versionMod.version}
                <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
                <div class="ver-row rise-in" class:current={isCurrent} class:active={key === (selectedVersionKey || versionOpts[0]?.id || versionOpts[0]?.url)}
                     style="animation-delay:{Math.min(i,20)*18}ms"
                     onclick={() => selectedVersionKey = key}>
                  <span class="vr-type" class:beta={v.versionType === 'beta'} class:alpha={v.versionType === 'alpha'}>
                    {versionTypeLabel(v.versionType)}
                  </span>
                  <div class="vr-info">
                    <div class="vr-ver">{v.versionNumber}</div>
                    <div class="vr-meta">
                      {#if v.gameVersion}<span class="chip">{v.gameVersion}</span>{/if}
                      {#if v.loader}<span class="chip">{v.loader}</span>{/if}
                    </div>
                  </div>
                  {#if isCurrent}
                    <span class="vr-current">{t('mods.current')}</span>
                  {/if}
                </div>
              {/each}
            </div>

            {#if activeOpt}
              {@const isCurrent = activeOpt.isCurrent || activeOpt.versionNumber === versionMod.version}
              <div class="ver-detail">
                <div class="vd-head">
                  <div class="vd-ver-row">
                    <span class="vd-ver">{activeOpt.versionNumber}</span>
                    <span class="vr-type" class:beta={activeOpt.versionType === 'beta'} class:alpha={activeOpt.versionType === 'alpha'}>
                      {versionTypeLabel(activeOpt.versionType)}
                    </span>
                  </div>
                  {#if activeOpt.datePublished}<span class="vd-date">{formatDate(activeOpt.datePublished)}</span>{/if}
                </div>
                <div class="vd-meta">
                  {#if activeOpt.gameVersion}<span class="chip">{activeOpt.gameVersion}</span>{/if}
                  {#if activeOpt.loader}<span class="chip">{activeOpt.loader}</span>{/if}
                </div>
                {#if activeOpt.changelog}
                  <div class="vd-changelog-label">{t('mods.changelog')}</div>
                  <div class="vd-changelog">{activeOpt.changelog}</div>
                {/if}
                {#if !isCurrent}
                  <div class="vd-warn">
                    <i class="ti ti-alert-triangle"></i> {t('mods.versionSwitchWarn')}
                  </div>
                {/if}
              </div>
            {/if}
          </div>
        {/if}
      </div>
    {#snippet footer()}
      {#if installingVersion}
        <span class="md-working"><i class="ti ti-loader spin"></i> {t('mods.installing')}</span>
      {/if}
      <button class="btn btn-ghost" onclick={() => versionMod = null} disabled={installingVersion}>{t('cancel')}</button>
      {#if activeOpt && !(activeOpt.isCurrent || activeOpt.versionNumber === vm.version)}
        <button class="btn btn-primary" onclick={() => installVersion(activeOpt)} disabled={installingVersion}>
          {#if installingVersion}<i class="ti ti-loader spin"></i>{:else}<i class="ti ti-download"></i>{/if}
          {t('mods.installVersion', { v: activeOpt.versionNumber })}
        </button>
      {/if}
    {/snippet}
  </UiModal>
{/if}


{#if updateAllOpen}
  {@const toUpd = mods.filter(m => m.enabled && m.hasUpdate)}
  <UiModal
    open={true}
    size="lg"
    title={t('mods.updateAllTitle', { n: toUpd.length })}
    icon="ti-refresh"
    color="var(--orange)"
    locked={updateAllRunning}
    onclose={() => { if (!updateAllRunning) updateAllOpen = false }}
  >
        {#if toUpd.length === 0}
          <div class="mods-empty"><i class="ti ti-circle-check" style="color:var(--green)"></i> {t('mods.upToDate')}</div>
        {:else}
          <div class="ua-list">
            {#each toUpd as m (m.fileName)}
              <div class="ua-row">
                <span class="ua-name" use:launcherTip={m.fileName}>{m.name}</span>
                <span class="ua-old">{m.version}</span>
                <i class="ti ti-arrow-right ua-arr"></i>
                <span class="ua-new">{m.latestVersion}</span>
              </div>
            {/each}
          </div>
          <button type="button" role="checkbox" aria-checked={updateAllBackup}
                  class="ua-backup" class:checked={updateAllBackup} disabled={updateAllRunning}
                  onclick={() => updateAllBackup = !updateAllBackup}>
            <span class="ua-check"><i class="ti ti-check"></i></span>
            <span>{t('mods.updateAllBackup')}</span>
          </button>
          {#if updateAllProgress}
            <div class="ua-prog"><i class="ti ti-loader spin"></i> {t('mods.updateProgress', { p: updateAllProgress })}
              {#if updateAllBytes && updateAllBytes.bytes > 0}<span class="up-bytes">{fmtMB(updateAllBytes.bytes)}{updateAllBytes.size > 0 ? ` / ${fmtMB(updateAllBytes.size)}` : ''} MB</span>{/if}
            </div>
          {/if}
        {/if}
    {#snippet footer()}
      <button class="btn btn-ghost" onclick={() => updateAllOpen = false} disabled={updateAllRunning}>{t('cancel')}</button>
      <button class="btn btn-primary" onclick={runUpdateAll} disabled={updateAllRunning || toUpd.length === 0}>
        {#if updateAllRunning}<i class="ti ti-loader spin"></i>{:else}<i class="ti ti-refresh"></i>{/if}
        {t('mods.updateAll')}
      </button>
    {/snippet}
  </UiModal>
{/if}

{#if updateOneMod}
  <UiModal
    open={true}
    size="sm"
    title={t('mods.updateOneTitle', { name: updateOneMod.name })}
    icon="ti-refresh"
    color="var(--orange)"
    locked={updateOneRunning}
    onclose={() => { if (!updateOneRunning) updateOneMod = null }}
  >
        <div class="ua-row">
          <span class="ua-name" use:launcherTip={updateOneMod.fileName}>{updateOneMod.name}</span>
          <span class="ua-old">{updateOneMod.version}</span>
          <i class="ti ti-arrow-right ua-arr"></i>
          <span class="ua-new">{updateOneMod.latestVersion}</span>
        </div>
        <button type="button" role="checkbox" aria-checked={updateOneBackup}
                class="ua-backup" class:checked={updateOneBackup} disabled={updateOneRunning}
                onclick={() => updateOneBackup = !updateOneBackup}>
          <span class="ua-check"><i class="ti ti-check"></i></span>
          <span>{t('mods.updateAllBackup')}</span>
        </button>
        {#if updateOneRunning}
          {@const pct = updateOneStage.phase === 'download' && updateOneStage.size > 0
            ? Math.min(100, Math.round(updateOneStage.bytes * 100 / updateOneStage.size))
            : updateOneStage.phase === 'finish' ? 100 : -1}
          <div class="up-box" role="status" aria-live="polite">
            <div class="up-head">
              <span>{t(`mods.updateStage.${updateOneStage.phase}`)}</span>
              <span class="up-bytes">
                {#if updateOneStage.phase === 'download' && updateOneStage.bytes > 0}
                  {fmtMB(updateOneStage.bytes)}{updateOneStage.size > 0 ? ` / ${fmtMB(updateOneStage.size)}` : ''} MB{pct >= 0 ? ` · ${pct}%` : ''}
                {/if}
              </span>
            </div>
            <div class="up-bar" class:indet={pct < 0}><div class="up-fill" style:width={pct >= 0 ? `${pct}%` : null}></div></div>
          </div>
        {/if}
    {#snippet footer()}
      <button class="btn btn-ghost" onclick={() => updateOneMod = null} disabled={updateOneRunning}>{t('cancel')}</button>
      <button class="btn btn-primary" onclick={confirmUpdateOne} disabled={updateOneRunning}>
        {#if updateOneRunning}<i class="ti ti-loader spin"></i>{:else}<i class="ti ti-refresh"></i>{/if}
        {t('mods.updateOne')}
      </button>
    {/snippet}
  </UiModal>
{/if}

{#if tempModDialog}
  <UiModal
    open={true}
    size="sm"
    title={t('mods.temp.dialogTitle', { name: tempModDialog.mod.name })}
    icon="ti-clock-hour-4"
    color="var(--orange)"
    locked={tempModDialog.saving}
    onclose={() => { if (!tempModDialog?.saving) tempModDialog = null }}
  >
    <label class="tm-label" for="tm-date">{t('mods.temp.dateLabel')}</label>
    <input
      id="tm-date"
      type="date"
      class="tm-date-input"
      value={tempModDialog.date}
      min={new Date().toISOString().slice(0, 10)}
      disabled={tempModDialog.saving}
      oninput={(e: Event) => { if (tempModDialog) tempModDialog.date = (e.target as HTMLInputElement).value }}
    />

    <div class="tm-action-row">
      <span class="tm-label">{t('mods.temp.actionLabel')}</span>
      <div class="tm-action-pills">
        <button
          type="button"
          class="pill"
          class:on={tempModDialog.action === 'disable'}
          disabled={tempModDialog.saving}
          onclick={() => { if (tempModDialog) tempModDialog.action = 'disable' }}
        >
          <i class="ti ti-power"></i> {t('mods.temp.actionDisable')}
        </button>
        <button
          type="button"
          class="pill"
          class:on={tempModDialog.action === 'delete'}
          disabled={tempModDialog.saving}
          onclick={() => { if (tempModDialog) tempModDialog.action = 'delete' }}
        >
          <i class="ti ti-trash"></i> {t('mods.temp.actionDelete')}
        </button>
      </div>
    </div>

    <button type="button" role="checkbox" aria-checked={tempModDialog.includeDeps}
            class="ua-backup" class:checked={tempModDialog.includeDeps} disabled={tempModDialog.saving}
            onclick={() => { if (tempModDialog) tempModDialog.includeDeps = !tempModDialog.includeDeps }}>
      <span class="ua-check"><i class="ti ti-check"></i></span>
      <span>{t('mods.temp.includeDeps')}</span>
    </button>
    <p class="tm-hint">{t('mods.temp.hint')}</p>

    {#snippet footer()}
      <button class="btn btn-ghost" onclick={() => tempModDialog = null} disabled={tempModDialog?.saving}>{t('cancel')}</button>
      <button class="btn btn-primary" onclick={submitTempModDialog} disabled={tempModDialog?.saving || !tempModDialog?.date}>
        {#if tempModDialog?.saving}<i class="ti ti-loader spin"></i>{:else}<i class="ti ti-check"></i>{/if}
        {t('save')}
      </button>
    {/snippet}
  </UiModal>
{/if}
{#if backupsOpen}
  <UiModal
    open={true}
    size="lg"
    title={t('mods.backupsTitle')}
    icon="ti-archive"
    color="var(--green)"
    onclose={() => backupsOpen = false}
  >
        {#if backups.length === 0}
          <div class="mods-empty"><i class="ti ti-archive-off"></i> {t('mods.backupsNone')}</div>
        {:else}
          <div class="bk-list">
            {#each backups as b (b.id)}
              <div class="bk-row">
                <div class="bk-info">
                  <div class="bk-name">{b.name}</div>
                  <div class="bk-sub">{b.version} · {formatDate(b.date)}</div>
                </div>
                {#if b.sourceUrl}
                  <button aria-label={t('mods.backupSource')} class="btn btn-ghost btn-sm" onclick={() => copyBackupSource(b)} use:launcherTip={t('mods.backupSource')}>
                    <i class="ti ti-link"></i>
                  </button>
                {/if}
                <button class="btn btn-ghost btn-sm" onclick={() => restoreBackup(b)} disabled={restoringId === b.id}>
                  {#if restoringId === b.id}<i class="ti ti-loader spin"></i>{:else}<i class="ti ti-rotate-clockwise"></i>{/if}
                  {t('mods.restore')}
                </button>
              </div>
            {/each}
          </div>
        {/if}
  </UiModal>
{/if}

{#if migrateOpen || portOpen}
  <ModMigrationDialog
    {packId}
    {packName}
    {mcVersion}
    {loader}
    mode={portOpen ? 'port' : 'migrate'}
    onClose={() => { migrateOpen = false; portOpen = false; loadMods() }}
  />
{/if}

{#if compareOpen}
  <PackCompareDialog
    {packId}
    {packName}
    {mcVersion}
    {loader}
    {iconUrl}
    {icon}
    {color}
    packPicker={comparePicker}
    onClose={() => { compareOpen = false; loadMods() }}
  />
{/if}

{#if exportOpen}
  <ModListExportDialog {packId} open={true} selectedFileNames={exportSelectedFiles} onClose={() => exportOpen = false} />
{/if}

<style>
  .mods { display: flex; flex-direction: column; gap: 12px; }

  /* Завжди два рядки: пошук із фільтрами й кнопки. Висота не залежить від того, що вже завантажилось. */
  .mods-toolbar {
    display: flex; flex-direction: column; gap: 8px;
    position: sticky; top: var(--mt-top, 0px); z-index: 18;
    margin: -4px -4px 8px; padding: 8px 4px 10px;
    background: linear-gradient(180deg,
      color-mix(in srgb, var(--bg-page) 92%, transparent) 0%,
      color-mix(in srgb, var(--bg-page) 78%, transparent) 100%);
    backdrop-filter: blur(12px); -webkit-backdrop-filter: blur(12px);
    border-radius: 0 0 var(--r-lg) var(--r-lg);
  }
  .mt-group { display: flex; align-items: center; gap: 8px; }
  .mt-group-main { min-width: 0; }
  .mt-group-actions { flex-wrap: wrap; }
  .mt-group-actions .btn { height: 36px; white-space: nowrap; }
  .mt-group-actions .btn:has(.upd-badge) { overflow: visible; }
  .mt-spacer { flex: 1; }
  .row-menu.tools-menu { min-width: 270px; }
  .tools-menu i { font-size: 16px; color: var(--text-mute); }
  /* Лежить на куті кнопки й не міняє її ширини: сусідні кнопки не зсуваються, коли знайдено оновлення. */
  .upd-badge {
    position: absolute; top: -7px; right: -5px; box-sizing: border-box;
    display: inline-flex; align-items: center; justify-content: center;
    min-width: 20px; height: 20px; padding: 0 5px; border-radius: 999px; border: 2px solid var(--orange);
    background: var(--bg-card); color: var(--orange); font-size: var(--fs-min); font-weight: 800;
  }

  .mods-status { display: flex; align-items: center; gap: 12px; height: 28px; overflow-x: auto; scrollbar-width: none; white-space: nowrap; font-size: 11.5px; color: var(--text-mute); }
  .mods-status > * { flex: none; }
  .ms-chip { display: inline-flex; align-items: center; gap: 5px; height: 26px; padding: 0 10px; border: 1px solid rgba(var(--orange-rgb), .35); border-radius: 8px; background: rgba(var(--orange-rgb), .1); color: var(--orange); font: 700 11.5px var(--font-ui); cursor: pointer; }
  .ms-chip:hover { background: rgba(var(--orange-rgb), .18); }
  .ms-chip.err { color: var(--red); border-color: color-mix(in srgb, var(--red) 35%, transparent); background: color-mix(in srgb, var(--red) 10%, transparent); }
  .ms-chip.err:hover { background: color-mix(in srgb, var(--red) 18%, transparent); }

  .dup-widget {
    margin: 6px 0 12px; border: 1px solid rgba(239,68,68,.35); border-radius: var(--r-lg);
    background: linear-gradient(180deg, rgba(239,68,68,.05), rgba(239,68,68,.02));
    overflow: hidden;
    box-shadow: 0 4px 18px -8px rgba(239,68,68,.25);
  }
  .dup-search {
    display: flex; align-items: center; gap: 8px; margin: 12px 14px;
    background: var(--bg-input); border: 1px solid var(--border); border-radius: var(--r-sm);
    padding: 0 11px; height: 30px; transition: border-color .15s;
  }
  .dup-search:focus-within { border-color: var(--orange); }
  .dup-search i { color: var(--text-dim); font-size: 14px; flex-shrink: 0; }
  .dup-search input { flex: 1; min-width: 0; background: none; border: none; outline: none; color: var(--text); font-size: 12px; font-family: inherit; }
  .dup-search-clear { background: none; border: none; color: var(--text-dim); cursor: pointer; padding: 2px; font-size: 13px; display: flex; align-items: center; border-radius: 4px; transition: color .15s; }
  .dup-search-clear:hover { color: var(--text); background: var(--hover); }
  .dup-empty {
    display: flex; align-items: center; justify-content: center; gap: 8px;
    padding: 18px 14px; color: var(--text-mute); font-size: 12px;
  }
  .dup-empty i { font-size: 16px; color: var(--text-dim); }
  .dup-groups { display: flex; flex-direction: column; gap: 10px; padding: 0 14px 14px; }
  .dup-group {
    border: 1px solid var(--border); border-radius: var(--r-lg); background: var(--bg-card); overflow: hidden;
    transition: border-color .15s, box-shadow .2s;
  }
  .dup-group:hover { border-color: rgba(239,68,68,.4); box-shadow: 0 4px 14px -8px rgba(239,68,68,.2); }
  .dup-group-head { display: flex; align-items: center; gap: 10px; padding: 10px 12px; }
  .dup-group-ic {
    width: 32px; height: 32px; min-width: 32px; border-radius: 8px; overflow: hidden;
    background: var(--bg-panel); border: 1px solid var(--border);
    display: flex; align-items: center; justify-content: center; color: var(--text-dim); font-size: 14px;
  }
  .dup-group-ic img { width: 100%; height: 100%; object-fit: cover; }
  .dup-group-meta { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 2px; }
  .dup-group-name { font-size: 12.5px; font-weight: 700; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .dup-group-sub { font-size: var(--fs-min); color: var(--text-mute); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .dup-group-count {
    font-size: var(--fs-min); font-weight: 800; color: #ef4444; font-family: var(--font-mono);
    background: rgba(239,68,68,.1); padding: 3px 9px; border-radius: 999px; flex-shrink: 0;
  }
  .dup-group-del { flex-shrink: 0; }
  .dup-group-files { display: flex; flex-direction: column; border-top: 1px solid var(--border); }
  .dup-file {
    display: flex; align-items: center; gap: 9px; padding: 7px 12px; font-size: 11.5px;
    transition: background .13s;
  }
  .dup-file:hover { background: var(--hover); }
  .dup-file + .dup-file { border-top: 1px solid var(--border-dim, var(--border)); }
  .dup-file > .ti-file { color: var(--text-dim); font-size: 12px; flex-shrink: 0; }
  .dup-file-name { flex: 1; min-width: 0; font-family: var(--font-mono); font-size: var(--fs-min); color: var(--text); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .dup-file-meta { font-size: var(--fs-min); color: var(--text-mute); font-family: var(--font-mono); flex-shrink: 0; }
  .dup-keep-badge { font-size: var(--fs-min); font-weight: 800; color: var(--green); background: rgba(16,185,129,.12); padding: 2px 7px; border-radius: 999px; flex-shrink: 0; }
  .dup-file.keep { background: rgba(16,185,129,.05); }
  .dup-file:not(.keep) { color: var(--text-mute); }
  .dup-file-keep {
    background: none; border: none; padding: 3px; cursor: pointer; color: var(--text-dim);
    font-size: 14px; display: flex; align-items: center; border-radius: 6px; flex-shrink: 0;
    transition: color .15s, transform .15s;
  }
  .dup-file-keep:hover { color: var(--green); transform: scale(1.12); }
  .dup-file-keep.on { color: var(--green); }
  .dup-file-keep i { font-size: 14px; }
  .dup-file-del {
    background: none; border: none; padding: 4px; cursor: pointer; color: var(--text-dim);
    font-size: 13px; display: flex; align-items: center; border-radius: 6px; flex-shrink: 0;
    transition: color .15s, background .15s, transform .15s;
  }
  .dup-file-del:hover { color: var(--red); background: rgba(239,68,68,.1); transform: scale(1.1); }
  .dup-file-del:disabled { opacity: .4; cursor: not-allowed; transform: none; }

  .ms-item { display: inline-flex; align-items: center; gap: 5px; }
  .ms-item.acc { color: var(--orange); font-weight: 600; }
  .ms-item.dim { color: var(--text-dim); }
  .ms-item.err { color: var(--red); }

  .mods-list { display: flex; flex-direction: column; gap: 8px; }
  .mod-row { content-visibility: auto; contain-intrinsic-size: auto 70px; }
  /* Поза екраном тут лише кілька рядків, а їхня справжня висота потрібна для точної прокрутки. */
  .mods-list.virt { overflow-anchor: none; }
  .mods-list.virt .mod-row { content-visibility: visible; }
  .mod-row {
    display: flex; align-items: center; gap: 14px;
    padding: 12px 16px; border-radius: var(--r-md);
    background: var(--bg-panel); border: 1px solid var(--border);
    transition: border-color .15s;
    position: relative; z-index: 0;
  }
  .mod-row:hover { border-color: var(--border-hi); }
  .mod-row.upd { border-color: rgba(var(--orange-rgb), .4); }
  .mod-row.disabled { opacity: .55; }
  .mod-row.dup { border-color: rgba(239,68,68,.5); --ring: rgba(239,68,68,.25); }
  .mod-row.menu-open {
    z-index: 50;
    content-visibility: visible;
    contain: none;
  }
  .mod-row.dup::after, .mod-row.incompat::after {
    content: ''; position: absolute; inset: -1px; border-radius: inherit; pointer-events: none;
    box-shadow: 0 0 0 3px var(--ring); animation: soft-pulse 1.5s ease-in-out infinite;
  }
  .badge.hashed { background: rgba(99,102,241,.15); color: #818cf8; }
  .badge.dup { background: rgba(239,68,68,.15); color: #ef4444; }

  .mod-ic {
    position: relative; width: 40px; height: 40px; min-width: 40px; border-radius: 10px;
    background: var(--bg-input); border: 1px solid var(--border);
    display: flex; align-items: center; justify-content: center;
    font-size: 18px; color: var(--violet-l); overflow: visible;
  }
  .mod-ic img { width: 100%; height: 100%; object-fit: cover; border-radius: 9px; }
  button.mod-ic {
    padding: 0; cursor: pointer; font-family: inherit;
    transition: border-color .15s, transform .1s;
  }
  button.mod-ic:hover { border-color: var(--violet-l); }
  button.mod-ic:active { transform: scale(.96); }
  .mod-src {
    position: absolute; right: -6px; bottom: -6px; width: 17px; height: 17px; border-radius: 50%;
    overflow: hidden;
    display: flex; align-items: center; justify-content: center;
    border: 2px solid var(--bg-panel); background: var(--bg-panel);
  }
  .mod-src img { width: 100%; height: 100%; object-fit: cover; display: block; }

  .mod-info { flex: 1; min-width: 0; }
  .mod-name {
    font-size: 13px; font-weight: 700; color: var(--text);
    display: flex; align-items: center; gap: 8px; height: 22px; overflow: hidden; white-space: nowrap;
  }
  .mod-name > * { flex: none; }
  .mod-name > .mod-name-btn, .mod-name > span:first-child { flex: 0 1 auto; min-width: 90px; overflow: hidden; text-overflow: ellipsis; }
  .mod-name-btn {
    padding: 0; margin: 0; border: none; background: transparent; cursor: pointer;
    font: inherit; font-weight: 700; color: var(--text); text-align: left;
  }
  .mod-name-btn:hover { color: var(--violet-l); text-decoration: underline; }
  .mod-checking { font-size: 12px; color: var(--text-mute); }
  .mod-meta {
    font-size: var(--fs-min); color: var(--text-mute); margin-top: 2px;
    font-family: var(--font-mono);
    white-space: nowrap; overflow: hidden; text-overflow: ellipsis;
  }

  .badge { font-size: var(--fs-min); font-weight: 700; padding: 2px 7px; border-radius: 5px; font-family: var(--font-mono); letter-spacing: .3px; }
  .badge.upd { background: rgba(16,185,129,.15); color: var(--green); }
  
  
  .badge.off { background: var(--bg-input); color: var(--text-mute); border: 1px solid var(--border); }

  .mod-acts { display: flex; align-items: center; gap: 4px; flex-shrink: 0; }
  .icon-btn {
    width: 30px; height: 30px; border-radius: 7px; background: transparent; border: none; cursor: pointer;
    display: flex; align-items: center; justify-content: center; color: var(--text-mute); font-size: 15px;
    transition: background .15s, color .15s;
  }
  .icon-btn:hover { background: rgba(255,255,255,.08); color: var(--text); }
  .icon-btn.upd { color: var(--green); }
  .icon-btn.upd:hover { background: rgba(16,185,129,.12); }
  .badge.upd { display: inline-flex; align-items: center; gap: 3px; }
  .badge.upd .ti-arrow-up { font-size: 9px; }
  .icon-btn.del:hover { background: rgba(239,68,68,.12); color: var(--red); }
  .icon-btn:disabled { opacity: .5; cursor: default; }

  .toggle {
    position: relative; width: 42px; height: 24px; min-width: 42px;
    background: var(--bg-input); border-radius: 14px; cursor: pointer;
    transition: background .2s; border: 1px solid var(--border);
  }
  .toggle::after {
    content: ''; position: absolute; top: 2px; left: 3px; width: 18px; height: 18px;
    border-radius: 50%; background: var(--text-mute); transition: transform .22s, background .22s;
    box-shadow: 0 2px 4px rgba(0,0,0,.4);
  }
  .toggle.on { background: rgba(255,138,0,.25); border-color: rgba(255,138,0,.4); }
  .toggle.on::after { transform: translateX(18px); background: var(--orange); box-shadow: 0 2px 8px rgba(255,138,0,.5); }

  .mods-empty {
    display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 14px;
    padding: 64px 10px; color: var(--text-mute); font-size: 13.5px; text-align: center;
  }
  .mods-empty i { font-size: 64px; color: var(--text-dim); }

  .suggest-mods { margin: 0 0 14px; }
  .suggest-mods-list { display: flex; flex-direction: column; gap: 8px; }
  .suggest-mod-card { content-visibility: auto; contain-intrinsic-size: auto 56px; }
  .suggest-mod-card {
    display: flex; align-items: center; gap: 12px;
    padding: 10px 12px; border-radius: var(--r-md);
    background: var(--bg-panel); border: 1px solid var(--border);
  }
  .suggest-mod-icon {
    width: 32px; height: 32px; border-radius: var(--r-sm);
    object-fit: cover; flex-shrink: 0; background: var(--bg-input);
  }
  .suggest-mod-icon-fallback {
    display: flex; align-items: center; justify-content: center;
    color: var(--text-dim); font-size: 16px;
  }
  .suggest-mod-info { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 2px; }
  .suggest-mod-name { font-size: 13.5px; font-weight: 600; color: var(--text); }
  .suggest-mod-req { font-size: 11.5px; color: var(--text-mute); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .suggest-mod-install, .suggest-mod-dismiss {
    display: flex; align-items: center; justify-content: center;
    width: 30px; height: 30px; border-radius: var(--r-sm); border: 1px solid var(--border);
    background: var(--bg-input); color: var(--text-mute); cursor: pointer; transition: .15s; flex-shrink: 0;
  }
  .suggest-mod-install:hover:not(:disabled) { border-color: var(--accent); color: var(--accent); }
  .suggest-mod-install:disabled { opacity: .6; cursor: default; }
  .suggest-mod-dismiss:hover { border-color: var(--border-hi); color: var(--text); }

  .ver-list { display: flex; flex-direction: column; gap: 6px; }
  .ver-row {
    display: flex; align-items: center; gap: 10px;
    padding: 10px 12px; background: var(--bg-input); border: 1px solid var(--border);
    border-radius: var(--r-sm); cursor: pointer; transition: .15s;
  }
  .ver-row:hover { border-color: var(--border-hi); background: var(--hover); }
  .ver-row.current { border-color: rgba(16,185,129,.4); }
  .vr-info { flex: 1; min-width: 0; }
  .vr-ver { font-size: 12.5px; font-weight: 700; color: var(--text); font-family: var(--font-mono); }
  .vr-meta { display: flex; align-items: center; gap: 6px; margin-top: 4px; flex-wrap: wrap; }
  .chip {
    font-size: var(--fs-min); font-weight: 600; color: var(--text-mute);
    background: var(--bg-panel); border: 1px solid var(--border);
    padding: 2px 7px; border-radius: 999px;
  }
  
  .vr-current { font-size: var(--fs-min); font-weight: 700; color: var(--green); }
  
  .md-working { display: inline-flex; align-items: center; gap: 6px; font-size: 12px; color: var(--text-mute); margin-right: auto; }
  
  

  .ua-list { display: flex; flex-direction: column; gap: 5px; max-height: 300px; overflow-y: auto; }
  .ua-row {
    display: flex; align-items: center; gap: 8px;
    padding: 7px 10px; background: var(--bg-input); border: 1px solid var(--border); border-radius: var(--r-sm);
    font-size: 12px;
  }
  .ua-name { flex: 1; min-width: 0; font-weight: 600; color: var(--text); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .ua-old { font-family: var(--font-mono); font-size: var(--fs-min); color: var(--text-dim); text-decoration: line-through; }
  .ua-arr { color: var(--text-dim); font-size: 12px; }
  .ua-new { font-family: var(--font-mono); font-size: var(--fs-min); color: var(--green); }
  .ua-backup {
    display: flex; align-items: center; gap: 8px; margin-top: 12px;
    font-size: 12px; color: var(--text); cursor: pointer; user-select: none;
    border: none; background: none; padding: 0; font-family: inherit; text-align: left;
  }
  .ua-backup:disabled { opacity: .55; cursor: not-allowed; }
  .ua-check {
    width: 18px; height: 18px; flex-shrink: 0; margin: 0; padding: 0;
    border-radius: 6px; border: 1.5px solid var(--border-hi);
    background: var(--bg-input);
    display: flex; align-items: center; justify-content: center;
    color: transparent; font-size: 13px; line-height: 1;
    transition: border-color .15s, background .15s, color .12s, transform .12s;
  }
  .ua-backup:hover:not(:disabled) .ua-check { border-color: var(--orange); transform: scale(1.08); }
  .ua-backup.checked .ua-check { background: var(--orange); border-color: var(--orange); color: #fff; }
  .ua-prog { display: flex; align-items: center; gap: 7px; margin-top: 10px; font-size: 12px; color: var(--orange); }
  .up-bytes { margin-left: auto; font-family: var(--mono, monospace); font-size: 11px; color: var(--text-2, #aaa); font-variant-numeric: tabular-nums; }
  .up-box { margin-top: 12px; display: flex; flex-direction: column; gap: 6px; }
  .up-head { display: flex; align-items: center; gap: 8px; font-size: 12px; color: var(--orange); }
  .up-bar { position: relative; height: 6px; border-radius: 3px; background: rgba(255,255,255,0.08); overflow: hidden; }
  .up-fill { height: 100%; width: 0; background: var(--orange); border-radius: 3px; transition: width .2s ease; }
  .up-bar.indet .up-fill { position: absolute; width: 35%; animation: up-indet 1.1s ease-in-out infinite; }
  @keyframes up-indet { from { left: -35%; } to { left: 100%; } }
  @media (prefers-reduced-motion: reduce) { .up-bar.indet .up-fill { animation: none; left: 0; width: 100%; opacity: .4; } .up-fill { transition: none; } }

  .bk-list { display: flex; flex-direction: column; gap: 6px; }
  .bk-row {
    display: flex; align-items: center; gap: 10px;
    padding: 9px 11px; background: var(--bg-input); border: 1px solid var(--border);
    border-radius: var(--r-sm);
  }
  .bk-info { flex: 1; min-width: 0; }
  .bk-name { font-size: 12.5px; font-weight: 700; color: var(--text); }
  .bk-sub { font-size: 11px; color: var(--text-mute); font-family: var(--font-mono); margin-top: 2px; }

  .mod-row.incompat { border-color: rgba(239,68,68,.55); --ring: rgba(239,68,68,.3); }
  .badge.incompat { background: rgba(239,68,68,.15); color: #ef4444; }
  .badge.connector { background: rgba(14,165,233,.15); color: #0ea5e9; }
  .badge.client { background: rgba(245, 158, 11, .15); color: var(--yellow); }
  .badge.temp { background: rgba(245,197,66,.15); color: #f5c542; }

  .tm-label {
    display: block; font: 600 12px/1.4 var(--font-ui); color: var(--text-dim);
    margin-bottom: 6px;
  }
  .tm-date-input {
    width: 100%; padding: 9px 12px; margin-bottom: 16px;
    background: var(--bg-input, var(--bg-card));
    border: 1px solid var(--border); border-radius: 10px;
    color: var(--text); font: 500 13px/1.4 var(--font-ui);
  }
  .tm-date-input:focus { outline: none; border-color: color-mix(in srgb, var(--orange) 50%, var(--border)); }
  .tm-action-row { margin-bottom: 14px; }
  .tm-action-pills { display: flex; gap: 8px; }
  .tm-action-pills .pill {
    display: inline-flex; align-items: center; gap: 6px;
    padding: 8px 14px; border-radius: 999px;
    background: var(--bg-input, var(--bg-card)); border: 1px solid var(--border);
    color: var(--text-mute);
    font: 700 12px/1 var(--font-ui);
    cursor: pointer;
    transition: transform .18s ease, border-color .15s, background .15s, color .15s;
  }
  .tm-action-pills .pill:hover:not(:disabled) {
    transform: translateY(-1px);
    border-color: var(--border-hi);
    color: var(--text);
  }
  .tm-action-pills .pill.on {
    color: var(--orange);
    border-color: rgba(var(--orange-rgb), .5);
    background: rgba(var(--orange-rgb), .1);
    box-shadow: inset 0 0 0 1px rgba(var(--orange-rgb), .18);
  }
  .tm-action-pills .pill:disabled { opacity: .55; cursor: default; transform: none; }
  .tm-hint {
    margin: 10px 0 0; font: 500 11.5px/1.5 var(--font-ui); color: var(--text-mute);
  }

  .mod-check {
    width: 18px; height: 18px; flex-shrink: 0; margin: 0; padding: 0;
    border-radius: 6px; border: 1.5px solid var(--border-hi);
    background: var(--bg-input);
    display: flex; align-items: center; justify-content: center;
    color: transparent; cursor: pointer; font-size: 13px; line-height: 1;
    transition: border-color .15s, background .15s, color .12s, transform .12s;
  }
  .mod-check:hover { border-color: var(--orange); transform: scale(1.08); }
  .mod-check.checked { background: var(--orange); border-color: var(--orange); color: #fff; }
  .mod-check.checked:hover { background: color-mix(in srgb, var(--orange) 85%, #fff); }
  .mod-row.selected { border-color: rgba(255,138,0,.5); background: rgba(255,138,0,.05); }

  .mod-row.grouped { box-shadow: inset 4px 0 0 var(--gc); }
  .mod-row.grouped:not(.selected) { background: color-mix(in srgb, var(--gc) 10%, var(--bg-panel)); }
  .mod-row.grouped:not(.selected, .dup, .incompat) { border-color: color-mix(in srgb, var(--gc) 45%, var(--border)); }
  .rm-groups { display: flex; flex-direction: column; flex-shrink: 0; max-height: 200px; overflow-y: auto; margin-left: 10px; border-left: 1px solid var(--border); padding-left: 4px; }
  .rm-groups button { flex-shrink: 0; }
  .rm-dot { width: 9px; height: 9px; border-radius: 50%; flex: none; }
  .rm-name { max-width: 180px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .rm-end { margin-left: auto; }
  .mod-group { display: inline-flex; align-items: center; gap: 6px; padding: 1px 8px; border-radius: 7px; font-size: 11px; font-weight: 600; color: var(--text-mute); border: 1px solid var(--border); }
  .mod-group::before { content: ''; width: 6px; height: 6px; border-radius: 50%; background: var(--gc); }
  .bulk-bar {
    position: sticky; bottom: 8px; z-index: 15;
    display: flex; align-items: center; gap: 10px; flex-wrap: wrap;
    padding: 8px 12px; background: var(--bg-panel); border: 1px solid rgba(255,138,0,.4);
    border-radius: var(--r-md); box-shadow: 0 6px 20px rgba(0,0,0,.35);
  }
  .bulk-icons { display: flex; align-items: center; flex-shrink: 0; }
  .bulk-ic {
    width: 26px; height: 26px; border-radius: 7px; overflow: hidden;
    background: var(--bg-input); border: 2px solid var(--bg-panel);
    display: flex; align-items: center; justify-content: center;
    font-size: 12px; color: var(--text-dim);
    margin-left: -8px;
  }
  .bulk-ic:first-child { margin-left: 0; }
  .bulk-ic img { width: 100%; height: 100%; object-fit: cover; }
  .bulk-clear {
    width: 24px; height: 24px; border-radius: 6px; background: transparent; border: none; cursor: pointer;
    display: flex; align-items: center; justify-content: center; color: var(--text-mute); flex-shrink: 0;
  }
  .bulk-clear:hover { background: rgba(255,255,255,.08); color: var(--text); }
  .bulk-count { font-size: 12.5px; font-weight: 700; color: var(--text); white-space: nowrap; }
  .bulk-del:hover { background: rgba(239,68,68,.12); color: var(--red); }

  .row-menu-wrap { position: relative; }
  .row-menu {
    position: absolute; top: calc(100% + 4px); right: 0; z-index: 2147483000;
    display: flex; flex-direction: column; min-width: 190px;
    background: var(--bg-panel); border: 1px solid var(--border-hi); border-radius: var(--r-md);
    box-shadow: 0 8px 24px rgba(0,0,0,.4); padding: 4px; gap: 1px;
  }
  .row-menu button {
    display: flex; align-items: center; gap: 8px; width: 100%;
    padding: 8px 10px; background: transparent; border: none; border-radius: var(--r-sm);
    color: var(--text); font-size: 12.5px; text-align: left; cursor: pointer;
  }
  .row-menu button:hover { background: var(--hover); }
  
  
  .row-menu button:disabled { opacity: .5; cursor: default; }
  

  .mods-dropzone { position: relative; border-radius: var(--r-md); transition: background .15s; }
  :global(.ui-body.ver-modal-body) {
    padding: 0; overflow: hidden; display: flex; flex-direction: column; min-height: 0;
  }
  .ver-modal-inner { flex: 1; min-height: 0; display: flex; flex-direction: column; }
  .ver-split { display: grid; grid-template-columns: 260px 1fr; gap: 0; flex: 1; min-height: 0; }
  :global(.ver-modal-body .ver-list) {
    padding: 12px; overflow-y: auto; border-right: 1px solid var(--border);
    gap: 4px;
    min-height: 0;
  }
  :global(.ver-modal-body .ver-row) { cursor: pointer; }
  :global(.ver-modal-body .ver-row.active) { border-color: var(--orange); background: rgba(255,138,0,.08); }
  .vr-type {
    font-size: var(--fs-min); font-weight: 800; letter-spacing: .3px; text-transform: uppercase;
    padding: 2px 6px; border-radius: 5px; background: rgba(16,185,129,.15); color: var(--green);
    flex-shrink: 0;
  }
  .vr-type.beta { background: rgba(245,158,11,.15); color: var(--yellow); }
  .vr-type.alpha { background: rgba(239,68,68,.15); color: var(--red); }

  .ver-detail { padding: 16px; overflow-y: auto; display: flex; flex-direction: column; gap: 10px; min-height: 0; }
  .vd-head { display: flex; align-items: center; justify-content: space-between; gap: 10px; }
  .vd-ver-row { display: flex; align-items: center; gap: 8px; }
  .vd-ver { font-size: 16px; font-weight: 800; color: var(--text); font-family: var(--font-mono); }
  .vd-date { font-size: 11.5px; color: var(--text-dim); }
  .vd-meta { display: flex; gap: 6px; flex-wrap: wrap; }
  .vd-changelog-label { font-size: 11px; font-weight: 700; color: var(--text-mute); text-transform: uppercase; letter-spacing: .3px; margin-top: 4px; }
  .vd-changelog {
    font-size: 12.5px; color: var(--text); line-height: 1.6; white-space: pre-wrap;
    background: var(--bg-input); border: 1px solid var(--border); border-radius: var(--r-sm);
    padding: 10px 12px; max-height: 220px; overflow-y: auto;
  }
  .vd-warn {
    display: flex; align-items: center; gap: 6px; font-size: 12px; color: var(--yellow);
    background: rgba(245,158,11,.1); border: 1px solid rgba(245,158,11,.3);
    border-radius: var(--r-sm); padding: 8px 10px; margin-top: auto;
  }
  .src-badge { display: inline-flex; align-items: center; gap: 4px; margin-left: 8px; padding: 1px 8px;
    border-radius: 999px; font-size: 11px; font-weight: 600; vertical-align: middle;
    background: color-mix(in srgb, var(--violet) 22%, transparent); color: var(--violet); }
  .src-badge.gone { background: color-mix(in srgb, var(--orange) 25%, transparent); color: var(--orange); }
</style>
