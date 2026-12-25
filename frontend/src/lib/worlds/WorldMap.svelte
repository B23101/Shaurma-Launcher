<script lang="ts">
  import '../settings/settings.css'
  import { onMount, untrack } from 'svelte'
  import { App, on } from '../wails'
  import { t, getLanguage } from '../i18n.svelte'
  import { toast } from '../ui/toast.svelte'
  import { tip as launcherTip } from '../friends/tooltip'
  import { formatAgo, formatBytes, formatCount } from '../ui/format'
  import StSelect from '../ui/StSelect.svelte'
  import EditDialog, { type EditChoice } from './EditDialog.svelte'
  import { MapView, key, slimeTest, type Marker, type Scene } from './mapView'
  import { defaultSets, denseSets, lookOfId, lookOfSet } from './structures'
  import { errText, worldNav } from './worldStore.svelte'
  import type { ChunkInfo, CloudKind, EditScope, EditUnit, MapPlayer, MapRegion, MapStructure, WorldBiome, WorldMapView } from './types'

  let { kind, id, world, onedited, busy = false }: { kind: CloudKind; id: string; world: string; onedited: () => void; busy?: boolean } = $props()

  type Tool = 'pan' | 'select' | 'move' | 'erase' | 'photo'
  type Cell = [number, number]
  type Box = { x0: number; z0: number; x1: number; z1: number }

  let data = $state.raw<WorldMapView | null>(null)
  let failed = $state('')
  let mode = $state<'world' | 'seed'>('world')
  let dim = $state('')
  let tool = $state<Tool>('pan')
  let unit = $state<EditUnit>('chunk')
  let selected = $state.raw(new Set<string>())
  let hover = $state.raw<Cell | null>(null)
  let cursor = $state.raw<Cell>([0, 0])
  let moving = $state.raw<{ from: Cell; to: Cell | null } | null>(null)
  let boxed = $state.raw<Box | null>(null)
  // Знімок ділянки: межі в блоках, x1 і z1 не включно.
  let shot = $state.raw<Box | null>(null)
  let shotScale = $state(16)
  let shotFlat = $state(false)
  let grip = $state.raw<Grip | null>(null) // ручка рамки під курсором
  let shooting = $state(-1) // відсоток готового, -1 — знімка немає
  let menu = $state.raw<{ x: number; y: number; cell: Cell; chunk: Cell; region: Cell } | null>(null)
  let chunk = $state.raw<ChunkInfo | null>(null)
  let picked = $state.raw<Marker | null>(null)
  let layers = $state({ chunks: true, regions: true, names: true, structures: true, players: true, slime: false })
  let cut = $state(false)
  let cutY = $state(60)
  let cutShown = $state(60)
  let loading = $state(0)
  let peak = $state(0) // скільки плиток було в черзі від початку цієї порції
  let now = $state(Date.now())
  let openedAt = $state(Date.now())
  let movedAt = $state(Date.now()) // коли востаннє щось просунулось
  let mods = $state.raw<{ done: number; total: number } | null>(null)
  let showUnknown = $state(false)
  const unknownCount = $derived(data?.players.filter((p) => p.uuid && !p.name).length ?? 0)
  const waiting = $derived(!data && !failed)
  const quiet = $derived(Math.max(0, Math.floor((now - movedAt) / 1000)))
  const seconds = $derived(Math.max(0, Math.floor((now - openedAt) / 1000)))
  const percent = $derived(waiting ? (mods?.total ? Math.round(mods.done / mods.total * 100) : -1) : peak ? Math.round((peak - loading) / peak * 100) : -1)
  $effect(() => {
    if (!waiting && !loading) return
    now = Date.now()
    const h = setInterval(() => (now = Date.now()), 1000)
    return () => clearInterval(h)
  })
  let texts = $state.raw<Record<string, string>>({})
  let gotoX = $state('')
  let gotoZ = $state('')
  let dialog = $state.raw<{ title: string; message?: string; icon: string; choices?: EditChoice[]; confirm?: string; danger: boolean; run: (choice: string, backup: boolean) => Promise<boolean> } | null>(null)
  let highlight = $state.raw<Map<string, number> | null>(null)
  let highlightName = $state('')

  // Голови гравців і гравець, якого зараз несуть мишею.
  let heads = $state.raw<Record<string, HTMLImageElement>>({})
  let carried = $state.raw<{ i: number; x: number; z: number } | null>(null)
  // Зміна біома.
  let biomes = $state.raw<WorldBiome[]>([])
  let biomeFor = $state.raw<{ u: EditUnit; items: Cell[] } | null>(null)
  let biomePick = $state('')
  let biomeQuery = $state('')
  const biomeList = $derived(biomes.filter((b) => (b.title + ' ' + b.id).toLowerCase().includes(biomeQuery.trim().toLowerCase())))

  // Карта за seed.
  let seed = $state('')
  let seedText = $state('')
  let otherSeed = $state(false) // дивимось не seed цього світу
  let ver = $state(0)
  let versions = $state.raw<{ name: string; data: number }[]>([])
  let sets = $state.raw<string[]>([])
  let shown = $state.raw(new Set(defaultSets))
  let overlay = $state(false)
  let predicted = $state.raw<Record<string, MapStructure[]>>({})
  let biome = $state('')
  let art = $state.raw<Record<string, HTMLImageElement>>({}) // значки структур зі встановленої гри
  let near = $state.raw<{ set: string; list: MapStructure[] } | null>(null)
  let nearBusy = $state('')

  let host = $state<HTMLDivElement | null>(null)
  let canvas = $state<HTMLCanvasElement | null>(null)
  let view = $state.raw<MapView | null>(null)
  let tick = $state(0) // змінюється, коли карта зупинилась: час оновити те, що видно
  let settle: ReturnType<typeof setTimeout> | undefined

  const regions = $derived(new Map((data?.regions ?? []).map((r) => [key(r.x, r.z), r])))
  const bits = new Map<string, Uint8Array>()
  const busyWorld = $derived(busy)
  const editable = $derived(mode === 'world' && !busyWorld)
  const ownSeed = $derived(!!data && !otherSeed && seed === data.info.seed)
  const dims = $derived(mode === 'seed' ? ['minecraft:overworld', 'minecraft:the_nether', 'minecraft:the_end'] : (data?.dims ?? []).map((d) => d.id))
  const seedDim = $derived(['minecraft:overworld', 'minecraft:the_nether', 'minecraft:the_end'].includes(dim) ? dim : 'minecraft:overworld')
  const large = $derived(ownSeed && !!data?.seed.large)
  const slime = $derived(seed || data?.info.seed ? slimeTest(mode === 'seed' ? seed : data!.info.seed!) : null)

  const dimName = (d: string) => {
    const k = 'wm.dim.' + d.replace('minecraft:', '')
    const s = t(k)
    return s === k ? d : s
  }
  const setName = (set: string) => t('wm.st.' + set)
  const structureName = (s: string) => {
    const l = lookOfId(s)
    return l.set === 'other' ? s : setName(l.set)
  }
  const biomeName = (b: string) => {
    const [ns, path] = b.includes(':') ? b.split(':') : ['minecraft', b]
    return texts[`biome.${ns}.${path}`] || path.replaceAll('_', ' ')
  }
  const cellName = (u: EditUnit, c: Cell) => u === 'chunk' ? t('wm.chunkN', { x: c[0], z: c[1] }) : `r.${c[0]}.${c[1]}.mca`

  function chunkExists(x: number, z: number): boolean {
    const r = regions.get(key(x >> 5, z >> 5))
    if (!r) return false
    let b = bits.get(r.bits)
    if (!b) {
      b = Uint8Array.from(atob(r.bits), (c) => c.charCodeAt(0))
      bits.set(r.bits, b)
    }
    const i = (x & 31) | ((z & 31) << 5)
    return (b[i >> 3] & (1 << (i & 7))) !== 0
  }
  const exists = (u: EditUnit, c: Cell) => u === 'chunk' ? chunkExists(c[0], c[1]) : regions.has(key(c[0], c[1]))
  const cellOf = (x: number, z: number, u = unit): Cell => { const s = u === 'chunk' ? 16 : 512; return [Math.floor(x / s), Math.floor(z / s)] }

  // ── Справжні структури: читаються лише для регіонів на екрані ──
  let real = $state.raw(new Map<string, MapStructure[]>())
  const asked = new Set<string>()
  let queue: MapRegion[] = []
  let running = 0
  function pump() {
    while (running < 3 && queue.length) {
      const r = queue.shift()!
      const d = dim
      running++
      App.GetWorldMapRegion(kind, id, world, d, r.x, r.z)
        .then((m) => { if (d === dim) { const next = new Map(real); next.set(key(r.x, r.z), m.structures ?? []); real = next } })
        .catch(() => {})
        .finally(() => { running--; pump() })
    }
  }

  const markers = $derived.by((): Marker[] => {
    const out: Marker[] = []
    if (!data) return out
    if (mode === 'world' || overlay) {
      if (layers.structures && mode === 'world') {
        for (const list of real.values()) for (const s of list) {
          const l = lookOfId(s.id)
          if (l.rank >= 5) continue
          out.push({ key: s.id + s.x + ',' + s.z, x: s.x, z: s.z, icon: l.icon, img: art[l.set], color: l.color, label: structureName(s.id), rank: l.rank })
        }
      }
    }
    if (mode === 'seed') {
      for (const [set, list] of Object.entries(predicted)) {
        if (!shown.has(set)) continue
        const l = lookOfSet(set)
        for (const s of list ?? []) out.push({ key: s.id + s.x + ',' + s.z, x: s.x, z: s.z, icon: l.icon, img: art[set], color: l.color, label: setName(set), rank: l.rank, rough: s.rough })
      }
    }
    if (layers.players && (mode === 'world' || ownSeed)) {
      if (dim === 'minecraft:overworld') out.push({ key: 'spawn', x: data.info.spawnX, z: data.info.spawnZ, icon: 'ti-flag-3', color: '#16a34a', label: t('wm.spawn'), rank: 1 })
      data.players.forEach((p, i) => {
        const at = carried?.i === i ? carried : p
        // Без uuid — власник одиночного світу з level.dat, він не «невідомий».
        if (p.uuid && !p.name && !showUnknown) return
        if (p.dim === dim) out.push({ key: 'p' + i, x: at.x, z: at.z, icon: 'ti-user', color: '#2563eb', label: p.name || (p.uuid ? '? ' + p.uuid.slice(0, 8) : t('wm.player')), img: heads[p.uuid], player: i, rank: 0 })
      })
    }
    return out
  })

  const scene = $derived.by((): Scene => {
    const base = data?.base ?? ''
    const q = new URLSearchParams({ kind, id, world, dim }).toString()
    const y = cut ? `&y=${cutShown}` : ''
    return {
      regions: mode === 'world' || overlay ? regions : new Map(),
      tileUrl: mode === 'world' || overlay ? (r, l) => `${base}/tile?${q}&x=${r.x}&z=${r.z}&l=${l}&v=${r.v}${y}` : null,
      seedUrl: mode === 'seed' && seed && ver ? (x, z, step) => `${base}/seed?seed=${seed}&ver=${ver}&large=${large ? 1 : 0}&dim=${seedDim}&x=${x}&z=${z}&step=${step}` : null,
      chunkGrid: layers.chunks,
      regionGrid: layers.regions,
      names: layers.names && mode === 'world',
      slime: layers.slime && dim === 'minecraft:overworld' ? slime : null,
      markers,
      selected,
      unit,
      highlight,
      move: moving,
      box: boxed ?? shot,
      handles: !!shot && !boxed && shooting < 0,
      hover: mode === 'world' && (tool !== 'pan' || menu) ? (menu ? (unit === 'chunk' ? menu.chunk : menu.region) : hover) : null,
      accent: '#ff901e',
      dark: true,
    }
  })
  $effect(() => { const s = scene; if (view) { view.scene = s; view.draw() } })

  // ── Завантаження ──
  async function load(want: string, keepView = false) {
    try {
      const v = await App.OpenWorldMap(kind, id, world, want)
      const first = !data
      data = v
      failed = ''
      carried = null
      void loadHeads(v.players)
      if (mode === 'world') dim = v.dim
      real = new Map(); asked.clear(); queue = []
      if (first) {
        seed = v.info.seed ?? ''
        ver = v.info.dataVersion ?? 0
        // Для світів до 1.18 карти за їхнім seed немає: лишається тільки ввести інший.
        otherSeed = !v.seed.supported
        if (!v.regions.length && v.seed.supported) mode = 'seed'
      }
      if (!keepView) home()
      changed()
    } catch (e) { failed = errText(e) }
  }

  async function loadHeads(players: MapPlayer[]) {
    await Promise.all(players.filter((p) => p.uuid && !heads[p.uuid]).map(async (p) => {
      try {
        // Версія UUID 4 — ліцензійний гравець, 3 — ні.
        const src = await App.GetAccountHead(p.uuid, p.name, p.uuid[14] === '4')
        if (!src) return
        const img = new Image()
        img.src = src
        await img.decode()
        heads = { ...heads, [p.uuid]: img }
      } catch { /* лишається кольоровий квадрат */ }
    }))
  }

  async function dropPlayer(i: number, x: number, z: number) {
    const p = data?.players[i]
    if (!p) { carried = null; return }
    const name = p.name || t('wm.player')
    try {
      const r = await App.MoveWorldPlayer({ kind, id, world, file: p.file, name, dim, x: Math.floor(x), z: Math.floor(z) })
      done(r, t('wm.done.player', { name, y: r.y }))
    } catch (e) { carried = null; toast(errText(e), 'error', 9000) }
  }

  function askBiome(u: EditUnit, items: Cell[]) {
    biomePick = ''; biomeQuery = ''
    biomeFor = { u, items }
    App.WorldBiomes(kind, id, world, getLanguage()).then((l) => (biomes = l ?? [])).catch((e) => toast(errText(e), 'error', 6000))
  }

  function home() {
    if (!view || !data) return
    const list = data.regions
    if (mode === 'seed' || !list.length) { view.flyTo(data.info.spawnX, data.info.spawnZ, 0.25); return }
    const player = data.players.find((p) => p.dim === dim)
    const at = player ?? (dim === 'minecraft:overworld' ? { x: data.info.spawnX, z: data.info.spawnZ } : null)
    if (at && regions.has(key(Math.floor(at.x / 512), Math.floor(at.z / 512)))) view.flyTo(at.x, at.z, 1)
    else fitAll()
  }
  function fitAll() {
    if (!view || !data?.regions.length) return
    const xs = data.regions.map((r) => r.x), zs = data.regions.map((r) => r.z)
    view.fit({ x0: Math.min(...xs) * 512, z0: Math.min(...zs) * 512, x1: (Math.max(...xs) + 1) * 512, z1: (Math.max(...zs) + 1) * 512 })
  }

  function changed() {
    clearTimeout(settle)
    settle = setTimeout(() => tick++, 160)
  }

  // Коли карта зупинилась — дочитуємо структури видимої частини.
  let seedRun = 0
  $effect(() => {
    void tick; void shown; void sets; void seed; void ver; void mode; void dim; void layers.structures
    if (!view || !data) return
    untrack(() => {
      const b = view!.bounds()
      if (mode === 'world') {
        if (!layers.structures || view!.scale < 0.03) return
        queue = []
        for (const r of data!.regions) {
          const k = key(r.x, r.z)
          if (real.has(k) || r.x * 512 > b.x1 || (r.x + 1) * 512 < b.x0 || r.z * 512 > b.z1 || (r.z + 1) * 512 < b.z0) continue
          queue.push(r)
        }
        pump()
        return
      }
      if (!seed || !ver) return
      const run = ++seedRun
      const pad = 8
      App.SeedStructures({ seed, ver, large, dim: seedDim, sets: sets.filter((s) => shown.has(s)), x0: Math.floor(b.x0 / 16) - pad, z0: Math.floor(b.z0 / 16) - pad, x1: Math.ceil(b.x1 / 16) + pad, z1: Math.ceil(b.z1 / 16) + pad })
        .then((r) => { if (run === seedRun) predicted = r ?? {} })
        .catch(() => {})
    })
  })
  $effect(() => {
    if (mode !== 'seed' || !seed || !ver) return
    const d = seedDim
    App.SeedSets(seed, ver, d).then((s) => { sets = s ?? []; near = null }).catch(() => { sets = [] })
  })

  onMount(() => {
    view = new MapView(canvas!, scene)
    view.onframe = () => {
      const n = view!.loading
      if (n === loading) return
      if (!loading) { openedAt = Date.now(); peak = n } else peak = n ? Math.max(peak, n) : 0
      movedAt = now = Date.now()
      loading = n
    }
    openedAt = movedAt = Date.now()
    const offProgress = on('world:map-progress', (e: any) => {
      if (e?.id !== id || e?.kind !== kind) return
      mods = { done: Math.max(e.done, mods?.total === e.total ? mods!.done : 0), total: e.total }
      movedAt = now = Date.now()
    })
    const ro = new ResizeObserver(() => { if (host && view) { view.resize(host.clientWidth, host.clientHeight); changed() } })
    ro.observe(host!)
    void load('')
    App.WorldTexts(kind, id, getLanguage()).then((x) => (texts = x ?? {})).catch(() => {})
    App.StructureIcons().then(async (list) => {
      const out: Record<string, HTMLImageElement> = {}
      await Promise.all(Object.entries(list ?? {}).map(async ([set, src]) => {
        const img = new Image()
        img.src = src
        try { await img.decode(); out[set] = img } catch { /* лишається звичайний значок */ }
      }))
      art = out
    }).catch(() => {})
    App.SeedVersions().then((v) => (versions = v ?? [])).catch(() => {})
    const offJob = on('world:job', (e: any) => { if (e?.stage === 'photo' && e.kind === kind && e.id === id && e.world === world && shooting >= 0) shooting = Math.round((e.done / Math.max(e.total, 1)) * 100) })
    const off = on('world:edited', (e: any) => { if (e?.id === id && e?.world === world) { selected = new Set(); void load(dim, true) } })
    if (worldNav.highlight) void showBlock(worldNav.highlight)
    return () => { ro.disconnect(); off(); offJob(); offProgress(); clearTimeout(settle); clearTimeout(biomeTimer); clearTimeout(cutTimer); view?.destroy(); view = null }
  })

  async function showBlock(block: string) {
    worldNav.highlight = ''
    highlightName = block
    highlight = new Map()
    try {
      while (!data && !failed) await new Promise((r) => setTimeout(r, 60))
      if (!data) return
      for (const d of data.dims) {
        const r = await App.FindWorldBlock(kind, id, world, d.id, block)
        if (!r.chunks.length) continue
        if (d.id !== dim) await load(d.id)
        highlight = new Map(r.chunks.map((c) => [key(c.x, c.z), c.n]))
        view?.flyTo(r.chunks[0].x * 16 + 8, r.chunks[0].z * 16 + 8, 1.5)
        return
      }
      toast(t('wm.blockNowhere'), 'info')
      highlight = null
    } catch (e) { highlight = null; toast(errText(e), 'error', 6000) }
  }

  function switchMode(m: 'world' | 'seed') {
    if (mode === m) return
    mode = m
    selected = new Set(); moving = null; chunk = null; picked = null; near = null
    if (tool === 'photo') pickTool('pan')
    if (m === 'world' && data && !data.dims.some((d) => d.id === dim) && data.dims[0]) void load(data.dims[0].id)
    if (m === 'seed' && view && view.scale > 0.6) view.flyTo(view.cx, view.cz, 0.35)
    changed()
  }
  function switchDim(d: string) {
    selected = new Set(); chunk = null; picked = null; highlight = null
    if (shooting < 0) shot = null
    if (mode === 'world') void load(d)
    else {
      dim = d; predicted = {}
      if (overlay) void load(d, true)
      changed()
    }
  }

  // ── Миша ──
  let drag: { x: number; y: number; at: Cell; moved: boolean; kind: 'pan' | 'box' | 'move' | 'player' | 'frame'; player?: number; button: number; grip?: Grip; from?: Box } | null = null
  const local = (e: MouseEvent): Cell => { const r = canvas!.getBoundingClientRect(); return [e.clientX - r.left, e.clientY - r.top] }

  function down(e: PointerEvent) {
    if (!view || menu) { menu = null; return }
    if (e.button === 2) return
    canvas!.setPointerCapture(e.pointerId)
    canvas!.focus({ preventScroll: true })
    const [px, py] = local(e)
    const [x, z] = view.toWorld(px, py)
    const c = cellOf(x, z)
    let k: 'pan' | 'box' | 'move' | 'player' | 'frame' = 'pan'
    if (e.button === 0 && tool === 'photo' && mode === 'world') {
      grip = shooting < 0 ? gripAt(px, py) : null
      k = shooting >= 0 ? 'pan' : grip ? 'frame' : 'box'
    }
    if (e.button === 0 && editable) {
      if (tool === 'select') k = 'box'
      if (tool === 'move' && !moving && exists(unit, c)) { k = 'move'; moving = { from: c, to: null } }
    }
    const who = e.button === 0 && editable && !moving && tool !== 'photo' ? view.markerAt(px, py)?.player : undefined
    if (who !== undefined) k = 'player'
    drag = { x: e.clientX, y: e.clientY, at: [x, z], moved: false, kind: k, player: who, button: e.button, grip: grip ?? undefined, from: shot ?? undefined }
  }

  let biomeTimer: ReturnType<typeof setTimeout> | undefined
  function move(e: PointerEvent) {
    if (!view) return
    const [px, py] = local(e)
    const [x, z] = view.toWorld(px, py)
    cursor = [Math.floor(x), Math.floor(z)]
    const c = cellOf(x, z)
    if (!hover || hover[0] !== c[0] || hover[1] !== c[1]) hover = c
    if (mode === 'seed') {
      clearTimeout(biomeTimer)
      biomeTimer = setTimeout(() => {
        App.SeedBiomeAt({ seed, ver, large, dim: seedDim, sets: [], x0: 0, z0: 0, x1: 0, z1: 0 }, cursor[0], cursor[1]).then((b) => (biome = b)).catch(() => (biome = ''))
      }, 60)
    }
    if (moving && (!drag || drag.kind === 'move')) moving = { from: moving.from, to: c }
    if (!drag) { grip = shot && tool === 'photo' && shooting < 0 ? gripAt(px, py) : null; return }
    const dx = e.clientX - drag.x, dy = e.clientY - drag.y
    if (!drag.moved && Math.hypot(dx, dy) < 4) return
    if (drag.kind === 'pan') {
      view.pan(dx, dy)
      drag.x = e.clientX; drag.y = e.clientY
    } else if (drag.kind === 'player') {
      carried = { i: drag.player!, x, z }
    } else if (drag.kind === 'frame' && drag.from && drag.grip) {
      shot = pullFrame(drag.from, drag.grip, x - drag.at[0], z - drag.at[1])
    } else if (drag.kind === 'box') {
      boxed = { x0: drag.at[0], z0: drag.at[1], x1: x, z1: z }
    }
    drag.moved = true
  }

  function up(e: PointerEvent) {
    const d = drag
    drag = null
    if (!d || !view) return
    const [px, py] = local(e)
    const [x, z] = view.toWorld(px, py)
    const c = cellOf(x, z)
    if (d.kind === 'pan' && d.moved) { changed(); return }
    if (d.kind === 'player' && d.moved) { void dropPlayer(d.player!, x, z); return }
    if (d.kind === 'box' && d.moved && boxed && tool === 'photo') { frame(boxed); boxed = null; return }
    if (d.kind === 'frame') { if (d.moved && shot) frame(shot); return }
    if (tool === 'photo') return
    if (d.kind === 'box' && d.moved && boxed) { selectBox(boxed, e.ctrlKey || e.metaKey); boxed = null; return }
    if (d.kind === 'move' && d.moved && moving) { finishMove(c); return }
    if (d.button !== 0) return
    click(px, py, c)
  }

  function click(px: number, py: number, c: Cell) {
    const m = view!.markerAt(px, py)
    if (m && tool !== 'erase' && !(tool === 'move' && moving)) { picked = m; return }
    picked = null
    if (!editable || tool === 'pan') { if (mode === 'world') void inspect(c, unit); return }
    if (tool === 'select') toggleCell(c)
    else if (tool === 'erase') { if (exists(unit, c)) askErase(unit, [c]) }
    else if (tool === 'move') {
      // Другий спосіб без перетягування: клік по першому, потім по другому.
      if (moving) finishMove(c)
      else if (exists(unit, c)) moving = { from: c, to: null }
    }
  }

  function toggleCell(c: Cell) {
    if (!exists(unit, c)) return
    const next = new Set(selected)
    const k = key(c[0], c[1])
    if (!next.delete(k)) next.add(k)
    selected = next
  }
  function selectBox(b: { x0: number; z0: number; x1: number; z1: number }, add: boolean) {
    const [ax, az] = cellOf(Math.min(b.x0, b.x1), Math.min(b.z0, b.z1))
    const [bx, bz] = cellOf(Math.max(b.x0, b.x1), Math.max(b.z0, b.z1))
    const next = new Set(add ? selected : [])
    for (let z = az; z <= bz; z++) for (let x = ax; x <= bx; x++) {
      if (next.size >= 20000) { toast(t('wm.tooMany'), 'warn'); selected = next; return }
      if (exists(unit, [x, z])) next.add(key(x, z))
    }
    selected = next
  }

  // ── Знімок ділянки ──
  const maxSide = 32000, maxPixels = 500_000_000
  const px = (n: number) => n.toLocaleString(getLanguage())
  const shotScales = [1, 4, 8, 16, 32]
  const fits = (b: Box, s: number) => { const w = (b.x1 - b.x0) * s, h = (b.z1 - b.z0) * s; return w <= maxSide && h <= maxSide && w * h <= maxPixels }
  function frame(b: Box) {
    shot = { x0: Math.floor(Math.min(b.x0, b.x1)), z0: Math.floor(Math.min(b.z0, b.z1)), x1: Math.ceil(Math.max(b.x0, b.x1)), z1: Math.ceil(Math.max(b.z0, b.z1)) }
    chunk = null; picked = null
    if (!fits(shot, shotScale)) shotScale = [...shotScales].reverse().find((s) => fits(shot!, s)) ?? 1
  }
  // Ручки рамки: кути й середини сторін тягнуть свій край, а сама рамка всередині переноситься цілком.
  type Grip = { x: -1 | 0 | 1; z: -1 | 0 | 1 }
  const gripCursor = (g: Grip) => (!g.x && !g.z ? 'move' : !g.x ? 'ns-resize' : !g.z ? 'ew-resize' : g.x === g.z ? 'nwse-resize' : 'nesw-resize')
  function gripAt(px: number, py: number): Grip | null {
    if (!shot || !view) return null
    const [ax, ay] = view.toScreen(shot.x0, shot.z0)
    const [bx, by] = view.toScreen(shot.x1, shot.z1)
    const near = 12
    if (px < ax - near || px > bx + near || py < ay - near || py > by + near) return null
    // На вузькій рамці краї не перекривають середини: тягнеться ближчий.
    const side = (v: number, lo: number, hi: number): -1 | 0 | 1 => {
      const reach = Math.min(near, Math.max((hi - lo) / 3, 3))
      if (v < lo + reach) return -1
      return v > hi - reach ? 1 : 0
    }
    return { x: side(px, ax, bx), z: side(py, ay, by) }
  }
  function pullFrame(b: Box, g: Grip, dx: number, dz: number): Box {
    dx = Math.round(dx); dz = Math.round(dz)
    if (!g.x && !g.z) return { x0: b.x0 + dx, z0: b.z0 + dz, x1: b.x1 + dx, z1: b.z1 + dz }
    const n = { ...b }
    if (g.x < 0) n.x0 = Math.min(b.x0 + dx, b.x1 - 1)
    if (g.x > 0) n.x1 = Math.max(b.x1 + dx, b.x0 + 1)
    if (g.z < 0) n.z0 = Math.min(b.z0 + dz, b.z1 - 1)
    if (g.z > 0) n.z1 = Math.max(b.z1 + dz, b.z0 + 1)
    return n
  }

  async function shoot() {
    if (!shot || shooting >= 0) return
    shooting = 0
    try {
      const path = await App.SaveWorldPhoto({ kind, id, world, dim, ...shot, scale: shotScale, flat: shotFlat, cut, y: cutY })
      if (path) toast(t('wm.photo.saved'), 'success', 12000, { label: t('wm.photo.show'), onClick: () => { App.RevealPath(path).catch((e) => toast(errText(e), 'error', 6000)) } })
    } catch (e) { toast(errText(e), 'error', 8000) }
    finally { shooting = -1 }
  }
  const stopShot = () => void App.CancelWorldPhoto(kind, id, world).catch(() => {})

  async function inspect(c: Cell, u: EditUnit) {
    const at: Cell = u === 'chunk' ? c : cellOf(cursor[0], cursor[1], 'chunk')
    try { chunk = await App.WorldChunkInfo(kind, id, world, dim, at[0], at[1]) } catch (e) { toast(errText(e), 'error', 6000) }
  }

  function wheel(e: WheelEvent) {
    e.preventDefault()
    menu = null
    const [px, py] = local(e)
    view?.zoomAt(px, py, Math.exp(-Math.sign(e.deltaY) * Math.min(Math.abs(e.deltaY), 120) * 0.0022))
    changed()
  }
  function zoom(f: number) { if (view) { view.flyTo(view.cx, view.cz, view.scale * f); setTimeout(changed, 430) } }

  function context(e: MouseEvent) {
    e.preventDefault()
    if (!view) return
    const [px, py] = local(e)
    const [x, z] = view.toWorld(px, py)
    moving = null
    menu = { x: Math.min(px, view.width - 270), y: Math.max(6, Math.min(py, view.height - (mode === 'world' ? 438 : 84))), cell: [Math.floor(x), Math.floor(z)], chunk: cellOf(x, z, 'chunk'), region: cellOf(x, z, 'region') }
  }

  function keys(e: KeyboardEvent) {
    const step = 80
    const act: Record<string, () => void> = {
      Escape: () => { if (menu) menu = null; else if (moving) moving = null; else if (shot) { if (shooting < 0) shot = null } else if (selected.size) selected = new Set(); else { tool = 'pan'; chunk = null; picked = null } },
      Delete: () => { if (editable && selected.size) askErase(unit, cells()) },
      '+': () => zoom(1.5), '=': () => zoom(1.5), '-': () => zoom(1 / 1.5),
      ArrowLeft: () => view?.pan(step, 0), ArrowRight: () => view?.pan(-step, 0), ArrowUp: () => view?.pan(0, step), ArrowDown: () => view?.pan(0, -step),
    }
    const f = act[e.key]
    if (!f) return
    if (e.key === 'Escape' && !menu && !moving && !selected.size && tool === 'pan' && !chunk && !picked) return
    e.preventDefault(); e.stopPropagation()
    f(); changed()
  }

  // ── Правки ──
  const cells = (): Cell[] => [...selected].map((k) => k.split(',').map(Number) as Cell)

  // Файли змінились: плитки зі старою позначкою часу більше не підходять.
  function refresh() {
    onedited()
    selected = new Set(); chunk = null
    if (view) void load(dim, true)
  }
  function done(r: { undoId: string }, text: string) {
    refresh()
    toast(text, 'success', 12000, {
      label: t('wb.undo'),
      onClick: () => { App.WorldUndo(kind, id, world, r.undoId, false).then(() => { toast(t('wm.undone'), 'success'); refresh() }).catch((e) => toast(errText(e), 'error', 6000)) },
    })
  }
  async function edit(op: 'delete' | 'clear' | 'swap' | 'biome', u: EditScope, items: Cell[], to: Cell, backup: boolean, biome = ''): Promise<boolean> {
    try {
      const r = await App.WorldEditChunks({ kind, id, world, dim, op, unit: u, items, to, backup, biome })
      done(r, t(u === 'dim' ? 'wm.done.dim' : 'wm.done.' + op, { n: formatCount(r.chunks) }))
      return true
    } catch (e) { toast(errText(e), 'error', 9000); return false }
  }

  function askErase(u: EditUnit, items: Cell[]) {
    dialog = {
      title: items.length === 1 ? t(u === 'chunk' ? 'wm.erase.chunk' : 'wm.erase.region', { name: cellName(u, items[0]) }) : t(u === 'chunk' ? 'wm.erase.chunks' : 'wm.erase.regions', { n: items.length }),
      icon: 'ti-eraser', danger: true,
      choices: [
        { id: 'delete', icon: 'ti-refresh-dot', title: t('wm.erase.regen'), hint: t('wm.erase.regenHint'), danger: true },
        { id: 'clear', icon: 'ti-wind', title: t('wm.erase.air'), hint: t('wm.erase.airHint'), danger: true },
      ],
      run: (choice, backup) => edit(choice as 'delete' | 'clear', u, items, [0, 0], backup),
    }
  }

  function askDim() {
    const inside = data?.players.filter((p) => p.dim === dim).length ?? 0
    dialog = {
      title: t('wm.dimDelete.title', { name: dimName(dim) }), icon: 'ti-world-x', danger: true, confirm: t('wm.dimDelete.go'),
      message: t(dim === 'minecraft:overworld' ? 'wm.dimDelete.over' : 'wm.dimDelete.msg') + (inside ? ' ' + t('wm.dimDelete.players', { n: inside }) : ''),
      run: (_c, backup) => edit('delete', 'dim', [], [0, 0], backup),
    }
  }

  function finishMove(to: Cell) {
    const m = moving
    moving = null
    if (!m || (to[0] === m.from[0] && to[1] === m.from[1])) return
    const busy = exists(unit, to)
    const u = unit
    moving = { from: m.from, to }
    dialog = {
      title: t(busy ? 'wm.swap.title' : 'wm.move.title'), icon: busy ? 'ti-arrows-exchange' : 'ti-arrows-move', danger: false,
      message: t(busy ? 'wm.swap.msg' : 'wm.move.msg', { from: cellName(u, m.from), to: cellName(u, to) }) + (data?.info.modded ? ' ' + t('wm.move.modded') : ''),
      confirm: t(busy ? 'wm.swap.go' : 'wm.move.go'),
      run: (_c, backup) => edit('swap', u, [m.from], to, backup),
    }
  }

  function fromMenu(u: EditUnit, act: 'info' | 'select' | 'move' | 'biome' | 'erase') {
    const c = u === 'chunk' ? menu!.chunk : menu!.region
    menu = null
    if (act === 'info') { void inspect(c, 'chunk'); return }
    if (act === 'erase') { askErase(u, [c]); return }
    if (act === 'biome') { askBiome(u, [c]); return }
    if (unit !== u) { unit = u; selected = new Set() }
    if (act === 'select') { tool = 'select'; toggleCell(c) }
    else { tool = 'move'; moving = { from: c, to: null } }
  }
  async function copy(text: string) {
    menu = null
    try { await navigator.clipboard.writeText(text); toast(t('wm.copied', { text }), 'success') } catch (e) { toast(errText(e), 'error') }
  }

  // ── Seed ──
  async function useSeed() {
    const v = seedText.trim()
    if (!v) return
    seed = await App.ParseSeed(v)
    if (!versions.some((x) => x.data === ver) && ver < 2860) ver = versions[0]?.data ?? 0
    predicted = {}; near = null
  }
  function mySeed() {
    otherSeed = false
    seed = data?.info.seed ?? ''
    ver = data?.info.dataVersion ?? 0
    predicted = {}; near = null
  }
  async function findNear(set: string) {
    if (!view) return
    nearBusy = set
    try {
      const list = await App.SeedNearest({ seed, ver, large, dim: seedDim, sets: [set], x0: 0, z0: 0, x1: 0, z1: 0 }, Math.round(view.cx), Math.round(view.cz))
      near = { set, list }
      if (!shown.has(set)) toggleSet(set)
      if (list[0]) goto(list[0].x, list[0].z, 0.5)
      else toast(t('wm.nearNone'), 'info')
    } catch (e) { toast(errText(e), 'error', 6000) }
    finally { nearBusy = '' }
  }
  function toggleSet(s: string) {
    const next = new Set(shown)
    if (!next.delete(s)) next.add(s)
    shown = next
  }
  function goto(x: number, z: number, s?: number) {
    view?.flyTo(x, z, s ?? Math.max(view.scale, 0.5))
    setTimeout(changed, 440)
  }
  function jump() {
    const x = parseInt(gotoX), z = parseInt(gotoZ)
    if (Number.isFinite(x) && Number.isFinite(z)) goto(x, z, 1.5)
  }

  let cutTimer: ReturnType<typeof setTimeout> | undefined
  $effect(() => { const y = cutY; clearTimeout(cutTimer); cutTimer = setTimeout(() => (cutShown = y), 180) })

  const versionOptions = $derived.by(() => {
    const list = versions.map((v) => ({ value: String(v.data), label: v.name }))
    const own = data?.info.dataVersion
    if (own && data?.seed.supported && !versions.some((v) => v.data === own)) list.unshift({ value: String(own), label: data!.info.version ?? String(own) })
    return list
  })
  const tools: { id: Tool; icon: string }[] = [{ id: 'pan', icon: 'ti-hand-stop' }, { id: 'select', icon: 'ti-marquee-2' }, { id: 'move', icon: 'ti-arrows-move' }, { id: 'erase', icon: 'ti-eraser' }, { id: 'photo', icon: 'ti-camera' }]
  const hint = $derived(mode === 'seed' ? '' : tool === 'move' && moving ? t('wm.hint.moveTo') : t('wm.hint.' + tool))
  const layerRows = [
    { id: 'chunks', icon: 'ti-grid-dots' }, { id: 'regions', icon: 'ti-grid-4x4' }, { id: 'names', icon: 'ti-letter-t' },
    { id: 'structures', icon: 'ti-home' }, { id: 'players', icon: 'ti-user' }, { id: 'slime', icon: 'ti-droplet' },
  ] as const
  const played = $derived(data?.info.lastPlayed ?? 0)
  function pickUnit(u: EditUnit) { if (unit !== u) { unit = u; selected = new Set(); moving = null } }
  function pickTool(x: Tool) { tool = x; moving = null; if (x !== 'photo' && shooting < 0) shot = null; if (x !== 'select') selected = new Set() }
</script>

{#snippet toggle(label: string, icon: string, on: boolean, change: () => void)}
  <button type="button" class="row" role="switch" aria-checked={on} onclick={change}>
    <i class="ti {icon}"></i><span>{label}</span><span class="st-switch" class:on aria-hidden="true"></span>
  </button>
{/snippet}

<div class="wm">
  <aside class="wm-side">
    <div class="seg" role="tablist" aria-label={t('wm.mode')}>
      <button role="tab" aria-selected={mode === 'world'} class:on={mode === 'world'} onclick={() => switchMode('world')}><i class="ti ti-map-2"></i> {t('wm.mode.world')}</button>
      <button role="tab" aria-selected={mode === 'seed'} class:on={mode === 'seed'} onclick={() => switchMode('seed')}><i class="ti ti-seeding"></i> {t('wm.mode.seed')}</button>
    </div>

    {#if dims.length > 1}
      <section>
        <h4>{t('wm.dimension')}</h4>
        <div class="dims">
          {#each dims as d (d)}
            <button class="dim" class:on={dim === d} data-dim={d} onclick={() => switchDim(d)}>{dimName(d)}</button>
          {/each}
        </div>
        {#if mode === 'world'}
          <button class="link bad" disabled={!editable} onclick={askDim}><i class="ti ti-trash"></i> {t('wm.dimDelete.btn', { name: dimName(dim) })}</button>
        {/if}
      </section>
    {/if}

    {#if mode === 'seed'}
      <section>
        <h4>{t(otherSeed ? 'wm.seedOther' : 'wm.seedThis')}</h4>
        {#if otherSeed}
          <div class="field">
            <input bind:value={seedText} spellcheck="false" placeholder={t('wm.seedInput')} aria-label={t('wm.seedInput')} onkeydown={(e) => { if (e.key === 'Enter') void useSeed() }} onblur={() => void useSeed()} />
          </div>
          <div class="sel"><StSelect ariaLabel={t('wm.version')} value={String(ver)} options={versionOptions} placeholder={t('wm.version')} minWidth="100%" onchange={(v) => { ver = Number(v); predicted = {}; near = null }} /></div>
          {#if data?.info.seed && data.seed.supported}
            <button class="link" onclick={mySeed}><i class="ti ti-arrow-back-up"></i> {t('wm.seedMine')}</button>
          {/if}
        {:else}
          <div class="own"><span><b>{seed}</b><small>{data?.info.version ?? ''}</small></span>
            <button class="ibtn sm" onclick={() => copy(seed)} aria-label={t('wm.copySeed')} use:launcherTip={t('wm.copySeed')}><i class="ti ti-copy"></i></button></div>
          <button class="link" onclick={() => { otherSeed = true; seedText = ''; overlay = false }}><i class="ti ti-pencil"></i> {t('wm.seedAnother')}</button>
        {/if}
        {#if ownSeed && regions.size && data?.dims.some((d) => d.id === dim)}
          {@render toggle(t('wm.overlay'), 'ti-stack-2', overlay, () => { overlay = !overlay; if (overlay) void load(dim, true) })}
        {/if}
      </section>
      {#if ownSeed && data && (data.seed.generator || data.seed.changes.length)}
        <p class="warn"><i class="ti ti-alert-triangle"></i> <span>{data.seed.generator ? t('wm.seedCustom') : t('wm.seedMods', { mods: data.seed.changes.slice(0, 3).join(', ') + (data.seed.changes.length > 3 ? ` +${data.seed.changes.length - 3}` : '') })}</span></p>
      {:else if ownSeed && data?.seed.structures.length}
        <p class="note">{t('wm.seedModStructures', { n: data.seed.structures.length })}</p>
      {/if}
      <section class="grow">
        <h4>{t('wm.structures')}</h4>
        {#each sets as s (s)}
          {@const l = lookOfSet(s)}
          <div class="st" class:off={!shown.has(s)}>
            <button class="st-main" role="switch" aria-checked={shown.has(s)} onclick={() => toggleSet(s)}>
              {#if art[s]}<span class="dot art" style="border-color:{l.color}"><img src={art[s].src} alt="" /></span>{:else}<span class="dot" style="background:{l.color}"><i class="ti {l.icon}"></i></span>{/if}
              <span>{setName(s)}{#if denseSets.includes(s) && shown.has(s) && !(s in predicted)}<small>{t('wm.zoomIn')}</small>{/if}</span>
            </button>
            <button class="ibtn sm" onclick={() => findNear(s)} disabled={!!nearBusy} aria-label={t('wm.nearest', { name: setName(s) })} use:launcherTip={t('wm.nearest', { name: setName(s) })}>
              <i class="ti {nearBusy === s ? 'ti-loader spin' : 'ti-current-location'}"></i>
            </button>
          </div>
          {#if near?.set === s}
            <ul class="near">
              {#each near.list as p (p.x + ',' + p.z)}
                <li><button onclick={() => goto(p.x, p.z, 1)}>{p.rough ? '≈ ' : ''}{p.x}, {p.z}</button><span>{t('wm.blocksAway', { n: formatCount(Math.round(Math.hypot(p.x - (view?.cx ?? 0), p.z - (view?.cz ?? 0)))) })}</span>
                  <button class="ibtn sm" onclick={() => copy(`/tp ${p.x} ~ ${p.z}`)} aria-label={t('wm.copyTp')} use:launcherTip={t('wm.copyTp')}><i class="ti ti-copy"></i></button></li>
              {/each}
            </ul>
          {/if}
        {/each}
      </section>
    {/if}

    <section>
      <h4>{t('wm.layers')}</h4>
      {#each layerRows as l (l.id)}
        {#if !(l.id === 'structures' && mode === 'seed') && !(l.id === 'slime' && (dim !== 'minecraft:overworld' || !slime)) && !(l.id === 'names' && mode === 'seed')}
          {@render toggle(t('wm.layer.' + l.id), l.icon, layers[l.id], () => (layers[l.id] = !layers[l.id]))}
        {/if}
      {/each}
      {#if unknownCount && layers.players}
        {@render toggle(t('wm.unknownPlayers', { n: unknownCount }), 'ti-user-question', showUnknown, () => (showUnknown = !showUnknown))}
      {/if}
      {#if mode === 'world'}
        {@render toggle(t('wm.cut'), 'ti-stack-pop', cut, () => (cut = !cut))}
        {#if cut}
          <label class="cut"><input type="range" min="-64" max="320" bind:value={cutY} aria-label={t('wm.cut')} /><output>Y {cutY}</output></label>
        {/if}
      {/if}
    </section>

    <section>
      <h4>{t('wm.goto')}</h4>
      <form class="field" onsubmit={(e) => { e.preventDefault(); jump() }}>
        <input bind:value={gotoX} inputmode="numeric" placeholder="X" aria-label="X" />
        <input bind:value={gotoZ} inputmode="numeric" placeholder="Z" aria-label="Z" />
        <button class="ibtn" type="submit" aria-label={t('wm.goto')} use:launcherTip={t('wm.goto')}><i class="ti ti-chevron-right"></i></button>
      </form>
    </section>
  </aside>

  <div class="wm-main">
    <div class="bar">
      {#if mode === 'world'}
        <div class="seg units" role="radiogroup" aria-label={t('wm.unit')}>
          <button role="radio" aria-checked={unit === 'chunk'} class:on={unit === 'chunk'} onclick={() => pickUnit('chunk')}>{t('wm.unit.chunk')}</button>
          <button role="radio" aria-checked={unit === 'region'} class:on={unit === 'region'} onclick={() => pickUnit('region')}>{t('wm.unit.region')}</button>
        </div>
        <div class="tools" role="radiogroup" aria-label={t('wm.tools')}>
          {#each tools as x (x.id)}
            <button class="tool" role="radio" aria-checked={tool === x.id} class:on={tool === x.id} class:red={x.id === 'erase'} disabled={x.id !== 'pan' && x.id !== 'photo' && !editable} onclick={() => pickTool(x.id)} aria-label={t('wm.tool.' + x.id)} use:launcherTip={t('wm.tool.' + x.id)}>
              <i class="ti {x.icon}"></i><span>{t('wm.tool.' + x.id)}</span>
            </button>
          {/each}
        </div>
      {:else}
        <span class="bar-note"><i class="ti ti-seeding"></i> {t('wm.seedNote')}</span>
      {/if}
      <span class="gap"></span>
      <button class="ibtn" onclick={() => home()} aria-label={t('wm.home')} use:launcherTip={t('wm.home')}><i class="ti ti-focus-2"></i></button>
      {#if mode === 'world'}<button class="ibtn" onclick={() => { fitAll(); changed() }} aria-label={t('wm.fit')} use:launcherTip={t('wm.fit')}><i class="ti ti-maximize"></i></button>{/if}
      <button class="ibtn" onclick={() => zoom(1 / 1.8)} aria-label={t('wm.zoomOut')} use:launcherTip={t('wm.zoomOut')}><i class="ti ti-minus"></i></button>
      <button class="ibtn" onclick={() => zoom(1.8)} aria-label={t('wm.zoomInBtn')} use:launcherTip={t('wm.zoomInBtn')}><i class="ti ti-plus"></i></button>
    </div>

    {#if busyWorld && mode === 'world'}
      <div class="lock" role="status"><i class="ti ti-lock"></i> {t(kind === 'server' ? 'wm.busyServer' : 'wm.busyPack')}</div>
    {/if}

    <div class="stage" bind:this={host}>
      <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
      <canvas bind:this={canvas} tabindex="0" aria-label={t('wm.canvas')} data-tool={mode === 'world' ? tool : 'pan'} class:dragging={!!moving}
              style:cursor={tool === 'photo' && mode === 'world' ? (grip ? gripCursor(grip) : 'crosshair') : null}
              onpointerdown={down} onpointermove={move} onpointerup={up} onpointercancel={() => { drag = null; boxed = null; moving = null; carried = null }}
              onpointerleave={() => { if (!drag) hover = null }} onwheel={wheel} oncontextmenu={context} onkeydown={keys}
              ondblclick={(e) => { if (tool === 'pan') { const [px, py] = local(e); view?.zoomAt(px, py, 2); changed() } }}></canvas>

      {#if !data && !failed}
        <div class="veil" role="status"><i class="ti ti-loader spin"></i>
          <b>{mods && mods.done < mods.total ? t('wm.readMods', { n: mods.done, m: mods.total }) : t('wm.preparing')}</b>
          <span class="meter" class:busy={percent < 0}><span style="width:{percent < 0 ? 35 : percent}%"></span></span>
          <span>{t('wm.elapsed', { n: seconds })}{quiet >= 15 ? ' · ' + t('wm.quiet', { n: quiet }) : ''}</span>
        </div>
      {:else if failed}
        <div class="veil"><i class="ti ti-map-off"></i> {failed}</div>
      {:else if mode === 'world' && !data?.regions.length}
        <div class="veil"><i class="ti ti-map-off"></i> <b>{t('wm.empty')}</b><span>{t('wm.emptyHint')}</span></div>
      {:else if mode === 'seed' && !(seed && ver >= 2860)}
        <div class="veil"><i class="ti ti-seeding-off"></i> <b>{t('wm.seedOld')}</b><span>{t('wm.seedOldHint')}</span></div>
      {/if}

      {#if loading > 0 && data}
        <div class="load" role="status">
          <span><i class="ti ti-loader spin"></i> {t('wm.drawing', { n: loading })} · {t('wm.elapsed', { n: seconds })}</span>
          <span class="meter" class:busy={percent <= 0}><span style="width:{percent <= 0 ? 35 : percent}%"></span></span>
          {#if quiet >= 15}<span class="slow">{t('wm.quiet', { n: quiet })}</span>{/if}
        </div>
      {/if}
      {#if hint && data}<div class="hint">{hint}</div>{/if}

      {#if highlight}
        <div class="pill top"><span class="hl"></span> {t('wm.showing', { name: highlightName, n: formatCount(highlight.size) })}
          <button class="ibtn sm" onclick={() => (highlight = null)} aria-label={t('wm.hide')}><i class="ti ti-x"></i></button></div>
      {/if}

      {#if selected.size}
        <div class="pill bottom">
          <b>{t('wm.selected', { n: formatCount(selected.size) })}</b>
          <button class="btn btn-ghost btn-sm" disabled={!editable} onclick={() => askBiome(unit, cells())}><i class="ti ti-trees"></i> {t('wm.biome')}</button>
          <button class="btn btn-danger btn-sm" disabled={!editable} onclick={() => askErase(unit, cells())}><i class="ti ti-eraser"></i> {t('wm.eraseBtn')}</button>
          <button class="btn btn-ghost btn-sm" onclick={() => (selected = new Set())}>{t('wm.unselect')}</button>
        </div>
      {/if}

      {#if shot}
        <div class="card shot">
          <header><i class="ti ti-camera"></i><b>{t('wm.photo.title')}</b>
            {#if shooting < 0}<button class="ibtn sm" onclick={() => (shot = null)} aria-label={t('wm.unselect')} use:launcherTip={t('wm.unselect')}><i class="ti ti-x"></i></button>{/if}</header>
          <dl>
            <dt>{t('wm.photo.area')}</dt><dd>{t('wm.photo.blocks', { w: formatCount(shot.x1 - shot.x0), h: formatCount(shot.z1 - shot.z0) })}</dd>
            <dt>{t('wm.photo.size')}</dt><dd>{px((shot.x1 - shot.x0) * shotScale)} × {px((shot.z1 - shot.z0) * shotScale)} px</dd>
          </dl>
          <span class="shot-t">{t('wm.photo.look')}</span>
          <div class="seg scales" role="radiogroup" aria-label={t('wm.photo.look')}>
            <button role="radio" aria-checked={!shotFlat} class:on={!shotFlat} disabled={shooting >= 0} onclick={() => (shotFlat = false)}>{t('wm.photo.textures')}</button>
            <button role="radio" aria-checked={shotFlat} class:on={shotFlat} disabled={shooting >= 0} onclick={() => (shotFlat = true)}>{t('wm.photo.asMap')}</button>
          </div>
          <span class="shot-t">{t('wm.photo.quality')}</span>
          <div class="seg scales" role="radiogroup" aria-label={t('wm.photo.quality')}>
            {#each shotScales as s (s)}
              <button role="radio" aria-checked={shotScale === s} class:on={shotScale === s} disabled={shooting >= 0 || !fits(shot, s)} onclick={() => (shotScale = s)}>{s}</button>
            {/each}
          </div>
          <p class="shot-n">{t(!fits(shot, shotScale) ? 'wm.photo.tooBig' : shotFlat ? 'wm.photo.hintFlat' : 'wm.photo.hint')}</p>
          {#if shooting >= 0}
            <span class="meter" class:busy={shooting === 0}><span style="width:{shooting || 35}%"></span></span>
            <button class="btn btn-ghost btn-sm" onclick={stopShot}><i class="ti ti-x"></i> {t('cancel')}</button>
          {:else}
            <button class="btn btn-primary btn-sm" disabled={!fits(shot, shotScale)} onclick={shoot}><i class="ti ti-download"></i> {t('wm.photo.save')}</button>
          {/if}
        </div>
      {:else if picked}
        <div class="card">
          <header>{#if picked.img}<span class="dot art" style="border-color:{picked.color}"><img src={picked.img.src} alt="" /></span>{:else}<span class="dot" style="background:{picked.color}"><i class="ti {picked.icon}"></i></span>{/if}<b>{picked.label}</b>
            <button class="ibtn sm" onclick={() => (picked = null)} aria-label={t('wm.hide')}><i class="ti ti-x"></i></button></header>
          {#if picked.img && picked.img.width > 64}<img class="photo" src={picked.img.src} alt={picked.label} />{/if}
          <p>{picked.rough ? t('wm.rough') + ' ' : ''}X {Math.round(picked.x)}, Z {Math.round(picked.z)}</p>
          <button class="btn btn-ghost btn-sm" onclick={() => copy(`/tp ${Math.round(picked!.x)} ~ ${Math.round(picked!.z)}`)}><i class="ti ti-copy"></i> {t('wm.copyTp')}</button>
        </div>
      {:else if chunk}
        <div class="card">
          <header><i class="ti ti-cube"></i><b>{t('wm.chunkN', { x: chunk.x, z: chunk.z })}</b>
            <button class="ibtn sm" onclick={() => (chunk = null)} aria-label={t('wm.hide')}><i class="ti ti-x"></i></button></header>
          {#if !chunk.exists}<p>{t('wm.chunk.none')}</p>
          {:else if chunk.broken}<p class="bad">{t('wm.chunk.broken')}</p>
          {:else}
            <dl>
              <dt>{t('wm.chunk.state')}</dt><dd>{t(chunk.full ? 'wm.chunk.full' : 'wm.chunk.partial')}</dd>
              {#if chunk.biome}<dt>{t('wm.biome')}</dt><dd>{biomeName(chunk.biome)}</dd>{/if}
              <dt>{t('wm.chunk.spent')}</dt><dd>{t('wm.minutes', { n: Math.round(chunk.inhabited / 1200) })}</dd>
              <dt>{t('wm.chunk.saved')}</dt><dd>{chunk.saved ? formatAgo(new Date(chunk.saved * 1000).toISOString()) : '—'}</dd>
              <dt>{t('wm.chunk.content')}</dt><dd>{t('wm.chunk.contentN', { b: chunk.blockEntities, e: chunk.entities })}</dd>
              <dt>{t('wm.chunk.size')}</dt><dd>{formatBytes(chunk.size)}</dd>
              {#if chunk.structures.length}<dt>{t('wm.structures')}</dt><dd>{[...new Set(chunk.structures.map((s) => structureName(s.id)))].join(', ')}</dd>{/if}
            </dl>
          {/if}
        </div>
      {/if}

      {#if menu}
        <!-- svelte-ignore a11y_no_static_element_interactions, a11y_click_events_have_key_events -->
        <div class="menu-back" onclick={() => (menu = null)} oncontextmenu={(e) => { e.preventDefault(); menu = null }}></div>
        <div class="menu" style="left:{menu.x}px;top:{menu.y}px" role="menu">
          {#each [['chunk', menu.chunk], ['region', menu.region]] as [u, c] (u)}
            {@const cell = c as Cell}
            {#if mode === 'world'}
              <div class="menu-t">{cellName(u as EditUnit, cell)}</div>
              {#if exists(u as EditUnit, cell)}
                {#if u === 'chunk'}<button role="menuitem" onclick={() => fromMenu('chunk', 'info')}><i class="ti ti-info-circle"></i> {t('wm.menu.info')}</button>{/if}
                <button role="menuitem" disabled={!editable} onclick={() => fromMenu(u as EditUnit, 'select')}><i class="ti ti-marquee-2"></i> {t('wm.menu.select')}</button>
                <button role="menuitem" disabled={!editable} onclick={() => fromMenu(u as EditUnit, 'move')}><i class="ti ti-arrows-move"></i> {t('wm.menu.move')}</button>
                <button role="menuitem" disabled={!editable} onclick={() => fromMenu(u as EditUnit, 'biome')}><i class="ti ti-trees"></i> {t('wm.menu.biome')}</button>
                <button role="menuitem" class="red" disabled={!editable} onclick={() => fromMenu(u as EditUnit, 'erase')}><i class="ti ti-eraser"></i> {t('wm.menu.erase')}</button>
              {:else}<div class="menu-n">{t('wm.chunk.none')}</div>{/if}
            {/if}
          {/each}
          <div class="menu-t">X {menu.cell[0]}, Z {menu.cell[1]}</div>
          <button role="menuitem" onclick={() => copy(`/tp ${menu!.cell[0]} ~ ${menu!.cell[1]}`)}><i class="ti ti-copy"></i> {t('wm.copyTp')}</button>
        </div>
      {/if}
    </div>

    <footer class="status">
      <span>X <b>{cursor[0]}</b> Z <b>{cursor[1]}</b></span>
      <span>{t('wm.chunkN', { x: cursor[0] >> 4, z: cursor[1] >> 4 })}</span>
      <span class="mono">r.{cursor[0] >> 9}.{cursor[1] >> 9}.mca</span>
      {#if mode === 'seed' && biome}<span>{biomeName(biome)}</span>{/if}
      <span class="gap"></span>
      {#if mode === 'world' && data}<span>{t('wm.regionsN', { n: formatCount(data.regions.length), size: formatBytes(data.regions.reduce((s, r) => s + r.size, 0)) })}</span>{/if}
    </footer>
  </div>
</div>

{#if dialog}
  <EditDialog {kind} {id} {world} {played} title={dialog.title} message={dialog.message} icon={dialog.icon} choices={dialog.choices} confirmLabel={dialog.confirm} danger={dialog.danger}
              run={dialog.run} onclose={() => { dialog = null; moving = null }} />
{/if}

{#if biomeFor}
  {@const f = biomeFor}
  <EditDialog {kind} {id} {world} {played} title={t('wm.biomeTitle', { n: f.items.length })} icon="ti-trees" danger={false} confirmLabel={t('wm.biomeGo')} blocked={!biomePick}
              run={(_c, backup) => edit('biome', f.u, f.items, [0, 0], backup, biomePick)} onclose={() => (biomeFor = null)}>
    {#snippet extra()}
      <input class="bq" bind:value={biomeQuery} placeholder={t('wm.biomeSearch')} aria-label={t('wm.biomeSearch')} spellcheck="false" />
      <div class="bl" role="radiogroup" aria-label={t('wm.biome')}>
        {#each biomeList as b (b.id)}
          <button type="button" role="radio" aria-checked={biomePick === b.id} class:on={biomePick === b.id} onclick={() => (biomePick = b.id)}><span>{b.title}</span><small>{b.id}</small></button>
        {/each}
      </div>
    {/snippet}
  </EditDialog>
{/if}

<style>
  .bq { width: 100%; box-sizing: border-box; margin-bottom: 8px; padding: 9px 11px; border-radius: 10px; border: 1px solid var(--border-hi); background: var(--bg-input); color: var(--text); font: 500 13px var(--font-ui); outline: none; }
  .bq:focus { border-color: var(--orange); }
  .bl { display: flex; flex-direction: column; gap: 2px; height: 240px; overflow-y: auto; margin-bottom: 12px; }
  .bl button { display: flex; justify-content: space-between; gap: 12px; padding: 7px 10px; border: 1px solid transparent; border-radius: 9px; background: none; color: var(--text); font: 500 13px var(--font-ui); text-align: left; cursor: pointer; }
  .bl button:hover { background: var(--hover); }
  .bl button.on { border-color: var(--orange); background: color-mix(in srgb, var(--orange) 10%, transparent); }
  .bl small { color: var(--text-dim); font: 500 11px var(--font-mono); }
  .wm { display: grid; grid-template-columns: 262px minmax(0, 1fr); gap: 12px; flex: 1; min-height: 0; }
  .wm-side { display: flex; flex-direction: column; gap: 14px; min-height: 0; overflow-y: auto; padding: 12px; border: 1px solid var(--border); border-radius: 16px; background: var(--bg-card); }
  .wm-side section { display: flex; flex-direction: column; gap: 4px; }
  h4 { margin: 0 0 4px; font: 700 12px/1.2 var(--font-ui); color: var(--text-mute); }
  .seg { display: flex; gap: 3px; padding: 3px; border-radius: 12px; background: var(--bg-input); border: 1px solid var(--border); }
  .seg button { flex: 1; display: inline-flex; align-items: center; justify-content: center; gap: 6px; padding: 7px 10px; border: 0; border-radius: 9px; background: none; color: var(--text-mute); font: 600 12.5px var(--font-ui); cursor: pointer; white-space: nowrap; }
  .seg button:hover { color: var(--text); }
  .seg button.on { background: var(--bg-card); color: var(--text); box-shadow: 0 1px 4px rgba(0,0,0,.25); }
  .seg button.on i { color: var(--orange); }
  .dims { display: flex; flex-wrap: wrap; gap: 6px; }
  .dim { padding: 7px 12px; border-radius: 10px; border: 1px solid var(--border); background: none; color: var(--text-mute); font: 600 12px var(--font-ui); cursor: pointer; --c: #4ade80; }
  .dim[data-dim='minecraft:the_nether'] { --c: #f87171; }
  .dim[data-dim='minecraft:the_end'] { --c: #c4b5fd; }
  .dim:hover { color: var(--text); border-color: var(--border-hi); }
  .dim.on { color: var(--text); border-color: var(--c); background: color-mix(in srgb, var(--c) 13%, transparent); }
  .row { display: flex; align-items: center; gap: 9px; width: 100%; padding: 6px 4px; border: 0; border-radius: 9px; background: none; color: var(--text); font: 500 12.5px var(--font-ui); text-align: left; cursor: pointer; }
  .row:hover { background: var(--hover); }
  .row i { font-size: 16px; color: var(--text-dim); }
  .row > span:nth-child(2) { flex: 1; min-width: 0; }
  .field { display: flex; gap: 6px; }
  .field input { flex: 1; width: 0; min-width: 0; padding: 7px 10px; border-radius: 10px; border: 1px solid var(--border); background: var(--bg-input); color: var(--text); font: 500 12px var(--font-mono); }
  .field input:focus { outline: none; border-color: var(--orange); }
  .sel { margin: 4px 0; }
  .own { display: flex; align-items: center; gap: 6px; padding: 8px 8px 8px 11px; border-radius: 11px; background: var(--bg-input); }
  .own span { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 3px; }
  .own b { font: 600 12.5px var(--font-mono); overflow-wrap: anywhere; user-select: text; }
  .own small { font-size: 11.5px; color: var(--text-dim); }
  .link.bad { color: var(--red); }
  .link:disabled { opacity: .45; cursor: default; }
  .link { align-self: flex-start; padding: 4px 0; border: 0; background: none; color: var(--orange); font: 600 12px var(--font-ui); cursor: pointer; }
  .cut { display: flex; align-items: center; gap: 10px; padding: 4px; }
  .cut input { flex: 1; min-width: 0; accent-color: var(--orange); }
  .cut output { width: 48px; font: 600 12px var(--font-mono); color: var(--text-mute); text-align: right; }
  .warn, .note { margin: 0; font-size: 12px; line-height: 1.45; color: var(--text-mute); }
  .warn { display: flex; gap: 8px; padding: 10px; border-radius: 11px; background: rgba(245, 158, 11, .1); border: 1px solid rgba(245, 158, 11, .28); overflow-wrap: anywhere; }
  .warn i { color: var(--yellow); font-size: 16px; }
  .st { display: flex; align-items: center; gap: 4px; border-radius: 9px; }
  .st:hover { background: var(--hover); }
  .st-main { flex: 1; min-width: 0; display: flex; align-items: center; gap: 9px; padding: 5px 4px; border: 0; background: none; color: var(--text); font: 500 12.5px var(--font-ui); text-align: left; cursor: pointer; }
  .st-main small { display: block; font-size: 11px; color: var(--text-dim); }
  .st.off .st-main { color: var(--text-dim); }
  .st.off .dot { filter: grayscale(1); opacity: .45; }
  .dot { width: 24px; height: 24px; flex: none; display: grid; place-items: center; border-radius: 50%; color: #fff; font-size: 14px; }
  .dot.art { box-sizing: border-box; width: 34px; height: 34px; border: 1.5px solid; background: #5c6676; }
  .dot.art img { width: 27px; height: 27px; }
  .photo { display: block; width: 150px; height: 150px; margin: 10px auto 2px; animation: pop .22s var(--ease-out); }
  .near { list-style: none; margin: 0 0 6px 33px; padding: 0; font-size: 12px; }
  .near li { display: flex; align-items: center; gap: 8px; }
  .near li > button:first-child { padding: 3px 0; border: 0; background: none; color: var(--orange); font: 600 12px var(--font-mono); cursor: pointer; }
  .near span { flex: 1; color: var(--text-dim); font-size: 11px; }
  .wm-main { container-type: inline-size; display: flex; flex-direction: column; min-width: 0; min-height: 0; border: 1px solid var(--border); border-radius: 16px; background: var(--bg-card); overflow: hidden; }
  .bar { display: flex; align-items: center; gap: 6px; padding: 8px 10px; border-bottom: 1px solid var(--border); }
  .units button { padding: 6px 12px; }
  .tools { display: flex; gap: 4px; }
  .tool { display: inline-flex; align-items: center; gap: 7px; height: 34px; padding: 0 12px; border-radius: 10px; border: 1px solid transparent; background: none; color: var(--text-mute); font: 600 12.5px var(--font-ui); cursor: pointer; }
  .tool i { font-size: 17px; }
  .tool:hover:not(:disabled) { background: var(--hover); color: var(--text); }
  .tool.on { color: var(--orange); background: color-mix(in srgb, var(--orange) 13%, transparent); border-color: color-mix(in srgb, var(--orange) 40%, transparent); }
  .tool.on.red { color: var(--red); background: rgba(239, 68, 68, .12); border-color: rgba(239, 68, 68, .4); }
  .tool:disabled { opacity: .4; cursor: default; }
  .bar-note { display: inline-flex; align-items: center; gap: 8px; font-size: 12.5px; color: var(--text-mute); }
  .gap { flex: 1; }
  .ibtn { width: 34px; height: 34px; flex: none; display: grid; place-items: center; border-radius: 10px; border: 1px solid var(--border); background: none; color: var(--text-mute); font-size: 16px; cursor: pointer; }
  .ibtn:hover:not(:disabled) { background: var(--hover); color: var(--text); }
  .ibtn.sm { width: 26px; height: 26px; border: 0; font-size: 14px; }
  .ibtn:disabled { opacity: .45; }
  .lock { display: flex; align-items: center; gap: 8px; padding: 8px 14px; font-size: 12.5px; color: var(--text); background: rgba(245, 158, 11, .12); border-bottom: 1px solid rgba(245, 158, 11, .28); }
  .lock i { color: var(--yellow); }
  .stage { position: relative; flex: 1; min-height: 0; overflow: hidden; background: #101114; }
  canvas { position: absolute; inset: 0; width: 100%; height: 100%; display: block; touch-action: none; outline: none; cursor: grab; }
  canvas:active { cursor: grabbing; }
  canvas[data-tool='select'] { cursor: crosshair; }
  canvas[data-tool='move'] { cursor: move; }
  canvas[data-tool='erase'] { cursor: crosshair; }
  .veil { position: absolute; inset: 0; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 8px; padding: 30px; text-align: center; color: #b9bcc4; font-size: 13px; background: rgba(16, 17, 20, .82); pointer-events: none; }
  .veil i { font-size: 34px; }
  .veil b { color: #fff; font-size: 15px; }
  .load, .hint, .pill, .card { position: absolute; color: #fff; background: rgba(18, 19, 23, .88); border: 1px solid rgba(255,255,255,.12); border-radius: 12px; font-size: 12px; animation: pop .18s var(--ease-out); }
  @keyframes pop { from { opacity: 0; transform: translateY(4px); } }
  .load { right: 12px; bottom: 12px; padding: 8px 12px; display: flex; flex-direction: column; gap: 6px; min-width: 220px; max-width: 300px; }
  .meter { display: block; width: 220px; max-width: 100%; height: 4px; border-radius: 2px; overflow: hidden; background: rgba(255,255,255,.14); }
  .meter > span { display: block; height: 100%; background: var(--orange); transition: width .2s; }
  .meter.busy > span { animation: bar-run 1.2s ease-in-out infinite; }
  @keyframes bar-run { from { translate: -100% 0; } to { translate: 300% 0; } }
  .slow { color: #fbbf24; }
  .hint { left: 12px; bottom: 12px; padding: 7px 12px; color: #c9ccd4; pointer-events: none; max-width: 55%; }
  .pill { left: 50%; translate: -50% 0; display: flex; align-items: center; gap: 10px; padding: 8px 10px 8px 14px; font-size: 13px; }
  .pill.top { top: 12px; }
  .pill.bottom { bottom: 52px; }
  .hl { width: 12px; height: 12px; border-radius: 4px; background: #d946ef; }
  .card { right: 12px; top: 12px; width: 264px; padding: 12px; }
  .card header { display: flex; align-items: center; gap: 9px; }
  .card header b { flex: 1; font-size: 13.5px; }
  .card p { margin: 8px 0; color: #c9ccd4; font-family: var(--font-mono); }
  .card .ibtn, .pill .ibtn { color: #c9ccd4; }
  .card .btn, .pill .btn-ghost { color: #fff; border-color: rgba(255,255,255,.16); background: rgba(255,255,255,.08); }
  .card dl { display: grid; grid-template-columns: auto 1fr; gap: 6px 12px; margin: 10px 0 0; }
  .card dt { color: #9a9ea8; }
  .card dd { margin: 0; text-align: right; overflow-wrap: anywhere; }
  .card .bad { color: #fca5a5; font-family: var(--font-ui); }
  .shot .btn { width: 100%; margin-top: 10px; justify-content: center; }
  .shot .btn-primary { background: var(--orange); border-color: transparent; }
  .shot .meter { width: 100%; }
  .shot-t { display: block; margin: 12px 0 6px; color: #9a9ea8; }
  .scales button { color: #c9ccd4; }
  .scales button:disabled { opacity: .35; }
  .card .shot-n { font-family: var(--font-ui); line-height: 1.4; }
  .menu-back { position: absolute; inset: 0; }
  .menu { position: absolute; width: 258px; padding: 6px; border-radius: 14px; background: var(--bg-panel); border: 1px solid var(--border-hi); box-shadow: 0 18px 44px rgba(0,0,0,.5); animation: pop .14s var(--ease-out); }
  .menu-t { padding: 8px 10px 4px; font: 700 11.5px var(--font-mono); color: var(--text-dim); }
  .menu-n { padding: 4px 10px 8px; font-size: 12px; color: var(--text-dim); }
  .menu button { display: flex; align-items: center; gap: 10px; width: 100%; padding: 8px 10px; border: 0; border-radius: 9px; background: none; color: var(--text); font: 500 13px var(--font-ui); text-align: left; cursor: pointer; }
  .menu button:hover:not(:disabled) { background: var(--hover); }
  .menu button i { font-size: 16px; color: var(--text-mute); }
  .menu button.red, .menu button.red i { color: var(--red); }
  .menu button:disabled { opacity: .4; }
  .status { display: flex; align-items: center; gap: 18px; padding: 7px 14px; border-top: 1px solid var(--border); font-size: 12px; color: var(--text-mute); white-space: nowrap; overflow: hidden; }
  .status b, .mono { font-family: var(--font-mono); font-weight: 600; color: var(--text); font-variant-numeric: tabular-nums; }
  .tool span { white-space: nowrap; }
  @container (max-width: 940px) { .tool:not(.on) span { display: none; } .tool { padding: 0 10px; } }
  @media (max-width: 1080px) { .wm { grid-template-columns: 226px minmax(0, 1fr); } }
</style>
