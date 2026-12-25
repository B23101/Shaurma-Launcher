import { Ragdoll, type Limbs, type Part } from './ragdoll'
import { BUSY, type TossView } from './toss'

/** Де на екрані стоїть фігура: пікселів на одиницю моделі, зсув підошов від середини низу блока, поворот. */
export interface Stance { unit: number; x: number; up: number; yaw: number }

export interface TumbleOptions {
  /** Елемент, у межах якого тіло падає: він же ловить натискання. */
  area: HTMLElement
  /** Блок талісмана на своєму місці. */
  body: HTMLElement
  mirror: () => boolean
  stance: () => Stance | null
  ondraw: (v: TossView) => void
  /** Згин суглобів, поки тілом керує фізика; null — персонаж знову рухається сам. */
  onlimbs: (limbs: Limbs | null) => void
  /** Ударили клацанням. */
  onpoke: () => void
  /** Сильно вдарився об стіну чи підлогу. */
  onhit: () => void
  /** Після сильного удару в нього крутяться зірочки. */
  ondazed: (on: boolean) => void
}

export interface Tumbler {
  /** Стоїть на ногах і ніким не зайнятий. */
  free(): boolean
  /** Іде до точки (пікселі від лівого краю зони); false — дорогою його схопили чи вдарили. pace — одиниць за секунду, beyond — можна вийти за край. */
  walk(to: number, how?: { pace?: number; beyond?: boolean }): Promise<boolean>
  /** Ставить його в точку без руху, зокрема за краєм зони. */
  place(to: number): void
  /** Де зараз його ноги, у пікселях зони. */
  at(): { x: number; y: number; home: number; unit: number } | null
  dispose(): void
}

const RISE = 0.75 // секунд, щоб підвестися
const PACE = 1.5 // швидкість ходи, одиниць за секунду
const HARD = 5 // удар, після якого лежить довше, одиниць за секунду
const ease = (k: number) => k * k * (3 - 2 * k)
// Проскакує стійку й пружно повертається.
const spring = (k: number) => 1 + 2.6 * (k - 1) ** 3 + 1.6 * (k - 1) ** 2

/** Персонажа можна схопити за будь-яку частину тіла, кинути чи вдарити клацанням. Від удару він сахається, а кинутий падає як тіло із суглобами й потім встає. */
export function tumbler(o: TumbleOptions): Tumbler {
  let x = 0, y = 0 // зсув ніг від свого місця, пікселі
  let doll: Ragdoll | null = null
  let st: Stance = { unit: 1, x: 0, up: 0, yaw: 0 }
  let rise: { t: number; x: number; a: number; limbs: Limbs } | null = null
  let stroll: { to: number; pace: number; done: (ok: boolean) => void } | null = null
  let held = false, moved = false, lying = 0, hurt = false
  let from = { x: 0, y: 0 }
  let raf = 0, last = 0, hovering = false
  let squash = 0, squashV = 0 // більше нуля — нижчий і ширший
  let clock = 0, stamina = 0, steady = 0 // час зусиль, скільки ще балансуватиме, скільки вже стоїть рівно
  let recoil = 0 // відсахнувся від удару, пікселів за секунду
  let dazed = 0 // секунд до кінця запаморочення

  const place = () => {
    const a = o.area.getBoundingClientRect(), k = a.width / (o.area.offsetWidth || a.width) || 1
    return { k, ax: a.left, ay: a.top, W: o.area.clientWidth, H: o.area.clientHeight, x0: o.body.offsetLeft + o.body.offsetWidth / 2 + st.x, y0: o.body.offsetTop + o.body.offsetHeight - st.up }
  }
  // Точка курсора в одиницях моделі від місця, де персонаж стоїть за налаштуваннями.
  const point = (e: PointerEvent) => { const p = place(); return { x: ((e.clientX - p.ax) / p.k - p.x0) / st.unit, y: ((e.clientY - p.ay) / p.k - p.y0) / st.unit } }
  const room = () => { const p = place(); return { left: -p.x0 / st.unit, right: (p.W - p.x0) / st.unit, top: Math.min(-p.y0 / st.unit, -2.4), floor: Math.max(0, (p.H - p.y0 - st.up) / st.unit) } }

  function refresh(): boolean {
    if (doll) return true
    const s = o.stance()
    if (s) st = s
    return !!s && s.unit > 0
  }
  function ragdoll(): Ragdoll {
    if (!doll) {
      doll = new Ragdoll(x / st.unit, y / st.unit, st.yaw, o.mirror(), room())
      stop(false)
    }
    rise = null; lying = 0; recoil = 0
    return doll
  }
  function stop(ok: boolean) { const s = stroll; stroll = null; s?.done(ok) }

  function reach(e: PointerEvent) {
    if ((e.target as Element | null)?.closest?.(BUSY) || !refresh()) return null
    const p = point(e)
    if (Math.hypot(p.x - x / st.unit, p.y - y / st.unit) > 3.2 && !doll) return null
    const d = doll ?? new Ragdoll(x / st.unit, y / st.unit, st.yaw, o.mirror(), room())
    return d.pick(p.x, p.y) ? p : null
  }

  function down(e: PointerEvent) {
    if (e.defaultPrevented || e.button !== 0 || !e.isPrimary || held) return
    const p = reach(e)
    if (!p) return
    e.preventDefault()
    from = p; held = true; moved = false
    o.area.style.cursor = 'grabbing'
    window.addEventListener('pointermove', carry)
    window.addEventListener('pointerup', drop)
    window.addEventListener('pointercancel', drop)
  }
  function carry(e: PointerEvent) {
    const p = point(e)
    if (!moved) {
      if (Math.hypot(p.x - from.x, p.y - from.y) * st.unit < 4) return
      moved = true
      stamina = 1.6
      const d = ragdoll(), s = d.pick(from.x, from.y, 0.4) ?? d.torso
      d.impact = 0; hurt = false
      d.grab(s, from.x, from.y)
      start()
    }
    doll?.drag(p.x, p.y)
  }
  function drop() {
    unhand()
    held = hovering = false
    o.area.style.cursor = ''
    if (moved && doll) {
      const d = doll
      d.release()
      // Рівно на ноги з руки майже не ставлять.
      d.torso.w += (Math.random() - 0.5) * 1.2
    } else {
      // Удар відкидає від руки; того, хто лежить, ще й підкидає.
      const off = from.x - (doll ? doll.torso.x : x / st.unit), side = Math.abs(off) > 0.05 ? -Math.sign(off) : Math.random() < 0.5 ? -1 : 1
      if (doll && !rise) doll.push(doll.pick(from.x, from.y, 0.4) ?? doll.torso, from.x, from.y, side * 200, -220)
      else if (!doll) { stop(false); recoil = side * 1.6 * st.unit }
      squashV += 6
      o.onpoke()
    }
    start()
  }
  function unhand() {
    window.removeEventListener('pointermove', carry)
    window.removeEventListener('pointerup', drop)
    window.removeEventListener('pointercancel', drop)
  }
  function hover(e: PointerEvent) {
    if (held) return
    const h = !!reach(e)
    if (h !== hovering) { hovering = h; o.area.style.cursor = h ? 'grab' : '' }
  }

  // У руці пручається, у польоті махає руками й вирівнюється, на ногах ловить рівновагу. Після сильного удару обм'якає.
  function struggle(d: Ragdoll, dt: number) {
    clock += dt
    const s = (rate: number, phase = 0) => Math.sin(clock * rate + phase)
    const t = d.torso, a = Math.atan2(Math.sin(t.a), Math.cos(t.a))
    if (held) {
      // Поривається ривками: побрикався, перепочив і знову.
      const power = clock % 2.2 < 1.4 ? 1 : 0.15
      d.effort = { bend: { ra: 1.3 + 0.8 * s(17), la: -1.3 + 0.8 * s(15, 1), rl: 0.8 * s(14), ll: -0.8 * s(14), head: 0.35 * s(9) }, power, upright: 0 }
    } else if (hurt) d.effort = null
    else if (!d.touching) d.effort = { bend: { ra: 1.6 + 0.6 * s(20), la: -1.6 + 0.6 * s(20, 2), rl: 0.35, ll: -0.35, head: 0 }, power: 0.6, upright: 0.12 }
    else if (d.footing && Math.abs(a) < 1 && stamina > 0) {
      stamina -= dt
      // Нога ступає туди, куди несе тіло, руки крутяться для противаги.
      const step = Math.max(-0.7, Math.min(0.7, -0.3 * t.vx)) - a
      const swing = Math.min(1, Math.abs(a) * 2 + Math.abs(t.vx) * 0.4)
      d.effort = { bend: { ra: 0.2 + swing * (1.2 + 0.8 * s(18)), la: -0.2 - swing * (1.2 + 0.8 * s(18, 1.5)), rl: step + 0.16, ll: step - 0.16, head: -a * 0.6 }, power: 1, upright: Math.min(1, stamina + 0.3) }
    } else d.effort = null
    steady = d.effort?.upright && d.footing && !held && Math.abs(a) < 0.22 && Math.abs(t.w) < 1 && Math.hypot(t.vx, t.vy) < 0.6 ? steady + dt : 0
  }

  function daze(seconds: number) {
    if (dazed <= 0) o.ondazed(true)
    dazed = Math.max(dazed, seconds)
  }

  function step(dt: number) {
    if (dazed > 0 && (dazed -= dt) <= 0) o.ondazed(false)
    // У польоті тіло витягується, від удару об підлогу плющиться й тремтить, як желе.
    const stretch = doll && !rise ? -Math.min(Math.abs(doll.torso.vy) * 0.018, 0.16) : 0
    for (let left = dt; left > 0; left -= 1 / 240) {
      const h = Math.min(left, 1 / 240)
      squashV += ((stretch - squash) * 380 - squashV * 11) * h
      squash = Math.max(-0.3, Math.min(0.45, squash + squashV * h))
    }
    if (doll && rise) {
      rise.t += dt / RISE
      const k = Math.min(rise.t, 1), r = rise
      // Спершу підбирає руки й ноги, потім випростується.
      const bend = 1 - ease(Math.min(k * 1.5, 1)), lean = 1 - spring(Math.max(0, (k - 0.2) / 0.8))
      const limbs = Object.fromEntries(Object.entries(r.limbs).map(([p, v]) => [p, v * bend])) as Limbs
      for (const p of ['rl', 'll'] as Part[]) limbs[p as keyof Limbs] -= Math.sign(r.a) * 0.9 * Math.sin(Math.PI * k) * Math.min(Math.abs(r.a), 1)
      doll.pose(r.x, r.a * lean, limbs)
      if (k === 1) {
        [x, y] = doll.foot.map((v) => v * st.unit) as [number, number]
        doll = rise = null
        squashV += 7
        o.onlimbs(null)
        return
      }
    } else if (doll) {
      struggle(doll, dt)
      doll.advance(dt)
      if (doll.thump > 1.5) squashV += Math.min(doll.thump * 0.9, 9)
      doll.thump = 0
      if (!held && doll.impact > HARD && !hurt) { hurt = true; daze(3); o.onhit() }
      if (!held && doll.touching) lying += dt
      if (steady > 0.25 || doll.still > (hurt ? 1.1 : 0.35) || lying > 4.5) {
        const a = Math.atan2(Math.sin(doll.torso.a), Math.cos(doll.torso.a))
        const edge = doll.room, mid = Math.max(edge.left + 0.5, Math.min(edge.right - 0.5, doll.torso.x))
        rise = { t: 0, x: doll.torso.x, a, limbs: doll.limbs }
        if (mid !== rise.x) rise.x = mid
        doll.impact = steady = 0; hurt = false
        doll.effort = null
      }
    } else if (recoil) {
      const r = room()
      x = Math.max(Math.min((r.left + 0.5) * st.unit, x), Math.min(Math.max((r.right - 0.5) * st.unit, x), x + recoil * dt))
      recoil *= Math.exp(-8 * dt)
      if (Math.abs(recoil) < 4) recoil = 0
    } else if (stroll) {
      const left = stroll.to - x, go = stroll.pace * st.unit * dt
      x += Math.abs(left) <= go ? left : Math.sign(left) * go
      if (Math.abs(left) <= go) stop(true)
    }
    if (doll) o.onlimbs(doll.limbs)
  }

  function frame(now: number) {
    raf = 0
    const dt = Math.min((now - last) / 1000, 0.05)
    last = now
    step(dt)
    const origin = `calc(50% + ${st.x}px) calc(100% - ${st.up}px)`
    const u = st.unit
    if (doll) {
      const [fx, fy] = doll.foot, t = doll.torso, h = doll.solids[1]
      // Лежачи тіло плющиться до підлоги, у повітрі — навколо своєї середини.
      const pivot = { x: t.x * u, y: (doll.touching || rise ? doll.room.floor : t.y) * u }
      o.ondraw({ x: fx * u, y: fy * u, angle: t.a, squash, origin, pivot, head: { x: h.x * u, y: (h.y - 0.45) * u, left: st.x, up: st.up } })
    } else o.ondraw({ x, y, angle: 0, squash, origin, pivot: { x, y }, head: { x, y: y - 2.2 * u, left: st.x, up: st.up } })
    const wobbly = Math.abs(squash) > 0.004 || Math.abs(squashV) > 0.05
    if (!wobbly && !doll) squash = squashV = 0
    if (doll || stroll || recoil || wobbly || dazed > 0) start(false)
  }
  function start(fresh = true) { if (!raf) { if (fresh) last = performance.now(); raf = requestAnimationFrame(frame) } }

  o.area.addEventListener('pointerdown', down)
  o.area.addEventListener('pointermove', hover, { passive: true })
  return {
    free: () => !doll && !held && !stroll,
    place(to) {
      if (!refresh() || doll) return
      x = to - place().x0; y = 0
      start()
    },
    walk(to, how = {}) {
      if (doll || held || !refresh()) return Promise.resolve(false)
      stop(false)
      const p = place(), half = 0.5 * st.unit
      return new Promise((done) => { stroll = { to: (how.beyond ? to : Math.max(half, Math.min(p.W - half, to))) - p.x0, pace: how.pace ?? PACE, done }; start() })
    },
    at() {
      if (!refresh()) return null
      const p = place()
      const [fx, fy] = doll ? doll.foot.map((v) => v * st.unit) : [x, y]
      return { x: p.x0 + fx, y: p.y0 + fy, home: p.x0, unit: st.unit }
    },
    dispose() {
      unhand()
      stop(false)
      cancelAnimationFrame(raf)
      if (dazed > 0) o.ondazed(false)
      o.area.removeEventListener('pointerdown', down)
      o.area.removeEventListener('pointermove', hover)
      o.area.style.cursor = ''
    },
  }
}
