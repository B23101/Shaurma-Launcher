<script lang="ts">
  import { tip as launcherTip } from '../friends/tooltip'

  // Людський текст помилки: без префікса "Error: " і без технічного хвоста "[429 Too Many Requests: {...}]", який бекенд дописує для логів.
  function friendlyErr(e: unknown): string {
    const raw = e instanceof Error ? e.message : String(e)
    return raw.replace(/^Error:\s*/, '').replace(/\s*\[[^\]]*\]\s*$/, '')
  }

  import { onMount, onDestroy } from 'svelte'
  import SettingPath from '../settings/SettingPath.svelte'
  import { fade, fly, scale } from 'svelte/transition'
  import { cubicOut } from 'svelte/easing'
  import { flip } from 'svelte/animate'
  import { t } from '../i18n.svelte'
  import { App, on } from '../wails'
  import { toast, confirmDialog } from '../ui/toast.svelte'
  import type { WardrobeViewerHandle } from './wardrobe3d'
  import MiniSkin3D from './MiniSkin3D.svelte'
  import WardrobeModal from './WardrobeModal.svelte'
  import type { SkinPreset, CapeInfo, PlayerProfile, Account, ShaurmaCapes } from '../types'
  import steveSkin from '../../assets/skins/steve.png'
  import alexSkin from '../../assets/skins/alex.png'
  import noorSkin from '../../assets/skins/noor.png'
  import sunnySkin from '../../assets/skins/sunny.png'
  import ariSkin from '../../assets/skins/ari.png'
  import zuriSkin from '../../assets/skins/zuri.png'
  import makenaSkin from '../../assets/skins/makena.png'
  import kaiSkin from '../../assets/skins/kai.png'
  import efeSkin from '../../assets/skins/efe.png'

  let {
    activeAccount,
    shaurma = false,
    nickMismatch = false,
    skinAuthNick = '',
  }: {
    activeAccount: Account | undefined
    shaurma?: boolean
    nickMismatch?: boolean
    skinAuthNick?: string
  } = $props()


  let presets = $state<SkinPreset[]>([])
  let selectedPresetId = $state<string | null>(null)
  let activePresetId = $state<string | null>(null)
  let loading = $state(true)
  let applying = $state(false)

  let anim = $state<'idle' | 'run' | 'sit'>('idle')

  let defaultPresetIds = $state<Record<string, string>>({})
  let defaultBusy = $state('')
  // Усталений скін, який лише приміряють: пресет із нього з'явиться аж після «Застосувати».
  let tryOn = $state<string | null>(null)

  let dragPresetId = $state<string | null>(null)
  let dragOverPresetId = $state<string | null>(null)
  let dragOverPos = $state<'before' | 'after' | null>(null)

  function onPresetDragStart(id: string) {
    if (applying || defaultBusy) return
    dragPresetId = id
  }

  // Спільний розрахунок позиції вставки: ліва половина цільової картки = before, права = after (горизонтальний потік сітки).
  function presetDropPos(e: DragEvent, el: HTMLElement): 'before' | 'after' {
    const rect = el.getBoundingClientRect()
    return (e.clientX - rect.left) / (rect.width || 1) < 0.5 ? 'before' : 'after'
  }

  function onPresetDragOver(e: DragEvent, id: string) {
    if (!dragPresetId || dragPresetId === id) return
    e.preventDefault()
    e.dataTransfer!.dropEffect = 'move'
    dragOverPresetId = id
    dragOverPos = presetDropPos(e, e.currentTarget as HTMLElement)
  }

  // Контейнер .wr2-grid теж ловить dragover/drop: шукаємо рядок, у якому курсор (за Y), і всередині рядка — слот за X.
  function onGridDragOver(e: DragEvent) {
    if (!dragPresetId) return
    const t = e.target as HTMLElement
    if (t.closest?.('.wr2-card')) return
    e.preventDefault()
    if (e.dataTransfer) e.dataTransfer.dropEffect = 'move'
    const grid = e.currentTarget as HTMLElement
    const cards = Array.from(grid.querySelectorAll<HTMLElement>('.wr2-card'))
    if (!cards.length) return
    let row = cards.filter(c => {
      const r = c.getBoundingClientRect()
      return e.clientY >= r.top && e.clientY <= r.bottom
    })
    if (!row.length) {
      row = [...cards].sort((a, b) => {
        const ra = a.getBoundingClientRect(), rb = b.getBoundingClientRect()
        const da = Math.min(Math.abs(e.clientY - ra.top), Math.abs(e.clientY - ra.bottom))
        const db = Math.min(Math.abs(e.clientY - rb.top), Math.abs(e.clientY - rb.bottom))
        return da - db
      }).slice(0, 1)
    }
    row.sort((a, b) => a.getBoundingClientRect().left - b.getBoundingClientRect().left)
    const target = row.find(c => e.clientX < c.getBoundingClientRect().left + c.getBoundingClientRect().width / 2)
    if (target) {
      const id = presetIdOfCard(target)
      if (id && id !== dragPresetId) {
        dragOverPresetId = id
        dragOverPos = 'before'
      }
    } else {
      const last = row[row.length - 1]
      const id = presetIdOfCard(last)
      if (id && id !== dragPresetId) {
        dragOverPresetId = id
        dragOverPos = 'after'
      }
    }
  }

  function presetIdOfCard(card: HTMLElement): string | null {
    return card.dataset.presetId ?? null
  }

  async function commitPresetReorder(from: string, toId: string, pos: 'before' | 'after' | null) {
    if (!from || !toId || from === toId) return
    const ids = presets.map((p) => p.id)
    const fromIdx = ids.indexOf(from)
    const toIdx = ids.indexOf(toId)
    if (fromIdx === -1 || toIdx === -1) return
    ids.splice(fromIdx, 1)
    const newToIdx = ids.indexOf(toId)
    ids.splice(pos === 'before' ? newToIdx : newToIdx + 1, 0, from)
    presets = ids.map((pid) => presets.find((p) => p.id === pid)!).filter(Boolean)
    if (!activeAccount?.id) return
    try {
      presets = await App.ReorderWardrobePresets(activeAccount.id, ids)
    } catch (err) {
      toast(t('error.withMessage', { message: String(err) }), 'error')
      if (activeAccount?.id) await loadPresets(activeAccount.id)
    }
  }

  async function onPresetDrop(e: DragEvent, id: string) {
    e.preventDefault()
    const from = dragPresetId
    const pos = dragOverPos
    dragPresetId = null
    dragOverPresetId = null
    dragOverPos = null
    await commitPresetReorder(from ?? '', id, pos)
  }

  async function onGridDrop(e: DragEvent) {
    e.preventDefault()
    const from = dragPresetId
    const toId = dragOverPresetId
    const pos = dragOverPos
    dragPresetId = null
    dragOverPresetId = null
    dragOverPos = null
    await commitPresetReorder(from ?? '', toId ?? '', pos)
  }

  function onPresetDragEnd() {
    dragPresetId = null
    dragOverPresetId = null
    dragOverPos = null
  }

  let viewerContainer: HTMLDivElement | undefined = $state()
  let viewer: WardrobeViewerHandle | null = $state(null)

  let viewerCtor: ((container: HTMLElement) => Promise<WardrobeViewerHandle>) | null = null
  let destroyed = false
  let editorViewerPending = false
  let copyViewerPending = false
  let viewerCtorPromise: Promise<void> | null = null
  function ensureViewerModule(): Promise<void> {
    if (!viewerCtorPromise) {
      viewerCtorPromise = import('./wardrobe3d').then((mod) => {
        viewerCtor = mod.createWardrobeViewer
      })
    }
    return viewerCtorPromise
  }

  onMount(() => {
    let idleId: number | undefined
    let timer: ReturnType<typeof setTimeout> | undefined
    const startViewer = () => {
      if (!viewerContainer) return
      ensureViewerModule().then(() => {
        if (viewerCtor && viewerContainer) {
          viewerCtor(viewerContainer).then((h) => {
            if (destroyed) h.dispose()
            else viewer = h
          })
        }
      })
    }
    if (typeof window.requestIdleCallback === 'function') {
      idleId = window.requestIdleCallback(startViewer, { timeout: 300 })
    } else {
      timer = setTimeout(startViewer, 90)
    }
    const onSelect = (e: Event) => {
      const id = (e as CustomEvent<string>).detail
      if (id) pendingSelectId = id
    }
    window.addEventListener('wardrobe:select', onSelect)
    return () => {
      if (idleId !== undefined && typeof window.cancelIdleCallback === 'function') window.cancelIdleCallback(idleId)
      if (timer) clearTimeout(timer)
      window.removeEventListener('wardrobe:select', onSelect)
    }
  })
  let pendingSelectId = ''
  onDestroy(() => {
    destroyed = true
    viewer?.dispose()
    viewer = null
    editorViewer?.dispose()
    editorViewer = null
    copyViewer?.dispose()
    copyViewer = null
  })

  let sceneFade = $state(false)
  function pulseSceneFade() {
    sceneFade = true
    setTimeout(() => (sceneFade = false), 320)
  }

  $effect(() => {
    const p = selectedPreset()
    const v = viewer
    if (!v) return
    const d = trying
    if (!p && !d && loading) return
    const sc = shaurmaCapes
    let alive = true
    const show = (look: { skin: string | null; cape: string | null; slim: boolean }) => {
      if (alive && v.setLook(look)) pulseSceneFade()
    }
    if (p) {
      const shaurmaCape = presetShaurmaCape(p)
      Promise.all([
        App.GetWardrobeTextureDataURL(p.skinPath),
        shaurmaCape !== undefined ? Promise.resolve(shaurmaCape)
          : p.capePath ? App.GetWardrobeTextureDataURL(p.capePath).catch(() => null) : Promise.resolve(null),
      ]).then(([skin, cape]) => show({ skin, cape, slim: p.slimArms })).catch(() => {})
      return () => { alive = false }
    }
    if (d) {
      const cape = sc && !sc.licensed ? sc.capes.find((x) => x.id === sc.active)?.texture || null : null
      show({ skin: d.tex, cape, slim: d.slim })
      return () => { alive = false }
    }
    const acc = activeAccount
    if (!acc?.id) return
    App.GetWardrobeActiveLook(acc.id).then((look) => {
      void sc
      show({ skin: look?.skinDataUrl || null, cape: look?.capeDataUrl ?? null, slim: !!look?.slimArms })
    }).catch(() => {})
    return () => { alive = false }
  })

  $effect(() => { viewer?.playAnimation(anim) })

  // Плащ Шаурми пресету: data URL, null (система Шаурми, без плаща) або undefined (не система Шаурми — беремо Mojang-плащ пресету).
  function presetShaurmaCape(p: SkinPreset): string | null | undefined {
    const sc = shaurmaCapes
    if (!sc) return undefined
    if (p.capeSystem === 'shaurma') return sc.capes.find((c) => c.id === p.shaurmaCapeId)?.texture || null
    if (!p.capeSystem && !sc.licensed) return sc.capes.find((c) => c.id === sc.active)?.texture || null
    return undefined
  }

  onMount(() => {
    loadShaurmaCapes()
    return on('capes:changed', () => { loadShaurmaCapes() })
  })

  let presetTextures = $state<Record<string, string>>({})
  let presetCapeTextures = $state<Record<string, string>>({})
  const presetTextureSig: Record<string, string> = {}
  // Текстури пресетів вантажимо по кілька за раз, а не всі одночасно: інакше відкриття гардероба блокує інтерфейс.
  const texQueue: (() => void)[] = []
  let texActive = 0
  function loadTexLimited(path: string): Promise<string> {
    return new Promise((resolve, reject) => {
      const run = () => {
        texActive++
        App.GetWardrobeTextureDataURL(path).then(resolve, reject).finally(() => {
          texActive--
          texQueue.shift()?.()
        })
      }
      if (texActive < 3) run()
      else texQueue.push(run)
    })
  }

  $effect(() => {
    const list = presets
    if (list.length === 0) return
    for (const p of list) {
      const sig = p.skinPath + '|' + (p.capePath ?? '')
      if (presetTextureSig[p.id] === sig) continue
      presetTextureSig[p.id] = sig
      delete presetTextures[p.id]
      delete presetCapeTextures[p.id]
      loadTexLimited(p.skinPath)
        .then((d) => { presetTextures[p.id] = d })
        .catch(() => { presetTextures[p.id] = '' })
      if (p.capePath) {
        loadTexLimited(p.capePath)
          .then((d) => { presetCapeTextures[p.id] = d })
          .catch(() => { presetCapeTextures[p.id] = '' })
      }
    }
  })

  // Вирізає передню панель плаща для картки.
  function cropCapeFront(dataUrl: string): Promise<string> {
    return new Promise((resolve, reject) => {
      const img = new Image()
      img.onload = () => {
        try {
          const srcX = 1, srcY = 2, srcW = 10, srcH = 15
          const ch = Math.max(1, Math.min(srcH, img.height - srcY))
          const c = document.createElement('canvas')
          c.width = 50
          c.height = 60
          const ctx = c.getContext('2d')
          if (!ctx) { reject(new Error('canvas unavailable')); return }
          ctx.imageSmoothingEnabled = false
          ctx.drawImage(img, srcX, srcY, srcW, ch, 0, 0, c.width, c.height)
          resolve(c.toDataURL('image/png'))
        } catch (e) { reject(e) }
      }
      img.onerror = () => reject(new Error('cape load failed'))
      img.src = dataUrl
    })
  }

  let editorViewerContainer: HTMLDivElement | undefined = $state()
  let editorViewer: WardrobeViewerHandle | null = $state(null)

  $effect(() => {
    if (!editorOpen) {
      editorViewer?.dispose()
      editorViewer = null
      return
    }
    const el = editorViewerContainer
    if (el && !editorViewer && !editorViewerPending) {
      editorViewerPending = true
      ensureViewerModule().then(() => {
        if (!viewerCtor || !el) { editorViewerPending = false; return }
        viewerCtor(el).then((h) => {
          editorViewerPending = false
          if (editorOpen && !destroyed && !editorViewer) editorViewer = h
          else h.dispose()
        }, () => { editorViewerPending = false })
      })
    }
  })

  $effect(() => {
    const v = editorViewer
    if (!v) return
    if (editorPendingSkin) { v.setTexture(editorPendingSkin); return }
    const p = editorPreset
    if (p) {
      let alive = true
      App.GetWardrobeTextureDataURL(p.skinPath).then((d) => alive && v.setTexture(d)).catch(() => {})
      return () => { alive = false }
    } else {
      v.setTexture(steveSkin)
    }
  })

  $effect(() => {
    const v = editorViewer
    if (!v || !editorOpen) return
    if (editorCapeSystem === 'shaurma') {
      v.setCapeTexture(editorShaurmaCapeId ? (shaurmaCapes?.capes.find((c) => c.id === editorShaurmaCapeId)?.texture || null) : null)
      return
    }
    const url = editorPreviewCapeUrl
    if (!url) { v.setCapeTexture(null); return }
    let alive = true
    App.GetWardrobeCapeDataURL(url).then((d) => alive && v.setCapeTexture(d)).catch(() => alive && v.setCapeTexture(null))
    return () => { alive = false }
  })

  $effect(() => { editorViewer?.setSlim(editorSlim) })

  let copyModalOpen = $state(false)
  let copyNick = $state('')
  let copyStatus = $state<'idle' | 'searching' | 'found' | 'notfound' | 'nosk' | 'error'>('idle')
  let copyTexLoading = $state(false)
  let copyResult = $state<PlayerProfile | null>(null)
  let copyIncludeCape = $state(true)
  let copyBusy = $state(false)
  let copyDebounceTimer: ReturnType<typeof setTimeout> | undefined

  let copyViewerContainer: HTMLDivElement | undefined = $state()
  let copyViewer: WardrobeViewerHandle | null = $state(null)
  let copyHeadUrl = $state('')

  async function loadCopyHead(p: PlayerProfile) {
    copyHeadUrl = ''
    try {
      const skin = await App.GetWardrobeRemoteSkinDataURL(p.skinUrl)
      const img = new Image()
      img.onload = () => {
        try {
          const c = document.createElement('canvas')
          c.width = 52; c.height = 52
          const ctx = c.getContext('2d')
          if (!ctx) return
          ctx.imageSmoothingEnabled = false
          ctx.drawImage(img, 8, 8, 8, 8, 0, 0, 52, 52)
          ctx.drawImage(img, 40, 8, 8, 8, 0, 0, 52, 52)
          copyHeadUrl = c.toDataURL('image/png')
        } catch {}
      }
      img.src = skin
    } catch {}
  }

  $effect(() => {
    if (!copyModalOpen || !copyResult) {
      copyViewer?.dispose()
      copyViewer = null
      return
    }
    const el = copyViewerContainer
    if (el && !copyViewer && !copyViewerPending) {
      copyViewerPending = true
      ensureViewerModule().then(() => {
        if (!viewerCtor || !el) { copyViewerPending = false; return }
        viewerCtor(el).then((h) => {
          copyViewerPending = false
          if (copyModalOpen && copyResult && !destroyed && !copyViewer) copyViewer = h
          else h.dispose()
        }, () => { copyViewerPending = false })
      })
    }
  })

  $effect(() => {
    const v = copyViewer
    const p = copyResult
    if (!v || !p) return
    v.setSlim(p.slimArms)
    let alive = true
    App.GetWardrobeRemoteSkinDataURL(p.skinUrl)
      .then((d) => { if (alive) v.setTexture(d) })
      .catch(() => {})
      .finally(() => { copyTexLoading = false })
    if (copyIncludeCape && p.capeUrl) {
      App.GetWardrobeCapeDataURL(p.capeUrl).then((d) => alive && v.setCapeTexture(d)).catch(() => alive && v.setCapeTexture(null))
    } else {
      v.setCapeTexture(null)
    }
    return () => { alive = false }
  })

  let editorOpen = $state(false)
  let editorPreset = $state<SkinPreset | null>(null)
  let editorName = $state('')
  let editorSlim = $state(false)
  let editorCapeGrid = $state<CapeInfo[]>([])
  let editorSelectedCapeId = $state<string>('')
  let editorPreviewCapeUrl = $state<string | null>(null)
  let editorCapeTouched = $state(false)
  let shaurmaCapes = $state<ShaurmaCapes | null>(null)
  let shaurmaThumbs = $state<Record<string, string>>({})
  let editorCapeSystem = $state<'mojang' | 'shaurma'>('mojang')
  let editorShaurmaCapeId = $state('')
  let editorCapeSystemTouched = $state(false)
  let redeemCode = $state('')
  let redeemBusy = $state(false)
  let redeemMsg = $state<{ tone: 'good' | 'bad'; text: string } | null>(null)
  let redeemOpen = $state(false)

  // Експорт PNG скіна туди, куди скаже гравець (діалог збереження).
  async function exportSkinPNG(dataUrl: string | null | undefined, name: string) {
    if (!dataUrl) return
    try {
      const path = await App.ExportWardrobeSkinPNG(dataUrl, name)
      if (path) toast(t('wardrobe.exported'), 'success')
    } catch (e) {
      toast(String(e), 'error')
    }
  }
  async function exportEditorSkin() {
    const data = editorPendingSkin ?? (editorPreset ? await App.GetWardrobeTextureDataURL(editorPreset.skinPath).catch(() => null) : null)
    await exportSkinPNG(data, editorName.trim() || editorPreset?.name || 'skin')
  }
  const editorLicensed = $derived(!!activeAccount?.isLicensed)

  async function loadShaurmaCapes() {
    if (!shaurma) { shaurmaCapes = null; return }
    try {
      const st = await App.GetShaurmaCapesFor(activeAccount?.id ?? '')
      shaurmaCapes = st
      const next: Record<string, string> = {}
      await Promise.all(st.capes.map(async (c) => {
        if (c.texture) { try { next[c.id] = await cropCapeFront(c.texture) } catch { } }
      }))
      shaurmaThumbs = next
    } catch {
      shaurmaCapes = null
    }
  }

  async function redeemCape() {
    const code = redeemCode.trim()
    if (!code || redeemBusy) return
    redeemBusy = true
    redeemMsg = null
    try {
      const r = await App.RedeemShaurmaCapeFor(activeAccount?.id ?? '', code)
      if (r.result === 'granted' && r.cape) {
        redeemCode = ''
        redeemMsg = { tone: 'good', text: t('capes.redeem.granted', { name: r.cape.title }) }
        await loadShaurmaCapes()
        editorCapeSystem = 'shaurma'
        editorShaurmaCapeId = r.cape.id
        editorCapeSystemTouched = true
      } else if (r.result === 'too_many_attempts') {
        redeemMsg = { tone: 'bad', text: t('capes.redeem.too_many_attempts', { min: Math.max(1, Math.ceil((r.retryAfterSec ?? 60) / 60)) }) }
      } else {
        redeemMsg = { tone: 'bad', text: t('capes.redeem.' + r.result) }
      }
    } catch (e) {
      redeemMsg = { tone: 'bad', text: String(e) }
    } finally {
      redeemBusy = false
    }
  }
  let editorFileInput: HTMLInputElement | undefined = $state()
  let editorCapeThumbs = $state<Record<string, string>>({})
  let editorPendingSkin = $state<string | null>(null)
  let editorPendingSkinName = $state('')

  async function loadEditorCapeThumbs(grid: CapeInfo[]) {
    editorCapeThumbs = {}
    const next: Record<string, string> = {}
    await Promise.all(grid.map(async (cape) => {
      try {
        const full = await App.GetWardrobeCapeDataURL(cape.url)
        next[cape.id] = await cropCapeFront(full)
      } catch {}
    }))
    editorCapeThumbs = next
  }

  const DEFAULT_SKINS = [
    { name: 'Steve', slim: false, tex: steveSkin },
    { name: 'Alex', slim: true, tex: alexSkin },
    { name: 'Noor', slim: true, tex: noorSkin },
    { name: 'Sunny', slim: false, tex: sunnySkin },
    { name: 'Ari', slim: false, tex: ariSkin },
    { name: 'Zuri', slim: false, tex: zuriSkin },
    { name: 'Makena', slim: true, tex: makenaSkin },
    { name: 'Kai', slim: false, tex: kaiSkin },
    { name: 'Efe', slim: true, tex: efeSkin },
  ]
  const trying = $derived(selectedPresetId ? undefined : DEFAULT_SKINS.find((d) => d.name === tryOn))

  let presetsSeq = 0
  let presetsOwner: string | null = null
  async function loadPresets(accountID: string) {
    const seq = ++presetsSeq
    if (presetsOwner !== null && presetsOwner !== accountID) {
      presets = []
      defaultPresetIds = {}
      activePresetId = null
    }
    presetsOwner = accountID
    loading = true
    try {
      const list = await App.GetWardrobePresets(accountID)
      let matchedId = ''
      if (accountID) {
        try { matchedId = await App.GetWardrobeActivePresetID(accountID) } catch {}
      }
      if (seq !== presetsSeq) return
      presets = list
      const dmap: Record<string, string> = {}
      for (const d of DEFAULT_SKINS) {
        const m = presets.find((p) => p.name === d.name && p.slimArms === d.slim)
        if (m) dmap[d.name] = m.id
      }
      defaultPresetIds = dmap
      selectedPresetId = matchedId && presets.some((p) => p.id === matchedId) ? matchedId : null
      activePresetId = matchedId || null
      if (pendingSelectId && presets.some((p) => p.id === pendingSelectId)) {
        selectedPresetId = pendingSelectId
        pendingSelectId = ''
      }
    } catch (e) {
      if (seq === presetsSeq) toast(String(e), 'error')
    } finally {
      if (seq === presetsSeq) loading = false
    }
  }

  $effect(() => {
    selectedPresetId = null
    tryOn = null
    loadPresets(activeAccount?.id ?? '')
  })

  function selectedPreset(): SkinPreset | undefined {
    return presets.find((p) => p.id === selectedPresetId)
  }

  // Клік по картці пресета = лише вибір: виділяємо пресет у 3D-сцені й показуємо кнопку «Застосувати», якщо він.
  function selectPreset(id: string) {
    if (applying) return
    tryOn = null
    selectedPresetId = id
  }

  async function deletePreset(p: SkinPreset, ev: Event) {
    ev.stopPropagation()
    const ok = await confirmDialog(t('wardrobe.deleteConfirmTitle'), t('wardrobe.deleteConfirmMsg'), {
      confirmLabel: t('wardrobe.editor.delete'),
      cancelLabel: t('wardrobe.editor.cancel'),
      danger: true,
    })
    if (!ok) return
    try {
      await App.DeleteWardrobePreset(activeAccount?.id ?? '', p.id)
      presets = presets.filter((x) => x.id !== p.id)
      if (selectedPresetId === p.id) selectedPresetId = tryOn = null
      toast(t('wardrobe.deleted'), 'success')
    } catch (e) {
      toast(String(e), 'error')
    }
  }

  async function applyToAccount() {
    if (trying) { await applyDefaultSkin(trying); return }
    const p = selectedPreset()
    if (!p || applying) return
    applying = true
    try {
      await App.ApplyWardrobePreset(activeAccount?.id ?? '', p.id)
      activePresetId = p.id
      toast(t('wardrobe.applied'), 'success')
    } catch (e) {
      toast(t('wardrobe.applyError') + ': ' + friendlyErr(e), 'error')
    } finally {
      applying = false
    }
  }

  async function assetToBase64(url: string): Promise<string> {
    if (url.startsWith('data:')) return url.split(',')[1] ?? ''
    const res = await fetch(url)
    if (!res.ok) throw new Error('skin asset fetch failed')
    const blob = await res.blob()
    return await new Promise((resolve, reject) => {
      const r = new FileReader()
      r.onload = () => {
        const dataUrl = r.result as string
        resolve(dataUrl.split(',')[1] ?? '')
      }
      r.onerror = () => reject(new Error('skin asset read failed'))
      r.readAsDataURL(blob)
    })
  }

  // Клік по усталеному скіну, як і по збереженому, лише показує його в 3D-сцені.
  function pickDefaultSkin(d: (typeof DEFAULT_SKINS)[number]) {
    if (applying) return
    const saved = defaultPresetIds[d.name]
    if (saved && presets.some((p) => p.id === saved)) { selectPreset(saved); return }
    selectedPresetId = null
    tryOn = d.name
  }

  async function applyDefaultSkin(d: (typeof DEFAULT_SKINS)[number]) {
    if (applying || !activeAccount?.id) return
    applying = true
    defaultBusy = d.name
    try {
      const base64 = await assetToBase64(d.tex)
      const preset = await App.SaveWardrobeLocalSkin(activeAccount.id, uniquePresetName(d.name), base64, d.slim)
      presets = [preset, ...presets.filter((p) => p.id !== preset.id)]
      defaultPresetIds[d.name] = preset.id
      selectedPresetId = preset.id
      tryOn = null
      await App.ApplyWardrobePreset(activeAccount.id, preset.id)
      activePresetId = preset.id
      toast(t('wardrobe.applied'), 'success')
    } catch (e) {
      toast(t('wardrobe.applyError') + ': ' + friendlyErr(e), 'error')
    } finally {
      applying = false
      defaultBusy = ''
    }
  }

  function openCopyModal() {
    copyModalOpen = true
    copyNick = ''
    copyStatus = 'idle'
    copyResult = null
    copyHeadUrl = ''
    copyIncludeCape = true
  }

  // Унікальна назва пресета для авто-назв (дефолтні скіни, імпорт файлу без ручного імені): якщо пресет з такою назвою вже існує.
  function uniquePresetName(base: string, excludeId?: string): string {
    const taken = new Set(
      presets.filter((p) => p.id !== excludeId).map((p) => p.name)
    )
    if (!taken.has(base)) return base
    for (let i = 2; ; i++) {
      const cand = `${base} (${i})`
      if (!taken.has(cand)) return cand
    }
  }

  function onCopyNickInput() {
    clearTimeout(copyDebounceTimer)
    copyResult = null
    copyHeadUrl = ''
    const nick = copyNick.trim()
    if (nick.length < 3) { copyStatus = 'idle'; return }
    copyStatus = 'searching'
    copyDebounceTimer = setTimeout(runCopyLookup, 500)
  }

  async function runCopyLookup() {
    const nick = copyNick.trim()
    if (nick.length < 3) return
    copyStatus = 'searching'
    try {
      const profile = await App.LookupWardrobePlayer(nick)
      copyResult = profile
      copyTexLoading = true
      copyStatus = 'found'
      loadCopyHead(profile)
    } catch (e) {
      const msg = String(e)
      if (msg.includes('player not found')) copyStatus = 'notfound'
      else if (msg.includes('no custom skin')) copyStatus = 'nosk'
      else copyStatus = 'error'
      copyResult = null
    }
  }

  async function createPresetFromCopy() {
    if (!copyResult || copyBusy) return
    copyBusy = true
    try {
      const preset = await App.CopyWardrobePlayerSkin(activeAccount?.id ?? '', copyResult, copyIncludeCape)
      presets = [preset, ...presets.filter((p) => p.id !== preset.id)]
      selectedPresetId = preset.id
      copyModalOpen = false
      toast(t('wardrobe.copy.created') + ' «' + preset.name + '»', 'success')
    } catch (e) {
      toast(String(e), 'error')
    } finally {
      copyBusy = false
    }
  }

  async function openEditor(p: SkinPreset | null) {
    editorPreset = p
    editorName = p?.name ?? ''
    editorSlim = p?.slimArms ?? false
    editorSelectedCapeId = ''
    editorPreviewCapeUrl = p?.capeUrl ?? null
    editorCapeTouched = false
    editorPendingSkin = null
    editorPendingSkinName = ''
    editorCapeSystem = (p?.capeSystem as 'mojang' | 'shaurma') || (activeAccount?.isLicensed ? 'mojang' : 'shaurma')
    editorShaurmaCapeId = p?.shaurmaCapeId ?? ''
    editorCapeSystemTouched = false
    redeemCode = ''
    redeemMsg = null
    redeemOpen = false
    editorOpen = true
    loadShaurmaCapes()
    try {
      editorCapeGrid = await App.GetWardrobeOwnedCapes(activeAccount?.id ?? '')
    } catch {
      editorCapeGrid = []
    }
    loadEditorCapeThumbs(editorCapeGrid)
    if (p?.capeUrl) {
      const match = editorCapeGrid.find((c) => c.url === p.capeUrl)
      if (match) editorSelectedCapeId = match.id
    }
  }

  function pickEditorFile() { editorFileInput?.click() }

  // Вибір файлу у редакторі — це лише прев'ю.
  function onEditorFileChange(ev: Event) {
    const input = ev.target as HTMLInputElement
    const file = input.files?.[0]
    if (!file) return
    const reader = new FileReader()
    reader.onload = () => {
      editorPendingSkin = reader.result as string
      editorPendingSkinName = file.name.replace(/\.png$/i, '')
      if (!editorName.trim()) editorName = uniquePresetName(editorPendingSkinName)
      input.value = ''
    }
    reader.readAsDataURL(file)
  }

  async function onEditSkinClick() {
    const p = selectedPreset()
    if (p) { openEditor(p); return }
    if (trying) {
      const d = trying
      try {
        const skin = 'data:image/png;base64,' + (await assetToBase64(d.tex))
        void openEditor(null)
        editorName = uniquePresetName(d.name)
        editorSlim = d.slim
        editorPendingSkin = skin
        editorPendingSkinName = d.name
      } catch (e) { toast(friendlyErr(e), 'error') }
      return
    }
    if (!activeAccount?.isLicensed) { openEditor(null); return }
    // Перед пропозицією створити пресет перевіряємо, чи такого вигляду справді немає серед збережених.
    try {
      const accId = activeAccount.id
      const id = await App.GetWardrobeActivePresetID(accId)
      if (activeAccount?.id !== accId) return
      const found = presets.find((x) => x.id === id)
      if (found) {
        activePresetId = selectedPresetId = found.id
        openEditor(found)
        return
      }
    } catch (e) {
      toast(friendlyErr(e), 'error')
      return
    }
    const ok = await confirmDialog(
      t('wardrobe.createFromActiveTitle'),
      t('wardrobe.createFromActiveMsg'),
      { confirmLabel: t('wardrobe.createFromActiveBtn'), cancelLabel: t('wardrobe.editor.cancel') },
    )
    if (!ok) return
    try {
      const preset = await App.SaveWardrobeActiveLookPreset(activeAccount.id, activeAccount.username || t('wardrobe.activeLookDefaultName'))
      presets = [preset, ...presets.filter((x) => x.id !== preset.id)]
      selectedPresetId = preset.id
      toast(t('wardrobe.copy.created') + ' «' + preset.name + '»', 'success')
    } catch (e) {
      toast(String(e), 'error')
    }
  }

  async function saveEditorCape() {
    if (!editorCapeTouched) return
    const accId = activeAccount?.id ?? ''
    try {
      if (editorSelectedCapeId === '') {
        await App.SetWardrobeActiveCape(accId, '')
      } else {
        const cape = editorCapeGrid.find((c) => c.id === editorSelectedCapeId)
        if (cape) await App.SetWardrobeActiveCape(accId, cape.id)
      }
    } catch (e) {
      toast(String(e), 'error')
    }
  }

  async function saveEditor() {
    const accId = activeAccount?.id ?? ''
    const pending = editorPendingSkin
    const origin = editorPreset
    if (!origin?.id && !pending) {
      toast(t('wardrobe.editor.noSkin'), 'error')
      return
    }
    const worn = !!origin?.id && origin.id === activePresetId
    if (worn && editorCapeSystem === 'mojang') await saveEditorCape()
    const capeUrl = editorCapeSystem === 'mojang' && editorCapeTouched
      ? (editorSelectedCapeId === '' ? '' : (editorCapeGrid.find((c) => c.id === editorSelectedCapeId)?.url ?? ''))
      : (origin?.capeUrl ?? '')
    try {
      let base = origin
      if (pending) {
        const b64 = pending.split(',')[1] ?? ''
        if (base?.id) {
          base = await App.UpdateWardrobePresetSkin(accId, base.id, b64, editorSlim)
        } else {
          const name = editorName.trim() ? editorName : uniquePresetName(editorPendingSkinName || 'skin')
          base = await App.SaveWardrobeLocalSkin(accId, name, b64, editorSlim)
        }
      }
      if (!base?.id) { editorOpen = false; return }
      const savedBase = base
      let updated = await App.UpdateWardrobePreset(accId, savedBase.id, editorName || savedBase.name, editorSlim, capeUrl)
      const capeId = editorCapeSystem === 'shaurma' ? editorShaurmaCapeId : ''
      const capeSysChanged = !!shaurmaCapes &&
        (editorCapeSystem !== (origin?.capeSystem || '') || capeId !== (origin?.shaurmaCapeId ?? ''))
      if (capeSysChanged) {
        updated = await App.SetWardrobePresetCape(accId, updated.id, editorCapeSystem, capeId)
      }
      presets = [updated, ...presets.filter((x) => x.id !== savedBase.id && x.id !== updated.id)]
      selectedPresetId = updated.id
      const lookChanged = worn && (pending != null || editorSlim !== origin!.slimArms || capeUrl !== (origin!.capeUrl ?? '') || capeSysChanged)
      if (lookChanged) {
        try { await App.ApplyWardrobePreset(accId, updated.id); activePresetId = updated.id }
        catch (e) { activePresetId = null; toast(String(e), 'error'); editorOpen = false; return }
        loadShaurmaCapes()
      }
    } catch (e) {
      toast(String(e), 'error'); return
    }
    editorPendingSkin = null
    editorPendingSkinName = ''
    editorOpen = false
    toast(t('wardrobe.editor.saved'), 'success')
  }

  async function deleteFromEditor() {
    if (!editorPreset) return
    const p = editorPreset
    editorOpen = false
    await deletePreset(p, new Event('click'))
  }

  const hasChanges = $derived(!!activeAccount?.id && !!trying || !!selectedPreset() && selectedPresetId !== activePresetId)

  const skinsCount = $derived(presets.length + DEFAULT_SKINS.length)

  const showNickMismatchBanner = $derived(shaurma && nickMismatch && activeAccount?.isLicensed !== true)
</script>


{#if showNickMismatchBanner}
  <div class="wr2-mismatch-banner">
    <i class="ti ti-alert-triangle"></i>
    <div class="wr2-mismatch-text">
      <b>Скін-акаунт увійшов під ніком «{skinAuthNick}»</b>, а поточний акаунт лаунчера — «{activeAccount?.username ?? ''}».
      Скін застосовується за ніком скін-акаунта, тож обраний тут пресет не з'явиться в грі, поки ніки не збігатимуться.
      Перейменуйте акаунт лаунчера в налаштуваннях або увійдіть у «Скін-акаунт» під потрібним ніком (<SettingPath ref="card:account/profile" />).
    </div>
    <button class="wr2-btn wr2-btn-ghost" onclick={() => window.dispatchEvent(new CustomEvent('open-settings-skin-account'))}>
      <i class="ti ti-settings"></i> Відкрити в налаштуваннях
    </button>
  </div>
{/if}

<div class="wr2-shell">

  <section class="wr2-scene">
    <div class="wr2-scene-card">
      <div class="wr2-scene-bg"></div>

      <div class="wr2-3d-wrap {sceneFade ? 'fading' : ''}">
        <div class="wr2-3d-canvas" bind:this={viewerContainer}></div>
      </div>

      <div class="wr2-scene-hint">
        <i class="ti ti-hand-move"></i> {t('wardrobe.dragHint')}
      </div>

      <div class="wr2-anim">
        {#each [
          { id: 'idle', label: t('wardrobe.animIdle'), icon: 'ti-user' },
          { id: 'run',  label: t('wardrobe.animRun'),  icon: 'ti-run' },
          { id: 'sit',  label: t('wardrobe.animSit'),  icon: 'ti-armchair' },
        ] as a}
          <button
            class="wr2-anim-btn {anim === a.id ? 'active' : ''}"
            onclick={() => (anim = a.id as 'idle' | 'run' | 'sit')}
            use:launcherTip={a.label}
          >
            <i class="ti {a.icon}"></i>
            <span>{a.label}</span>
          </button>
        {/each}
      </div>
    </div>

    <div class="wr2-scene-actions">
      {#if hasChanges}
        <button
          class="wr2-btn wr2-btn-primary"
          disabled={applying}
          onclick={applyToAccount}
          in:fly={{ y: 8, duration: 240, easing: cubicOut }}
        >
          <i class="ti {applying ? 'ti-loader-2 spin' : 'ti-device-floppy'}"></i>
          {applying ? t('wardrobe.applying') : t('wardrobe.applyBtn')}
        </button>
      {/if}
      <button class="wr2-btn wr2-btn-ghost" onclick={onEditSkinClick}>
        <i class="ti ti-edit"></i> {t('wardrobe.editSkin')}
      </button>
    </div>
  </section>

  <section class="wr2-grid-wrap">
    <div class="wr2-grid-head">
      <span class="wr2-head-ic"><i class="ti ti-hanger"></i></span>
      <div class="wr2-head-tx">
        <h3>{t('nav.wardrobe')}</h3>
        <p>{skinsCount} {t('wardrobe.skins').toLowerCase()}</p>
      </div>
      <button class="wr2-btn wr2-btn-ghost wr2-btn-sm wr2-copy-btn" onclick={openCopyModal} use:launcherTip={t('wardrobe.copySkin')}>
        <i class="ti ti-user-search"></i>
        <span class="wr2-copy-label">{t('wardrobe.copySkin')}</span>
      </button>
    </div>

    <div class="wr2-grid-scroll" in:fade={{ duration: 220 }}>
        <div class="wr2-section-head">
          <div class="wr2-section-title">
            <i class="ti ti-sparkles"></i>
            {t('wardrobe.savedSkins')}
          </div>
          <div class="wr2-section-count">{presets.length}</div>
        </div>

        <!-- svelte-ignore a11y_no_static_element_interactions -->
        <div class="wr2-grid" ondragover={onGridDragOver} ondrop={onGridDrop} ondragend={onPresetDragEnd}>
          <button
            class="wr2-add-card"
            onclick={() => openEditor(null)}
            in:scale={{ duration: 260, start: 0.94, easing: cubicOut }}
          >
            <div class="wr2-add-icon"><i class="ti ti-plus"></i></div>
            <div class="wr2-add-title">{t('wardrobe.addSkin')}</div>
            <div class="wr2-add-sub">{t('wardrobe.addSkinHint')}</div>
          </button>

          {#each presets as p, i (p.id)}
            <div
              class="wr2-card {selectedPresetId === p.id ? 'active' : ''} {activePresetId === p.id ? 'is-applied' : ''} {dragPresetId === p.id ? 'dragging' : ''} {dragOverPresetId === p.id && dragOverPos === 'before' ? 'drop-before' : ''} {dragOverPresetId === p.id && dragOverPos === 'after' ? 'drop-after' : ''}"
              data-preset-id={p.id}
              data-pad-x=".wr2-icon-btn:not(.wr2-icon-danger)"
              data-pad-x-label={t('wardrobe.editor.editShort')}
              onfocus={() => { if (document.documentElement.dataset.input === 'pad') selectPreset(p.id) }}
              onclick={() => selectPreset(p.id)}
              role="button"
              tabindex="0"
              draggable={!applying && !defaultBusy}
              ondragstart={(e) => onPresetDragStart(p.id)}
              ondragover={(e) => onPresetDragOver(e, p.id)}
              ondrop={(e) => onPresetDrop(e, p.id)}
              onkeydown={(e) => { if (e.key === 'Enter' || e.key === ' ') selectPreset(p.id) }}
              animate:flip={{ duration: 260 }}
              in:fly={{ y: 10, duration: 260, delay: Math.min(i, 12) * 24, easing: cubicOut }}
            >
              {#if activePresetId === p.id}
                <div class="wr2-badge-applied"><i class="ti ti-check"></i></div>
              {/if}
              <div class="wr2-card-preview">
                <div class="wr2-card-halo"></div>
                {#if presetTextures[p.id] === undefined}
                  <div class="wr2-skeleton"></div>
                {/if}
                <MiniSkin3D slim={p.slimArms} textureUrl={presetTextures[p.id]} capeTextureUrl={presetShaurmaCape(p) !== undefined ? (presetShaurmaCape(p) ?? '') : presetCapeTextures[p.id]} />
              </div>

              <div class="wr2-card-info">
                <div class="wr2-card-name">{p.name}</div>
                <div class="wr2-card-meta">
                  <span class="wr2-chip">{p.slimArms ? t('wardrobe.slim') : t('wardrobe.classic')}</span>
                  {#if p.capePath}
                    <span class="wr2-chip wr2-chip-violet"><i class="ti ti-wind"></i> {t('wardrobe.withCape')}</span>
                  {/if}
                </div>
              </div>

              <div class="wr2-card-actions">
                <button aria-label={t('wardrobe.editor.editShort')} class="wr2-icon-btn" onclick={(e) => { e.stopPropagation(); openEditor(p) }} use:launcherTip={t('wardrobe.editor.editShort')}>
                  <i class="ti ti-edit"></i>
                </button>
                <button aria-label={t('wardrobe.editor.delete')} class="wr2-icon-btn wr2-icon-danger" onclick={(e) => deletePreset(p, e)} use:launcherTip={t('wardrobe.editor.delete')}>
                  <i class="ti ti-trash"></i>
                </button>
              </div>
            </div>
          {/each}

          {#if !loading && presets.length === 0}
            <div class="wr2-empty">{t('wardrobe.emptyState')}</div>
          {/if}
        </div>

        <div class="wr2-section-head wr2-section-gap">
          <div class="wr2-section-title">
            <i class="ti ti-crown"></i>
            {t('wardrobe.defaultSkins')}
          </div>
          <div class="wr2-section-count">{DEFAULT_SKINS.length}</div>
        </div>

        <div class="wr2-grid wr2-grid-compact">
          {#each DEFAULT_SKINS as d, i (d.name)}
            <!-- svelte-ignore a11y_click_events_have_key_events -->
            <div
              class="wr2-card wr2-card-compact
                {trying?.name === d.name || (selectedPresetId && selectedPresetId === defaultPresetIds[d.name]) ? 'active' : ''}
                {defaultBusy === d.name ? 'busy' : ''}"
              onclick={() => pickDefaultSkin(d)}
              role="button"
              tabindex="0"
              in:fly={{ y: 8, duration: 240, delay: 60 + i * 22, easing: cubicOut }}
            >
              <div class="wr2-card-preview">
                <div class="wr2-card-halo"></div>
                <MiniSkin3D slim={d.slim} textureUrl={d.tex} />
                {#if defaultBusy === d.name}
                  <div class="wr2-busy-overlay"><i class="ti ti-loader-2 spin"></i></div>
                {/if}
              </div>
              <div class="wr2-card-info">
                <div class="wr2-card-name">{d.name}</div>
                <div class="wr2-card-meta">
                  <span class="wr2-chip">{d.slim ? t('wardrobe.slim') : t('wardrobe.classic')}</span>
                </div>
              </div>
            </div>
          {/each}
        </div>
      </div>
  </section>
</div>


<WardrobeModal
  open={copyModalOpen}
  onClose={() => (copyModalOpen = false)}
  title={t('wardrobe.copy.title')}
  icon="ti-user-search"
  accent="orange"
  size="lg"
>
  {#snippet body()}
    <p class="wm-desc">{t('wardrobe.copy.desc')}</p>

    <div class="wm-input-row">
      <i class="ti ti-user"></i>
      <input
        type="text"
        bind:value={copyNick}
        placeholder={t('wardrobe.copy.placeholder')}
        maxlength="16"
        oninput={onCopyNickInput}
        onkeydown={(e) => { if (e.key === 'Enter') runCopyLookup() }}
      />
    </div>

    <div class="wm-status
      {copyStatus === 'notfound' || copyStatus === 'nosk' || copyStatus === 'error' ? 'err' : ''}
      {copyStatus === 'found' ? 'ok' : ''}">
      {#if copyStatus === 'searching'}
        <i class="ti ti-loader-2 spin"></i> {t('wardrobe.copy.searching')}
      {:else if copyStatus === 'notfound'}
        <i class="ti ti-alert-circle"></i> {t('wardrobe.copy.notFound')}
      {:else if copyStatus === 'nosk'}
        <i class="ti ti-alert-circle"></i> {t('wardrobe.copy.noSkin')}
      {:else if copyStatus === 'error'}
        <i class="ti ti-alert-circle"></i> {t('wardrobe.copy.networkError')}
      {:else if copyStatus === 'found' && copyResult}
        <i class="ti ti-circle-check"></i> {copyResult.capeUrl ? t('wardrobe.copy.found') : t('wardrobe.copy.foundNoCape')}
      {/if}
    </div>

    {#if copyResult || copyStatus === 'searching' || copyTexLoading}
      <div class="wm-copy-result" in:fly={{ y: 8, duration: 260, easing: cubicOut }}>
        <div class="wm-copy-3d" bind:this={copyViewerContainer}>
          {#if copyStatus === 'searching' || (!copyResult && copyTexLoading) || (copyResult && copyTexLoading)}
            <div class="wm-copy-loading">
              <i class="ti ti-loader-2 spin"></i>
              <span>{t('wardrobe.copy.loadingSkin')}</span>
            </div>
          {/if}
        </div>
        {#if copyResult}
        <div class="wm-copy-info">
          <div class="wm-copy-player">
            <div class="wm-copy-avatar" style={copyHeadUrl ? `background-image:url('${copyHeadUrl}')` : ''}>
              {#if !copyHeadUrl}<i class="ti ti-user"></i>{/if}
            </div>
            <div class="wm-copy-name-wrap">
              <div class="wm-copy-name">{copyResult.nickname}</div>
              <div class="wm-copy-sub">{copyResult.slimArms ? t('wardrobe.slim') : t('wardrobe.classic')}</div>
            </div>
          </div>

          <div class="wm-toggle-row">
            <div>
              <div class="wm-toggle-label">{t('wardrobe.copy.withCapeLabel')}</div>
              <div class="wm-toggle-hint">{t('wardrobe.copy.withCapeHint')}</div>
            </div>
            <button
              aria-label={t('wardrobe.copy.withCapeLabel')} class="wm-toggle {copyIncludeCape ? 'on' : ''} {!copyResult.capeUrl ? 'disabled' : ''}"
              onclick={() => { if (copyResult?.capeUrl) copyIncludeCape = !copyIncludeCape }}
              disabled={!copyResult.capeUrl}
              aria-pressed={copyIncludeCape}
            ></button>
          </div>
        </div>
        {/if}
      </div>
    {/if}
  {/snippet}

  {#snippet foot()}
    <button class="wr2-btn wr2-btn-ghost wm-foot-left" disabled={!copyResult}
      onclick={async () => { if (copyResult) exportSkinPNG(await App.GetWardrobeRemoteSkinDataURL(copyResult.skinUrl).catch(() => null), copyResult.nickname) }}>
      <i class="ti ti-file-download"></i> {t('wardrobe.exportPng')}
    </button>
    <button class="wr2-btn wr2-btn-ghost" onclick={() => (copyModalOpen = false)}>
      {t('wardrobe.editor.cancel')}
    </button>
    <button class="wr2-btn wr2-btn-primary" disabled={!copyResult || copyBusy} onclick={createPresetFromCopy}>
      <i class="ti {copyBusy ? 'ti-loader-2 spin' : 'ti-plus'}"></i>
      {t('wardrobe.copy.createBtn')}
    </button>
  {/snippet}
</WardrobeModal>

<WardrobeModal
  open={editorOpen}
  onClose={() => (editorOpen = false)}
  title={t('wardrobe.editor.title')}
  icon="ti-edit"
  accent="orange"
  size="xl"
  bodyNoScroll
>
  {#snippet body()}
    <div class="wm-editor">
      <div class="wm-editor-left">
        <div class="wm-editor-3d-card">
          <div class="wm-editor-3d" bind:this={editorViewerContainer}></div>
        </div>
      </div>

      <div class="wm-editor-right">
        <div class="wm-row2">
        <div>
          <!-- svelte-ignore a11y_label_has_associated_control -->
          <label class="wm-label">{t('wardrobe.editor.nameLabel')}</label>
          <div class="wm-input-row">
            <i class="ti ti-tag"></i>
            <input type="text" bind:value={editorName} />
          </div>
          {#if editorName.trim() && editorName !== editorPreset?.name && presets.some((p) => p.id !== editorPreset?.id && p.name === editorName.trim())}
            <div class="wm-name-warn"><i class="ti ti-alert-triangle"></i> {t('wardrobe.editor.nameDuplicate')}</div>
          {/if}
        </div>

        <div>
          <!-- svelte-ignore a11y_label_has_associated_control -->
          <label class="wm-label">{t('wardrobe.editor.armLabel')}</label>
          <div class="wm-seg wm-seg-sm">
            <div class="wm-seg-thumb" style="transform: translateX({editorSlim ? 100 : 0}%);"></div>
            <button class="wm-seg-btn {!editorSlim ? 'active' : ''}" onclick={() => (editorSlim = false)}>
              {t('wardrobe.editor.armClassic')}
            </button>
            <button class="wm-seg-btn {editorSlim ? 'active' : ''}" onclick={() => (editorSlim = true)}>
              {t('wardrobe.editor.armSlim')}
            </button>
          </div>
        </div>
        </div>

        <div>
          <!-- svelte-ignore a11y_label_has_associated_control -->
          <label class="wm-label">{t('wardrobe.editor.fileLabel')}</label>
          <div class="wm-file-row">
            <button class="wm-file-btn" onclick={pickEditorFile} use:launcherTip={t('wardrobe.editor.dropSpec')}>
              <i class="ti ti-upload"></i>
              <span>{editorPendingSkin ? editorPendingSkinName + '.png' : t('wardrobe.editor.replaceSkin')}</span>
            </button>
            <button class="wm-file-btn wm-file-export" onclick={exportEditorSkin} disabled={!editorPendingSkin && !editorPreset}
              aria-label={t('wardrobe.exportPng')} use:launcherTip={t('wardrobe.exportPng')}>
              <i class="ti ti-file-download"></i><span>PNG</span>
            </button>
            <input type="file" bind:this={editorFileInput} accept=".png" style="display:none;" onchange={onEditorFileChange} />
          </div>
        </div>

        <div class="wm-editor-capes">
          <!-- svelte-ignore a11y_label_has_associated_control -->
          {#if shaurmaCapes && editorLicensed}
            <div class="wm-cape-head">
              <!-- svelte-ignore a11y_label_has_associated_control -->
              <label class="wm-label">{t('capes.system')}</label>
              <div class="wm-seg wm-seg-sm">
                <div class="wm-seg-thumb" style="transform: translateX({editorCapeSystem === 'shaurma' ? 100 : 0}%);"></div>
                <button class="wm-seg-btn {editorCapeSystem === 'mojang' ? 'active' : ''}"
                  onclick={() => { editorCapeSystem = 'mojang'; editorCapeSystemTouched = true }}>Mojang</button>
                <button class="wm-seg-btn {editorCapeSystem === 'shaurma' ? 'active' : ''}"
                  onclick={() => { editorCapeSystem = 'shaurma'; editorCapeSystemTouched = true }}>{t('capes.shaurma')}</button>
              </div>
            </div>
          {/if}
          {#if shaurmaCapes && editorCapeSystem === 'shaurma'}
          {#if !editorLicensed}
            <!-- svelte-ignore a11y_label_has_associated_control -->
            <label class="wm-label">{t('capes.system')}</label>
          {/if}
          {#if redeemOpen}
            <form class="wm-redeem" onsubmit={(e) => { e.preventDefault(); redeemCape() }}>
              <!-- svelte-ignore a11y_autofocus -->
              <input class="wm-redeem-input" bind:value={redeemCode} maxlength="80" autocomplete="off" spellcheck="false" autofocus
                placeholder={t('capes.redeem.placeholder')} aria-label={t('capes.redeem.placeholder')} />
              <button type="submit" class="wr2-btn wr2-btn-ghost" disabled={redeemBusy || !redeemCode.trim()}>
                <i class="ti {redeemBusy ? 'ti-loader spin' : 'ti-key'}"></i> {t('capes.redeem.button')}
              </button>
            </form>
          {:else}
            <button class="wm-redeem-link" onclick={() => (redeemOpen = true)}><i class="ti ti-key"></i> {t('capes.redeem.have')}</button>
          {/if}
          {#if redeemMsg}
            <div class="wm-redeem-msg {redeemMsg.tone}" role="status">{redeemMsg.text}</div>
          {/if}
          <div class="wm-cape-grid">
            <button aria-label={t('wardrobe.editor.noCape')}
              class="wm-cape wm-cape-none {editorShaurmaCapeId === '' ? 'sel' : ''}"
              onclick={() => { editorShaurmaCapeId = ''; editorCapeSystemTouched = true }}
              use:launcherTip={t('wardrobe.editor.noCape')}
            >
              <div class="wm-cape-swatch wm-cape-swatch-none"><i class="ti ti-ban"></i></div>
              <div class="wm-cape-check"><i class="ti ti-check"></i></div>
            </button>
            {#each shaurmaCapes.capes as cape (cape.id)}
              <button aria-label={cape.title}
                class="wm-cape {editorShaurmaCapeId === cape.id ? 'sel' : ''}"
                onclick={() => { editorShaurmaCapeId = cape.id; editorCapeSystemTouched = true }}
                use:launcherTip={cape.title}
              >
                <div class="wm-cape-swatch" style="background-image:url('{shaurmaThumbs[cape.id] ?? ''}');"></div>
                <div class="wm-cape-check"><i class="ti ti-check"></i></div>
              </button>
            {/each}
          </div>
          {:else}
          {#if !(shaurmaCapes && editorLicensed)}
            <!-- svelte-ignore a11y_label_has_associated_control -->
            <label class="wm-label">{t('wardrobe.editor.capeLabel')}</label>
          {/if}
          <div class="wm-cape-grid">
            <button aria-label={t('wardrobe.editor.noCape')}
              class="wm-cape wm-cape-none {editorSelectedCapeId === '' ? 'sel' : ''}"
              onclick={() => { editorSelectedCapeId = ''; editorPreviewCapeUrl = null; editorCapeTouched = true }}
              use:launcherTip={t('wardrobe.editor.noCape')}
            >
              <div class="wm-cape-swatch wm-cape-swatch-none"><i class="ti ti-ban"></i></div>
              <div class="wm-cape-check"><i class="ti ti-check"></i></div>
            </button>
            {#each editorCapeGrid as cape (cape.id)}
              <button aria-label={cape.alias || cape.id}
                class="wm-cape {editorSelectedCapeId === cape.id ? 'sel' : ''}"
                onclick={() => { editorSelectedCapeId = cape.id; editorPreviewCapeUrl = cape.url; editorCapeTouched = true }}
                use:launcherTip={cape.alias || cape.id}
              >
                <div class="wm-cape-swatch" style="background-image:url('{editorCapeThumbs[cape.id] ?? ''}');"></div>
                <div class="wm-cape-check"><i class="ti ti-check"></i></div>
              </button>
            {/each}
            {#if editorCapeGrid.length === 0}
              <div class="wm-cape-empty">{t('wardrobe.editor.capeLocked')}</div>
            {/if}
          </div>
          {/if}
        </div>
      </div>
    </div>
  {/snippet}

  {#snippet foot()}
    {#if editorPreset}
      <button class="wr2-btn wr2-btn-danger wm-foot-left" onclick={deleteFromEditor}>
        <i class="ti ti-trash"></i> {t('wardrobe.editor.delete')}
      </button>
    {/if}
    <button class="wr2-btn wr2-btn-ghost" onclick={() => (editorOpen = false)}>
      {t('wardrobe.editor.cancel')}
    </button>
    <button class="wr2-btn wr2-btn-primary" onclick={saveEditor}>
      <i class="ti ti-device-floppy"></i> {t(editorPreset && editorPreset.id === activePresetId ? 'wardrobe.editor.saveApply' : 'wardrobe.editor.save')}
    </button>
  {/snippet}
</WardrobeModal>

<style>
  :global(:root) {
    --wr2-radius: var(--r-lg);
    --wr2-radius-sm: var(--r-md);
    --wr2-accent: var(--orange);
    --wr2-accent-2: var(--orange-2);
    --wr2-violet: #7b4dff;
    --wr2-violet-l: #9d7cff;
    --wr2-surface: color-mix(in srgb, var(--bg-panel) 78%, transparent);
    --wr2-surface-hi: color-mix(in srgb, var(--bg-card) 85%, transparent);
    --wr2-border: var(--border);
    --wr2-border-hi: var(--border-hi);
    --wr2-text-mute: var(--text-mute);
    --wr2-text-dim: var(--text-dim);
    --wr2-white: var(--text);
    --wr2-stage-a: #171719;
    --wr2-stage-b: #0d0d0f;
    --wr2-stage-prev-a: #1c1c20;
    --wr2-stage-prev-b: #131316;
    --wr2-stage-cape-a: #242428;
    --wr2-stage-cape-b: #16161a;
  }

  .wr2-copy-btn { flex: 0 0 auto; }

  .wr2-mismatch-banner {
    display: flex;
    align-items: flex-start;
    gap: 12px;
    padding: 12px 16px;
    margin-bottom: 12px;
    border-radius: var(--r-md);
    background: rgba(245, 158, 11, .1);
    border: 1px solid rgba(245, 158, 11, .32);
    color: var(--text);
    font-size: 13px;
    line-height: 1.5;
  }
  .wr2-mismatch-banner > .ti-alert-triangle {
    color: var(--yellow);
    font-size: 20px;
    flex-shrink: 0;
    margin-top: 1px;
  }
  .wr2-mismatch-text { flex: 1; min-width: 0; }
  .wr2-mismatch-text b { color: var(--text); }
  .wr2-mismatch-banner .wr2-btn { flex-shrink: 0; }

  .wr2-shell {
    display: grid;
    grid-template-columns: minmax(320px, 1fr) minmax(0, 1.5fr);
    gap: 16px;
    flex: 1; min-height: 0;
  }

  .wr2-grid-head {
    display: flex; align-items: center; gap: 12px;
    padding: 15px 20px 12px;
    border-bottom: 1px solid var(--border);
    flex-shrink: 0;
  }
  .wr2-head-ic {
    width: 34px; height: 34px; border-radius: 10px; flex: none; font-size: 17px;
    display: flex; align-items: center; justify-content: center;
    background: rgba(var(--orange-rgb), .13); color: var(--orange);
  }
  .wr2-head-tx { flex: 1; min-width: 0; }
  .wr2-head-tx h3 { margin: 0; font-size: 14.5px; font-weight: 700; }
  .wr2-head-tx p { margin: 2px 0 0; font-size: 12px; color: var(--text-mute); }

  .wr2-scene {
    display: flex; flex-direction: column; gap: 14px;
    min-height: 0;
  }
  .wr2-scene-card {
    position: relative; flex: 1; min-height: 320px;
    border-radius: var(--r-lg);
    overflow: hidden;
    background: linear-gradient(180deg, var(--wr2-stage-a) 0%, var(--wr2-stage-b) 100%);
    border: 1px solid var(--border);
    cursor: grab;
  }
  .wr2-scene-card:active { cursor: grabbing; }

  .wr2-scene-bg {
    position: absolute; inset: 0;
    background: radial-gradient(60% 50% at 50% 30%, rgba(var(--orange-rgb), 0.12), transparent 65%);
    pointer-events: none;
  }

  .wr2-3d-wrap { position: absolute; inset: 0; transition: opacity 0.28s ease; }
  .wr2-3d-wrap.fading { opacity: 0.35; }
  .wr2-3d-canvas { position: absolute; inset: 0; cursor: grab; }
  .wr2-3d-canvas:active { cursor: grabbing; }

  .wr2-scene-hint {
    position: absolute; bottom: 12px; left: 0; right: 0;
    display: flex; align-items: center; justify-content: center; gap: 6px;
    font-size: 11px; color: rgba(255, 255, 255, 0.4); pointer-events: none;
  }

  .wr2-anim {
    position: absolute; top: 12px; left: 50%; transform: translateX(-50%);
    display: flex; gap: 3px; padding: 3px;
    background: rgba(12, 12, 14, 0.72);
    border: 1px solid rgba(255, 255, 255, 0.1);
    border-radius: 12px;
  }
  .wr2-anim-btn {
    display: inline-flex; align-items: center; gap: 6px;
    padding: 7px 11px;
    background: transparent; border: 1px solid transparent;
    color: rgba(255, 255, 255, 0.6);
    font: 600 12px var(--font-ui);
    border-radius: 9px; cursor: pointer;
    transition: background 0.15s, color 0.15s, border-color 0.15s;
  }
  .wr2-anim-btn i { font-size: 14px; }
  .wr2-anim-btn:hover { color: #fff; }
  .wr2-anim-btn.active {
    background: rgba(var(--orange-rgb), 0.16);
    border-color: rgba(var(--orange-rgb), 0.5);
    color: var(--orange);
  }

  .wr2-scene-actions { display: flex; gap: 10px; }

  .wr2-btn {
    display: inline-flex; align-items: center; justify-content: center; gap: 8px;
    padding: 10px 16px;
    border: 1px solid transparent;
    border-radius: var(--r-md);
    font: 600 12.5px var(--font-ui);
    cursor: pointer;
    transition: background 0.15s, border-color 0.15s, transform 0.15s, box-shadow 0.2s;
    flex: 1;
  }
  .wr2-btn i { font-size: 15px; }
  .wr2-btn:disabled { opacity: 0.6; cursor: default; transform: none !important; }
  .wr2-btn:not(:disabled):hover { transform: translateY(-1px); }
  .wr2-btn:not(:disabled):active { transform: scale(.97); }
  .wr2-btn-sm { padding: 7px 12px; font-size: 12px; }
  .wr2-btn-sm i { font-size: 14px; }
  .wr2-btn-primary {
    background: var(--orange);
    color: #fff;
    box-shadow: 0 6px 16px rgba(var(--orange-rgb), 0.3);
  }
  .wr2-btn-primary:hover { background: var(--orange-2, var(--orange)); }
  .wr2-btn-ghost {
    background: var(--hover);
    color: var(--text);
    border-color: var(--border);
  }
  .wr2-btn-ghost:hover { background: var(--hover-strong); border-color: var(--border-hi); }
  .wr2-btn-danger {
    background: transparent;
    color: var(--red);
    border-color: rgba(239, 68, 68, 0.4);
  }
  .wr2-btn-danger:hover { background: rgba(239, 68, 68, 0.1); border-color: var(--red); }

  .wr2-grid-wrap {
    display: flex; flex-direction: column; min-height: 0;
    background: var(--bg-card);
    border: 1px solid var(--border);
    border-radius: var(--r-lg);
    overflow: hidden;
  }
  .wr2-grid-scroll {
    flex: 1; min-height: 0;
    overflow-y: auto;
    padding: 16px 20px 22px;
   
  }
  .wr2-grid-scroll::-webkit-scrollbar { width: 8px; }
  .wr2-grid-scroll::-webkit-scrollbar-thumb { background: color-mix(in srgb, var(--wr2-white) 8%, transparent); border-radius: 4px; }

  .wr2-section-head {
    display: flex; align-items: center; gap: 8px;
    padding: 2px 2px 10px;
  }
  .wr2-section-gap { margin-top: 22px; }
  .wr2-section-title {
    display: inline-flex; align-items: center; gap: 7px;
    font-size: var(--fs-min); font-weight: 700; letter-spacing: .9px; text-transform: uppercase;
    color: var(--text-dim);
  }
  .wr2-section-title i { color: var(--orange); font-size: 14px; }
  .wr2-section-count {
    display: inline-flex; align-items: center;
    padding: 2px 8px;
    font-size: 11px; font-weight: 600;
    border-radius: 999px;
    background: var(--hover-strong);
    color: var(--text-mute);
  }

  .wr2-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(150px, 1fr));
    gap: 12px;
  }
  .wr2-grid-compact { grid-template-columns: repeat(auto-fill, minmax(130px, 1fr)); }

  .wr2-card {
    position: relative;
    display: flex; flex-direction: column;
    aspect-ratio: 3 / 4;
    border-radius: 12px;
    background: var(--bg-input);
    border: 1px solid var(--border);
    overflow: hidden;
    cursor: pointer;
    transition: transform 0.18s ease, border-color 0.15s, box-shadow 0.2s;
  }
  .wr2-card:hover {
    transform: translateY(-2px);
    border-color: var(--border-hi);
    box-shadow: 0 10px 24px rgba(0, 0, 0, 0.25);
  }
  .wr2-card:hover .wr2-card-halo { opacity: 1; }
  .wr2-card:hover .wr2-card-actions { opacity: 1; transform: translateY(0); }
  .wr2-card.active {
    border-color: var(--orange);
    box-shadow: 0 0 0 1px rgba(var(--orange-rgb), 0.35);
  }
  .wr2-card.busy { opacity: 0.55; pointer-events: none; }

  .wr2-card { overflow: visible; }
  .wr2-card.dragging { opacity: 0.32; cursor: grabbing; filter: saturate(0.4); }

  .wr2-card.drop-before::before,
  .wr2-card.drop-after::after {
    content: '';
    position: absolute;
    top: 4px; bottom: 4px;
    width: 3px;
    border-radius: 3px;
    background: var(--orange);
    box-shadow: 0 0 10px color-mix(in srgb, var(--orange) 65%, transparent);
    z-index: 6;
    pointer-events: none;
    animation: wr2-drop-line-in .13s ease both;
  }
  .wr2-card.drop-before::before { left: -7px; }
  .wr2-card.drop-after::after { right: -7px; }
  @keyframes wr2-drop-line-in {
    from { opacity: 0; transform: scaleY(.6); }
    to   { opacity: 1; transform: scaleY(1); }
  }

  .wr2-card-preview {
    position: relative;
    flex: 1; min-height: 0;
    display: flex; align-items: center; justify-content: center;
    overflow: hidden;
    border-radius: 11px 11px 0 0;
    background:
      radial-gradient(60% 50% at 50% 40%, rgba(var(--orange-rgb), 0.08), transparent 70%),
      linear-gradient(180deg, var(--wr2-stage-prev-a) 0%, var(--wr2-stage-prev-b) 100%);
  }
  .wr2-card-halo {
    position: absolute; inset: -30% -30% -30% -30%;
    background: radial-gradient(circle, rgba(var(--orange-rgb), 0.14), transparent 60%);
    opacity: 0; transition: opacity 0.35s; pointer-events: none;
  }
  .wr2-card.active .wr2-card-halo { opacity: 1; }

  .wr2-badge-applied {
    position: absolute; top: 8px; left: 8px;
    width: 22px; height: 22px;
    border-radius: 50%;
    background: var(--orange);
    color: #fff;
    display: flex; align-items: center; justify-content: center;
    font-size: 12px;
    box-shadow: 0 2px 6px rgba(0, 0, 0, 0.35);
    z-index: 3;
    animation: wr2-pop-in 0.35s cubic-bezier(.22,1.6,.36,1);
  }
  @keyframes wr2-pop-in { from { transform: scale(0); } to { transform: scale(1); } }

  .wr2-card-info {
    padding: 10px 12px 12px;
  }
  .wr2-card-name {
    font-size: 13px; font-weight: 600; color: var(--text);
    white-space: nowrap; overflow: hidden; text-overflow: ellipsis;
  }
  .wr2-card-meta {
    display: flex; flex-wrap: wrap; gap: 5px;
    margin-top: 6px;
  }
  .wr2-chip {
    display: inline-flex; align-items: center; gap: 4px;
    padding: 2px 8px;
    font-size: 11px; font-weight: 600;
    color: var(--text-mute);
    background: var(--hover-strong);
    border-radius: 999px;
  }
  .wr2-chip i { font-size: 11px; }
  .wr2-chip-violet {
    color: var(--violet-l, #9d7cff);
    background: rgba(123, 77, 255, 0.14);
  }

  .wr2-card-actions {
    position: absolute; top: 8px; right: 8px;
    display: flex; gap: 6px;
    opacity: 0; transform: translateY(-4px);
    transition: opacity 0.2s, transform 0.2s;
    z-index: 3;
  }
  .wr2-icon-btn {
    width: 30px; height: 30px;
    display: flex; align-items: center; justify-content: center;
    border-radius: var(--r-sm);
    background: rgba(12, 12, 14, 0.8);
    border: 1px solid rgba(255, 255, 255, 0.12);
    color: #fff;
    font-size: 14px;
    cursor: pointer;
    transition: background 0.15s, border-color 0.15s;
  }
  .wr2-icon-btn:hover { background: rgba(40, 40, 46, 0.95); border-color: rgba(255, 255, 255, 0.22); }
  .wr2-icon-danger { color: #ff8a8a; }
  .wr2-icon-danger:hover { background: rgba(239, 68, 68, 0.28); border-color: rgba(239, 68, 68, 0.5); }

  .wr2-add-card {
    display: flex; flex-direction: column; align-items: center; justify-content: center;
    gap: 10px;
    aspect-ratio: 3 / 4; min-height: 0;
    border: 1.5px solid var(--border);
    border-radius: 12px;
    background: transparent;
    color: var(--text-mute);
    cursor: pointer;
    transition: background 0.15s, border-color 0.15s, color 0.15s;
    font-family: inherit;
    padding: 12px;
  }
  .wr2-add-card:hover {
    border-color: rgba(var(--orange-rgb), 0.6);
    color: var(--orange);
    background: rgba(var(--orange-rgb), 0.05);
  }
  .wr2-add-icon {
    width: 42px; height: 42px;
    display: flex; align-items: center; justify-content: center;
    border-radius: 10px;
    background: rgba(var(--orange-rgb), 0.13);
    color: var(--orange);
    font-size: 20px;
  }
  .wr2-add-title { font-size: 13px; font-weight: 600; color: var(--text); }
  .wr2-add-sub { font-size: 11.5px; color: var(--text-mute); text-align: center; line-height: 1.4; }

  .wr2-empty {
    grid-column: 1 / -1;
    text-align: center;
    padding: 40px 20px;
    color: var(--wr2-text-mute);
    font-size: 12px;
  }

  .wr2-skeleton {
    position: absolute; inset: 0;
    background:
      linear-gradient(110deg,
        color-mix(in srgb, var(--wr2-white) 4%, transparent) 8%,
        color-mix(in srgb, var(--wr2-white) 10%, transparent) 18%,
        color-mix(in srgb, var(--wr2-white) 4%, transparent) 28%);
    background-size: 200% 100%;
    animation: wr2-skeleton 1.4s linear infinite;
  }
  @keyframes wr2-skeleton {
    from { background-position: 200% 0; }
    to   { background-position: -200% 0; }
  }
  .wr2-busy-overlay {
    position: absolute; inset: 0;
    display: flex; align-items: center; justify-content: center;
    background: rgba(0, 0, 0, 0.5);
    color: #fff; font-size: 22px;
  }
  .spin { animation: wr2-spin 1s linear infinite; }
  @keyframes wr2-spin { to { transform: rotate(360deg); } }

  .wr2-capes-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(110px, 1fr));
    gap: 12px;
  }
  .wr2-cape-card {
    position: relative;
    display: flex; flex-direction: column; gap: 6px;
    padding: 8px 8px 10px;
    border-radius: 14px;
    background: linear-gradient(170deg, color-mix(in srgb, var(--wr2-white) 4%, transparent), color-mix(in srgb, var(--wr2-white) 1%, transparent));
    border: 1.5px solid var(--wr2-border);
    cursor: pointer;
    transition: transform 0.22s cubic-bezier(.22,1.2,.36,1),
                border-color 0.2s, box-shadow 0.25s;
    font-family: inherit;
    color: inherit;
    text-align: center;
  }
  .wr2-cape-card:disabled { cursor: default; }
  .wr2-cape-card:not(:disabled):hover {
    transform: translateY(-3px);
    border-color: rgba(123, 77, 255, 0.45);
    box-shadow: 0 14px 32px rgba(123, 77, 255, 0.18);
  }
  .wr2-cape-card.active {
    border-color: var(--wr2-violet);
    box-shadow: 0 0 0 1px rgba(123, 77, 255, 0.35), 0 12px 30px rgba(123, 77, 255, 0.25);
  }
  .wr2-cape-swatch {
    position: relative;
    padding-bottom: 160%;
    border-radius: 10px;
    background:
      linear-gradient(160deg, var(--wr2-stage-cape-a), var(--wr2-stage-cape-b));
    background-repeat: no-repeat;
    background-size: 100% 100%;
    background-position: center;
    image-rendering: pixelated;
    overflow: hidden;
  }
  .wr2-cape-swatch-none {
    display: flex; align-items: center; justify-content: center;
    padding: 0;
    height: 130px;
    background: color-mix(in srgb, var(--wr2-white) 2%, transparent);
    border: 1.5px solid var(--wr2-border-hi);
    color: color-mix(in srgb, var(--wr2-white) 35%, transparent);
    font-size: 20px;
  }
  .wr2-cape-name {
    font-size: var(--fs-min); font-weight: 700;
    color: color-mix(in srgb, var(--wr2-white) 75%, transparent);
    white-space: nowrap; overflow: hidden; text-overflow: ellipsis;
  }
  .wr2-cape-skeleton {
    padding: 0;
    height: 190px;
    background: color-mix(in srgb, var(--wr2-white) 3%, transparent);
    animation: wr2-skeleton-fade 1.4s ease-in-out infinite;
    border-color: transparent;
  }
  @keyframes wr2-skeleton-fade {
    0%, 100% { opacity: 0.4; }
    50%      { opacity: 0.85; }
  }

  .wm-desc { color: var(--text-mute); font-size: 13px; line-height: 1.5; margin: 0 0 14px; }
  .wm-input-row { position: relative; }
  .wm-input-row i {
    position: absolute; left: 14px; top: 50%; transform: translateY(-50%);
    color: var(--wr2-text-mute); font-size: 15px; pointer-events: none;
  }
  .wm-input-row input {
    width: 100%; height: 38px; box-sizing: border-box; padding: 0 12px 0 38px;
    background: var(--bg-input);
    border: 1px solid var(--border-hi);
    border-radius: var(--r-md);
    color: var(--text); font: 500 13px var(--font-ui);
    transition: border-color 0.15s, box-shadow 0.15s;
  }
  .wm-input-row input:focus {
    outline: none;
    border-color: rgba(var(--orange-rgb), .7);
    box-shadow: 0 0 0 3px rgba(var(--orange-rgb), .13);
  }

  .wm-status {
    font-size: 11.5px; color: var(--wr2-text-mute);
    margin-top: 10px;
    display: flex; align-items: center; gap: 6px;
    min-height: 16px;
    transition: color 0.2s;
  }
  .wm-status.err { color: var(--red); }
  .wm-status.ok  { color: var(--green); }
  .wm-status i { font-size: 14px; }

  .wm-copy-result {
    display: flex; gap: 16px; margin-top: 16px;
    padding: 14px;
    background: var(--bg-card);
    border: 1px solid var(--border);
    border-radius: var(--r-lg);
  }
  .wm-copy-3d {
    width: 150px; height: 200px; flex-shrink: 0;
    border-radius: 12px;
    overflow: hidden;
    cursor: grab;
    position: relative;
    background:
      radial-gradient(60% 50% at 50% 30%, rgba(var(--orange-rgb), 0.14), transparent 65%),
      linear-gradient(180deg, #1a1a1e, #0f0f12);
    border: 1px solid var(--wr2-border);
  }
  .wm-copy-loading {
    position: absolute; inset: 0; z-index: 3;
    display: flex; flex-direction: column; align-items: center; justify-content: center;
    gap: 8px; padding: 10px; text-align: center;
    background: color-mix(in srgb, #0f0f12 78%, transparent);
    backdrop-filter: blur(2px);
    font: 500 var(--fs-min)/1.35 var(--font-ui); color: color-mix(in srgb, var(--wr2-white) 78%, transparent);
    pointer-events: none;
  }
  .wm-copy-loading i { font-size: 22px; color: var(--orange); }
  .wm-copy-3d:active { cursor: grabbing; }
  .wm-copy-info { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 14px; justify-content: center; }
  .wm-copy-player {
    display: flex; align-items: center; gap: 14px;
    padding: 12px;
    background: var(--bg-input);
    border: 1px solid var(--border);
    border-radius: var(--r-md);
  }
  .wm-copy-avatar {
    width: 52px; height: 52px; flex-shrink: 0;
    border-radius: 10px;
    background: linear-gradient(160deg, #3a3a44, #1a1a20);
    background-size: cover; background-position: center;
    image-rendering: pixelated;
    display: flex; align-items: center; justify-content: center;
    color: #fff; font-size: 22px;
  }
  .wm-copy-name { font-size: 13.5px; font-weight: 800; color: var(--text); }
  .wm-copy-sub { font-size: 12px; color: var(--text-mute); margin-top: 2px; }

  .wm-toggle-row { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
  .wm-toggle-label { font-size: 13.5px; font-weight: 600; color: var(--text); }
  .wm-toggle-hint { font-size: 12px; color: var(--text-mute); margin-top: 2px; line-height: 1.45; }
  .wm-toggle {
    position: relative;
    width: 42px; height: 24px; min-width: 42px; padding: 0;
    border-radius: 999px;
    background: var(--bg-input-hi, var(--bg-input));
    border: 1px solid var(--border-hi);
    cursor: pointer;
    transition: background 0.18s, border-color 0.18s;
    flex-shrink: 0;
  }
  .wm-toggle::after {
    content: ''; position: absolute; top: 2px; left: 2px;
    width: 18px; height: 18px; border-radius: 50%;
    background: #8c8c8c; box-shadow: 0 1px 3px rgba(0, 0, 0, 0.35);
    transition: transform 0.2s, background 0.2s;
  }
  .wm-toggle.on { background: rgba(var(--orange-rgb), 0.3); border-color: rgba(var(--orange-rgb), 0.55); }
  .wm-toggle.on::after { transform: translateX(18px); background: var(--orange); }
  .wm-toggle.disabled { opacity: 0.4; cursor: not-allowed; }

  .wm-editor {
    display: grid;
    grid-template-columns: minmax(280px, 1.05fr) minmax(0, 1fr);
    gap: 18px;
    flex: 0 1 min(620px, calc(88vh - 140px));
    min-height: 0;
    grid-template-rows: minmax(0, 1fr);
    padding: 16px 20px;
  }
  .wm-editor-left { display: flex; min-height: 0; }
  .wm-editor-3d-card {
    position: relative;
    flex: 1;
    min-height: 140px;
    border-radius: var(--r-lg);
    overflow: hidden;
    background:
      radial-gradient(60% 50% at 50% 30%, rgba(var(--orange-rgb), 0.1), transparent 65%),
      linear-gradient(180deg, var(--wr2-stage-a), var(--wr2-stage-b));
    border: 1px solid var(--border);
    cursor: grab;
  }
  .wm-editor-3d-card:active { cursor: grabbing; }
  .wm-editor-3d { position: absolute; inset: 0; }
  .wm-editor-right {
    display: flex; flex-direction: column; gap: 14px;
    min-height: 0;
    overflow-y: auto;
    padding-right: 6px;
    scrollbar-gutter: stable;
  }
  .wm-editor-right::-webkit-scrollbar { width: 6px; }
  .wm-editor-right::-webkit-scrollbar-thumb { background: color-mix(in srgb, var(--wr2-white) 10%, transparent); border-radius: 3px; }
  .wm-label {
    font-size: 13px; font-weight: 600;
    color: var(--text);
    display: block; margin-bottom: 8px;
  }
  .wm-name-warn {
    display: flex; align-items: center; gap: 6px;
    margin-top: 6px;
    font-size: 12px; color: var(--yellow); font-weight: 600;
  }
  .wm-name-warn i { font-size: 13px; }

  .wm-seg {
    position: relative;
    display: grid; grid-template-columns: 1fr 1fr; gap: 3px;
    padding: 3px;
    background: var(--bg-input);
    border: 1px solid var(--border-hi);
    border-radius: 12px;
  }
  .wm-seg-thumb {
    position: absolute; top: 3px; bottom: 3px; left: 3px;
    width: calc(50% - 3px);
    box-sizing: border-box;
    border-radius: 9px;
    background: var(--bg-card);
    border: 1px solid rgba(var(--orange-rgb), 0.5);
    transition: transform 220ms ease;
    pointer-events: none;
  }
  .wm-seg-btn {
    position: relative; z-index: 1;
    padding: 8px 12px;
    background: transparent; border: none;
    color: var(--text-mute);
    font: 600 13px var(--font-ui);
    border-radius: 9px; cursor: pointer;
    transition: color 0.15s;
  }
  .wm-seg-btn.active { color: var(--orange); }
  .wm-seg-btn:hover:not(.active) { color: var(--text); }

  .wm-drop {
    display: flex; align-items: center; gap: 12px;
    width: 100%; padding: 12px 13px;
    background: var(--bg-input);
    border: 1.5px solid var(--border);
    border-radius: var(--r-md);
    color: inherit; font-family: inherit;
    cursor: pointer;
    transition: background 0.2s, border-color 0.2s;
    text-align: left;
  }
  .wm-drop:hover { background: rgba(var(--orange-rgb), 0.06); border-color: rgba(var(--orange-rgb), 0.6); }
  .wm-drop-icon {
    width: 40px; height: 40px; flex-shrink: 0;
    display: flex; align-items: center; justify-content: center;
    border-radius: 10px;
    background: rgba(var(--orange-rgb), 0.12);
    color: var(--orange);
    font-size: 18px;
  }
  .wm-drop-title { font-size: 13px; font-weight: 600; color: var(--text); }
  .wm-drop-sub { font-size: 12px; color: var(--text-mute); margin-top: 2px; }

  .wm-row2 { display: grid; grid-template-columns: minmax(0, 1.5fr) minmax(170px, 1fr); gap: 12px; align-items: start; }
  .wm-seg-sm .wm-seg-btn { padding-top: 7px; padding-bottom: 7px; font-size: 12.5px; }
  .wm-file-row { display: flex; gap: 8px; }
  .wm-file-btn {
    flex: 1; min-width: 0; display: flex; align-items: center; gap: 8px;
    padding: 9px 12px; border-radius: var(--r-md); cursor: pointer;
    background: var(--bg-input); border: 1px solid var(--border-hi); color: var(--text);
    font: 600 12.5px var(--font-ui); text-align: left;
    transition: border-color .15s, background .15s;
  }
  .wm-file-btn span { min-width: 0; overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
  .wm-file-btn i { color: var(--orange); font-size: 16px; flex: none; }
  .wm-file-btn:hover:not(:disabled) { border-color: rgba(var(--orange-rgb), .6); background: rgba(var(--orange-rgb), .06); }
  .wm-file-btn:disabled { opacity: .45; cursor: default; }
  .wm-file-export { flex: none; }
  .wm-cape-head { display: flex; align-items: center; justify-content: space-between; gap: 10px; margin-bottom: 8px; }
  .wm-cape-head .wm-label { margin: 0; }
  .wm-cape-head .wm-seg { width: 210px; }
  .wm-redeem-link {
    align-self: flex-start; margin-bottom: 6px; padding: 4px 0; border: 0; background: none; cursor: pointer;
    color: var(--text-mute); font: 600 12px var(--font-ui); display: inline-flex; align-items: center; gap: 6px;
  }
  .wm-redeem-link:hover { color: var(--orange); }
  .wm-cape-src { margin-bottom: 10px; }
  .wm-redeem { display: flex; gap: 8px; margin-bottom: 8px; }
  .wm-redeem-input {
    flex: 1; min-width: 0; padding: 8px 11px; border-radius: 9px;
    font: 600 12.5px var(--font-mono); letter-spacing: .5px; text-transform: uppercase;
    color: var(--text); background: var(--bg-input); border: 1px solid var(--wr2-border);
  }
  .wm-redeem-input:focus { outline: none; border-color: var(--orange); }
  .wm-redeem-msg { margin-bottom: 8px; font-size: 12px; }
  .wm-redeem-msg.good { color: var(--green); }
  .wm-redeem-msg.bad { color: var(--red); }

  .wm-editor-capes {
    display: flex; flex-direction: column;
  }
  .wm-cape-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(64px, 1fr));
    gap: 8px;
    padding: 4px 2px;
    align-content: start;
  }
  .wm-cape {
    position: relative;
    padding: 0; padding-bottom: 160%;
    border-radius: 10px;
    border: 1.5px solid var(--wr2-border);
    background: linear-gradient(160deg, var(--wr2-stage-cape-a), var(--wr2-stage-cape-b));
    cursor: pointer;
    overflow: hidden;
    transition: transform 0.2s, border-color 0.2s, box-shadow 0.2s;
  }
  .wm-cape:hover { transform: translateY(-1px); border-color: var(--wr2-border-hi); }
  .wm-cape.sel { border-color: var(--orange); box-shadow: 0 0 0 2px rgba(var(--orange-rgb), 0.25); }
  .wm-cape-swatch {
    position: absolute; inset: 0;
    background-repeat: no-repeat;
    background-size: 100% 100%;
    background-position: center;
    image-rendering: pixelated;
  }
  .wm-cape-swatch-none {
    display: flex; align-items: center; justify-content: center;
    background: color-mix(in srgb, var(--wr2-white) 3%, transparent);
    border: 1.5px solid var(--wr2-border-hi);
    box-sizing: border-box;
    color: var(--wr2-text-dim); font-size: 13px;
  }
  .wm-cape-check {
    position: absolute; top: 4px; right: 4px;
    width: 14px; height: 14px; border-radius: 50%;
    background: var(--orange); color: #fff;
    display: none; align-items: center; justify-content: center;
    font-size: var(--fs-min);
  }
  .wm-cape.sel .wm-cape-check { display: flex; }
  .wm-cape-empty {
    grid-column: 1 / -1;
    padding: 10px;
    font-size: 11px; color: var(--wr2-text-dim);
  }
  .wm-foot-left { margin-right: auto; flex: 0 0 auto; }

  @media (max-width: 1180px) {
    .wr2-shell { grid-template-columns: minmax(300px, 1fr) minmax(0, 1.35fr); }
    .wr2-copy-btn .wr2-copy-label { display: none; }
    .wr2-copy-btn { padding: 7px 9px; }
  }
  @media (max-width: 900px) {
    .wr2-shell { grid-template-columns: 1fr; grid-template-rows: minmax(340px, 46%) 1fr; }
    .wr2-scene { grid-column: 1 / 2; grid-row: 1 / 2; }
    .wr2-grid-wrap { grid-column: 1 / 2; grid-row: 2 / 3; }
    .wm-editor { grid-template-columns: minmax(200px, .8fr) minmax(0, 1fr); }
  }
  @media (max-width: 640px) {
    .wm-editor { grid-template-columns: 1fr; grid-template-rows: minmax(120px, 34%) minmax(0, 1fr); }
  }
  @media (prefers-reduced-motion: reduce) {
    .wr2-copy-shine { animation: none; }
    .wr2-card, .wr2-seg-btn, .wr2-btn { transition: none; }
  }
  @media (max-height: 760px) {
    .wr2-scene-card { min-height: 240px; }
  }
</style>
