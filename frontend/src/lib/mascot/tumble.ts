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
  /** Персонаж стоїть поверх сторінки: натискання на нього до неї не доходить. */
  above?: boolean
  /** Курсор на фігурі: body — на ній самій, under — на кнопці чи полі, яке вона затуляє. */
  onhover?: (over: 'body' | 'under' | null) => void
}

/** Чому відпустив курсор: струсили, втомився, гравець клацнув, вдарився або курсор зник зі сторінки. */
export type Fall = 'shaken' | 'tired' | 'click' | 'hit' | 'gone'

export interface Tumbler {
  /** Стоїть на ногах і ніким не зайнятий. */
  free(): boolean
  /** Іде до точки (пікселі від лівого краю зони); false — дорогою його схопили чи вдарили. pace — одиниць за секунду, beyond — можна вийти за край, y — куди дістатися по висоті: так він лізе по стіні, pulse — рухається ривками, по одному на стільки секунд. */
  walk(to: number, how?: { pace?: number; beyond?: boolean; y?: number; pulse?: number }): Promise<boolean>
  /** Стрибає так, щоб ноги опинилися в точці зони, завмирає там на мить і приземляється. top — чи дострибнув, down — уже на підлозі. */
  leap(to: { x: number; y: number }): { top: Promise<boolean>; down: Promise<void> }
  /** Перестрибує дугою в точку зони й лишається стояти там, зокрема за краєм зони. speed — у скільки разів швидше звичайного. */
  hop(to: { x: number; y: number }, speed?: number): Promise<boolean>
  /** Зістрибує на підлогу в межах зони. */
  land(): Promise<boolean>
  /** Ставить його в точку без руху, зокрема за краєм зони. */
  place(to: number): void
  /** Чіпляється за курсор і їде на ньому, доки втримається. seconds — на скільки вистачить сил; ended — чому відпустив. */
  ride(at: { clientX: number; clientY: number }, seconds: number, ended: (why: Fall) => void): boolean
  /** Відпускає курсор, якщо висить на ньому. */
  release(): void
  /** Де зараз його ноги, у пікселях зони; floor — висота підлоги. */
  at(): { x: number; y: number; home: number; floor: number; unit: number } | null
  dispose(): void
}

const RISE = 0.75 // секунд, щоб підвестися
const PACE = 1.5 // швидкість ходи, одиниць за секунду
const HANG = 0.32 // секунд, поки висить нагорі стрибка
const FALL = 30 // прискорення у стрибку з місця на місце, одиниць за секунду²
const HARD = 5 // удар, після якого лежить довше, одиниць за секунду
/** Від підошов до долоні піднятої руки, одиниць моделі. */
export const GRIP = 2.15
const ease = (k: number) => k * k * (3 - 2 * k)
// Проскакує стійку й пружно повертається.
const spring = (k: number) => 1 + 2.6 * (k - 1) ** 3 + 1.6 * (k - 1) ** 2

/** Персонажа можна схопити за будь-яку частину тіла, кинути чи вдарити клацанням. Від удару він сахається, а кинутий падає як тіло із суглобами й потім встає. */
export function tumbler(o: TumbleOptions): Tumbler {
  let x = 0, y = 0 // зсув ніг від свого місця, пікселі
  let doll: Ragdoll | null = null
  let st: Stance = { unit: 1, x: 0, up: 0, yaw: 0 }
  let rise: { t: number; x: number; a: number; limbs: Limbs } | null = null
  let stroll: { to: number; y: number; pace: number; pulse: number; t: number; done: (ok: boolean) => void } | null = null
  let jump: { t: number; up: number; from: { x: number; y: number }; to: { x: number; y: number }; top: (ok: boolean) => void; down: () => void } | null = null
  // Стрибок дугою: up — секунд до найвищої точки, time — до приземлення, high — на скільки пікселів вона вища за старт.
  let hop: { t: number; up: number; time: number; high: number; fall: number; from: { x: number; y: number }; to: { x: number; y: number }; done: (ok: boolean) => void } | null = null
  let held = false, moved = false, lying = 0, hurt = false
  let from = { x: 0, y: 0 }
  let raf = 0, last = 0, hovering = false
  let hovered: 'body' | 'under' | null = null
  let squash = 0, squashV = 0 // більше нуля — нижчий і ширший
  let clock = 0, stamina = 0, steady = 0 // час зусиль, скільки ще балансуватиме, скільки вже стоїть рівно
  let recoil = 0 // відсахнувся від удару, пікселів за секунду
  // Їде на курсорі: to — де курсор, now — де долоня (плавно його наздоганяє), wild — наскільки його трясуть.
  let rider: { to: { x: number; y: number }; now: { x: number; y: number }; v: { x: number; y: number }; left: number; wild: number; ended: (why: Fall) => void } | null = null
  let shed = -1 // коли відпустив через клацання: само клацання йому не дістається
  let dazed = 0 // секунд до кінця запаморочення

  const place = () => {
    const a = o.area.getBoundingClientRect(), k = a.width / (o.area.offsetWidth || a.width) || 1
    return { k, ax: a.left, ay: a.top, W: o.area.clientWidth, H: o.area.clientHeight, x0: o.body.offsetLeft + o.body.offsetWidth / 2 + st.x, y0: o.body.offsetTop + o.body.offsetHeight - st.up }
  }
  // Точка курсора в одиницях моделі від місця, де персонаж стоїть за налаштуваннями.
  const point = (e: { clientX: number; clientY: number }) => { const p = place(); return { x: ((e.clientX - p.ax) / p.k - p.x0) / st.unit, y: ((e.clientY - p.ay) / p.k - p.y0) / st.unit } }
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
      unjump()
      unhop(false)
    }
    rise = null; lying = 0; recoil = 0
    return doll
  }
  const lead = (e: PointerEvent) => { if (rider) rider.to = point(e) }
  const letGo = (e: PointerEvent) => { shed = e.timeStamp; dismount('click') }
  const lost = () => dismount('gone')
  function dismount(why: Fall) {
    const r = rider
    if (!r) return
    rider = null
    window.removeEventListener('pointermove', lead)
    window.removeEventListener('pointerdown', letGo, true)
    document.documentElement.removeEventListener('pointerleave', lost)
    doll?.release()
    stamina = why === 'shaken' ? 0 : 1.6
    r.ended(why)
  }
  function unjump() { const j = jump; jump = null; j?.top(false); j?.down() }
  function unhop(ok: boolean) { const h = hop; hop = null; h?.done(ok) }
  function leapTo(goal: { x: number; y: number }, speed: number): Promise<boolean> {
    stop(false)
    const u = st.unit, rises = (y - goal.y) / u
    const high = Math.max(0, rises) + 0.45, fall = FALL * speed * speed
    const up = Math.sqrt((2 * high) / fall)
    squashV += 5
    return new Promise((done) => {
      hop = { t: 0, up, time: up + Math.sqrt((2 * (high - rises)) / fall), high: high * u, fall: fall * u, from: { x, y }, to: goal, done }
      start()
    })
  }
  function stop(ok: boolean) { const s = stroll; stroll = null; s?.done(ok) }

  const taken = (e: PointerEvent) => !!(e.target as Element | null)?.closest?.(BUSY)
  function reach(e: PointerEvent) {
    if (!refresh()) return null
    const p = point(e)
    if (Math.hypot(p.x - x / st.unit, p.y - y / st.unit) > 3.2 && !doll) return null
    const d = doll ?? new Ragdoll(x / st.unit, y / st.unit, st.yaw, o.mirror(), room())
    return d.pick(p.x, p.y) ? p : null
  }

  function down(e: PointerEvent) {
    if (rider || e.timeStamp === shed || e.defaultPrevented || e.button !== 0 || !e.isPrimary || held || taken(e)) return
    const p = reach(e)
    if (!p) return
    e.preventDefault()
    if (o.above) e.stopPropagation()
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
  const swallow = (e: Event) => { e.stopPropagation(); e.preventDefault() }
  function drop() {
    unhand()
    held = hovering = false
    if (o.above) {
      // Клацання, яким закінчився дотик до персонажа, теж не для сторінки.
      o.area.addEventListener('click', swallow, { capture: true, once: true })
      setTimeout(() => o.area.removeEventListener('click', swallow, true), 60)
    }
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
    if (held || rider) return
    const inside = !!reach(e), h = inside && !taken(e)
    if (h !== hovering) { hovering = h; o.area.style.cursor = h ? 'grab' : '' }
    const over = h ? 'body' : inside ? 'under' : null
    if (over !== hovered) { hovered = over; o.onhover?.(over) }
  }

  function left() {
    if (held) return
    if (hovering) { hovering = false; o.area.style.cursor = '' }
    if (hovered) { hovered = null; o.onhover?.(null) }
  }

  // У руці пручається, у польоті махає руками й вирівнюється, на ногах ловить рівновагу. Після сильного удару обм'якає.
  function struggle(d: Ragdoll, dt: number) {
    clock += dt
    const s = (rate: number, phase = 0) => Math.sin(clock * rate + phase)
    const t = d.torso, a = Math.atan2(Math.sin(t.a), Math.cos(t.a))
    if (rider) {
      // Висить на одній руці: спокійно — тримається й другою та дриґає ногами, а як трясуть — метляє всім, чим може.
      const fast = Math.min(1, Math.hypot(rider.v.x, rider.v.y) / 9)
      d.effort = { bend: { la: -2.7 + fast * (1.2 + 0.9 * s(16)), rl: (0.25 + fast * 0.5) * s(5 + fast * 9), ll: -(0.25 + fast * 0.5) * s(5 + fast * 9), head: 0.2 * s(2.3) - Math.max(-0.4, Math.min(0.4, rider.v.x * 0.05)) }, power: 0.7, upright: 0 }
    } else if (held) {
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

  // Той самий рух миші для малого персонажа — більше власних зростів: щоб він тримався не гірше за великого, рахуються пікселі.
  const firm = () => Math.min(1, st.unit / 170)
  // Долоня наздоганяє курсор плавно, а різкі зміни напряму розхитують хватку.
  function hold(r: NonNullable<typeof rider>, d: Ragdoll, dt: number) {
    const k = 1 - Math.exp(-22 * dt), f = firm(), was = r.now, before = r.v
    r.now = { x: was.x + (r.to.x - was.x) * k, y: was.y + (r.to.y - was.y) * k }
    if (dt > 0) r.v = { x: (r.now.x - was.x) / dt, y: (r.now.y - was.y) / dt }
    r.wild = Math.max(0, r.wild + Math.min(12, Math.hypot(r.v.x - before.x, r.v.y - before.y) * f) - 40 * dt)
    d.drag(r.now.x, r.now.y)
    r.left -= dt
    if (r.wild > 110 || d.slip > 2 / f) dismount('shaken')
    else if (r.left <= 0) dismount('tired')
  }

  function daze(seconds: number) {
    if (dazed <= 0) o.ondazed(true)
    dazed = Math.max(dazed, seconds)
  }

  // real — скільки минуло насправді: хода й стрибок тримають темп, навіть коли кадрів мало.
  function step(dt: number, real: number) {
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
      if (rider) hold(rider, doll, dt)
      struggle(doll, dt)
      doll.advance(dt)
      if (doll.thump > 1.5) squashV += Math.min(doll.thump * 0.9, 9)
      doll.thump = 0
      if (rider && doll.impact > (HARD * 1.6) / firm()) dismount('hit')
      if (rider) { doll.impact = 0; return void o.onlimbs(doll.limbs) }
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
    } else if (jump) {
      const j = jump
      j.t += real
      const k = Math.min(j.t / j.up, 1), fall = Math.max(0, (j.t - j.up - HANG) / j.up)
      x = j.from.x + (j.to.x - j.from.x) * k
      y = fall ? j.to.y * (1 - Math.min(fall, 1) ** 2) : j.from.y + (j.to.y - j.from.y) * (1 - (1 - k) ** 2)
      if (k === 1) j.top(true)
      if (fall >= 1) { y = 0; jump = null; squashV += 7; j.down() }
    } else if (hop) {
      const h = hop
      h.t = Math.min(h.t + real, h.time)
      x = h.from.x + ((h.to.x - h.from.x) * h.t) / h.time
      y = h.from.y - h.high + (h.fall * (h.t - h.up) ** 2) / 2
      if (h.t === h.time) { ({ x, y } = h.to); squashV += 6; unhop(true) }
    } else if (recoil) {
      const r = room()
      x = Math.max(Math.min((r.left + 0.5) * st.unit, x), Math.min(Math.max((r.right - 0.5) * st.unit, x), x + recoil * dt))
      recoil *= Math.exp(-8 * dt)
      if (Math.abs(recoil) < 4) recoil = 0
    } else if (stroll) {
      const dx = stroll.to - x, dy = stroll.y - y, left = Math.hypot(dx, dy), go = stroll.pace * st.unit * real * (stroll.pulse ? 1 - 0.9 * Math.cos((Math.PI * 2 * (stroll.t += real)) / stroll.pulse) : 1)
      const k = left <= go ? 1 : go / left
      x += dx * k; y += dy * k
      if (k === 1) stop(true)
    }
    if (doll) o.onlimbs(doll.limbs)
  }

  function frame(now: number) {
    raf = 0
    const real = Math.min((now - last) / 1000, 0.3), dt = Math.min(real, 0.05)
    last = now
    step(dt, real)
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
    if (doll || stroll || jump || hop || recoil || wobbly || dazed > 0) start(false)
  }
  function start(fresh = true) { if (!raf) { if (fresh) last = performance.now(); raf = requestAnimationFrame(frame) } }

  o.area.addEventListener('pointerdown', down, !!o.above)
  o.area.addEventListener('pointermove', hover, { passive: true })
  o.area.addEventListener('pointerleave', left)
  return {
    free: () => !doll && !held && !stroll && !jump && !hop,
    place(to) {
      if (!refresh() || doll || jump || hop) return
      x = to - place().x0; y = 0
      cancelAnimationFrame(raf)
      frame(last = performance.now())
    },
    walk(to, how = {}) {
      if (doll || held || jump || hop || !refresh()) return Promise.resolve(false)
      stop(false)
      const p = place(), half = 0.5 * st.unit
      return new Promise((done) => { stroll = { to: (how.beyond ? to : Math.max(half, Math.min(p.W - half, to))) - p.x0, y: how.y === undefined ? y : Math.min(0, how.y - p.y0), pace: how.pace ?? PACE, pulse: how.pulse ?? 0, t: 0, done }; start() })
    },
    hop(to, speed = 1) {
      if (doll || held || jump || hop || !refresh()) return Promise.resolve(false)
      const p = place()
      return leapTo({ x: to.x - p.x0, y: Math.min(0, to.y - p.y0) }, speed)
    },
    land() {
      if (doll || held || jump || hop || !refresh()) return Promise.resolve(false)
      const p = place(), half = 0.5 * st.unit
      return leapTo({ x: Math.max(half, Math.min(p.W - half, p.x0 + x)) - p.x0, y: 0 }, 1)
    },
    leap(to) {
      if (doll || held || jump || hop || !refresh()) return { top: Promise.resolve(false), down: Promise.resolve() }
      stop(false)
      const p = place(), half = 0.5 * st.unit
      const goal = { x: Math.max(half, Math.min(p.W - half, to.x)) - p.x0, y: Math.min(0, to.y - p.y0) }
      let top!: (ok: boolean) => void, down!: () => void
      const out = { top: new Promise<boolean>((r) => (top = r)), down: new Promise<void>((r) => (down = r)) }
      jump = { t: 0, up: Math.max(0.28, Math.min(0.6, 0.17 * Math.sqrt(-goal.y / st.unit))), from: { x, y }, to: goal, top, down }
      squashV += 5
      start()
      return out
    },
    ride(at, seconds, ended) {
      if (doll || held || jump || hop || !refresh()) return false
      const to = point(at), d = ragdoll(), hand = { x: x / st.unit + d.solids[2].at[0], y: y / st.unit - GRIP }
      d.hang(hand.x, hand.y)
      rider = { to, now: hand, v: { x: 0, y: 0 }, left: seconds, wild: 0, ended }
      hovering = false; hurt = false
      o.area.style.cursor = ''
      window.addEventListener('pointermove', lead, { passive: true })
      window.addEventListener('pointerdown', letGo, true)
      document.documentElement.addEventListener('pointerleave', lost)
      start()
      return true
    },
    release: () => dismount('tired'),
    at() {
      if (!refresh()) return null
      const p = place()
      const [fx, fy] = doll ? doll.foot.map((v) => v * st.unit) : [x, y]
      return { x: p.x0 + fx, y: p.y0 + fy, home: p.x0, floor: p.y0, unit: st.unit }
    },
    dispose() {
      if (rider) { rider.ended = () => {}; dismount('gone') }
      unhand()
      stop(false)
      unjump()
      unhop(false)
      cancelAnimationFrame(raf)
      if (dazed > 0) o.ondazed(false)
      o.area.removeEventListener('pointerdown', down, !!o.above)
      o.area.removeEventListener('pointermove', hover)
      o.area.removeEventListener('pointerleave', left)
      o.area.style.cursor = ''
    },
  }
}
