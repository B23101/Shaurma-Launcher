import './controller.css'
import { windowActive } from './windowActive.svelte'
import { pad, detectKind, type PadCtx } from './controllerState.svelte'
import { playPadSound } from './controllerSound'

// Керування лаунчером геймпадом (Gamepad API, стандартна розкладка).
//   D-pad / лівий стик — рух фокусу       A — вибрати        B — назад
//   X — контекстне меню (як ПКМ)           Y — пошук
//   LB / RB — вкладки екрана               LT / RT — розділи лаунчера
//   Select — перейти між меню та вмістом   Start — довідка
//   Правий стик — прокрутка. На текстовому полі A відкриває екранну клавіатуру.

type Dir = 'up' | 'down' | 'left' | 'right'

export interface PadHandlers {
  // Перейти на сусідній розділ лаунчера (-1 / +1).
  section?: (delta: 1 | -1) => void
  // Відкрити пошук.
  search?: () => void
  // B поза діалогами: поверни true, якщо екран сам повернувся назад.
  back?: () => boolean
  // Guide / довге утримання Start: увімкнути чи вимкнути режим для контролера.
  toggleMode?: () => void
}

let handlers: PadHandlers = {}
export function setPadHandlers(h: PadHandlers) { handlers = h }

// Перехоплення кнопок (екранна клавіатура): true — кнопку оброблено, стандартна дія не потрібна.
let buttonHook: ((btn: number) => boolean) | null = null
export function setPadButtonHook(fn: ((btn: number) => boolean) | null) { buttonHook = fn }

export const BTN = {
  A: 0, B: 1, X: 2, Y: 3, LB: 4, RB: 5, LT: 6, RT: 7, SELECT: 8, START: 9, L3: 10, R3: 11,
  UP: 12, DOWN: 13, LEFT: 14, RIGHT: 15, GUIDE: 16,
} as const

const STICK_ON = 0.6
const SCROLL_DEAD = 0.2
const SCROLL_SPEED = 22
const REPEAT_FIRST_MS = 380
const REPEAT_MS = 110
const START_HOLD_MS = 700
const TEXT_TYPES = ['text', 'search', 'number', 'password', 'email', 'url', 'tel']

const FOCUSABLE = [
  'a[href]', 'button', 'input:not([type="hidden"])', 'select', 'textarea', 'summary',
  '[tabindex]:not([tabindex="-1"])', '[data-pad]', '[data-pack-id]', '[data-folder-id]',
  '[role="button"]', '[role="tab"]', '[role="switch"]', '[role="checkbox"]', '[role="radio"]',
  '[role="menuitem"]', '[role="option"]',
].join(',')

const ZONE_SEL = '.bp-nav, .sidebar'

function isVisible(el: HTMLElement): boolean {
  if ((el as HTMLButtonElement).disabled || el.closest('[inert],[aria-hidden="true"]')) return false
  const r = el.getBoundingClientRect()
  if (r.width < 2 || r.height < 2) return false
  const cv = (el as any).checkVisibility
  return typeof cv === 'function' ? cv.call(el, { visibilityProperty: true }) : true
}

// Найвищий відкритий діалог: навігація не виходить за його межі.
function scopeRoot(): ParentNode {
  const dialogs = document.querySelectorAll<HTMLElement>('[role="dialog"][aria-modal="true"]')
  return dialogs.length ? dialogs[dialogs.length - 1] : document
}

function isOccluded(el: HTMLElement, r: DOMRect): boolean {
  const cx = r.left + r.width / 2
  const cy = r.top + r.height / 2
  if (cx < 0 || cy < 0 || cx > innerWidth || cy > innerHeight) return false
  const top = document.elementFromPoint(cx, cy)
  return !!top && !el.contains(top) && !top.contains(el)
}

// Збирає елементи, на які можна стати: нативні та позначені, а також «клікабельні» блоки (cursor: pointer),
// у яких немає власної кнопки всередині — так плитки й пункти меню без tabindex теж досяжні.
function walk(el: HTMLElement, parentPointer: boolean, out: HTMLElement[]): boolean {
  if (el.hidden || el.inert || el.getAttribute('aria-hidden') === 'true') return false
  // Кнопки вікна (згорнути / закрити) геймпадом не чіпаємо: випадкове A закрило б лаунчер.
  if (el.classList.contains('ctrl-box')) return false
  // Плитка збірки — одна ціль: кнопки всередині неї (грати, пауза) геймпадом окремо не вибираємо.
  if (!el.hasAttribute('data-pack-id') && el.parentElement?.closest('[data-pack-id]')) return false
  const cs = getComputedStyle(el)
  if (cs.display === 'none') return false
  const pointer = cs.cursor === 'pointer'
  let inner = false
  for (const c of Array.from(el.children)) {
    if (c instanceof HTMLElement && walk(c, pointer, out)) inner = true
  }
  if (el.matches(FOCUSABLE)) {
    if (isVisible(el)) { out.push(el); return true }
    return inner
  }
  if (pointer && !parentPointer && !inner && isVisible(el)) { out.push(el); return true }
  return inner
}

function candidates(): HTMLElement[] {
  const root = scopeRoot()
  const out: HTMLElement[] = []
  const start = root instanceof HTMLElement ? root : document.body
  walk(start, false, out)
  return out.filter(el => !isOccluded(el, el.getBoundingClientRect()))
}

function currentFocus(list: HTMLElement[]): HTMLElement | null {
  const a = document.activeElement as HTMLElement | null
  return a && list.includes(a) ? a : null
}

function inZone(el: Element | null): boolean {
  return !!el && !!el.closest(ZONE_SEL)
}

// Без бічного меню та шапки: першим фокусом має бути сам вміст екрана.
function contentOnly(list: HTMLElement[]): HTMLElement[] {
  const c = list.filter(e => !inZone(e) && !e.closest('.topbar'))
  return c.length ? c : list.filter(e => !inZone(e))
}

function pickInitial(list: HTMLElement[]): HTMLElement | null {
  const root = scopeRoot()
  const preferred = list.find(e => e.matches('[data-pad-default], [autofocus], .play-launch-btn'))
    ?? (root instanceof HTMLElement ? list.find(e => e.matches('[data-pack-id], .btn-primary')) : undefined)
  if (preferred) return preferred
  const inView = list.filter(e => {
    const r = e.getBoundingClientRect()
    return r.bottom > 0 && r.top < innerHeight && r.right > 0 && r.left < innerWidth
  })
  // У діалозі першим фокусом має бути вміст (плитки, поля), а не хрестик закриття в шапці.
  const noClose = inView.filter(e => !e.matches('.ui-x, .md-close'))
  const pool = noClose.length ? noClose : inView.length ? inView : list
  return pool.slice().sort((a, b) => {
    const ra = a.getBoundingClientRect(), rb = b.getBoundingClientRect()
    return (ra.top - rb.top) || (ra.left - rb.left)
  })[0] ?? null
}

function pickNext(from: HTMLElement, list: HTMLElement[], dir: Dir): HTMLElement | null {
  const fr = from.getBoundingClientRect()
  const fcx = fr.left + fr.width / 2
  const fcy = fr.top + fr.height / 2
  const horizontal = dir === 'left' || dir === 'right'
  const sign = dir === 'right' || dir === 'down' ? 1 : -1
  let best: HTMLElement | null = null
  let bestScore = Infinity
  for (const el of list) {
    if (el === from) continue
    const r = el.getBoundingClientRect()
    const cx = r.left + r.width / 2
    const cy = r.top + r.height / 2
    const main = (horizontal ? cx - fcx : cy - fcy) * sign
    if (main < 4) continue
    const cross = Math.abs(horizontal ? cy - fcy : cx - fcx)
    const overlap = horizontal
      ? Math.min(fr.bottom, r.bottom) - Math.max(fr.top, r.top) > 0
      : Math.min(fr.right, r.right) - Math.max(fr.left, r.left) > 0
    const score = main + cross * (overlap ? 0.5 : 5)
    if (score < bestScore) { bestScore = score; best = el }
  }
  return best
}

function stepRange(el: HTMLInputElement, dir: Dir): boolean {
  if (el.type !== 'range' || (dir !== 'left' && dir !== 'right')) return false
  const step = Number(el.step) > 0 ? Number(el.step) : 1
  const min = el.min !== '' ? Number(el.min) : 0
  const max = el.max !== '' ? Number(el.max) : 100
  const span = Math.max(step, (max - min) / 50)
  const next = Math.min(max, Math.max(min, Number(el.value) + (dir === 'right' ? span : -span)))
  if (String(next) === el.value) return true
  el.value = String(next)
  el.dispatchEvent(new Event('input', { bubbles: true }))
  el.dispatchEvent(new Event('change', { bubbles: true }))
  return true
}

// Вліво/вправо на <select> міняє значення без відкриття списку.
function stepSelect(el: HTMLSelectElement, dir: Dir): boolean {
  if (dir !== 'left' && dir !== 'right') return false
  const opts = Array.from(el.options).filter(o => !o.disabled)
  const i = opts.findIndex(o => o.value === el.value)
  const next = opts[Math.min(opts.length - 1, Math.max(0, i + (dir === 'right' ? 1 : -1)))]
  if (!next || next.value === el.value) return true
  el.value = next.value
  el.dispatchEvent(new Event('input', { bubbles: true }))
  el.dispatchEvent(new Event('change', { bubbles: true }))
  return true
}

function focusEl(target: HTMLElement) {
  // Плитки (div з data-pack-id) входять у вибірку, але самі не фокусуються без tabindex.
  if (target.tabIndex < 0 && !target.hasAttribute('tabindex')) target.tabIndex = -1
  target.focus({ preventScroll: true })
  const shelf = target.closest('[data-pad-shelf]')
  target.scrollIntoView({ block: 'nearest', inline: shelf ? 'center' : 'nearest', behavior: shelf ? 'smooth' : 'auto' })
}

function tabContainer(el: HTMLElement): Element | null {
  if (!el.matches('[role="tab"], .tab-btn, .st-nav-item, [data-pad-tab], .bp-tab:not(.bp-ico):not(.bp-search)')) return null
  return el.closest('[role="tablist"], .tabbar, .st-nav, [data-pad-tabs], .bp-tabs')
}

function move(dir: Dir) {
  const list = candidates()
  if (!list.length) return
  const cur = currentFocus(list)
  if (cur instanceof HTMLInputElement && stepRange(cur, dir)) return
  if (cur instanceof HTMLSelectElement && stepSelect(cur, dir)) return
  // Першим фокусом краще вміст екрана, а не бічне меню.
  const content = contentOnly(list)
  const target = cur ? (pickNext(cur, list, dir) ?? cur) : pickInitial(content.length ? content : list)
  if (target) {
    if (target !== cur) playPadSound('move')
    focusEl(target)
    // Як у Steam: верхні розділи й вкладки відкриваються самим рухом хрестика, без A.
    if (cur && target !== cur) {
      const c = tabContainer(target)
      if (c && c === tabContainer(cur)) target.click()
    }
  }
}

function isTextField(el: Element | null): el is HTMLInputElement | HTMLTextAreaElement {
  return (el instanceof HTMLInputElement && TEXT_TYPES.includes(el.type)) || el instanceof HTMLTextAreaElement
}

function activate() {
  const el = document.activeElement as HTMLElement | null
  // Фокус ще не на елементі (початок, щойно відкритий діалог): спершу ставимо його, а не «клікаємо» у порожнечу.
  if (!el || el === document.body || !currentFocus(candidates())) { move('down'); return }
  if (el instanceof HTMLSelectElement && typeof el.showPicker === 'function') {
    try { el.showPicker(); return } catch { }
  }
  if (isTextField(el)) {
    if (!el.readOnly && !el.disabled) pad.oskTarget = el
    return
  }
  el.click()
}

function back() {
  if (pad.launchFx) { pad.launchFx = null; return }
  if (pad.oskTarget) { const el = pad.oskTarget; pad.oskTarget = null; el.focus({ preventScroll: true }); return }
  if (pad.helpOpen) { pad.helpOpen = false; return }
  const a = document.activeElement as HTMLElement | null
  const modal = scopeRoot() !== document
  if (!modal && handlers.back?.()) return
  const target = a ?? document.body
  target.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', code: 'Escape', bubbles: true, cancelable: true }))
}

// X — те саме, що правий клік по виділеному елементу.
function contextMenu() {
  const el = document.activeElement as HTMLElement | null
  if (!el || el === document.body) return
  // Свою дію для X елемент задає сам: data-pad-x="селектор кнопки всередині".
  const own = el.closest<HTMLElement>('[data-pad-x]')
  const ownTarget = own?.dataset.padX ? own.querySelector<HTMLElement>(own.dataset.padX) : null
  if (ownTarget) { ownTarget.click(); return }
  const r = el.getBoundingClientRect()
  el.dispatchEvent(new MouseEvent('contextmenu', {
    bubbles: true, cancelable: true, button: 2, clientX: r.left + r.width / 2, clientY: r.top + r.height / 2,
  }))
}

function visibleBox(el: HTMLElement): boolean {
  const r = el.getBoundingClientRect()
  return r.width > 2 && r.height > 2
}

// Рядки вкладок: ARIA-таби та самописні (.tabbar, меню розділів налаштувань, data-pad-tabs).
const TABLIST_SEL = '[role="tablist"], .tabbar, .st-nav, [data-pad-tabs]'
const TAB_SEL = '[role="tab"], .tab-btn, .st-nav-item, [data-pad-tab]'

function tabsOf(list: HTMLElement): HTMLElement[] {
  return Array.from(list.querySelectorAll<HTMLElement>(TAB_SEL))
    .filter(t => !(t as HTMLButtonElement).disabled && visibleBox(t))
}

// Рядок вкладок поточного екрана: той, що містить фокус, або найближчий над ним.
function findTablist(): HTMLElement | null {
  const root = scopeRoot()
  const lists = Array.from(root.querySelectorAll<HTMLElement>(TABLIST_SEL))
    .filter(l => visibleBox(l) && !l.closest(ZONE_SEL) && !l.closest('[inert],[aria-hidden="true"]') && tabsOf(l).length >= 2)
  if (!lists.length) return null
  const a = document.activeElement
  if (a) {
    const own = lists.find(l => l.contains(a))
    if (own) return own
    const above = lists.filter(l => l.compareDocumentPosition(a) & Node.DOCUMENT_POSITION_FOLLOWING)
    if (above.length) return above[above.length - 1]
  }
  return lists[0]
}

function switchTab(delta: 1 | -1): boolean {
  const list = findTablist()
  if (!list) return false
  const tabs = tabsOf(list)
  let i = tabs.findIndex(t => t.getAttribute('aria-selected') === 'true' || t.getAttribute('aria-current') === 'page' || t.classList.contains('active'))
  if (i < 0) i = 0
  const next = tabs[Math.min(tabs.length - 1, Math.max(0, i + delta))]
  if (next && next !== tabs[i]) { next.click(); focusEl(next); playPadSound('tab') }
  return true
}

function refocusSoon() {
  window.setTimeout(() => {
    const a = document.activeElement
    if (a && a !== document.body && a.isConnected && isVisible(a as HTMLElement) && !inZone(a)) return
    const list = contentOnly(candidates())
    const t = pickInitial(list.length ? list : candidates())
    if (t) focusEl(t)
  }, 260)
}

function switchSection(delta: 1 | -1) {
  if (!handlers.section) return
  playPadSound('section')
  handlers.section(delta)
  refocusSoon()
}

let lastContentFocus: HTMLElement | null = null

// Select: фокус між меню (бічна панель / верхня навігація) і вмістом екрана.
function toggleZone() {
  const zone = document.querySelector<HTMLElement>(ZONE_SEL)
  if (!zone || !visibleBox(zone)) return
  const a = document.activeElement as HTMLElement | null
  if (inZone(a)) {
    const t = lastContentFocus && lastContentFocus.isConnected && isVisible(lastContentFocus)
      ? lastContentFocus
      : pickInitial(contentOnly(candidates()))
    if (t) focusEl(t)
    return
  }
  const inside = candidates().filter(e => zone.contains(e))
  const t = inside.find(e => e.matches('.active, [aria-current="page"], [aria-selected="true"]')) ?? inside[0]
  if (t) focusEl(t)
}

function scrollParent(el: Element | null): HTMLElement {
  for (let n = el as HTMLElement | null; n && n !== document.body; n = n.parentElement) {
    const oy = getComputedStyle(n).overflowY
    if ((oy === 'auto' || oy === 'scroll') && n.scrollHeight > n.clientHeight) return n
  }
  const root = scopeRoot()
  const inner = root instanceof HTMLElement
    ? [...root.querySelectorAll<HTMLElement>('*')].find(n => {
        const oy = getComputedStyle(n).overflowY
        return (oy === 'auto' || oy === 'scroll') && n.scrollHeight > n.clientHeight
      })
    : document.querySelector<HTMLElement>('.content')
  return inner ?? document.scrollingElement as HTMLElement
}

// Що зараз у фокусі — від цього залежать підказки внизу екрана.
function updateContext() {
  const a = document.activeElement as HTMLElement | null
  let ctx: PadCtx = 'default'
  if (a instanceof HTMLInputElement && a.type === 'range') ctx = 'range'
  else if (a instanceof HTMLSelectElement) ctx = 'select'
  else if (isTextField(a)) ctx = 'text'
  const modal = scopeRoot() !== document
  const hasTabs = !modal && !!findTablist()
  const xEl = a?.closest<HTMLElement>('[data-pad-x]') ?? null
  const canMenu = !!xEl || (!!a && !!a.closest('[data-pack-id], [data-folder-id], [data-ctx]'))
  const xLabel = xEl?.dataset.padXLabel ?? ''
  if (pad.xLabel !== xLabel) pad.xLabel = xLabel
  if (pad.ctx !== ctx) pad.ctx = ctx
  if (pad.modal !== modal) pad.modal = modal
  if (pad.hasTabs !== hasTabs) pad.hasTabs = hasTabs
  if (pad.canMenu !== canMenu) pad.canMenu = canMenu
}

// Запускає навігацію; повертає функцію зупинки.
export function initControllerNav(): () => void {
  if (typeof window === 'undefined' || typeof navigator.getGamepads !== 'function') return () => {}

  const root = document.documentElement
  const held = new Map<string, { since: number; last: number }>()
  const prev: boolean[] = []
  let raf = 0
  let timer = 0
  let running = false
  let lastCtxAt = 0
  let startAt = 0
  let startUsed = true

  const setMode = (mode: 'pad' | 'mouse') => {
    if (root.dataset.input !== mode) root.dataset.input = mode
    const on = mode === 'pad'
    if (pad.active !== on) pad.active = on
  }
  let px = -1
  let py = -1
  // Браузер сам шле «фальшиві» mousemove після прокрутки — рахуємо лише справжній зсув миші.
  const onPointer = (e: PointerEvent) => {
    const moved = e.type === 'pointerdown' || Math.abs(e.clientX - px) > 2 || Math.abs(e.clientY - py) > 2
    px = e.clientX
    py = e.clientY
    if (moved) setMode('mouse')
  }
  const onKey = (e: KeyboardEvent) => { if (e.isTrusted) setMode('mouse') }
  const onFocusIn = (e: FocusEvent) => {
    const t = e.target as HTMLElement | null
    if (t && t !== document.body && !inZone(t) && !t.closest('[role="dialog"]')) lastContentFocus = t
    updateContext()
  }

  function repeat(key: string, down: boolean, now: number, fire: () => void) {
    if (!down) { held.delete(key); return }
    const h = held.get(key)
    if (!h) { held.set(key, { since: now, last: now }); fire(); return }
    if (now - h.since >= REPEAT_FIRST_MS && now - h.last >= REPEAT_MS) { h.last = now; fire() }
  }

  function press(btn: number) {
    setMode('pad')
    if (buttonHook?.(btn)) return
    switch (btn) {
      case BTN.A: playPadSound('select'); activate(); break
      case BTN.B: playPadSound('back'); back(); break
      case BTN.X: contextMenu(); break
      case BTN.Y: if (!pad.helpOpen && pad.modal === false) { playPadSound('open'); handlers.search?.() } break
      case BTN.GUIDE: handlers.toggleMode?.(); break
      case BTN.LB: if (!switchTab(-1)) switchSection(-1); break
      case BTN.RB: if (!switchTab(1)) switchSection(1); break
      case BTN.LT: switchSection(-1); break
      case BTN.RT: switchSection(1); break
      case BTN.SELECT: toggleZone(); break
    }
    updateContext()
  }

  function poll(now: number) {
    const pads = Array.from(navigator.getGamepads()).filter((p): p is Gamepad => !!p && p.connected)
    if (!pads.length) { running = false; pad.connected = false; setMode('mouse'); return }
    if (!pad.connected) pad.connected = true
    const kind = detectKind(pads[0].id)
    if (pad.kind !== kind) pad.kind = kind

    let up = false, down = false, left = false, right = false
    const now_: boolean[] = []
    let sx = 0, sy = 0
    for (const p of pads) {
      up ||= !!p.buttons[BTN.UP]?.pressed || (p.axes[1] ?? 0) < -STICK_ON
      down ||= !!p.buttons[BTN.DOWN]?.pressed || (p.axes[1] ?? 0) > STICK_ON
      left ||= !!p.buttons[BTN.LEFT]?.pressed || (p.axes[0] ?? 0) < -STICK_ON
      right ||= !!p.buttons[BTN.RIGHT]?.pressed || (p.axes[0] ?? 0) > STICK_ON
      for (let i = 0; i <= BTN.GUIDE; i++) now_[i] = !!now_[i] || !!p.buttons[i]?.pressed
      if (Math.abs(p.axes[3] ?? 0) > Math.abs(sy)) sy = p.axes[3] ?? 0
      if (Math.abs(p.axes[2] ?? 0) > Math.abs(sx)) sx = p.axes[2] ?? 0
    }
    const horiz = left || right
    const vert = up || down
    const dirs: [string, boolean, Dir][] = [
      ['up', up && !(horiz && !vert), 'up'],
      ['down', down && !(horiz && !vert), 'down'],
      ['left', left && !(vert && !horiz), 'left'],
      ['right', right && !(vert && !horiz), 'right'],
    ]
    for (const [key, isDown, dir] of dirs) {
      repeat(key, isDown, now, () => {
        setMode('pad')
        if (!buttonHook?.(dir === 'up' ? BTN.UP : dir === 'down' ? BTN.DOWN : dir === 'left' ? BTN.LEFT : BTN.RIGHT)) move(dir)
        updateContext()
      })
    }
    for (let i = 0; i <= BTN.START; i++) {
      if (i === BTN.START) continue
      if (now_[i] && !prev[i]) press(i)
    }
    if (now_[BTN.GUIDE] && !prev[BTN.GUIDE]) press(BTN.GUIDE)
    // Start: короткий дотик — довідка, утримання — режим для контролера.
    if (now_[BTN.START] && !prev[BTN.START]) { startAt = now; startUsed = false; setMode('pad') }
    if (now_[BTN.START] && !startUsed && now - startAt >= START_HOLD_MS) {
      startUsed = true
      if (!buttonHook?.(BTN.START)) handlers.toggleMode?.()
    }
    if (!now_[BTN.START] && prev[BTN.START] && !startUsed) {
      if (!buttonHook?.(BTN.START)) { playPadSound('open'); pad.helpOpen = !pad.helpOpen }
      updateContext()
    }
    for (let i = 0; i <= BTN.GUIDE; i++) prev[i] = !!now_[i]
    if (Math.abs(sy) > SCROLL_DEAD || Math.abs(sx) > SCROLL_DEAD) {
      setMode('pad')
      const el = scrollParent(document.activeElement)
      el.scrollBy({ top: Math.abs(sy) > SCROLL_DEAD ? sy * SCROLL_SPEED : 0, left: Math.abs(sx) > SCROLL_DEAD ? sx * SCROLL_SPEED : 0 })
    }
    if (now - lastCtxAt > 300) { lastCtxAt = now; updateContext() }
  }

  function frame(now: number) {
    if (!running) return
    if (windowActive.active && !document.hidden) {
      poll(now)
      if (running) raf = requestAnimationFrame(frame)
    } else {
      held.clear()
      timer = window.setTimeout(() => { if (running) raf = requestAnimationFrame(frame) }, 400)
    }
  }

  function start() {
    if (running) return
    running = true
    pad.connected = true
    raf = requestAnimationFrame(frame)
  }

  const onConnect = () => start()
  window.addEventListener('gamepadconnected', onConnect)
  window.addEventListener('pointermove', onPointer, { passive: true })
  window.addEventListener('pointerdown', onPointer, { passive: true })
  window.addEventListener('keydown', onKey, true)
  window.addEventListener('focusin', onFocusIn, true)
  if (Array.from(navigator.getGamepads()).some(p => p?.connected)) start()

  return () => {
    running = false
    cancelAnimationFrame(raf)
    window.clearTimeout(timer)
    window.removeEventListener('gamepadconnected', onConnect)
    window.removeEventListener('pointermove', onPointer)
    window.removeEventListener('pointerdown', onPointer)
    window.removeEventListener('keydown', onKey, true)
    window.removeEventListener('focusin', onFocusIn, true)
    delete root.dataset.input
    pad.active = false
    pad.connected = false
  }
}
