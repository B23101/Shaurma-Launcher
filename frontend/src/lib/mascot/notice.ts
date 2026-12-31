import { on } from '../wails'
import { toasts } from '../ui/toast.svelte'
import type { Happening } from './mind'

type Feel = (h: Happening) => void
const FAST = 5000 // за стільки мілісекунд рахуються часті дії

/** Лічильник подій за останні секунди. */
function streak(ms = FAST) {
  let at: number[] = []
  return (n: number) => {
    const now = Date.now()
    at = [...at.filter((t) => now - t < ms), now]
    if (at.length < n) return false
    at = []
    return true
  }
}

/** Помічає, що гравець робить у лаунчері, і переказує це персонажеві. Повертає tick (раз на секунду) і stop. */
export function watchPlayer(feel: Feel, packName: (id: string) => string): { tick(page: string): void; stop(): void } {
  const saw = (topic: string, every: number, motion?: string, vars?: Record<string, string | number>) => feel({ kind: 'noticed', topic: 'n.' + topic, every, motion, vars })
  const clicks = streak(1800), turns = streak(1500), wheels = streak(4000), pages = streak(7000), keys = streak(9000)
  let spot = { x: 0, y: 0 }, last = { x: 0, dir: 0 }, away = 0, stare = '', stared = 0, page = '', seen = toasts.at(-1)?.id ?? 0
  const field = (e: Event) => (e.target as Element | null)?.closest?.('input, textarea, [contenteditable="true"]')
  const own = (e: Event) => !!(e.target as Element | null)?.closest?.('.mascot-talk')

  const dom: [EventTarget, string, (e: never) => void][] = [
    [window, 'pointerdown', (e: PointerEvent) => {
      if (own(e)) return
      const near = Math.hypot(e.clientX - spot.x, e.clientY - spot.y) < 24
      spot = { x: e.clientX, y: e.clientY }
      if (!near) clicks(1)
      else if (clicks(6)) saw('clicks', 6, 'laugh')
    }],
    [window, 'pointermove', (e: PointerEvent) => {
      const dx = e.clientX - last.x
      if (Math.abs(dx) < 40) return
      const dir = Math.sign(dx)
      if (last.dir && dir !== last.dir && !e.buttons && turns(9)) saw('shake', 8, 'spin')
      last = { x: e.clientX, dir }
    }],
    [window, 'wheel', () => { if (wheels(45)) saw('scroll', 10, 'spy') }],
    [window, 'keydown', (e: KeyboardEvent) => { if (!own(e) && field(e) && e.key.length === 1 && keys(24)) saw('typing', 12, 'spy') }],
    [window, 'copy', () => saw('copy', 15, 'spy')],
    [window, 'contextmenu', (e: Event) => { if (!own(e)) saw('menu', 25, 'look') }],
    [window, 'drop', () => saw('drop', 5, 'cheer')],
    [window, 'blur', () => { away = Date.now() }],
    [window, 'focus', () => { if (away && Date.now() - away > 5 * 60_000) setTimeout(() => saw('return', 10, 'wave'), 1200); away = 0 }],
  ]
  for (const [to, name, f] of dom) to.addEventListener(name, f as EventListener, { passive: true, capture: true })

  const root = document.documentElement
  let theme = root.dataset.theme
  const dye = new MutationObserver(() => {
    if (root.dataset.theme === theme) return
    theme = root.dataset.theme
    saw(theme === 'light' ? 'light' : 'dark', 3, theme === 'light' ? 'facepalm' : 'spy')
  })
  dye.observe(root, { attributes: true, attributeFilter: ['data-theme'] })

  const off = [
    on('gallery:new-screenshot', () => saw('photo', 5, 'cheer')),
    on('mods:changed', (id: string) => { const pack = packName(id); if (pack) saw('mods', 8, 'clap', { pack }) }),
    on('chat:message', (e: { mine?: boolean }) => { if (e?.mine) saw('sent', 25, 'spy'); else saw('message', 6, 'wave') }),
    on('server:status', (e: { status?: string }) => {
      if (e?.status === 'running') saw('serverUp', 5, 'cheer')
      else if (e?.status === 'crashed') saw('serverCrash', 5, 'facepalm')
      else if (e?.status === 'stopped') saw('serverDown', 10, 'shrug')
    }),
    on('server:player', (e: { name?: string; action?: string }) => { if (e?.name && e.action === 'join') saw('player', 5, 'wave', { name: e.name }) }),
    on('world:edited', () => saw('world', 10, 'spy')),
    on('avatar:changed', () => saw('skin', 5, 'clap')),
    on('cloud:changed', () => saw('cloud', 40, 'spy')),
  ]

  return {
    tick(now) {
      if (page && now !== page && pages(6)) saw('flip', 10, 'facepalm')
      page = now
      const fresh = toasts.filter((x) => x.id > seen)
      if (fresh.length) {
        seen = fresh.at(-1)!.id
        if (fresh.some((x) => x.kind === 'error')) saw('error', 4, 'sorry')
        else if (fresh.some((x) => x.kind === 'success')) saw('success', 12, 'clap')
      }
      if (document.querySelector('.tile-grid .drag-src')) saw('drag', 12, 'look')
      // Довго тримає курсор на одній збірці й не наважується.
      const tile = document.querySelector<HTMLElement>('.inst-tile[data-pack-id]:hover')?.dataset.packId ?? ''
      stared = tile && tile === stare ? stared + 1 : 0
      stare = tile
      const pack = stared === 6 && packName(tile)
      if (pack) saw('stare', 6, 'spy', { pack })
    },
    stop() {
      for (const [to, name, f] of dom) to.removeEventListener(name, f as EventListener, { capture: true })
      dye.disconnect()
      for (const f of off) f()
    },
  }
}
