<script lang="ts">
  import NumberInput from '../ui/NumberInput.svelte'
  import { tip as launcherTip } from '../friends/tooltip'
  import { onMount } from 'svelte'
  import { App, on } from '../wails'
  import { toast } from '../ui/toast.svelte'
  import { t } from '../i18n.svelte'
  import VersionPickerModal from '../packs/VersionPickerModal.svelte'
  import UiModal from '../ui/UiModal.svelte'
  import QuickSettingModal from '../settings/QuickSettingModal.svelte'
  import PreviewStateBar from '../ui/PreviewStateBar.svelte'
  import AppearanceEditor from '../packs/AppearanceEditor.svelte'
  import { packAsset } from '../packs/packAssets.svelte'
  import { flexverCompare } from '../packs/flexver'
  import MigrationPanel from '../packs/MigrationPanel.svelte'
  import ServerCard from './components/ServerCard.svelte'
  import ServerBanner from './components/ServerBanner.svelte'
  import CloudPick from '../cloud/CloudPick.svelte'
  import { ModMigrationFlow } from '../packs/modMigrationFlow.svelte'
  import { serverModTarget } from '../packs/modTarget'
  import type { MCVersionEntry, NewServerRequest, CoreDetectResult, ServerView, ServerFolderCheck, NetworkFolderInfo } from '../types'
  import vanillaIcon from '../../assets/images/vanilla_icon.png'
  import fabricIcon from '../../assets/images/fabric_icon.png'
  import forgeIcon from '../../assets/images/forge_icon.png'
  import neoforgeIcon from '../../assets/images/neoforge_icon.png'
  import quiltIcon from '../../assets/images/quilt_icon.png'
  import papermcIcon from '../../assets/images/papermc.svg'
  import purpurIcon from '../../assets/images/purpur.png'

  let { onclose, onCreated, initialTab = 'create' } = $props<{
    initialTab?: 'create' | 'cloud'
    onclose: () => void
    onCreated: (id: string, launchNow: boolean) => void
  }>()

  // svelte-ignore state_referenced_locally
  let tab = $state<'create' | 'folder' | 'cloud'>(initialTab)
  let submitting = $state(false)

  let serverType = $state<'mc' | 'proxy'>('mc')

  let attachCandidates = $state<ServerView[]>([])
  let attachSelected = $state<Set<string>>(new Set())
  let attachLoading = $state(false)
  async function loadAttachCandidates() {
    if (attachLoading) return
    attachLoading = true
    try {
      const list = (await App.ListServers()) ?? []
      const taken = new Set<string>()
      for (const s of list) {
        if (s.core !== 'velocity') continue
        try {
          const v = await App.NetworkGetView(s.id)
          for (const m of v.members ?? []) if (m.inNetwork) taken.add(m.serverId)
        } catch { }
      }
      attachCandidates = list.filter(s =>
        s.core !== 'velocity' && !taken.has(s.id) &&
        !['running', 'starting', 'stopping', 'installing'].includes(s.status),
      )
      for (const id of attachSelected) if (!attachCandidates.some(c => c.id === id)) attachSelected.delete(id)
    } finally {
      attachLoading = false
    }
  }
  $effect(() => { if (serverType === 'proxy' && tab === 'create') loadAttachCandidates() })

  // Ядро (для mc-типу).
  type CoreDef = { id: string; label: string; icon?: string; ti?: string; color: string; group: 'vanilla' | 'mod' | 'plugin' }
  const cores: CoreDef[] = [
    { id: 'vanilla', label: 'Vanilla', icon: vanillaIcon, color: '#8b8b8b', group: 'vanilla' },
    { id: 'paper', label: 'Paper', icon: papermcIcon, color: '#10b981', group: 'plugin' },
    { id: 'purpur', label: 'Purpur', icon: purpurIcon, color: '#ef4444', group: 'plugin' },
    { id: 'fabric', label: 'Fabric', icon: fabricIcon, color: '#ff8a00', group: 'mod' },
    { id: 'forge', label: 'Forge', icon: forgeIcon, color: '#d08b5b', group: 'mod' },
    { id: 'neoforge', label: 'NeoForge', icon: neoforgeIcon, color: '#ff6b35', group: 'mod' },
    { id: 'quilt', label: 'Quilt', icon: quiltIcon, color: '#9d7cff', group: 'mod' },
  ]
  let core = $state('vanilla')
  const selectedCore = $derived(cores.find(c => c.id === core) ?? cores[0])
  const needsCoreVersion = $derived(serverType === 'mc' && core !== 'vanilla')

  let mcVersion = $state('')
  let mcVersions = $state<MCVersionEntry[]>([])
  let mcVersionsLoading = $state(true)
  let showSnapshots = $state(false)
  const filteredMCVersions = $derived(mcVersions.filter(v => v.type === 'release' || (v.type === 'snapshot' && showSnapshots)))

  // minCoreMCVersionOK — статична, offline межа сумісності лоадера з версією Minecraft.
  function minCoreMCVersionOK(coreId: string, mc: string): boolean {
    let min = ''
    if (coreId === 'fabric' || coreId === 'quilt') min = '1.14'
    else if (coreId === 'neoforge') min = '1.20.1'
    else if (coreId === 'forge') min = '1.1'
    else return true
    return flexverCompare(mc, min) >= 0
  }
  const staticAvailableCores = $derived(
    cores.map(c => c.id).filter(id => !mcVersion || minCoreMCVersionOK(id, mcVersion))
  )

  let networkAvailableCores = $state<string[]>(cores.map(c => c.id))
  const availableCores = $derived(staticAvailableCores.filter(id => networkAvailableCores.includes(id)))

  async function loadMCVersions() {
    mcVersionsLoading = true
    try {
      mcVersions = (await App.GetServerMCVersions()) ?? []
      if (!mcVersion) {
        try { mcVersion = await App.GetServerDefaultMCVersion() }
        catch { mcVersion = mcVersions.find(v => v.type === 'release')?.id ?? '' }
      }
    } catch (e: any) {
      toast(`Помилка завантаження версій: ${e}`, 'error')
    } finally {
      mcVersionsLoading = false
    }
  }

  async function loadAvailableCores() {
    if (!mcVersion) return
    try {
      const list = await App.GetServerAvailableCores(mcVersion)
      networkAvailableCores = list?.length ? list : cores.map(c => c.id)
    } catch {
      networkAvailableCores = cores.map(c => c.id)
    }
  }

  let coreVersion = $state('')
  let coreVersions = $state<{ version: string; stable: boolean; recommended: boolean }[]>([])
  let coreVersionsLoading = $state(false)

  // Для Velocity версії беруться без прив'язки до MC: "проксі, яка версія".
  function coreVersionSource(): { coreId: string; mc: string } {
    if (serverType === 'proxy') return { coreId: 'velocity', mc: '' }
    return { coreId: core, mc: needsCoreVersion ? mcVersion : '' }
  }

  async function loadCoreVersions() {
    const { coreId, mc } = coreVersionSource()
    if (serverType === 'mc' && !needsCoreVersion) { coreVersions = []; coreVersion = ''; return }
    if (serverType === 'mc' && !mc) { coreVersions = []; coreVersion = ''; return }
    coreVersionsLoading = true
    try {
      const raw = await App.GetServerCoreVersions(coreId, mc)
      coreVersions = (raw ?? []).map(v => ({ version: v.version, stable: v.stable ?? true, recommended: v.recommended ?? false }))
      const recommended = coreVersions.find(v => v.recommended) ?? coreVersions[0]
      coreVersion = recommended?.version ?? ''
    } catch (e: any) {
      coreVersions = []
      toast(`Помилка завантаження версій ядра: ${e}`, 'error')
    } finally {
      coreVersionsLoading = false
    }
  }

  loadMCVersions()

  // Перемикання типу сервера: скидаємо неактуальний стан.
  function switchType(t: 'mc' | 'proxy') {
    if (t === serverType) return
    serverType = t
    core = t === 'proxy' ? 'velocity' : 'vanilla'
    coreVersion = ''
    coreVersions = []
  }

  let lastCoreKey = ''
  $effect(() => {
    const key = serverType === 'proxy' ? 'proxy:velocity' : `${core}:${mcVersion}`
    if (key !== lastCoreKey) {
      lastCoreKey = key
      loadCoreVersions()
    }
  })

  let lastAvailKey = ''
  $effect(() => {
    if (serverType === 'mc' && mcVersion && lastAvailKey !== mcVersion) {
      lastAvailKey = mcVersion
      loadAvailableCores()
    }
  })

  $effect(() => {
    if (serverType !== 'mc') return
    if (core !== 'vanilla' && !availableCores.includes(core)) {
      core = 'vanilla'
    }
  })

  function selectCore(id: string) {
    if (availableCores.includes(id)) { core = id; coreVersion = '' }
  }

  let name = $state('')
  const suggestedName = $derived(serverType === 'proxy' ? 'Velocity' : `${selectedCore.label} ${mcVersion || ''}`.trim())
  const effectiveName = $derived(name.trim() || suggestedName)

  let folderInput = $state('')
  let folderCheck = $state<ServerFolderCheck | null>(null)
  let folderChecking = $state(false)
  let autoFolder = $state('')
  let folderSeq = 0
  $effect(() => {
    const typed = folderInput.trim()
    const probe = (typed || effectiveName).trim()
    if (!probe) { folderCheck = null; autoFolder = ''; return }
    const seq = ++folderSeq
    folderChecking = true
    const timer = setTimeout(async () => {
      try {
        let res = await App.CheckServerFolder(probe)
        if (!typed) {
          const base = res.folder || probe
          for (let n = 2; !res.free && n <= 99; n++) {
            if (seq !== folderSeq) return
            res = await App.CheckServerFolder(`${base} ${n}`)
          }
          if (seq !== folderSeq) return
          autoFolder = res.free ? res.folder : ''
        } else if (seq === folderSeq) {
          autoFolder = ''
        }
        if (seq === folderSeq) { folderCheck = res; folderChecking = false }
      } catch {
        if (seq === folderSeq) { folderCheck = null; autoFolder = ''; folderChecking = false }
      }
    }, 220)
    return () => { clearTimeout(timer); folderChecking = false }
  })

  let port = $state<number | string | null>()
  let onlineMode = $state(true)
  let commandBlocks = $state(false)
  let maxPlayers = $state<number | string | null>(20)
  let motd = $state('A Minecraft Server')
  const supportsCommandBlocks = $derived(flexverCompare(mcVersion, '1.21.9') < 0)
  const portNumber = $derived(Number(port ?? 0))
  const playerLimit = $derived(Number(maxPlayers ?? 20))
  const validProperties = $derived(
    Number.isInteger(portNumber) && portNumber >= 0 && portNumber <= 65534 &&
    (serverType === 'proxy' || (Number.isInteger(playerLimit) && playerLimit >= 0 && playerLimit <= 2147483647))
  )

  const ramMin = $derived(serverType === 'proxy' ? 256 : 1024)
  const ramMax = $derived(serverType === 'proxy' ? 4096 : 16384)
  const ramStep = $derived(serverType === 'proxy' ? 128 : 256)
  let ramMB = $state(2048)
  $effect(() => { ramMB = serverType === 'proxy' ? 512 : 2048 })
  let ramDragging = $state(false)
  const ramPct = $derived(((ramMB - ramMin) / (ramMax - ramMin)) * 100)
  let ramWarn = $state('')

  function ramValueFromPoint(e: PointerEvent, el: HTMLElement): number {
    const r = el.getBoundingClientRect()
    let pct = (e.clientX - r.left) / r.width
    pct = Math.max(0, Math.min(1, pct))
    return Math.round((ramMin + pct * (ramMax - ramMin)) / ramStep) * ramStep
  }
  function startRamDrag(e: PointerEvent) {
    const el = e.currentTarget as HTMLElement
    el.setPointerCapture(e.pointerId)
    ramDragging = true
    ramMB = Math.max(ramMin, Math.min(ramMax, ramValueFromPoint(e, el)))
  }
  function onRamDragMove(e: PointerEvent) {
    if (!ramDragging) return
    ramMB = Math.max(ramMin, Math.min(ramMax, ramValueFromPoint(e, e.currentTarget as HTMLElement)))
  }
  function stopRamDrag() { ramDragging = false }

  async function checkRAM() {
    try {
      const res = await App.CheckServerRAM(ramMB)
      ramWarn = res.ok ? '' : `Доступно лише ${(res.available / 1024).toFixed(1)} ГБ вільної памʼяті`
    } catch { }
  }
  let ramCheckTimer: ReturnType<typeof setTimeout> | undefined
  $effect(() => {
    ramMB
    clearTimeout(ramCheckTimer)
    ramCheckTimer = setTimeout(checkRAM, 300)
  })

  const eulaNeeded = $derived(serverType === 'mc')
  let eulaAccepted = $state(false)
  let eulaModal = $state(false)
  let folderEulaModal = $state(false)
  function eulaConfirm() {
    if (folderEulaModal) {
      folderEulaModal = false
      folderEulaAccepted = true
      submitFolder()
      return
    }
    eulaModal = false
    eulaAccepted = true
    submitCreate()
  }

  let launchAfterCreate = $state(true)

  // Швидкий P2P: адреса <назва>-XXXXXX.play.shaurma-launcher.org закріплюється за сервером і вмикається сама,
  // щойно сервер запуститься. Потрібен акаунт Шаурми; якщо P2P вимкнено в налаштуваннях — картка це каже.
  // Превʼю в різних станах — як у майстрі збірок: як сервер виглядатиме зупиненим, під час запуску,
  // працюючим (оперативка, процесор, гравці, час роботи), під час встановлення і після падіння.
  // Картка й банер мають окремі перемикачі; поки їх не чіпають, стани гортаються самі (PreviewStateBar).
  let pvCardState = $state('stopped')
  let pvBannerState = $state('running')
  const pvStates: { id: string; icon: string; key: string }[] = [
    { id: 'stopped', icon: 'ti-player-pause', key: 'servers.status.stopped' },
    { id: 'installing', icon: 'ti-download', key: 'swz.pv.installing' },
    { id: 'starting', icon: 'ti-loader-2', key: 'servers.status.starting' },
    { id: 'running', icon: 'ti-player-play', key: 'servers.status.running' },
    { id: 'crashed', icon: 'ti-alert-triangle', key: 'servers.status.crashed' },
  ]
  // Приклад довгої помилки для превʼю: видно, як блок прокручується й копіюється.
  const CRASH_SAMPLE = [
    'Сервер зупинився з кодом 1: не вдалося зайняти порт 25565.',
    'java.lang.RuntimeException: Failed to bind to port 25565',
    '    at net.minecraft.server.dedicated.DedicatedServer.initServer(DedicatedServer.java:183)',
    '    at net.minecraft.server.MinecraftServer.runServer(MinecraftServer.java:634)',
    '    at java.base/java.lang.Thread.run(Thread.java:1583)',
    'Caused by: java.net.BindException: Address already in use: bind',
    '    at java.base/sun.nio.ch.Net.bind0(Native Method)',
    '    at io.netty.channel.socket.nio.NioServerSocketChannel.doBind(NioServerSocketChannel.java:141)',
  ].join('\n')
  const pvStateItems = $derived(pvStates.map((s) => ({ id: s.id, icon: s.icon, label: t(s.key) })))

  // «Живі» метрики в стані «Працює»: процесор і оперативка трохи гуляють, як у справжнього сервера.
  let pvTick = $state(0)
  $effect(() => {
    const id = setInterval(() => { if (!document.hidden) pvTick++ }, 1200)
    return () => clearInterval(id)
  })
  function wobble(seed: number, base: number, amp: number): number {
    const x = Math.sin(pvTick * 1.7 + seed) * 0.6 + Math.sin(pvTick * 0.53 + seed * 2.1) * 0.4
    return base + x * amp
  }
  let p2pOn = $state(false)
  let p2pSettingsOpen = $state(false)
  let p2pBase = $state('')
  let p2pBaseEdited = $state(false)
  let p2pState = $state<{ ok: boolean; reason: 'account' | 'disabled' | 'server' | '' }>({ ok: true, reason: '' })
  function checkP2P() {
    App.GetP2PStatus().then((st) => {
      if (st.disabledByUser) p2pState = { ok: false, reason: 'disabled' }
      else if (!st.configured) p2pState = { ok: false, reason: 'server' }
      else if (!st.accountOk) p2pState = { ok: false, reason: 'account' }
      else p2pState = { ok: true, reason: '' }
    }).catch(() => {})
  }
  // Увійшов в акаунт Шаурми поки відкритий майстер — картка оживає сама.
  onMount(() => { checkP2P(); return on('shaurma-account:changed', checkP2P) })
  const TR: Record<string, string> = { а:'a',б:'b',в:'v',г:'h',ґ:'g',д:'d',е:'e',є:'ie',ж:'zh',з:'z',и:'y',і:'i',ї:'i',й:'i',к:'k',л:'l',м:'m',н:'n',о:'o',п:'p',р:'r',с:'s',т:'t',у:'u',ф:'f',х:'kh',ц:'ts',ч:'ch',ш:'sh',щ:'shch',ь:'',ю:'iu',я:'ia',ё:'e',ы:'y',э:'e',ъ:'' }
  function p2pSlug(v: string): string {
    const lat = [...v.toLowerCase()].map((c) => TR[c] ?? c).join('')
    return lat.replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '').slice(0, 24).replace(/-+$/, '')
  }
  const p2pBaseFinal = $derived(p2pSlug(p2pBaseEdited ? p2pBase : (effectiveName || 'server')))
  const p2pBaseValid = $derived(/^[a-z0-9-]{3,24}$/.test(p2pBaseFinal))

  const modCore = $derived(serverType === 'mc' && selectedCore.group === 'mod')
  const migration = new ModMigrationFlow({ target: () => serverModTarget(''), mcVersion: () => mcVersion, loader: () => core })
  // Крок «Моди» у превʼю встановлення — лише коли вибрано міграцію модів.
  const pvWithMods = $derived(modCore && migration.selectedItems.length > 0)
  let migrationExpanded = $state(false)
  migration.loadPacks('')
  onMount(() => migration.listen())

  // Створення.
  async function submitCreate() {
    if (serverType === 'mc') {
      if (!mcVersion) { toast('Оберіть версію Minecraft', 'error'); return }
      if (!availableCores.includes(core)) { toast(`${selectedCore.label} не підтримує обрану версію Minecraft`, 'error'); return }
    }
    if (needsCoreVersion || serverType === 'proxy') {
      if (coreVersions.length > 0 && !coreVersion) { toast('Оберіть версію ядра', 'error'); return }
    }
    if (!validProperties) return
    if (eulaNeeded && !eulaAccepted) { eulaModal = true; return }

    submitting = true
    try {
      const req: NewServerRequest = {
        core: serverType === 'proxy' ? 'velocity' : core,
        mcVersion: serverType === 'proxy' ? '' : mcVersion,
        loaderVer: serverType === 'proxy' ? coreVersion : (needsCoreVersion ? coreVersion : ''),
        name: effectiveName,
        id: folderInput.trim() || autoFolder,
        dir: '',
        ramMB,
        port: portNumber || (serverType === 'proxy' ? 25577 : 0),
        requirePort: portNumber > 0,
        ...(serverType === 'mc' ? {
          onlineMode,
          commandBlocks: supportsCommandBlocks ? commandBlocks : undefined,
          maxPlayers: playerLimit,
          motd,
        } : {}),
        acceptEula: eulaNeeded ? eulaAccepted : true,
        javaMajor: 0,
        jvmArgs: '',
        programArgs: '',
      }
      const srv = await App.CreateServer(req)
      if (appearanceTouched) await applyFolderAppearance(srv.id)
      if (serverType === 'mc' && p2pOn && p2pState.ok && p2pBaseValid) {
        try {
          const claim = await App.ClaimP2PAddress(p2pBaseFinal, srv.id)
          await App.SaveServerConfig(srv.id, { autoStartP2P: true })
          toast(t('swz.p2p.done', { addr: claim.address }), 'success')
        } catch (e: any) {
          toast(t('swz.p2p.failed', { error: String(e?.message ?? e) }), 'error')
        }
      }
      if (modCore && migration.selectedItems.length > 0) {
        try {
          const res = await App.MigrateMods(serverModTarget(srv.id), migration.selectedItems)
          if (res.failed.length > 0) toast(t('mods.migrateDoneWithErrors', { n: res.migrated.length, total: migration.selectedItems.length }), 'error')
        } catch (e: any) {
          toast(t('error.withMessage', { message: e }), 'error')
        }
      }
      let attached = 0
      if (serverType === 'proxy' && attachSelected.size > 0) {
        try {
          const view = await App.NetworkGetView(srv.id)
          let order = 0
          const members = (view.members ?? []).map((m: any) => {
            const on = attachSelected.has(m.serverId)
            if (on) order += 1
            return { ...m, inNetwork: on, order: on ? order : m.order }
          })
          await App.NetworkSave(srv.id, members)
          attached = order
        } catch (e: any) {
          toast(`Проксі створено, але приєднати сервери не вдалося: ${e}`, 'error')
        }
      }
      if (attached > 0 && launchAfterCreate) {
        App.NetworkStart(srv.id).then(() => {}).catch((e: any) => toast(`Запуск мережі: ${e}`, 'error'))
        onCreated(srv.id, false)
      } else {
        onCreated(srv.id, launchAfterCreate)
      }
    } catch (e: any) {
      toast(`Не вдалося створити сервер: ${e}`, 'error')
    } finally {
      submitting = false
    }
  }

  let folderPath = $state('')
  let folderName = $state('')
  let detecting = $state(false)
  let detectError = $state('')
  let detected = $state<CoreDetectResult | null>(null)
  let folderEulaAccepted = $state(false)
  const folderNeedsEula = $derived(!!detected && detected.core !== 'velocity')
  let folderRamMB = $state(2048)
  let folderLaunchAfterCreate = $state(true)

  let folderIcon = $state('')
  let folderColor = $state('')
  // Вигляд (іконка/колір) спільний для «Створити» й «Додати з папки»; застосовується, лише якщо його змінювали.
  let appearanceTouched = $state(false)
  let folderIconSrc = $state('')
  const folderIconPreview = $derived(
    folderIconSrc ? (packAsset('local-file://' + folderIconSrc) ?? '') : ''
  )
  async function folderBrowseIcon() {
    try {
      const p = await App.BrowseImageFile()
      if (p) { folderIconSrc = p; folderIcon = ''; appearanceTouched = true }
    } catch { }
  }
  function folderSelectPreset(n: string) { folderIcon = n; folderIconSrc = ''; appearanceTouched = true }

  // Застосовуємо вигляд щойно створеному серверу (помилки не блокують: сервер уже доданий, поганий колір — не привід вважати все провалом).
  async function applyFolderAppearance(serverId: string) {
    try {
      if (folderIconSrc) {
        await App.SetLauncherIcon(serverId, folderIconSrc)
        if (folderColor) await App.SaveServerConfig(serverId, { color: folderColor })
      } else if (folderIcon) {
        await App.SaveServerConfig(serverId, { icon: folderIcon, color: folderColor })
      } else if (folderColor) {
        await App.SaveServerConfig(serverId, { color: folderColor })
      }
    } catch { }
  }

  let netFolder = $state<NetworkFolderInfo | null>(null)
  let importingNet = $state(false)
  const isNetworkFolder = $derived(!!netFolder && netFolder.hasProxy && netFolder.servers.length >= 2)
  async function detectNetworkFolder() {
    netFolder = null
    if (!folderPath) return
    try { netFolder = await App.DetectNetworkFolder(folderPath) } catch { netFolder = null }
  }
  async function importNetwork() {
    if (!netFolder || importingNet) return
    importingNet = true
    try {
      const res = await App.ImportNetworkFolder(netFolder.dir)
      for (const e of res.errors ?? []) toast(e, 'error')
      toast(t('servers.wizard.netImported', { n: res.added }), 'success')
      onCreated(res.proxyId, false)
    } catch (e: any) {
      toast(String(e), 'error')
    } finally {
      importingNet = false
    }
  }

  async function pickFolder() {
    try {
      const p = await App.BrowseFolder()
      if (!p) return
      folderPath = p
      if (!folderName) folderName = p.split(/[\\/]/).pop() ?? ''
      await Promise.all([runDetect(), detectNetworkFolder()])
    } catch { }
  }

  async function runDetect() {
    if (!folderPath) return
    detecting = true
    detectError = ''
    detected = null
    try {
      detected = await App.DetectServerCore(folderPath)
    } catch (e: any) {
      detectError = String(e)
    } finally {
      detecting = false
    }
  }

  async function submitFolder() {
    if (!folderPath) { toast('Оберіть папку сервера', 'error'); return }
    if (!detected) { toast('Спочатку дочекайтесь визначення ядра', 'error'); return }
    if (detected.confidence === 'low') { toast('Не вдалося визначити ядро сервера', 'error'); return }
    if (folderNeedsEula && !folderEulaAccepted) { folderEulaModal = true; return }

    submitting = true
    try {
      const srv = await App.AddServerFromFolder(folderPath, folderName, folderRamMB, folderNeedsEula ? folderEulaAccepted : true)
      if (appearanceTouched) await applyFolderAppearance(srv.id)
      onCreated(srv.id, folderLaunchAfterCreate)
    } catch (e: any) {
      toast(`Не вдалося додати сервер: ${e}`, 'error')
    } finally {
      submitting = false
    }
  }

  function confidenceLabel(c: string): string {
    if (c === 'high') return 'Впевнено визначено'
    if (c === 'medium') return 'Визначено приблизно'
    return 'Не вдалося впевнено визначити'
  }
  function confidenceColor(c: string): string {
    if (c === 'high') return 'var(--green)'
    if (c === 'medium') return 'var(--yellow)'
    return 'var(--red)'
  }

  // Прев'ю.
  function previewLabel(): string {
    if (tab === 'folder') return folderName || 'Сервер із папки'
    if (serverType === 'proxy') return effectiveName || 'Velocity'
    return effectiveName || 'Новий сервер'
  }
  function previewSub(): string {
    if (tab === 'folder') return detected ? `Визначено: ${detected.core || '—'}` : 'ще не визначено'
    if (serverType === 'proxy') return 'Velocity · проксі'
    return `${selectedCore.label}${mcVersion ? ' · ' + mcVersion : ''}`
  }

  const previewSrv = $derived<ServerView>({
    id: 'preview',
    name: previewLabel(),
    dir: '',
    core: tab === 'folder' ? (detected?.core || '') : serverType === 'proxy' ? 'velocity' : core,
    coreLabel: '',
    mcVersion: tab === 'folder' || serverType === 'proxy' ? '' : mcVersion,
    loaderVer: tab !== 'folder' && (serverType === 'proxy' || needsCoreVersion) ? coreVersion : '',
    javaMajor: 0,
    javaInstalled: false,
    coreInstalled: tab === 'folder',
    ramMB: tab === 'folder' ? folderRamMB : ramMB,
    port: tab === 'folder' ? detected?.port ?? 0 : portNumber || (serverType === 'proxy' ? 25577 : 0),
    status: 'stopped',
    hasWorlds: false, hasMods: false, hasPlugins: false,
    createdAt: 0,
    color: folderColor || undefined,
    icon: folderIcon || undefined,
    launcherIconData: folderIconPreview || undefined,
    autoBackup: { enabled: false, intervalMin: 60, keepCount: 10, keepDays: 7, maxPerDay: 0, worldDir: '' },
  } as ServerView)

  function pvSrv(st: string): ServerView {
    return { ...previewSrv, status: st, uptimeSec: st === 'running' ? 4980 + pvTick : 0,
             lastError: st === 'crashed' ? CRASH_SAMPLE : undefined } as ServerView
  }
  function pvStats(st: string) {
    if (st !== 'running') return null
    const ram = previewSrv.ramMB
    const heap = Math.round(Math.max(0.2, Math.min(0.92, wobble(1, 0.5, 0.12))) * ram)
    return {
      ramMB: Math.round(heap * 1.25), cpuPercent: Math.round(Math.max(3, wobble(4, 24, 12))),
      heapUsedMB: heap, heapCommittedMB: Math.round(ram * 0.7), heapMaxMB: ram,
      heapSource: 'jvm' as const, gcCount: 12, gcLastPauseMs: 18, gcPauseTotalMs: 210, gcLastAt: 0,
      playerCount: Math.min(3, playerLimit || 3), maxPlayers: playerLimit || 20, uptimeSec: 4980 + pvTick, pid: 0,
    }
  }
  function pvInstall(st: string) {
    if (st !== 'installing') return null
    // Превʼю проходить усі кроки по колу: Java → Ядро → Моди (лише якщо вибрано міграцію модів).
    const stages = pvWithMods ? ['java', 'core', 'mods'] : ['java', 'core']
    const cycle = pvTick % (stages.length * 6)
    const stage = stages[Math.floor(cycle / 6)]
    const pct = Math.min(100, ((cycle % 6) + 1) * 17)
    const msg = stage === 'java' ? t('swz.pv.installJava') : stage === 'mods' ? t('swz.pv.installMods') : t('swz.pv.installSample')
    return { stage, percent: pct, message: msg }
  }
</script>

{#snippet appearanceBlock()}
          <AppearanceEditor
            title={t('swz.iconColor')}
            desc=""
            ciClass="violet"
            iconPreviewUrl={folderIconPreview}
            iconName={folderIcon}
            color={folderColor || '#8b8b8b'}
            onBrowseIcon={folderBrowseIcon}
            onSelectPreset={folderSelectPreset}
            onColorChange={(c: string) => { folderColor = c; appearanceTouched = true }}
            onRemoveBackground={null}
            autoSaveState="idle"
          />
{/snippet}

{#snippet previewBlock()}
  <div>
    <div class="section-label" style="margin:2px 2px 8px;display:block">{t('swz.preview')}</div>
    <!-- Усі стани в одній клітинці сітки: висота = найвищий стан, тож превʼю не стрибає, а стани плавно перетікають. -->
    <div class="pv-stack">
      {#each pvStates as ps (ps.id)}
        <div class="pv-real pv-layer" class:on={pvCardState === ps.id} aria-hidden="true" inert>
          <ServerCard srv={pvSrv(ps.id)} stats={pvStats(ps.id)} installProgress={pvInstall(ps.id)} />
        </div>
      {/each}
    </div>
    <PreviewStateBar states={pvStateItems} bind:value={pvCardState} label={t('swz.preview')} />
    <div class="pv-stack" style="margin-top:16px">
      {#each pvStates as ps (ps.id)}
        <div class="pv-real pv-layer" class:on={pvBannerState === ps.id} aria-hidden="true" inert>
          <ServerBanner srv={pvSrv(ps.id)} displayStatus={ps.id} hideToolbar stats={pvStats(ps.id)}
                        installProgress={pvInstall(ps.id)} lastError={ps.id === 'crashed' ? CRASH_SAMPLE : ''} />
        </div>
      {/each}
    </div>
    <PreviewStateBar states={pvStateItems} bind:value={pvBannerState} label={t('swz.pv.banner')} />
  </div>
{/snippet}

<div class="create-page">
  <div class="tabbar">
    <button class="tab-btn" class:active={tab === 'create'} onclick={() => tab = 'create'}>
      <i class="ti ti-server-2"></i> Створити
    </button>
    <button class="tab-btn" class:active={tab === 'folder'} onclick={() => tab = 'folder'}>
      <i class="ti ti-folder-open"></i> Додати з папки
    </button>
    <button class="tab-btn" class:active={tab === 'cloud'} onclick={() => tab = 'cloud'}>
      <i class="ti ti-cloud"></i> {t('cloud.fromCloud')}
    </button>
  </div>

  {#key tab}
  <div class="create-form">
  {#if tab === 'cloud'}
    <CloudPick kind="server" />
  {:else if tab === 'create'}
  <div class="create-grid">
    <div>
      <div class="card">
        <div class="card-head">
          <div class="ci violet"><i class="ti ti-stack-2"></i></div>
          <div class="ctw"><div class="ct">{t('swz.type')}</div></div>
          <span class="step-num">1</span>
        </div>
        <div class="row col">
          <div class="type-seg">
            <button class="type-seg-btn" class:sel={serverType === 'mc'} onclick={() => switchType('mc')} type="button">
              <i class="ti ti-package" style="color:#ff8a00"></i>
              <span class="ts-name">{t('swz.mcServer')}</span>
              <span class="ts-sub">Vanilla, Paper, Fabric, Forge…</span>
            </button>
            <button class="type-seg-btn" class:sel={serverType === 'proxy'} onclick={() => switchType('proxy')} type="button">
              <i class="ti ti-router" style="color:#3b82f6"></i>
              <span class="ts-name">{t('swz.proxy')}</span>
              <span class="ts-sub">{t('swz.proxyHint')}</span>
            </button>
          </div>
          
        </div>
      </div>

      {#if serverType === 'proxy'}
        <div class="card">
          <div class="card-head">
            <div class="ci"><i class="ti ti-versions"></i></div>
            <div class="ctw"><div class="ct">{t('swz.proxyVer')}</div></div>
            <span class="step-num">2</span>
          </div>
          <div class="row">
            <div class="row-label"><div class="rl-name">{t('swz.velocityVer')}</div></div>
            <VersionPickerModal
              value={coreVersion}
              onselect={(v) => coreVersion = v}
              disabled={coreVersionsLoading || coreVersions.length === 0}
              minWidth="190px"
              placeholder={coreVersionsLoading ? '…' : coreVersions.length === 0 ? 'немає версій' : ''}
              title={t('swz.velocityVer')}
              icon="ti-versions"
              ariaLabel="Версія Velocity"
              emptyText="немає версій"
              options={coreVersions.map(v => ({
                value: v.version,
                label: v.version,
                badgeIcon: v.recommended ? 'ti-star' : undefined,
                badgeTitle: v.recommended ? 'Рекомендована' : undefined
              }))}
            />
          </div>
        </div>
      {:else}
        <div class="card">
          <div class="card-head">
            <div class="ci"><i class="ti ti-cube"></i></div>
            <div class="ctw"><div class="ct">{t('swz.mcVer')}</div></div>
            <span class="step-num">2</span>
          </div>
          <div class="row">
            <div class="row-label"><div class="rl-name">{t('swz.gameVer')}</div></div>
            <div class="flex gap8">
              <button type="button" aria-pressed={showSnapshots} class="chip" class:on={showSnapshots} onclick={() => showSnapshots = !showSnapshots}  >{t('swz.snapshots')}</button>
              <VersionPickerModal
                value={mcVersion}
                onselect={(v) => mcVersion = v}
                disabled={mcVersionsLoading}
                minWidth="170px"
                placeholder={mcVersionsLoading ? '…' : ''}
                title={t('swz.mcVer')}
                icon="ti-versions"
                ariaLabel="Версія Minecraft"
                options={filteredMCVersions.map(v => ({ value: v.id, label: v.id, sub: v.type !== 'release' ? v.type : undefined }))}
              />
            </div>
          </div>
        </div>

        <div class="card">
          <div class="card-head">
            <div class="ci"><i class="ti ti-server-2"></i></div>
            <div class="ctw"><div class="ct">{t('swz.core')}</div></div>
            <span class="step-num">3</span>
          </div>
          <div class="row col">
            {#if availableCores.length < cores.length}
              <div class="field-hint" style="margin-bottom:6px;color:var(--yellow)"><i class="ti ti-alert-triangle"></i> {t('swz.coreLimited')}</div>
            {/if}
            <div class="loader-grid">
              <!-- Недоступні для цієї версії ядра не зникають: «привиди» в кінці списку з поясненням. -->
              {#each [...cores.filter(c => availableCores.includes(c.id)), ...cores.filter(c => !availableCores.includes(c.id))] as c (c.id)}
                {@const off = !availableCores.includes(c.id)}
                <button type="button" aria-pressed={core === c.id} class="loader-opt" class:sel={core === c.id} class:ghost={off}
                        aria-disabled={off} use:launcherTip={off ? t('swz.coreUnavailable', { v: mcVersion }) : ''}
                        onclick={() => { if (!off) selectCore(c.id) }}>
                  {#if c.icon}
                    <img class="loader-ic" src={c.icon} alt="" style="--lcol:{c.color}" />
                  {:else}
                    <i class="ti {c.ti}" style="font-size:26px;color:{c.color}"></i>
                  {/if}
                  <span class="ln">{c.label}</span>
                </button>
              {/each}
            </div>
          </div>
        </div>

        {#if needsCoreVersion}
        <div class="card">
          <div class="card-head">
            <div class="ci"><i class="ti ti-versions"></i></div>
            <div class="ctw"><div class="ct">Версія {selectedCore.label}</div></div>
            <span class="step-num">4</span>
          </div>
          <div class="row">
            <div class="row-label"><div class="rl-name">Версія {selectedCore.label}</div></div>
            <VersionPickerModal
              value={coreVersion}
              onselect={(v) => coreVersion = v}
              disabled={coreVersionsLoading || coreVersions.length === 0}
              minWidth="170px"
              placeholder={coreVersionsLoading ? '…' : coreVersions.length === 0 ? 'немає версій' : ''}
              title={`Версія ${selectedCore.label}`}
              icon="ti-versions"
              ariaLabel={`Версія ${selectedCore.label}`}
              emptyText="немає версій"
              options={coreVersions.map(v => ({
                value: v.version,
                label: v.version,
                badgeIcon: v.recommended ? 'ti-star' : undefined,
                badgeTitle: v.recommended ? 'Рекомендована' : undefined
              }))}
            />
          </div>
        </div>
        {/if}

        {#if modCore && mcVersion}
          <MigrationPanel flow={migration} bind:expanded={migrationExpanded} {submitting} />
        {/if}
      {/if}

      {#if serverType === 'proxy'}
      <div class="card">
        <div class="card-head">
          <div class="ci"><i class="ti ti-network"></i></div>
          <div class="ctw"><div class="ct">{t('swz.netServers')}</div></div>
          <span class="step-num">3</span>
        </div>
        <div class="row col" style="gap:6px">
          {#if attachLoading}
            <div class="rl-sub"><i class="ti ti-loader spin"></i> {t('swz.loadingServers')}</div>
          {:else if attachCandidates.length === 0}
            <div class="rl-sub">{t('swz.noFree')}</div>
          {:else}
            <div class="attach-list">
              {#each attachCandidates as c}
                <label class="attach-row" style="--acol:{cores.find(x => x.id === c.core)?.color || 'var(--orange)'}">
                  <span class="attach-ic">
                    {#if cores.find(x => x.id === c.core)?.icon}
                      <img src={cores.find(x => x.id === c.core)!.icon} alt="" />
                    {:else}
                      <i class="ti {cores.find(x => x.id === c.core)?.ti || 'ti-server-2'}"></i>
                    {/if}
                  </span>
                  <span class="attach-info">
                    <span class="attach-name">{c.name}</span>
                    <span class="attach-sub">{cores.find(x => x.id === c.core)?.label || c.core} · {c.mcVersion || '—'} · порт {c.port}</span>
                  </span>
                  <input type="checkbox" checked={attachSelected.has(c.id)} onchange={(e) => {
                    if ((e.target as HTMLInputElement).checked) attachSelected.add(c.id)
                    else attachSelected.delete(c.id)
                  }} />
                </label>
              {/each}
            </div>
          {/if}
        </div>
      </div>
      {/if}

      <div class="card">
        <div class="card-head">
          <div class="ci"><i class="ti ti-id"></i></div>
          <div class="ctw"><div class="ct">{t('swz.nameAndPort')}</div></div>
          <span class="step-num">{serverType === 'proxy' ? 4 : needsCoreVersion ? 5 : 4}</span>
        </div>
        <div class="row col">
          <div class="rl-name">{t('swz.name')}</div>
          <input class="input" placeholder={suggestedName || t('swz.name')} bind:value={name} />
        </div>
        <div class="row col">
          <div class="rl-name">{t('swz.id')}</div>
          <input
            class="input"
            placeholder={autoFolder || suggestedName || 'id-сервера'}
            bind:value={folderInput}
          />
          <div class="field-hint" style="margin-top:6px">
            {#if folderChecking}
              <i class="ti ti-loader spin"></i> Перевірка…
            {:else if folderCheck}
              {#if folderCheck.free}
                <i class="ti ti-circle-check" style="color:#10b981"></i>
              {:else}
                <i class="ti ti-circle-x" style="color:#ef4444"></i>
                {folderCheck.reason || t('servers.wizard.folderTaken')}
              {/if}
            {/if}
          </div>
        </div>
        <label class="st-row">
          <span class="st-row-text st-row-name">{t('props.server-port.name')}</span>
          <NumberInput class="input mono" min="0" max="65534" step="1" bind:value={port}
            placeholder={t('swz.automaticPort')} style="width:140px" />
        </label>
        {#if serverType === 'mc'}
          <div class="st-row">
            <span class="st-row-text st-row-name">{t('props.online-mode.name')}</span>
            <button type="button" class="st-switch" class:on={onlineMode} role="switch"
                    aria-label={t('props.online-mode.name')} aria-checked={onlineMode}
                    onclick={() => onlineMode = !onlineMode}></button>
          </div>
          {#if supportsCommandBlocks}
            <div class="st-row">
              <span class="st-row-text st-row-name">{t('props.enable-command-block.name')}</span>
              <button type="button" class="st-switch" class:on={commandBlocks} role="switch"
                      aria-label={t('props.enable-command-block.name')} aria-checked={commandBlocks}
                      onclick={() => commandBlocks = !commandBlocks}></button>
            </div>
          {/if}
          <label class="st-row">
            <span class="st-row-text st-row-name">{t('props.max-players.name')}</span>
            <NumberInput class="input mono" min="0" max="2147483647" step="1" bind:value={maxPlayers}
              placeholder="20" style="width:140px" />
          </label>
          <label class="st-row">
            <span class="st-row-text st-row-name">{t('props.motd.name')}</span>
            <input class="input" bind:value={motd} style="width:min(55%, 320px)" />
          </label>
        {/if}
      </div>


      {@render appearanceBlock()}

      {#if serverType === 'mc'}
        <div class="card">
          <div class="card-head">
            <div class="ci violet"><i class="ti ti-world-share"></i></div>
            <div class="ctw"><div class="ct">{t('swz.p2p.title')}</div></div>
            <span class="step-num">{needsCoreVersion ? 6 : 5}</span>
          </div>
          <div class="row">
            <div class="row-label">
              <div class="rl-name">P2P</div>
              <div class="rl-sub">{t('swz.p2p.desc')}</div>
            </div>
            {#if p2pState.ok}
              <!-- svelte-ignore a11y_click_events_have_key_events -->
              <div class="toggle" class:on={p2pOn} onclick={() => p2pOn = !p2pOn} role="switch" aria-checked={p2pOn} aria-label={t('swz.p2p.title')} tabindex="0"></div>
            {:else if p2pState.reason === 'account'}
              <button type="button" class="btn btn-ghost btn-sm" onclick={() => window.dispatchEvent(new CustomEvent('open-login-modal'))}>{t('swz.p2p.signIn')}</button>
            {:else if p2pState.reason === 'disabled'}
              <button type="button" class="btn btn-ghost btn-sm" onclick={() => (p2pSettingsOpen = true)}>{t('swz.p2p.enable')}</button>
            {/if}
          </div>
          {#if !p2pState.ok}
            <div class="row col"><div class="field-hint"><i class="ti ti-info-circle"></i> {t(p2pState.reason === 'account' ? 'swz.p2p.needAccount' : p2pState.reason === 'disabled' ? 'swz.p2p.disabled' : 'swz.p2p.unavailable')}</div></div>
          {:else if p2pOn}
            <div class="row col">
              <div class="rl-name">{t('swz.p2p.address')}</div>
              <input class="input" value={p2pBaseEdited ? p2pBase : p2pBaseFinal} maxlength="24" spellcheck="false"
                     aria-label={t('swz.p2p.address')}
                     oninput={(e) => { p2pBaseEdited = true; p2pBase = (e.currentTarget as HTMLInputElement).value }} />
              <div class="field-hint" style="margin-top:6px">
                {#if p2pBaseValid}{p2pBaseFinal}-XXXXXX.play.shaurma-launcher.org · {t('swz.p2p.hint')}
                {:else}<i class="ti ti-circle-x" style="color:#ef4444"></i> {t('swz.p2p.badName')}{/if}
              </div>
            </div>
          {/if}
        </div>
      {/if}
      <div class="card">
        <div class="card-head">
          <div class="ci green"><i class="ti ti-cpu"></i></div>
          <div class="ctw"><div class="ct">{t('swz.perf')}</div></div>
          <span class="step-num">{serverType === 'proxy' ? 5 : needsCoreVersion ? 7 : 6}</span>
        </div>
        <div class="row col">
          <div class="flex" style="justify-content:space-between">
            <div class="rl-sub">RAM: <b class="mono" style="color:var(--orange)">{ramMB} MB</b></div>
            {#if ramWarn}<div class="rl-sub" style="color:var(--yellow)"><i class="ti ti-alert-triangle"></i> {ramWarn}</div>{/if}
          </div>
          <!-- svelte-ignore a11y_no_static_element_interactions -->
          <div class="ram-track" onpointerdown={startRamDrag} onpointermove={onRamDragMove} onpointerup={stopRamDrag} onpointercancel={stopRamDrag}>
            <div class="ram-fill" style="left:0%;width:{ramPct}%"></div>
            <div class="ram-knob" style="left:{ramPct}%"></div>
          </div>
        </div>
      </div>

      <div class="card">
        <div class="card-head">
          <div class="ci {eulaNeeded ? 'yellow' : 'green'}"><i class="ti {eulaNeeded ? 'ti-file-text' : 'ti-rocket'}"></i></div>
          <div class="ctw"><div class="ct">{t('swz.launch')}</div></div>
          <span class="step-num">{serverType === 'proxy' ? 6 : needsCoreVersion ? 8 : 7}</span>
        </div>
        <div class="row">
          <div class="row-label"><div class="rl-name">{t('swz.createStart')}</div></div>
          <!-- svelte-ignore a11y_click_events_have_key_events -->
          <div class="toggle" class:on={launchAfterCreate} onclick={() => launchAfterCreate = !launchAfterCreate} role="button" tabindex="0"></div>
        </div>
      </div>
    </div>

    <div class="preview-col">
      {@render previewBlock()}
    </div>
  </div>
  {:else}
  {@const folderEmpty = !detected && !isNetworkFolder}
  <div class="create-grid" class:single={!detected}>
    <div>
      {#if folderEmpty}
        <!-- Поки папку не вибрано: одна картка по центру, головна дія — кнопка. -->
        <div class="card fp-empty">
          <div class="fp-ic"><i class="ti ti-folder-open"></i></div>
          <div class="fp-t">{t('swz.existing')}</div>
          <div class="fp-d">{t('swz.existingHint')}</div>
          <button class="btn btn-primary" onclick={pickFolder}><i class="ti ti-folder"></i> {t('swz.pickFolder')}</button>
          <div class="fp-or">{t('swz.orPath')}</div>
          <input class="input" placeholder={t('swz.pathPh')} bind:value={folderPath} />
          {#if detecting}<div class="rl-sub"><i class="ti ti-loader spin"></i> {t('swz.detecting')}</div>
          {:else if detectError}<div class="rl-sub" style="color:var(--red)">{detectError}</div>{/if}
        </div>
      {:else}
      <div class="card">
        <div class="card-head"><div class="ci"><i class="ti ti-folder"></i></div><div class="ctw"><div class="ct">{t('swz.folder')}</div></div><span class="step-num">1</span></div>
        <div class="row col">
          <div class="folder-row">
            <input class="input" placeholder={t('swz.pathPh')} bind:value={folderPath} />
            <button class="btn btn-ghost" onclick={pickFolder} aria-label={t('swz.pickFolder')}><i class="ti ti-folder"></i></button>
          </div>
        </div>

        {#if isNetworkFolder && netFolder}
          <div class="row col">
            <div class="detected-pack">
              <i class="ti ti-topology-star-3 ok" style="color:var(--green)"></i>
              <div>
                <div class="dp-name">{t('servers.wizard.netFound', { n: netFolder.servers.length })}</div>
                {#each netFolder.servers as s (s.dir)}
                  <div class="rl-sub" style="margin-top:4px">
                    <i class="ti {s.core === 'velocity' ? 'ti-router' : 'ti-server-2'}"></i>
                    <b>{s.name}</b> · {s.core}{#if s.mcVersion} {s.mcVersion}{/if} · :{s.port}
                    {#if s.known} · {t('servers.wizard.netKnown')}{/if}
                    {#if s.skip}<span style="color:var(--yellow)"> · {s.skip}</span>{/if}
                  </div>
                {/each}
              </div>
            </div>
          </div>
          <div class="row">
            <div class="row-label"><div class="rl-name">{t('servers.wizard.netImport')}</div></div>
            <button class="btn btn-primary" onclick={importNetwork} disabled={importingNet}>
              {#if importingNet}<i class="ti ti-loader spin"></i>{:else}<i class="ti ti-topology-star-3"></i>{/if} {t('servers.wizard.netImportBtn')}
            </button>
          </div>
        {:else if detecting}
          <div class="row"><div class="rl-sub"><i class="ti ti-loader spin"></i> {t('swz.detecting')}</div></div>
        {:else if detectError}
          <div class="row"><div class="rl-sub" style="color:var(--red)">{detectError}</div></div>
        {:else if detected}
          <div class="row col">
            <div class="detected-pack" class:warn={detected.confidence === 'low'}>
              <i class="ti {detected.confidence === 'low' ? 'ti-alert-triangle' : 'ti-circle-check'} ok" style="color:{confidenceColor(detected.confidence)}"></i>
              <div>
                <div class="dp-name">{confidenceLabel(detected.confidence)}</div>
                <div class="dp-meta">
                  {detected.core || '—'}
                  {#if detected.core === 'velocity' && !detected.mcVersion}
                    · проксі
                  {:else if detected.mcVersion}
                    · {detected.mcVersion}
                  {/if}
                  · порт {detected.port || '—'}
                </div>
                {#each detected.messages ?? [] as msg}
                  <div class="rl-sub" style="margin-top:4px">{msg}</div>
                {/each}
              </div>
            </div>
          </div>
          <div class="row col">
            <div class="rl-name">{t('swz.name')}</div>
            <input class="input" placeholder={t('swz.namePh')} bind:value={folderName} />
          </div>
          <div class="row col">
            <div class="flex" style="justify-content:space-between">
              <div class="rl-sub">RAM: <b class="mono" style="color:var(--orange)">{folderRamMB} MB</b></div>
            </div>
            <NumberInput class="input mono" step="256" bind:value={folderRamMB} style="width:140px" />
          </div>
          <div class="row">
            <div class="row-label"><div class="rl-name">{t('swz.startNow')}</div></div>
            <!-- svelte-ignore a11y_click_events_have_key_events -->
            <div class="toggle" class:on={folderLaunchAfterCreate} onclick={() => folderLaunchAfterCreate = !folderLaunchAfterCreate} role="button" tabindex="0"></div>
          </div>
          {#if folderNeedsEula}
            <div class="row">
              <div class="row-label"><div class="rl-name">{t('swz.eula')}</div></div>
            </div>
          {/if}
        {/if}
      </div>
      {/if}
      {#if detected}{@render appearanceBlock()}{/if}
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
</div>

<div class="create-footer">
  <button class="btn btn-ghost" onclick={onclose}><i class="ti ti-x"></i> {t('cancel')}</button>
  {#if tab !== 'cloud'}
  <button
    class="btn btn-primary"
    disabled={submitting || (tab === 'folder' && !detected) || (tab === 'create' && (!validProperties || (!!folderCheck && !folderCheck.free)))}
    onclick={tab === 'create' ? submitCreate : submitFolder}
  >
    <i class="ti {submitting ? 'ti-loader spin' : 'ti-check'}"></i>
    {submitting ? 'Створення…' : tab === 'folder' ? 'Додати сервер' : serverType === 'proxy' ? 'Створити проксі' : 'Створити сервер'}
  </button>
  {/if}
</div>

{#if eulaModal || folderEulaModal}
  <UiModal open={true} onclose={() => { eulaModal = false; folderEulaModal = false }} icon="ti-file-text" color="var(--yellow)"
           width="460px" title={t('swz.eula')}>
    <div style="font-size:12.5px;line-height:1.6;color:var(--text)">
      Для запуску сервера прийми
      <a href="https://www.minecraft.net/eula" target="_blank" rel="noopener" style="color:var(--blue)">End User License Agreement</a>
      від Mojang.
    </div>
    {#snippet footer()}
      <button class="btn btn-ghost" onclick={() => { eulaModal = false; folderEulaModal = false }}>{t('cancel')}</button>
      <button class="btn btn-primary" onclick={eulaConfirm}><i class="ti ti-check"></i> {t('swz.eulaAccept')}</button>
    {/snippet}
  </UiModal>
{/if}

{#if p2pSettingsOpen}
  <QuickSettingModal keys={['disableP2P']} invert={['disableP2P']} title="P2P" icon="ti-world-share"
                     onsaved={() => { checkP2P(); p2pOn = true }} onclose={() => { p2pSettingsOpen = false; checkP2P() }} />
{/if}

<style>
  .type-seg { display: flex; gap: 8px; flex-wrap: wrap; }
  .type-seg-btn {
    display: flex; flex-direction: column; align-items: flex-start; gap: 3px;
    flex: 1; min-width: 220px; text-align: left;
    padding: 10px 12px; border-radius: 10px; cursor: pointer;
    background: var(--bg-input); border: 1px solid var(--border);
    color: var(--text-mute); transition: border-color .15s, background .15s, transform .12s;
  }
  .type-seg-btn:hover { border-color: var(--border-hi); transform: translateY(-1px); }
  .type-seg-btn.sel {
    border-color: color-mix(in srgb, var(--pcol, var(--orange)) 55%, var(--border-hi));
    background: color-mix(in srgb, var(--pcol, var(--orange)) 7%, var(--bg-card));
    box-shadow: 0 0 0 1px color-mix(in srgb, var(--pcol, var(--orange)) 22%, transparent);
  }
  .type-seg-btn.sel:has(i.ti-router) { border-color: rgba(59,130,246,.55); background: color-mix(in srgb, #3b82f6 9%, var(--bg-card)); }
  .type-seg-btn > i { font-size: 22px; }
  .ts-name { font: 700 12.5px/1 var(--font-ui); color: var(--text); }
  .ts-sub { font: 400 var(--fs-min)/1.25 var(--font-ui); color: var(--text-mute); }

  .attach-list { display: flex; flex-direction: column; gap: 4px; max-height: 200px; overflow-y: auto; }
  .attach-row {
    display: flex; align-items: center; gap: 9px; padding: 6px 8px;
    border-radius: 8px; border: 1px solid var(--border); background: var(--bg-input);
    cursor: pointer; transition: border-color .14s, background .14s;
  }
  .attach-row:hover { border-color: var(--border-hi); }
  .attach-row:has(input:checked) { border-color: color-mix(in srgb, var(--acol) 55%, var(--border-hi)); background: color-mix(in srgb, var(--acol) 7%, var(--bg-card)); }
  .attach-ic {
    width: 26px; height: 26px; border-radius: 7px; flex-shrink: 0;
    display: flex; align-items: center; justify-content: center;
    background: color-mix(in srgb, var(--acol) 14%, transparent);
    font-size: 14px; color: var(--acol); overflow: hidden;
  }
  .attach-ic img { width: 100%; height: 100%; object-fit: contain; }
  .attach-info { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 1px; }
  .attach-name { font: 600 11.5px/1.2 var(--font-ui); color: var(--text); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .attach-sub { font: 400 var(--fs-min)/1.2 var(--font-mono); color: var(--text-mute); }
  .attach-row input[type=checkbox] { --check-c: var(--acol); }
  .loader-opt.ghost { opacity: .32; filter: grayscale(1); cursor: not-allowed; }
  .loader-opt.ghost:hover { opacity: .45; }
  .fp-empty { display: flex; flex-direction: column; align-items: center; text-align: center; gap: 10px; padding: 34px 28px 28px; }
  .fp-ic { width: 56px; height: 56px; border-radius: 16px; display: grid; place-items: center; font-size: 28px;
    color: var(--pc, var(--orange)); background: color-mix(in srgb, var(--pc, var(--orange)) 14%, transparent); }
  .fp-t { font-size: 16px; font-weight: 800; color: var(--text); margin-top: 4px; }
  .fp-d { font-size: 12.5px; color: var(--text-mute); max-width: 420px; line-height: 1.45; margin-bottom: 6px; }
  .fp-or { font-size: 11.5px; color: var(--text-dim); margin-top: 6px; }
  .fp-empty .input { width: 100%; max-width: 460px; }
  .fp-empty .btn-primary { background: var(--pc, var(--orange)); border-color: transparent; color: #fff; box-shadow: 0 8px 20px -10px var(--pc, var(--orange)); }
  .pv-stack { display: grid; }
  /* Місце зарезервоване під найвищий стан, а сама картка — своєї природної висоти, притиснута догори. */
  .pv-layer { grid-area: 1 / 1; opacity: 0; visibility: hidden; transition: opacity .32s ease, visibility .32s; display: flex; flex-direction: column; }
  .pv-layer > :global(*) { flex: 1; }
  .pv-layer > :global(.svb) { align-content: center; }
  .pv-layer.on { opacity: 1; visibility: visible; }
  @media (prefers-reduced-motion: reduce) { .pv-layer { transition: none; } }
</style>
