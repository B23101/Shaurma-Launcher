/** Велетень: визирає з-за краю вікна й пальцем дотягується до кнопки. Тут рахується, де він стане; координати — пікселі вікна, y вниз. */

export interface Lurk {
  /** Плече руки, якою тицяє, і куди дивиться його маківка: кут за годинниковою від вертикалі. */
  x: number; y: number; lean: number
  /** Права рука на екрані ліворуч (−1), ліва — праворуч (1), і наскільки вона відведена від тіла. */
  arm: -1 | 1; raise: number
  /** Пікселів на одиницю моделі. */
  unit: number
  /** Напрям із-за краю всередину вікна й напрям тицяння. */
  inward: [number, number]; poke: [number, number]
  head: { x: number; y: number }
}

const REACH = 0.73 // від плеча до кінчика руки
export const SHOULDER = { x: 0.375, y: 1.5 } // плече від середини підошов
const EDGES: { n: [number, number]; lean: number; deep: number }[] = [
  { n: [1, 0], lean: 0.45, deep: 0.3 },
  { n: [-1, 0], lean: -0.45, deep: 0.3 },
  { n: [0, -1], lean: 0, deep: 0.3 },
  { n: [0, 1], lean: Math.PI, deep: 0.3 },
]

/** Усі способи дотягтися до точки (x, y) з-за країв вікна W×H. */
export function lurks(x: number, y: number, W: number, H: number): Lurk[] {
  const unit = Math.min(H * 0.62, W * 0.5), L = REACH * unit, out: Lurk[] = []
  for (const { n, lean, deep } of EDGES) {
    const across = n[0] !== 0
    // Відстань від краю до кнопки; плече стоїть трохи в глибині вікна, а за потреби висувається далі.
    const far = n[0] > 0 ? x : n[0] < 0 ? W - x : n[1] < 0 ? H - y : y
    const depth = Math.max(deep * unit, far - L * 0.97)
    if (depth > unit * 0.65) continue
    const side = Math.sqrt(Math.max(0, L * L - (far - depth) ** 2))
    for (const s of [-1, 1]) {
      const sx = across ? (n[0] > 0 ? depth : W - depth) : x + s * side
      const sy = across ? y + s * side : n[1] < 0 ? H - depth : depth
      const dx = x - sx, dy = y - sy, c = Math.cos(-lean), k = Math.sin(-lean)
      const lx = dx * c - dy * k, ly = dx * k + dy * c // напрям руки, якби він стояв рівно
      const arm = lx < 0 ? -1 : 1, raise = Math.atan2(Math.abs(lx), ly)
      const place = (ax: number, ay: number) => ({ x: sx + (ax * Math.cos(lean) - ay * Math.sin(lean)) * unit, y: sy + (ax * Math.sin(lean) + ay * Math.cos(lean)) * unit })
      const head = place(-arm * SHOULDER.x, -0.25), feet = [-0.25, 0.25].map((side) => place(side - arm * SHOULDER.x, SHOULDER.y))
      const cut = feet.every((f) => f.x < 0 || f.x > W || f.y > H || f.y < 0) // ноги лишаються за краєм
      const seen = head.x > -unit * 0.15 && head.x < W + unit * 0.15 && head.y > -unit * 0.05 && head.y < H + unit * 0.05
      if (!cut || !seen || Math.hypot(head.x - x, head.y - y) < unit * 0.42) continue
      out.push({ x: sx, y: sy, lean, arm, raise, unit, inward: n, poke: [dx / L, dy / L], head })
    }
  }
  return out
}

/** Видимі кнопки, які не накриті іншим: у таку можна тицьнути. */
export function buttons(): HTMLElement[] {
  return [...document.querySelectorAll<HTMLElement>('.sidebar .nav-item, .sidebar .sb-pack, .work .content button, .work .content .inst-tile')].filter(open)
}
export function open(el: HTMLElement): boolean {
  const r = el.getBoundingClientRect()
  if (r.width < 22 || r.height < 18 || r.bottom < 0 || r.top > innerHeight) return false
  const top = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2)
  return !!top && el.contains(top)
}
