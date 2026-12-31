/**
 * Шлях по самому інтерфейсу: персонаж бігає верхами кнопок і карток, перестрибує між збірками бічної панелі й лізе по стінах.
 * Координати — пікселі зони, y вниз; відстані й ціна кроків — в одиницях моделі (зріст — 2).
 */

/** Місце, де можна опинитися. Прив'язане до елемента, тож після прокрутки його видно на новому місці. */
export interface Spot {
  /** Поверхня: верх елемента, стіна або підлога. Між точками однієї поверхні йдуть чи лізуть, між різними — стрибають. */
  ledge: number
  kind: 'floor' | 'top' | 'wall' | 'hang'
  x: number
  y: number
  el?: HTMLElement
  /** Зсув від лівого верхнього кута елемента. */
  dx: number
  dy: number
  /** З якого боку від персонажа стіна. */
  side?: -1 | 1
}
export interface Move { how: 'run' | 'climb' | 'hop'; to: Spot }
interface Place { x: number; y: number; floor: number; unit: number }

const UP = 2.3, DOWN = 5, FAR = 3.2 // найвищий, найглибший і найдовший стрибок
const HEAD = 2.15 // стільки місця треба над ногами
const ARM = 2.05 // від підошов до піднятих долонь
const MOST = 420 // точок у пошуку

const PANEL = '.sidebar :is(.nav-item, .sb-create, .pack-switch, .sb-pack, .sf-row, .sidebar-footer)'
const PAGE = ':is(button, input, article, li, [class*="card"], [class*="tile"], [class*="row"], [class*="hero"], [class*="tabbar"], [class*="panel"])'

/** Переводить екранні пікселі в пікселі зони. */
export function ruler(area: HTMLElement) {
  const a = area.getBoundingClientRect(), k = a.width / (area.offsetWidth || a.width) || 1
  return (el: Element) => {
    const r = el.getBoundingClientRect()
    return { left: (r.left - a.left) / k, right: (r.right - a.left) / k, top: (r.top - a.top) / k, bottom: (r.bottom - a.top) / k, width: r.width / k, height: r.height / k }
  }
}

/** Де точка зараз; null — її елемент зник. */
export function where(area: HTMLElement, s: Spot): { x: number; y: number } | null {
  if (!s.el) return { x: s.x, y: s.y }
  if (!s.el.isConnected || !s.el.getClientRects().length) return null
  const r = ruler(area)(s.el)
  return { x: r.left + s.dx, y: r.top + s.dy }
}

/** Чи видно верхній край елемента: він не прокручений за межі списку й нічим не накритий. */
function bare(el: HTMLElement): boolean {
  const r = el.getBoundingClientRect(), top = document.elementFromPoint(r.left + r.width / 2, r.top + 3)
  return !!top && (el.contains(top) || top.contains(el))
}
/** Чи має елемент видиме тло або рамку: по невидимих обгортках не ходять. */
function solid(el: HTMLElement): boolean {
  const c = getComputedStyle(el)
  return c.opacity !== '0' && (c.backgroundImage !== 'none' || !/^(?:transparent|rgba\(.*, 0\))$/.test(c.backgroundColor) || (parseFloat(c.borderTopWidth) > 0 && !/, 0\)$/.test(c.borderTopColor)))
}

/** Усі місця, де зараз можна стати чи вчепитися. */
export function survey(area: HTMLElement, unit: number, floor: number): Spot[] {
  const measure = ruler(area), spots: Spot[] = []
  const sky = -measure(document.documentElement).top // стільки від верху вікна до верху зони
  const roof = HEAD * unit - sky, W = area.clientWidth
  let ledge = 1
  const span = (kind: Spot['kind'], el: HTMLElement | undefined, left: number, right: number, y: number) => {
    const w = right - left, inset = Math.min(0.35 * unit, w / 2), n = Math.max(1, Math.round((w - inset * 2) / (1.5 * unit)))
    const r = el && measure(el)
    for (let i = 0; i <= n; i++) {
      const x = n && w > unit * 0.8 ? left + inset + ((w - inset * 2) * i) / n : left + w / 2
      spots.push({ ledge, kind, el, x, y, dx: x - (r?.left ?? 0), dy: y - (r?.top ?? 0) })
      if (w <= unit * 0.8) break
    }
    ledge++
  }
  const wall = (el: HTMLElement, x: number, side: -1 | 1, top: number, bottom: number) => {
    const r = measure(el)
    for (let y = bottom; y >= top; y -= unit * 0.9) spots.push({ ledge, kind: 'wall', el, side, x, y, dx: x - r.left, dy: y - r.top })
    ledge++
  }
  span('floor', undefined, 0, W, floor)

  const panel = document.querySelector<HTMLElement>('.sidebar')
  if (panel?.offsetParent) wall(panel, measure(panel).right + unit * 0.3, -1, roof, floor)
  const page = [...area.querySelectorAll<HTMLElement>(`.content ${PAGE}`)].slice(0, 900)
  for (const el of [...document.querySelectorAll<HTMLElement>(PANEL), ...page]) {
    if (spots.length > MOST) break
    const r = measure(el)
    if (r.width < unit * 0.5 || r.height < 14 || r.top < roof - unit * 3 || r.top > floor - unit * 0.35) continue
    const inside = !!area.contains(el)
    if (inside && (r.left < -1 || r.right > W + 1)) continue
    if (!bare(el) || (inside && !solid(el))) continue
    if (r.top >= roof) span('top', el, r.left, r.right, r.top)
    // Бік високої картки — теж стіна.
    if (inside && r.height > unit * 1.8) {
      const top = Math.max(roof, r.top + unit * 0.8), bottom = Math.min(floor, r.bottom)
      if (r.left > unit * 0.7) wall(el, r.left - unit * 0.3, 1, top, bottom)
      if (r.right < W - unit * 0.7) wall(el, r.right + unit * 0.3, -1, top, bottom)
    }
  }
  return spots
}

/** Де стати, щоб торкнутися елемента: зверху на ньому, а під самим верхом вікна — повиснути на його нижньому краю. */
export function aim(area: HTMLElement, el: HTMLElement, unit: number): Spot {
  const measure = ruler(area), r = measure(el), dx = Math.min(r.width / 2, 160)
  const hang = r.top - measure(document.documentElement).top < HEAD * unit
  const y = hang ? r.bottom + (ARM - 0.15) * unit : r.top
  return { ledge: -1, kind: hang ? 'hang' : 'top', el, x: r.left + dx, y, dx, dy: y - r.top }
}

/** Ціна кроку між двома точками; 0 — так не дістатися. */
function price(a: Spot, b: Spot, unit: number, taste: (ledge: number) => number): number {
  const dx = Math.abs(a.x - b.x) / unit, up = (a.y - b.y) / unit, d = Math.hypot(dx, up)
  if (a.ledge === b.ledge) return a.kind === 'wall' ? (d < 1.1 ? d * 1.3 : 0) : d < 1.9 || a.kind === 'floor' ? d * (a.kind === 'floor' ? 1.5 : 0.8) + 0.01 : 0
  if (up > UP || up < -DOWN || dx > (up > 1 ? 2.4 : FAR)) return 0
  return (0.7 + d * 0.8) * taste(b.ledge)
}

/** Найдешевший шлях від from до goal; null — дістатися нема як. */
export function route(from: Place, goal: Spot, spots: Spot[], taste: (ledge: number) => number = () => 1): { moves: Move[]; cost: number } | null {
  const start: Spot = { ledge: 0, kind: 'top', x: from.x, y: from.y, dx: 0, dy: 0 }
  // Стоячи на поверхні, перший крок роблять нею ж, а не стрибком на те саме місце.
  const under = spots.filter((s) => s.kind !== 'wall' && Math.abs(s.y - from.y) < 3).sort((a, b) => Math.abs(a.x - from.x) - Math.abs(b.x - from.x))[0]
  if (under && Math.abs(under.x - from.x) < 2 * from.unit) { start.ledge = under.ledge; start.kind = under.kind }
  const own = goal.kind === 'top' ? spots.find((s) => s.kind === 'top' && s.el === goal.el)?.ledge : undefined
  const end = own === undefined ? goal : { ...goal, ledge: own }
  const all = [start, ...spots, end], last = all.length - 1
  const cost = all.map(() => Infinity), prev = all.map(() => -1), done = all.map(() => false)
  cost[0] = 0
  for (;;) {
    let i = -1
    for (let j = 0; j <= last; j++) if (!done[j] && cost[j] < Infinity && (i < 0 || cost[j] < cost[i])) i = j
    if (i < 0) return null
    if (i === last) break
    done[i] = true
    for (let j = 1; j <= last; j++) {
      if (done[j]) continue
      const p = price(all[i], all[j], from.unit, taste)
      if (p && cost[i] + p < cost[j]) { cost[j] = cost[i] + p; prev[j] = i }
    }
  }
  const moves: Move[] = []
  for (let i = last; prev[i] >= 0; i = prev[i]) {
    const a = all[prev[i]], b = all[i]
    const how = a.ledge !== b.ledge ? 'hop' : a.kind === 'wall' ? 'climb' : 'run'
    // Кілька кроків тією самою поверхнею — один рух.
    if (how !== 'hop' && moves[0]?.how === how) continue
    moves.unshift({ how, to: b })
  }
  return { moves, cost: cost[last] }
}

/** Шлях до елемента. З підлоги він часто веде через збірки бічної панелі, а щоразу трохи інший. */
export function plan(area: HTMLElement, el: HTMLElement, from: Place, rnd: () => number = Math.random): { moves: Move[]; cost: number } | null {
  const spots = survey(area, from.unit, from.floor), goal = aim(area, el, from.unit)
  const mood = new Map<number, number>()
  const taste = (l: number) => { if (!mood.has(l)) mood.set(l, 0.75 + 0.5 * rnd()); return mood.get(l)! }
  const straight = route(from, goal, spots, taste)
  if (from.y < from.floor - 3 || goal.x < 0 || (from.floor - goal.y) / from.unit < 2 || rnd() > 0.7) return straight
  const packs = spots.filter((s) => s.kind === 'top' && s.el?.matches('.sb-pack, .sf-row'))
  if (!packs.length) return straight
  const via = packs.reduce((m, s) => (Math.abs(s.y - goal.y) < Math.abs(m.y - goal.y) ? s : m))
  const first = route(from, via, spots, taste)
  const then = first && route({ ...from, x: via.x, y: via.y }, goal, spots, taste)
  if (!first || !then || first.cost + then.cost > Math.max(26, (straight?.cost ?? 0) * 2.5)) return straight
  return { moves: [...first.moves, ...then.moves], cost: first.cost + then.cost }
}
