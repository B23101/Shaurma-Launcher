<script lang="ts">
  import { loaderImgFor } from './packTile'
  import { fade } from 'svelte/transition'
  import PreviewStateBar from '../ui/PreviewStateBar.svelte'
  import { tip as launcherTip } from '../friends/tooltip'

  import { onMount } from 'svelte'
  import { t } from '../i18n.svelte'
  import { App, on } from '../wails'
  import { toast, confirmDialog } from '../ui/toast.svelte'
  import UiModal from '../ui/UiModal.svelte'
  import { packAsset } from './packAssets.svelte'
  import { sortVersionsDesc } from './flexver'
  import SelectField from '../ui/SelectField.svelte'
  import VersionPickerModal from './VersionPickerModal.svelte'
  import MigrationPanel from './MigrationPanel.svelte'
  import { ModMigrationFlow } from './modMigrationFlow.svelte'
  import AppearanceEditor from './AppearanceEditor.svelte'
  import JavaPicker from './JavaPicker.svelte'
  import type { CustomLoader, MCVersionEntry, LoaderVersionEntry, DetectedPack, Settings, LaunchProgress, ShaurmbundlePreview } from '../types'
  import { launchStageLabel, launchStagePct, launchStageColor, downloadStageLabel, downloadStageColor, downloadStageIcon, downloadStageGlow } from '../launch/launchStages'
  import vanillaIcon from '../../assets/images/vanilla_icon.png'
  import fabricIcon from '../../assets/images/fabric_icon.png'
  import forgeIcon from '../../assets/images/forge_icon.png'
  import neoforgeIcon from '../../assets/images/neoforge_icon.png'
  import quiltIcon from '../../assets/images/quilt_icon.png'


  let { settings, initialTab = 'manual', onCancel, onCreated, onTabChange, folders = [] } = $props<{
    settings: Settings
    initialTab?: 'manual' | 'import'
    onCancel: () => void
    onTabChange?: (tab: 'manual' | 'import') => void
    onCreated: (packId: string, folderId?: string) => void
    folders?: { id: string; name: string; color?: string }[]
  }>()

  // svelte-ignore state_referenced_locally
  let tab = $state<'manual' | 'import'>(initialTab)
  $effect(() => { onTabChange?.(tab) })
  let submitting = $state(false)
  let targetFolderId = $state('')

  let name = $state('')
  let description = $state('')
  let mcVersion = $state('')
  let loader = $state<CustomLoader>('vanilla')
  let loaderVersion = $state('')
  let showSnapshots = $state(false)
  let showOld = $state(false)

  let mcVersions = $state<MCVersionEntry[]>([])
  let loaderVersions = $state<LoaderVersionEntry[]>([])
  let mcVersionsLoading = $state(true)
  let loaderVersionsLoading = $state(false)

  let availableLoaders = $state<CustomLoader[]>(['vanilla', 'fabric', 'forge', 'neoforge', 'quilt'])
  let availabilityChecked = $state(false)

  const filteredMCVersions = $derived(
    mcVersions.filter(v => {
      if (v.type === 'release') return true
      if (v.type === 'snapshot') return showSnapshots
      return showOld
    })
  )

  // slugify — генератор ID збірки.
  function slugify(s: string | null | undefined): string {
    let r = (s ?? "").trim()
    r = r.replace(/[<>:"/\\|?*\u0000-\u001f]+/g, "")
    r = r.replace(/[ .!~`@#$%^\&()+=\[\]{}'';,]+$/g, "")
    r = r.replace(/^[ .]+/, "")
    r = r.replace(/\s+/g, " ").trim()
    return r || "pack"
  }
  const loaders: { id: CustomLoader; icon: string; color: string }[] = [
    { id: 'vanilla', icon: vanillaIcon, color: '#8b8b8b' },
    { id: 'fabric', icon: fabricIcon, color: '#ff8a00' },
    { id: 'forge', icon: forgeIcon, color: '#d08b5b' },
    { id: 'neoforge', icon: neoforgeIcon, color: '#ff6b35' },
    { id: 'quilt', icon: quiltIcon, color: '#9d7cff' },
  ]

  async function loadMCVersions() {
    mcVersionsLoading = true
    try {
      mcVersions = (await App.GetCustomPackMCVersions()) ?? []
      if (!mcVersion) {
        try { mcVersion = await App.GetCustomPackDefaultMCVersion() }
        catch { mcVersion = mcVersions.find(v => v.type === 'release')?.id ?? '' }
      }
    } catch (e: any) {
      toast(t('error.withMessage', { message: e }), 'error')
    } finally {
      mcVersionsLoading = false
    }
  }

  async function loadLoaderVersions() {
    if (loader === 'vanilla' || !mcVersion) { loaderVersions = []; loaderVersion = ''; return }
    loaderVersionsLoading = true
    try {
      const raw = await App.GetCustomPackLoaderVersions(loader, mcVersion)
      loaderVersions = sortVersionsDesc([...(raw ?? [])], v => v.version)
      const recommended = loaderVersions.find(v => v.recommended) ?? loaderVersions[0]
      loaderVersion = recommended?.version ?? ''
    } catch (e: any) {
      loaderVersions = []
      toast(t('error.withMessage', { message: e }), 'error')
    } finally {
      loaderVersionsLoading = false
    }
  }

  // Які лоадери мають версії під обрану версію Minecraft.
  async function loadLoaderAvailability() {
    if (!mcVersion) return
    try {
      const list = (await App.GetCustomPackLoaderAvailability(mcVersion)) as CustomLoader[]
      availabilityChecked = true
      const next: CustomLoader[] = list.length ? list : ['vanilla']
      availableLoaders = next.includes('vanilla') ? next : ['vanilla', ...next]
      if (!availableLoaders.includes(loader)) {
        loader = 'vanilla'
        loaderVersion = ''
        loaderVersions = []
      }
    } catch { }
  }

  let lastLoaderKey = ''
  $effect(() => {
    const key = `${loader}:${mcVersion}`
    if (key !== lastLoaderKey) {
      lastLoaderKey = key
      loadLoaderVersions()
    }
  })

  let lastAvailKey = ''
  $effect(() => {
    if (mcVersion && lastAvailKey !== mcVersion) {
      lastAvailKey = mcVersion
      loadLoaderAvailability()
    }
  })

  loadMCVersions()

  function selectLoader(id: CustomLoader) {
    if (availableLoaders.includes(id)) loader = id
  }

  const ramMin = 1024
  const ramMax = 16384
  const ramStep = 512
  let useCustomRam = $state(false)
  let ramMinValue = $state(2048)
  let ramMaxValue = $state(4096)
  let ramDragging = $state(false)
  const ramMinPct = $derived(((ramMinValue - ramMin) / (ramMax - ramMin)) * 100)
  const ramMaxPct = $derived(((ramMaxValue - ramMin) / (ramMax - ramMin)) * 100)

  function ramValueFromPoint(e: PointerEvent | MouseEvent, el: HTMLElement): number {
    const r = el.getBoundingClientRect()
    let pct = (e.clientX - r.left) / r.width
    pct = Math.max(0, Math.min(1, pct))
    return Math.round((ramMin + pct * (ramMax - ramMin)) / ramStep) * ramStep
  }

  function startRamDrag(e: PointerEvent) {
    const el = e.currentTarget as HTMLElement
    el.setPointerCapture(e.pointerId)
    ramDragging = true
    ramMaxValue = Math.max(ramMinValue + ramStep, Math.min(ramMax, ramValueFromPoint(e, el)))
  }
  function onRamDragMove(e: PointerEvent) {
    if (!ramDragging) return
    const el = e.currentTarget as HTMLElement
    ramMaxValue = Math.max(ramMinValue + ramStep, Math.min(ramMax, ramValueFromPoint(e, el)))
  }
  function stopRamDrag() { ramDragging = false }

  let useSeparateJava = $state(false)
  let javaPath = $state('')
  let javaProvider = $state('')

  let customLocation = $state(false)
  let location = $state('')
  async function browseLocation() {
    try {
      const p = await App.BrowseFolder()
      if (p) location = p
    } catch { }
  }

  const defaultPackColors = ['#7b4dff', '#3b82f6', '#10b981', '#ec4899', '#06b6d4']
  let color = $state(defaultPackColors[Math.floor(Math.random() * defaultPackColors.length)])
  let iconSrcPath = $state('')
  let backgroundSrcPath = $state('')
  let iconName = $state('ti-puzzle')

  // Пресет-іконки — у спільному компоненті PresetIconPicker (категорії, пошук, згортання; ti-castle прибрано — іконки не існує у шрифті).

  function selectPresetIcon(name: string) {
    iconName = name
    iconSrcPath = ''
  }

  async function browseIcon() {
    try {
      const p = await App.BrowseImageFile()
      if (p) { iconSrcPath = p; iconName = '' }
    } catch { }
  }
  async function browseBackground() {
    try {
      const p = await App.BrowseImageFile()
      if (p) backgroundSrcPath = p
    } catch { }
  }

  const migration = new ModMigrationFlow({ target: () => '', mcVersion: () => mcVersion, loader: () => loader })
  let migratingAfter = $state(false)
  let migrationExpanded = $state(false)
  let idConflict = $state<{ id: string; suggested: string } | null>(null)

  migration.loadPacks('').then(() => {
    const withMods = migration.packs.find(p => p.modCount > 0)
    if (withMods) migration.source = withMods.packId
  })
  onMount(() => migration.listen())

  // Створення (вкладка "Вручну").
  async function submitManual() {
    if (!mcVersion) { toast(t('createPack.error.mcVersionRequired'), 'error'); return }
    if (!effectiveName) { toast(t('createPack.error.nameRequired'), 'error'); return }
    if (loader !== 'vanilla' && !loaderVersion) {
      toast(t('createPack.error.loaderVersionRequired'), 'error')
      return
    }
    const finalName = effectiveName
    if (!idConflict) {
      try {
        const check = await App.CheckCustomPackID(finalName)
        if (check.exists) {
          idConflict = { id: check.id, suggested: check.suggested }
          return
        }
      } catch { }
    }
    await doCreatePack(finalName)
  }

  // doCreatePack — реальне створення збірки (викликається з submitManual або з модалки конфлікту ID).
  async function doCreatePack(finalName: string) {
    submitting = true
    try {
      const pack = await App.CreateCustomPack({
        name: finalName, description, iconSrcPath, backgroundSrcPath, icon: iconName, color,
        mcVersion, loader, loaderVersion,
        useCustomRam, minRamMb: useCustomRam ? ramMinValue : 0, maxRamMb: useCustomRam ? ramMaxValue : 0,
        useSeparateJava, javaPath, javaProvider,
        location: customLocation ? location.trim() : '',
      })
      if (migration.report && migration.selected.size > 0) {
        const todo = migration.selectedItems
        if (todo.length > 0) {
          migratingAfter = true
          try {
            App.StartModMigration(pack.id, todo).catch((e: any) => {
              toast(t('error.withMessage', { message: e }), 'error')
            })
          } finally {
            migratingAfter = false
          }
        }
      }
      toast(t('createPack.created'), 'success')
      onCreated(pack.id, targetFolderId)
    } catch (e: any) {
      toast(t('createPack.error.generic', { message: e }), 'error')
    } finally {
      submitting = false
    }
  }

  let importArchivePath = $state('')
  let detecting = $state(false)
  let detected = $state<DetectedPack | null>(null)
  let bundlePreview = $state<ShaurmbundlePreview | null>(null)
  let detectError = $state('')
  let importName = $state('')
  let dragOver = $state(false)
  let hasCFKey = $state(true)

  const importReady = $derived(!!detected || !!bundlePreview)

  App.HasCurseForgeAPIKey().then(v => hasCFKey = v).catch(() => {})

  const iconPreviewUrl = $derived(
    iconSrcPath
      ? packAsset('local-file://' + iconSrcPath)
      : (tab === 'import' && detected?.iconDataUrl ? detected.iconDataUrl : '')
  )
  const backgroundPreviewUrl = $derived(backgroundSrcPath ? packAsset('local-file://' + backgroundSrcPath) : '')

  // packwiz: посилання на pack.toml → бекенд готує .mrpack → далі звичайний імпорт архіву.
  let packwizURL = $state('')
  let packwizBusy = $state(false)
  let packwizProgress = $state<{ done: number; total: number } | null>(null)
  async function importPackwiz() {
    const url = packwizURL.trim()
    if (!url || packwizBusy) return
    packwizBusy = true
    packwizProgress = null
    detectError = ''
    const off = on('packwiz:progress', (p: { done: number; total: number }) => { packwizProgress = p })
    try {
      const path = await App.PreparePackwizImport(url)
      await detectArchive(path)
    } catch (e: any) {
      detectError = t('createPack.import.error', { message: String(e?.message ?? e) })
    } finally {
      off()
      packwizBusy = false
      packwizProgress = null
    }
  }

  async function pickArchive() {
    try {
      const p = await App.BrowseModpackArchive()
      if (p) await detectArchive(p)
    } catch { }
  }

  function isShaurmpackPath(path: string): boolean {
    return /\.shaurmpack$/i.test(path)
  }
  function isShaurmbundlePath(path: string): boolean {
    return /\.shaurmbundle$/i.test(path)
  }

  async function detectArchive(path: string) {
    importArchivePath = path
    detecting = true
    detectError = ''
    detected = null
    bundlePreview = null
    try {
      if (isShaurmbundlePath(path)) {
        const p = await App.PreviewShaurmbundle(path)
        bundlePreview = p
        if (!p.packs || p.packs.length === 0) {
          detectError = t('createPack.import.bundleEmpty')
        }
      } else if (isShaurmpackPath(path)) {
        const p = await App.PreviewShaurmpack(path)
        detected = {
          format: 'shaurmpack',
          suggestedName: p.name || p.packId,
          mcVersion: p.gameVersion,
          loader: p.loader,
          loaderVersion: p.loaderVersion ?? '',
          modCount: p.fileCount,
          hasOverrides: true,
          unresolvedCFCount: 0,
          iconDataUrl: p.iconDataUrl ?? ''
        }
        if (p.color) color = p.color
      } else {
        detected = await App.DetectModpackArchive(path)
      }
      if (detected) importName = detected.suggestedName ?? ''
      if (detected?.iconDataUrl && !iconSrcPath && iconName === 'ti-puzzle') iconName = ''
    } catch (e: any) {
      detectError = t('createPack.import.error', { message: String(e) })
    } finally {
      detecting = false
    }
  }

  function onDrop(e: DragEvent) {
    e.preventDefault()
    dragOver = false
    const file = e.dataTransfer?.files?.[0] as any
    const path = file?.path
    if (path) detectArchive(path)
  }

  function formatLoaderLabel(l: string): string {
    switch (l) {
      case 'fabric': return 'Fabric'
      case 'forge': return 'Forge'
      case 'neoforge': return 'NeoForge'
      case 'quilt': return 'Quilt'
      default: return 'Vanilla'
    }
  }

  function formatSourceLabel(f: string): string {
    switch (f) {
      case 'mrpack': return t('createPack.import.formatMrpack')
      case 'curseforge': return t('createPack.import.formatCurseforge')
      case 'shaurmpack': return t('createPack.import.formatShaurmpack')
      default: return t('createPack.import.formatGeneric')
    }
  }

  async function submitImport() {
    if (!detected && !bundlePreview) return
    if (bundlePreview) {
      submitting = true
      try {
        const res = await App.ImportShaurmbundleFile(importArchivePath, targetFolderId)
        const count = res?.packs?.length ?? bundlePreview.packCount
        toast(t('createPack.import.bundleDone', { count }), 'success')
        onCreated('', targetFolderId)
      } catch (e: any) {
        toast(t('createPack.error.generic', { message: e }), 'error')
      } finally {
        submitting = false
      }
      return
    }
    if (!detected) return
    if (detected.format === 'generic') {
      const ok = await confirmDialog(
        t('createPack.import.genericConfirmTitle'),
        t('createPack.import.genericConfirmBody'),
        { confirmLabel: t('createPack.import.genericConfirmOk'), cancelLabel: t('cancel'), danger: true }
      )
      if (!ok) return
    }
    const finalName = (importName ?? '').trim() || detected.suggestedName || ''
    if (!finalName) { toast(t('createPack.error.nameRequired'), 'error'); return }
    submitting = true
    try {
      const pack = detected.format === 'shaurmpack'
        ? await App.ImportShaurmpackFile(importArchivePath, finalName, color, iconSrcPath, iconName)
        : await App.ImportModpackArchive(importArchivePath, detected, finalName, color, iconSrcPath, iconName)
      toast(t('createPack.imported'), 'success')
      onCreated(pack.id, targetFolderId)
    } catch (e: any) {
      toast(t('createPack.error.generic', { message: e }), 'error')
    } finally {
      submitting = false
    }
  }

  function submit() {
    if (tab === 'manual') submitManual()
    else submitImport()
  }

  // Візуальний прев'ю: реальна картка .inst-tile + перемикачі станів.
  type PreviewState =
    | 'ready' | 'running' | 'not-installed' | 'needs-update'
    | 'downloading' | 'updating' | 'paused'
    | 'launch-checking' | 'launch-worker_update' | 'launch-java' | 'launch-loader'
    | 'sync-manifest_fetched' | 'sync-extracting' | 'sync-finalizing'

  let previewState = $state<PreviewState>('ready')
  const previewStates: { id: PreviewState; icon: string; labelKey: string }[] = [
    { id: 'ready', icon: 'ti-player-play', labelKey: 'createPack.preview.state.ready' },
    { id: 'running', icon: 'ti-player-stop', labelKey: 'createPack.preview.state.running' },
    { id: 'not-installed', icon: 'ti-download', labelKey: 'createPack.preview.state.notInstalled' },
    { id: 'needs-update', icon: 'ti-refresh', labelKey: 'createPack.preview.state.needsUpdate' },
    { id: 'downloading', icon: 'ti-download', labelKey: 'createPack.preview.state.downloading' },
    { id: 'updating', icon: 'ti-refresh', labelKey: 'createPack.preview.state.updating' },
    { id: 'paused', icon: 'ti-player-pause', labelKey: 'createPack.preview.state.paused' },
    { id: 'launch-checking', icon: 'ti-search', labelKey: 'launch.stage.checking' },
    { id: 'launch-worker_update', icon: 'ti-refresh', labelKey: 'launch.stage.workerUpdate' },
    { id: 'launch-java', icon: 'ti-coffee', labelKey: 'launch.stage.java' },
    { id: 'launch-loader', icon: 'ti-package', labelKey: 'launch.stage.loader' },
    { id: 'sync-manifest_fetched', icon: 'ti-file-download', labelKey: 'sync.stage.manifest' },
    { id: 'sync-extracting', icon: 'ti-archive', labelKey: 'sync.stage.extracting' },
    { id: 'sync-finalizing', icon: 'ti-check', labelKey: 'sync.stage.finalizing' },
  ]

  // Для панелі станів: групи «Стан» / «Запуск» / «Завантаження».
  const previewStateItems = $derived(previewStates.map((s) => ({
    id: s.id, icon: s.icon, label: t(s.labelKey),
    group: s.id.startsWith('launch-') ? t('psb.group.launch') : s.id.startsWith('sync-') || s.id === 'downloading' || s.id === 'updating' || s.id === 'paused' ? t('psb.group.sync') : t('psb.group.state'),
  })).sort((a, b) => (a.group === b.group ? 0 : [t('psb.group.state'), t('psb.group.sync'), t('psb.group.launch')].indexOf(a.group) - [t('psb.group.state'), t('psb.group.sync'), t('psb.group.launch')].indexOf(b.group))))

  const previewLaunchStage = $derived(
    previewState.startsWith('launch-') ? previewState.slice('launch-'.length) : undefined
  )
  const previewIsLaunching = $derived(!!previewLaunchStage)
  const previewLp = $derived<LaunchProgress | null>(
    previewIsLaunching
      ? { instanceId: 'preview', stage: previewLaunchStage as LaunchProgress['stage'], percent: -1, message: '', done: false }
      : null
  )
  const previewSyncStage = $derived(
    previewState.startsWith('sync-') ? previewState.slice('sync-'.length) : undefined
  )
  const previewIsSyncing = $derived(previewState === 'downloading' || previewState === 'updating' || !!previewSyncStage)
  const previewPaused = $derived(previewState === 'paused')
  const previewLimg = $derived(previewLaunchStage === 'loader' ? loaderImgFor(tab === 'manual' ? loader : detected?.loader) : undefined)

  const suggestedName = $derived(
    tab === 'manual'
      ? (loader === 'vanilla'
          ? (mcVersion ?? '')
          : `${formatLoaderLabel(loader)} ${mcVersion ?? ''}`.trim())
      : ''
  )
  const effectiveName = $derived((name ?? '').trim() || suggestedName || '')
  const slugId = $derived(slugify(effectiveName))
  const previewName = $derived(tab === 'manual' ? (effectiveName || t('createPack.namePlaceholder')) : (importName || t('createPack.namePlaceholder')))
  const previewLoaderLabel = $derived(tab === 'manual' ? formatLoaderLabel(loader) : detected ? formatLoaderLabel(detected.loader) : 'Vanilla')
  const previewMc = $derived(tab === 'manual' ? mcVersion : detected?.mcVersion ?? '')
  const previewBtnIcon = $derived(
    previewLimg ? undefined
      : previewLaunchStage === 'java' ? 'ti-coffee'
      : previewLaunchStage === 'worker_update' ? 'ti-refresh'
      : previewLaunchStage === 'checking' ? 'ti-search'
      : previewIsLaunching ? 'ti-loader'
      : previewState === 'running' ? 'ti-player-stop'
      : previewState === 'ready' ? 'ti-player-play'
      : previewState === 'needs-update' ? 'ti-refresh'
      : previewState === 'not-installed' ? 'ti-download'
      : previewPaused ? 'ti-player-pause'
      : previewIsSyncing ? 'ti-player-pause'
      : 'ti-loader'
  )
  const previewBtnSpin = $derived(
    !previewLimg && (previewLaunchStage === 'worker_update' || (previewIsLaunching && previewLaunchStage !== 'java' && previewLaunchStage !== 'checking'))
  )
  const previewStateLabel = $derived(t(previewStates.find(s => s.id === previewState)?.labelKey ?? 'createPack.preview.state.ready'))

  const previewBtnClass = $derived(
    previewState === 'running' ? 'stop'
      : previewState === 'ready' ? 'play'
      : previewState === 'needs-update' ? 'download'
      : previewState === 'not-installed' ? 'download'
      : previewPaused ? 'play'
      : previewIsSyncing ? 'pause'
      : 'disabled'
  )
  const previewSyncStageResolved = $derived(previewIsSyncing ? (previewSyncStage ?? 'downloading') : undefined)
  const previewSti = $derived(
    previewLaunchStage === 'checking' ? { icon: 'ti-search', cls: 'st-check' }
      : previewLaunchStage === 'worker_update' ? { icon: 'ti-refresh', cls: 'st-update' }
      : previewLaunchStage === 'java' ? { icon: 'ti-coffee', cls: 'st-java' }
      : previewLaunchStage === 'loader' ? { icon: 'ti-package', cls: 'st-loader' }
      : null
  )
  const previewDsti = $derived(
    !previewSti && previewIsSyncing && !previewPaused ? downloadStageIcon(previewSyncStageResolved) : null
  )
  const previewGlow = $derived(
    previewIsLaunching
      ? (previewLaunchStage === 'java' || previewLaunchStage === 'loader' ? 'glow-red' : previewLaunchStage === 'worker_update' ? 'glow-blue' : '')
      : previewState === 'running' ? 'glow-green'
      : previewIsSyncing ? downloadStageGlow(previewSyncStageResolved)
      : ''
  )
</script>

{#snippet previewBlock()}
  <div>
    <div class="section-label" style="margin:2px 2px 8px;display:block">{t('createPack.preview')}</div>
    {#key previewState}
    <div in:fade={{ duration: 260 }} class="inst-tile pv-tile" class:running={previewState === 'running'} class:glow-green={previewGlow === 'glow-green'} class:glow-orange={previewGlow === 'glow-orange'} class:glow-red={previewGlow === 'glow-red'} class:glow-blue={previewGlow === 'glow-blue'} class:glow-yellow={previewGlow === 'glow-yellow'} style="--pcol:{color}">
      <div class="it-ic" class:has-icon={!!iconPreviewUrl} class:blink={previewIsSyncing} style="--pcol:{color}">
        {#if iconPreviewUrl}
          <img src={iconPreviewUrl} alt="" />
        {:else}
          <i class="ti {iconName || 'ti-puzzle'}" style="color:var(--pcol)"></i>
        {/if}
      </div>
      <div class="it-info">
        <div class="it-name">{previewName}</div>
        <div class="it-sub" class:live={previewIsLaunching || previewIsSyncing}>
          {#if previewIsLaunching}
            <i class="ti ti-loader spin"></i>
            <span>{launchStageLabel(previewLaunchStage)}</span>
          {:else if previewIsSyncing}
            <i class="ti {previewPaused ? 'ti-player-pause' : 'ti-download'}"></i>
            <span>{downloadStageLabel(previewSyncStage)}</span>
          {:else}
            <span>{previewLoaderLabel} · {previewMc || '—'}</span>
          {/if}
        </div>
        {#if previewIsLaunching}
          <div class="it-stage"><i class="ti ti-file"></i> {t('createPack.preview.stageFileHint')}</div>
        {/if}
      </div>
      {#if previewSti}
        <div class="it-st {previewSti.cls}" use:launcherTip={launchStageLabel(previewLaunchStage)}>
          {#if previewLimg}
            <img src={previewLimg} alt="" />
          {:else}
            <i class="ti {previewSti.icon}"></i>
          {/if}
        </div>
      {:else if previewDsti}
        <div class="it-st {previewDsti.cls}" use:launcherTip={downloadStageLabel(previewSyncStageResolved)}>
          <i class="ti {previewDsti.icon}"></i>
        </div>
      {:else}
        <button aria-label={previewStateLabel} class="it-btn it-{previewBtnClass}" use:launcherTip={previewStateLabel}>
          <i class="ti {previewBtnIcon} {previewBtnSpin ? 'spin' : ''}"></i>
        </button>
      {/if}
      {#if previewIsLaunching}
        <div class="it-prog"><div class="it-prog-fill" style="width:{launchStagePct(previewLp)}%;background:{launchStageColor(previewLaunchStage)}"></div></div>
      {:else if previewIsSyncing}
        <div class="it-prog"><div class="it-prog-fill" style="width:47%;background:{downloadStageColor(previewSyncStageResolved)}"></div></div>
      {/if}
    </div>
    {/key}
    <PreviewStateBar states={previewStateItems} bind:value={previewState} label={t('createPack.preview')} />
    {#key `${color}|${iconName}|${iconSrcPath}|${backgroundSrcPath}`}
    <div class="inst-banner" style="margin-top:14px;height:110px" style:background={backgroundPreviewUrl ? undefined : `linear-gradient(135deg, color-mix(in srgb, ${color} 55%, #15131f), color-mix(in srgb, ${color} 22%, #0b0a12))`} style:background-image={backgroundPreviewUrl ? `url('${backgroundPreviewUrl}')` : undefined}>
      <div class="ib-title">
        <span class="ib-ic">
          {#if iconPreviewUrl}<img src={iconPreviewUrl} alt="" />{:else}<i class="ti {iconName || 'ti-puzzle'}" style="color:{color || 'var(--pc)'}"></i>{/if}
        </span>
        <div class="ib-meta">
          <div class="ib-name">{previewName}</div>
        </div>
      </div>
    </div>
    {/key}
  </div>
{/snippet}

<div class="create-page" style="--pc:{color}">
  <div class="tabbar" data-tour="tabs">
  <button class="tab-btn" class:active={tab === 'manual'} onclick={() => tab = 'manual'}>
    <i class="ti ti-adjustments"></i> {t('createPack.tab.manual')}
  </button>
  <button class="tab-btn" class:active={tab === 'import'} onclick={() => tab = 'import'}>
    <i class="ti ti-download"></i> {t('createPack.tab.import')}
  </button>
  </div>

  {#key tab}
  <div class="create-form">
  {#if tab === 'manual'}
  <div class="create-grid">
    <div>
      <div class="card" data-tour="basic">
        <div class="card-head">
          <div class="ci"><i class="ti ti-id"></i></div>
          <div class="ctw"><div class="ct">{t('createPack.section.basic')}</div></div>
          <span class="step-num">1</span>
        </div>
        <div class="row col">
          <div class="rl-name">{t('createPack.name')}</div>
          <input class="input" placeholder={tab === 'manual' ? (suggestedName || t('createPack.namePlaceholder')) : t('createPack.namePlaceholder')} bind:value={name} />

        </div>
        <div class="row">
          <div class="row-label"><div class="rl-name">{t('createPack.id')}</div></div>
          <span class="input mono" style="width:auto;color:var(--text-mute)">{slugId}</span>
        </div>
        <div class="row col">
          <div class="rl-name">{t('createPack.description')} <span class="muted" style="font-weight:500">{t('createPack.descriptionOptional')}</span></div>
          <input class="input" placeholder={t('createPack.descriptionPlaceholder')} bind:value={description} />
        </div>
        {#if folders.length > 0}
          <div class="row">
            <div class="row-label"><div class="rl-name">{t('createPack.folder')}</div></div>
            <SelectField
              value={targetFolderId}
              onchange={(v: string) => targetFolderId = v}
              minWidth="220px"
              options={[
                { value: '', label: t('packs.folderNone') },
                ...folders.map((f: { id: string; name: string; color?: string }) => ({ value: f.id, label: f.name, icon: 'ti-folder' as string }))
              ]}
            />
          </div>
        {/if}
      </div>

      <div class="card" data-tour="version">
        <div class="card-head">
          <div class="ci violet"><i class="ti ti-versions"></i></div>
          <div class="ctw"><div class="ct">{t('createPack.section.version')}</div></div>
          <span class="step-num">2</span>
        </div>
        <div class="row">
          <div class="row-label"><div class="rl-name">{t('createPack.mcVersion')}</div></div>
          <div class="flex gap8">
            <button type="button" aria-pressed={showSnapshots} class="chip" class:on={showSnapshots} onclick={() => showSnapshots = !showSnapshots}  >{t('createPack.mcVersion.snapshot')}</button>
            <button type="button" aria-pressed={showOld} class="chip" class:on={showOld} onclick={() => showOld = !showOld}  >{t('createPack.mcVersion.old')}</button>
            <VersionPickerModal
              value={mcVersion}
              onselect={(v) => mcVersion = v}
              disabled={mcVersionsLoading}
              minWidth="170px"
              placeholder={mcVersionsLoading ? '…' : ''}
              title={t('createPack.mcVersion')}
              icon="ti-versions"
              ariaLabel={t('createPack.mcVersion')}
              options={filteredMCVersions.map(v => ({ value: v.id, label: v.id, sub: v.type !== 'release' ? v.type : undefined }))}
            />
          </div>
        </div>
        <div class="row col">
          <div class="rl-name">{t('createPack.loader')}</div>
          {#if availabilityChecked && availableLoaders.length < loaders.length}
            <div class="field-hint" style="margin-bottom:6px;color:var(--yellow)"><i class="ti ti-alert-triangle"></i> {t('createPack.loader.unavailableHint')}</div>
          {/if}
          <div class="loader-grid" data-tour="loader">
            {#each loaders.filter(l => availableLoaders.includes(l.id)) as l (l.id)}
              <button type="button" aria-pressed={loader === l.id} class="loader-opt" class:sel={loader === l.id} onclick={() => selectLoader(l.id)}  >
                <img class="loader-ic" src={l.icon} alt="" style="--lcol:{l.color}" />
                <span class="ln">{t(`createPack.loader.${l.id}`)}</span>

              </button>
            {/each}
          </div>
          {#if loader !== 'vanilla'}
            <div class="flex" style="justify-content:space-between;margin-top:4px">
              <div class="rl-sub">{t('createPack.loaderVersion')}</div>
              <VersionPickerModal
                value={loaderVersion}
                onselect={(v) => loaderVersion = v}
                disabled={loaderVersionsLoading || loaderVersions.length === 0}
                minWidth="170px"
                placeholder={loaderVersionsLoading ? '…' : loaderVersions.length === 0 ? t('createPack.loaderVersion.none') : ''}
                title={t('createPack.loaderVersion')}
                icon="ti-versions"
                ariaLabel={t('createPack.loaderVersion')}
                emptyText={t('createPack.loaderVersion.none')}
                options={loaderVersions.map(v => ({
                  value: v.version,
                  label: v.version,
                  badgeIcon: v.recommended ? 'ti-star' : undefined,
                  badgeTitle: v.recommended ? t('createPack.loaderVersion.recommended') : undefined
                }))}
              />
            </div>
          {/if}
        </div>
      </div>

      {#if loader !== 'vanilla'}
        <MigrationPanel
          flow={migration}
          bind:expanded={migrationExpanded}
          {submitting}
          {migratingAfter}
        />
      {/if}

      <div class="card" data-tour="perf">
        <div class="card-head">
          <div class="ci green"><i class="ti ti-cpu"></i></div>
          <div class="ctw"><div class="ct">{t('createPack.section.perf')}</div></div>
          <span class="step-num">3</span>
        </div>
        <div class="row">
          <div class="row-label"><div class="rl-name">{t('createPack.customRam')}</div></div>
          <!-- svelte-ignore a11y_click_events_have_key_events -->
          <div class="toggle" class:on={useCustomRam} onclick={() => useCustomRam = !useCustomRam} role="button" tabindex="0"></div>
        </div>
        {#if useCustomRam}
          <div class="row col">
            <div class="flex" style="justify-content:space-between">
              <div class="rl-sub">{t('createPack.ramMin')}: <b class="mono" style="color:#fff">{ramMinValue} MB</b></div>
              <div class="rl-sub">{t('createPack.ramMax')}: <b class="mono" style="color:var(--pc)">{ramMaxValue} MB</b></div>
            </div>
            <!-- svelte-ignore a11y_no_static_element_interactions -->
            <div class="ram-track" onpointerdown={startRamDrag} onpointermove={onRamDragMove} onpointerup={stopRamDrag} onpointercancel={stopRamDrag}>
              <div class="ram-fill" style="left:{ramMinPct}%;width:{ramMaxPct - ramMinPct}%"></div>
              <div class="ram-knob" style="left:{ramMaxPct}%"></div>
            </div>
            <div class="rl-sub mono">{t('createPack.ramGlobal', { mb: settings.maxRAM, gb: (ramMax / 1024).toFixed(0) })}</div>
          </div>
        {/if}
      </div>

      <div class="card" data-tour="java">
        <div class="card-head">
          <div class="ci"><i class="ti ti-coffee"></i></div>
          <div class="ctw"><div class="ct">{t('createPack.section.java')}</div></div>
          <span class="step-num">4</span>
        </div>
        <div class="row col">
          <div class="rl-name">{t('java.provider')}</div>
          <JavaPicker provider={useSeparateJava ? 'custom' : javaProvider} path={javaPath} {mcVersion}
            onchange={(p, path) => {
              if (p === 'custom') { useSeparateJava = true; javaPath = path }
              else { useSeparateJava = false; javaProvider = p }
            }} />
        </div>
        <div class="row">
          <div class="row-label"><div class="rl-name">{t('createPack.customLocation')}</div></div>
          <!-- svelte-ignore a11y_click_events_have_key_events -->
          <div class="toggle" class:on={customLocation} onclick={() => customLocation = !customLocation} role="button" tabindex="0"></div>
        </div>
        {#if customLocation}
          <div class="row col">
            <div class="rl-name">{t('createPack.customLocationPath')}</div>
            <div class="folder-row">
              <input class="input" bind:value={location} placeholder={t('createPack.customLocationHint')} />
              <button class="btn btn-ghost" onclick={browseLocation} aria-label={t('export.browse')}><i class="ti ti-folder"></i></button>
            </div>
          </div>
        {/if}
      </div>
      <div data-tour="visual">
        <AppearanceEditor
          title={t('createPack.section.visual')}
          step={5}
          {iconPreviewUrl}
          {iconName}
          {color}
          onBrowseIcon={browseIcon}
          onSelectPreset={selectPresetIcon}
          onColorChange={(c: string) => color = c}
          {backgroundPreviewUrl}
          onBrowseBackground={browseBackground}
          onRemoveBackground={() => backgroundSrcPath = ''}
        />
      </div>
    </div>

    <div class="preview-col">
      {@render previewBlock()}
    </div>
  </div>
{:else}
  <div class="create-grid" class:single={!detected}>
    <div>
      <div class="card">
        <div class="row col">
          <!-- svelte-ignore a11y_click_events_have_key_events -->
          <div class="dropzone" class:big={!importArchivePath} class:drag-over={dragOver}
            role="button" tabindex="0"
            onclick={pickArchive}
            ondragover={(e) => { e.preventDefault(); dragOver = true }}
            ondragleave={() => dragOver = false}
            ondrop={onDrop}>
            <i class="ti ti-cloud-upload"></i>
            <div class="rl-name">{importArchivePath ? importArchivePath.split(/[\\/]/).pop() : t('createPack.import.dropTitle')}</div>

          </div>
        </div>
        <div class="row">
          <input class="input" placeholder={t('createPack.import.packwizPlaceholder')} bind:value={packwizURL}
            aria-label={t('createPack.import.packwiz')} disabled={packwizBusy}
            onkeydown={(e) => { if (e.key === 'Enter') importPackwiz() }} />
          <button class="btn btn-sm" onclick={importPackwiz} disabled={packwizBusy || !packwizURL.trim()}>
            <i class="ti {packwizBusy ? 'ti-loader spin' : 'ti-link'}"></i> {t('createPack.import.packwiz')}
          </button>
        </div>
        {#if packwizBusy && packwizProgress && packwizProgress.total > 0}
          <div class="row"><div class="rl-sub"><i class="ti ti-loader spin"></i> {t('createPack.import.packwizProgress', { done: packwizProgress.done, total: packwizProgress.total })}</div></div>
        {/if}

        {#if detecting}
          <div class="row"><div class="rl-sub"><i class="ti ti-loader spin"></i> {t('createPack.import.detecting')}</div></div>
        {:else if detectError}
          <div class="row"><div class="rl-sub" style="color:var(--red)">{detectError}</div></div>
        {:else if detected}
          <div class="row col">
            <div class="detected-pack" class:warn={detected.format === 'curseforge' && !hasCFKey}>
              {#if detected.iconDataUrl}
                <img class="dp-ic" src={detected.iconDataUrl} alt="" />
              {/if}
              <i class="ti {detected.format === 'curseforge' && !hasCFKey ? 'ti-alert-triangle' : 'ti-circle-check'} ok"></i>
              <div>
                <div class="dp-name">{t('createPack.import.detected')}: {detected.suggestedName}</div>
                <div class="dp-meta">{formatSourceLabel(detected.format)} · {formatLoaderLabel(detected.loader)} {detected.mcVersion} · {t('createPack.import.modCount', { count: detected.modCount })}</div>
                {#if detected.format === 'curseforge' && !hasCFKey && detected.unresolvedCFCount > 0}
                  <div class="rl-sub" style="margin-top:6px;color:var(--yellow)">{t('createPack.import.noCfKey', { count: detected.unresolvedCFCount })}</div>
                {/if}
                {#if detected.format === 'generic'}
                  <div class="rl-sub" style="margin-top:6px;color:var(--yellow)">
                    <i class="ti ti-alert-triangle"></i> {t('createPack.import.genericWarn')}
                  </div>
                {/if}
              </div>
            </div>
          </div>
          <div class="row col">
            <div class="rl-name">{t('createPack.import.nameLabel')}</div>
            <input class="input" placeholder={t('createPack.import.namePlaceholder')} bind:value={importName} />
          </div>
        {:else if bundlePreview}
          <div class="row col">
            <div class="detected-pack">
              <i class="ti ti-package ok"></i>
              <div>
                <div class="dp-name">{t('createPack.import.bundleDetected')}</div>
                <div class="dp-meta">{t('createPack.import.bundlePacks', { count: bundlePreview.packCount })} · {t('createPack.import.bundleFiles', { count: bundlePreview.totalFiles })}</div>

              </div>
            </div>
          </div>
          <div class="row col">
            <div class="bundle-pack-list">
              {#each bundlePreview.packs as bp (bp.packId)}
                <div class="bundle-pack-row">
                  <span class="bpi" style="--pcol:{bp.color || 'var(--pc)'}"><i class="ti ti-package"></i></span>
                  <div class="bpi-info">
                    <div class="bpi-name">{bp.name || bp.packId}</div>
                    <div class="rl-sub">{formatLoaderLabel(bp.loader)} · {bp.mcVersion || '—'} · {t('createPack.import.bundlePackFiles', { count: bp.fileCount })}</div>
                  </div>
                </div>
              {/each}
            </div>
          </div>
        {/if}
      </div>



      {#if detected}
        <div class="card">
          <div class="card-head">
            <div class="ci green"><i class="ti ti-cpu"></i></div>
            <div class="ctw"><div class="ct">{t('createPack.section.perf')}</div></div>
          <span class="step-num">3</span>
          </div>
          <div class="row">
            <div class="row-label"><div class="rl-name">{t('createPack.customRam')}</div></div>
            <!-- svelte-ignore a11y_click_events_have_key_events -->
            <div class="toggle" class:on={useCustomRam} onclick={() => useCustomRam = !useCustomRam} role="button" tabindex="0"></div>
          </div>
          {#if useCustomRam}
            <div class="row col">
              <div class="flex" style="justify-content:space-between">
                <div class="rl-sub">{t('createPack.ramMin')}: <b class="mono" style="color:#fff">{ramMinValue} MB</b></div>
                <div class="rl-sub">{t('createPack.ramMax')}: <b class="mono" style="color:var(--pc)">{ramMaxValue} MB</b></div>
              </div>
              <!-- svelte-ignore a11y_no_static_element_interactions -->
              <div class="ram-track" onpointerdown={startRamDrag} onpointermove={onRamDragMove} onpointerup={stopRamDrag} onpointercancel={stopRamDrag}>
                <div class="ram-fill" style="left:{ramMinPct}%;width:{ramMaxPct - ramMinPct}%"></div>
                <div class="ram-knob" style="left:{ramMaxPct}%"></div>
              </div>
            </div>
          {/if}
        </div>

        <AppearanceEditor
          title={t('createPack.section.visual')}
          step={5}
          {iconPreviewUrl}
          {iconName}
          {color}
          onBrowseIcon={browseIcon}
          onSelectPreset={selectPresetIcon}
          onColorChange={(c: string) => color = c}
        />
      {/if}
    </div>

    {#if detected}
      <div class="preview-col">
        {@render previewBlock()}
      </div>
    {/if}
  </div>
  {/if}
  </div>
  {/key}

{#if idConflict}
  {@const ic = idConflict}
  <UiModal
    open={true}
    size="sm"
    title={t('createPack.idConflictTitle')}
    icon="ti-alert-triangle"
    color="var(--yellow)"
    zIndex="2100000"
    locked={submitting}
    onclose={() => { if (!submitting) idConflict = null }}
  >
        <div class="rl-sub" style="margin-bottom:12px">{t('createPack.idConflictDesc', { id: ic.id })}</div>
        <div class="id-conflict-preview">
          <span>{t('createPack.idConflictWillBe')}</span>
          <b class="mono">{ic.suggested}</b>
        </div>
    {#snippet footer()}
      <button class="btn btn-ghost" onclick={() => idConflict = null}>
        <i class="ti ti-pencil"></i> {t('createPack.idConflictRename')}
      </button>
      <button class="btn btn-primary" onclick={() => { idConflict = null; doCreatePack(effectiveName) }}>
        <i class="ti ti-check"></i> {t('createPack.idConflictAuto', { id: ic.suggested })}
      </button>
    {/snippet}
  </UiModal>
{/if}

<div class="create-footer" data-tour="submit">
  <button class="btn btn-ghost" onclick={onCancel}><i class="ti ti-x"></i> {t('createPack.cancel')}</button>
  <button class="btn btn-primary" disabled={submitting || (tab === 'import' && !importReady) || (tab === 'manual' && loader !== 'vanilla' && !loaderVersion)} onclick={submit}>
    <i class="ti {submitting ? 'ti-loader spin' : tab === 'import' ? 'ti-download' : 'ti-check'}"></i>
    {submitting ? t('createPack.submitting')
      : tab === 'import'
        ? (bundlePreview ? t('createPack.import.bundleSubmit', { count: bundlePreview.packCount }) : t('createPack.import.submit'))
        : t('createPack.submit')}
  </button>
</div>
</div>

