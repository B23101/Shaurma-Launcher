/** Стан тіла: зсув від свого місця (y вниз, 0 — підлога), кут, стиснення; origin — навколо чого повертати, типово середина низу; pivot — точка, до якої тіло сплющується; head — маківка, left і up — підошви на своєму місці від середини низу. Усе в пікселях. */
export interface TossView { x: number; y: number; angle: number; squash: number; origin?: string; pivot?: { x: number; y: number }; head?: { x: number; y: number; left: number; up: number } }

export interface TossOptions {
  /** Елемент, у межах якого можна кидати: він же ловить натискання. */
  area: HTMLElement
  /** Блок талісмана на своєму місці. */
  body: HTMLElement
  /** Ширина самої фігури відносно висоти блока. */
  girth: () => number
  ondraw: (v: TossView) => void
  /** held — у руці, fall — летить, dizzy — лежить, null — знову сам по собі. */
  onact: (act: 'held' | 'fall' | 'dizzy' | null) => void
}

/** Натискання тут належить сторінці, а не талісману. */
export const BUSY = 'button, a, input, select, textarea, label, [role="button"], [role="tab"], [role="switch"], .tile-grid > *'
const GRAVITY = 3200
const HARD = 900 // швидкість удару, після якої не встояти на ногах

/** Дає схопити картинку чи модель, понести й кинути: він падає, підскакує, розплющується, лежить і підводиться. */
export function tossable(o: TossOptions): () => void {
  let x = 0, y = 0, vx = 0, vy = 0
  let angle = 0, spin = 0
  let squash = 0, squashV = 0 // більше нуля — нижчий і ширший
  let phase: 'rest' | 'held' | 'air' | 'down' | 'up' = 'rest'
  let wait = 0, hard = false, lie = 0
  let grip = { x: 0, y: 0 }, hand = { x: 0, y: 0, vx: 0, vy: 0 }, moved = false
  let raf = 0, last = 0, hovering = false

  // Точка опори — низ посередині, у тих самих пікселях, що й зсув.
  const layout = () => {
    const a = o.area.getBoundingClientRect(), k = a.width / (o.area.offsetWidth || a.width) || 1
    const w = o.body.offsetWidth, h = o.body.offsetHeight
    return { k, w, h, x0: o.body.offsetLeft + w / 2, y0: o.body.offsetTop + h, W: o.area.clientWidth, H: o.area.clientHeight, ax: a.left, ay: a.top }
  }
  const at = (e: PointerEvent) => { const l = layout(); return { x: (e.clientX - l.ax) / l.k, y: (e.clientY - l.ay) / l.k, l } }
  const turn = (px: number, py: number, a: number) => ({ x: px * Math.cos(a) - py * Math.sin(a), y: px * Math.sin(a) + py * Math.cos(a) })

  function over(e: PointerEvent): boolean {
    if ((e.target as Element | null)?.closest?.(BUSY)) return false
    const p = at(e)
    const d = turn(p.x - p.l.x0 - x, p.y - p.l.y0 - y, -angle)
    return Math.abs(d.x) < (p.l.h * o.girth()) / 2 && d.y < 4 && d.y > -p.l.h
  }

  function down(e: PointerEvent) {
    if (e.button !== 0 || !e.isPrimary || phase === 'held' || !over(e)) return
    e.preventDefault()
    const p = at(e)
    grip = turn(p.x - p.l.x0 - x, p.y - p.l.y0 - y, -angle)
    hand = { x: p.x, y: p.y, vx: 0, vy: 0 }
    moved = false
    phase = 'held'
    o.area.style.cursor = 'grabbing'
    window.addEventListener('pointermove', carry)
    window.addEventListener('pointerup', drop)
    window.addEventListener('pointercancel', drop)
    start()
  }
  let seen = 0
  function carry(e: PointerEvent) {
    const p = at(e), now = performance.now(), dt = Math.max((now - seen) / 1000, 0.004)
    if (!moved && Math.hypot(p.x - hand.x, p.y - hand.y) < 4) return
    if (!moved) { moved = true; o.onact('held') }
    else {
      const k = Math.min(dt * 14, 1)
      hand.vx += ((p.x - hand.x) / dt - hand.vx) * k
      hand.vy += ((p.y - hand.y) / dt - hand.vy) * k
    }
    seen = now
    hand.x = p.x; hand.y = p.y
  }
  function drop() {
    unhand()
    o.area.style.cursor = ''
    hovering = false
    if (!moved) { // просто натиснули: підскочив із несподіванки
      phase = 'air'; hard = false; vx = 0; vy = -520; squashV = -5
      o.onact('fall')
      return
    }
    // Рука завмерла перед тим, як відпустити, — це не кидок.
    const fresh = performance.now() - seen < 90
    const cap = (v: number) => Math.max(-2600, Math.min(2600, v))
    vx = fresh ? cap(hand.vx) : 0; vy = fresh ? cap(hand.vy) : 0
    spin += vx * 0.004
    hard = false
    phase = 'air'
    o.onact('fall')
  }
  function unhand() {
    window.removeEventListener('pointermove', carry)
    window.removeEventListener('pointerup', drop)
    window.removeEventListener('pointercancel', drop)
  }
  function hover(e: PointerEvent) {
    if (phase === 'held') return
    const h = over(e)
    if (h !== hovering) { hovering = h; o.area.style.cursor = h ? 'grab' : '' }
  }

  function step(dt: number) {
    const l = layout()
    const half = Math.min((l.h * o.girth()) / 2, l.W / 2)
    // Межі рахуються за всім тілом: лежачи чи сторч головою воно теж не вилазить за край.
    const bounds = () => {
      const c = Math.cos(angle), n = Math.sin(angle)
      const mid = l.x0 + (n * l.h) / 2, reach = Math.min(Math.abs(n) * (l.h / 2) + Math.abs(c) * half, l.W / 2)
      return { left: reach - mid, right: l.W - reach - mid, floor: l.H - l.y0 - ((Math.abs(c) - c) * l.h) / 2 - Math.abs(n) * half * 0.45 }
    }
    // На підлозі тіло повертається навколо своєї середини: лягає й підводиться там, де впало.
    const lean = (d: number) => { x += ((Math.sin(angle) - Math.sin(angle + d)) * l.h) / 2; angle += d }
    if (phase === 'held') {
      if (moved) {
        // Висить на руці й відстає від неї, як маятник.
        const want = Math.max(-1.1, Math.min(1.1, -hand.vx * 0.0011))
        spin += (want - angle) * 90 * dt
        spin *= Math.exp(-5 * dt)
        angle += spin * dt
        hand.vx *= Math.exp(-6 * dt); hand.vy *= Math.exp(-6 * dt)
        const g = turn(grip.x, grip.y, angle)
        x = hand.x - l.x0 - g.x
        y = Math.min(hand.y - l.y0 - g.y, bounds().floor)
      }
    } else if (phase === 'air') {
      vy += GRAVITY * dt
      x += vx * dt; y += vy * dt
      angle += spin * dt
      const { left, right, floor } = bounds()
      if (x < left || x > right) {
        x = Math.max(left, Math.min(right, x))
        spin = -spin * 0.6 + vx * 0.003
        vx *= -0.55
      }
      if (y < l.h * 0.4 - l.y0 && vy < 0) vy *= -0.3 // стеля
      if (y >= floor) {
        y = floor
        const hit = vy
        if (hit > HARD || Math.abs(Math.sin(angle)) > 0.6) hard = true
        squashV += Math.min(hit / 130, 14)
        if (hit > 420) { vy = -hit * 0.36; vx *= 0.6; spin *= 0.5 }
        else {
          vy = 0
          lie = hard ? (Math.sin(angle) < 0 || (Math.sin(angle) === 0 && vx < 0) ? -1 : 1) * (Math.PI / 2) : 0
          angle = Math.atan2(Math.sin(angle), Math.cos(angle))
          phase = 'down'; wait = hard ? 1.1 : 0.12
          o.onact(hard ? 'dizzy' : null)
        }
      }
    } else if (phase === 'down') {
      vx *= Math.exp(-9 * dt)
      lean((lie - angle) * Math.min(dt * 16, 1))
      const b = bounds()
      x = Math.max(b.left, Math.min(b.right, x + vx * dt))
      y = b.floor
      wait -= dt
      if (wait <= 0) { phase = 'up'; if (hard) { vy = -620; squashV = -6 } }
    } else if (phase === 'up') {
      vy += GRAVITY * dt
      lean(-angle * Math.min(dt * 12, 1))
      const { left, right, floor } = bounds()
      x = Math.max(left, Math.min(right, x))
      y = Math.min(y + vy * dt, floor)
      if (y >= floor && Math.abs(angle) < 0.01 && Math.abs(squash) < 0.01 && Math.abs(squashV) < 0.1) {
        phase = 'rest'; angle = squash = squashV = 0
      } else if (y >= floor && vy > 200) { squashV += 4; vy = 0; hard = false; o.onact(null) }
      else if (y >= floor) vy = 0
    }
    squashV += (-squash * 420 - squashV * 13) * dt
    squash = Math.max(-0.3, Math.min(0.5, squash + squashV * dt))
  }

  function frame(now: number) {
    raf = 0
    // Дрібні кроки: швидкий кидок не пролітає крізь стіну навіть після затримки кадру.
    let left = Math.min((now - last) / 1000, 0.05)
    last = now
    while (left > 0) { step(Math.min(left, 1 / 120)); left -= 1 / 120 }
    o.ondraw({ x, y, angle, squash })
    if (phase !== 'rest') raf = requestAnimationFrame(frame)
  }
  function start() { if (!raf) { last = performance.now(); raf = requestAnimationFrame(frame) } }

  o.area.addEventListener('pointerdown', down)
  o.area.addEventListener('pointermove', hover, { passive: true })
  return () => {
    unhand()
    cancelAnimationFrame(raf)
    o.area.removeEventListener('pointerdown', down)
    o.area.removeEventListener('pointermove', hover)
    o.area.style.cursor = ''
  }
}
