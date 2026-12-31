/**
 * Тіло персонажа як шість твердих частин із суглобами, у площині екрана. Довжина — в одиницях моделі (зріст — 2),
 * y вниз, кути за годинниковою стрілкою, маса в кілограмах, час у секундах.
 */
export type Part = 'torso' | 'head' | 'ra' | 'la' | 'rl' | 'll'
export type Limbs = Record<Exclude<Part, 'torso'>, number>

interface Solid {
  part: Part
  x: number; y: number; a: number
  px: number; py: number; pa: number
  vx: number; vy: number; w: number
  /** Обернені маса й момент інерції. */
  im: number; ii: number
  hw: number; hh: number
  /** Точка суглоба в тулубі та в самій частині й межі згину. */
  at: [number, number]; own: [number, number]; limit: [number, number]
}

export interface Room { left: number; right: number; top: number; floor: number }

// Мультяшне тіло: важчає швидше за справжнє (для зросту 1,8 м було б 10,9) і добре відскакує.
const GRAVITY = 17
const STEP = 1 / 600
const FRICTION = 0.55
const BOUNCE = 0.52
const SWING = 2.2 // як далеко рука відходить від тулуба
const REACH = 3.6 // а коли він на ній висить
const PALM = 0.275 // де на руці долоня, від середини руки
const HIP = 1.125 // від середини тулуба до підошов

const rot = (x: number, y: number, a: number): [number, number] => {
  const c = Math.cos(a), s = Math.sin(a)
  return [x * c - y * s, x * s + y * c]
}

export class Ragdoll {
  readonly solids: Solid[]
  room: Room
  /** Найсильніший удар тулубом чи головою від останнього читання, одиниць за секунду. */
  impact = 0
  /** Найсильніший удар будь-якою частиною об підлогу від останнього читання. */
  thump = 0
  touching = false
  /** Стоїть хоча б однією ногою. */
  footing = false
  /** Зусилля м'язів: куди згинати кінцівки, з якою силою (0–1) і як сильно тримати тулуб прямо. */
  effort: { bend: Partial<Limbs>; power: number; upright: number } | null = null
  private grip: { s: Solid; lx: number; ly: number; tx: number; ty: number } | null = null
  private rest = 0

  /** x, y — де стоять ноги; yaw — куди обличчям; mirror — картинку віддзеркалено. */
  constructor(x: number, y: number, yaw: number, mirror: boolean, room: Room) {
    this.room = room
    const c = Math.cos(yaw), wide = Math.abs(c), deep = Math.abs(Math.sin(yaw))
    const side = (mirror ? 1 : -1) * c
    const make = (part: Part, m: number, cx: number, cy: number, w: number, d: number, h: number, at: [number, number], own: [number, number], limit: number): Solid => {
      const hw = (w * wide + d * deep) / 2, hh = h / 2
      return { part, x: x + cx, y: y + cy, a: 0, px: 0, py: 0, pa: 0, vx: 0, vy: 0, w: 0, im: 1 / m, ii: 3 / (m * (hw * hw + hh * hh)), hw, hh, at, own, limit: [-limit, limit] }
    }
    const arm = 0.375 * side, leg = 0.125 * side
    this.solids = [
      make('torso', 36, 0, -HIP, 0.5, 0.25, 0.75, [0, 0], [0, 0], 0),
      make('head', 6, 0, -1.75, 0.5, 0.5, 0.5, [0, -0.375], [0, 0.25], 0.6),
      make('ra', 4.5, arm, -HIP, 0.25, 0.25, 0.75, [arm, -0.375], [0, -0.375], SWING),
      make('la', 4.5, -arm, -HIP, 0.25, 0.25, 0.75, [-arm, -0.375], [0, -0.375], SWING),
      make('rl', 14, leg, -0.375, 0.25, 0.25, 0.75, [leg, 0.375], [0, -0.375], 1.25),
      make('ll', 14, -leg, -0.375, 0.25, 0.25, 0.75, [-leg, 0.375], [0, -0.375], 1.25),
    ]
  }

  get torso() { return this.solids[0] }
  /** Де були б підошви прямого тіла: за цією точкою ставиться картинка. */
  get foot(): [number, number] {
    const t = this.torso, [x, y] = rot(0, HIP, t.a)
    return [t.x + x, t.y + y]
  }
  get limbs(): Limbs {
    const out = {} as Limbs
    for (const s of this.solids) if (s.part !== 'torso') out[s.part] = s.a - this.torso.a
    return out
  }
  /** Тіло лежить нерухомо стільки секунд. */
  get still() { return this.rest }

  /** Найближча до точки частина або null, якщо точка поза тілом. */
  pick(x: number, y: number, slack = 0.08): Solid | null {
    let best: Solid | null = null, near = slack
    for (const s of this.solids) {
      const [lx, ly] = rot(x - s.x, y - s.y, -s.a)
      const d = Math.max(Math.abs(lx) - s.hw, Math.abs(ly) - s.hh)
      if (d < near) { near = d; best = s }
    }
    return best
  }
  grab(s: Solid, x: number, y: number) {
    const [lx, ly] = rot(x - s.x, y - s.y, -s.a)
    this.grip = { s, lx, ly, tx: x, ty: y }
    this.rest = 0
  }
  drag(x: number, y: number) { if (this.grip) { this.grip.tx = x; this.grip.ty = y } }
  release() { this.grip = null; this.hanging = false }

  /** Чіпляється правою рукою за точку й висить на ній. */
  private hanging = false
  hang(x: number, y: number) {
    const [t, , ra] = this.solids
    this.hanging = true
    for (const s of this.solids) {
      s.vx = s.vy = s.w = 0
      s.a = s.part === 'ra' ? 3 : s.part === 'la' ? -2.7 : 0
      if (s.part === 'ra' || s.part === 'la') s.limit = [-REACH, REACH]
    }
    const [gx, gy] = rot(0, PALM, ra.a), [jx, jy] = rot(ra.own[0], ra.own[1], ra.a)
    t.x = x - gx + jx - ra.at[0]; t.y = y - gy + jy - ra.at[1]
    for (const s of this.solids) {
      if (s === t) continue
      const [bx, by] = rot(s.own[0], s.own[1], s.a)
      s.x = t.x + s.at[0] - bx; s.y = t.y + s.at[1] - by
    }
    this.grip = { s: ra, lx: 0, ly: PALM, tx: x, ty: y }
    this.rest = 0
  }
  /** Наскільки долоня відстала від того, за що тримається. */
  get slip(): number {
    const g = this.grip
    if (!g) return 0
    const [rx, ry] = rot(g.lx, g.ly, g.s.a)
    return Math.hypot(g.tx - g.s.x - rx, g.ty - g.s.y - ry)
  }

  /** Поштовх у точці: імпульс у кг·од/с. Частину його тіло передає тулубу. */
  push(s: Solid, x: number, y: number, jx: number, jy: number) {
    const give = (b: Solid, k: number) => {
      b.vx += jx * k * b.im; b.vy += jy * k * b.im
      b.w += ((x - b.x) * jy - (y - b.y) * jx) * k * b.ii * 0.5
    }
    if (s === this.torso) give(s, 1)
    else { give(s, 0.15); give(this.torso, 0.85) }
    this.rest = 0
  }

  private spare = 0
  advance(dt: number) {
    this.spare += Math.min(dt, 0.05)
    // Відпустив: піднята рука опускається до звичайного розмаху поступово.
    if (!this.hanging) for (const s of this.solids) if (s.limit[1] > SWING && s.part !== 'torso') { const m = Math.max(SWING, s.limit[1] - 5 * dt); s.limit = [-m, m] }
    while (this.spare >= STEP) { this.spare -= STEP; this.step(STEP) }
    const quick = Math.max(...this.solids.map((s) => Math.hypot(s.vx, s.vy) + Math.abs(s.w) * 0.3))
    this.rest = this.touching && !this.grip && quick < 0.25 ? this.rest + dt : 0
  }

  private step(h: number) {
    const hits: { s: Solid; rx: number; ry: number; nx: number; ny: number; before: number; load: number }[] = []
    this.touching = this.footing = false
    for (const s of this.solids) {
      s.vy += GRAVITY * h
      s.px = s.x; s.py = s.y; s.pa = s.a
      s.x += s.vx * h; s.y += s.vy * h; s.a += s.w * h
    }
    if (this.grip) {
      const g = this.grip, [rx, ry] = rot(g.lx, g.ly, g.s.a)
      this.pull(null, g.s, 0, 0, rx, ry, g.tx - g.s.x - rx, g.ty - g.s.y - ry, 0.00002 / (h * h))
    }
    const t = this.torso
    if (this.effort) this.strain(this.effort, h)
    for (let n = 0; n < 2; n++) for (const s of this.solids) {
      if (s === t) continue
      const [ax, ay] = rot(s.at[0], s.at[1], t.a), [bx, by] = rot(s.own[0], s.own[1], s.a)
      this.pull(t, s, ax, ay, bx, by, t.x + ax - s.x - bx, t.y + ay - s.y - by, 0)
      const bend = s.a - t.a, over = bend - Math.max(s.limit[0], Math.min(s.limit[1], bend))
      if (over) { const k = over / (s.ii + t.ii); s.a -= k * s.ii; t.a += k * t.ii }
    }
    for (const s of this.solids) for (const cx of [-s.hw, s.hw]) for (const cy of [-s.hh, s.hh]) {
      const { left, right, top, floor } = this.room
      for (const [nx, ny, edge] of [[0, -1, -floor], [1, 0, left], [-1, 0, -right], [0, 1, top]]) {
        const [rx, ry] = rot(cx, cy, s.a)
        const deep = edge - ((s.x + rx) * nx + (s.y + ry) * ny)
        if (deep <= 0) continue
        const [ox, oy] = rot(cx, cy, s.pa)
        const arm = rx * ny - ry * nx, load = deep / (s.im + arm * arm * s.ii)
        const before = (s.vx - s.w * ry) * nx + (s.vy + s.w * rx) * ny
        s.x += nx * load * s.im; s.y += ny * load * s.im; s.a += arm * load * s.ii
        // Тертя спокою: точка дотику лишається на місці, доки зсув слабший за притиск.
        const tx = -ny, ty = nx
        const slip = (s.x + rx - s.px - ox) * tx + (s.y + ry - s.py - oy) * ty
        const side = rx * ty - ry * tx, need = -slip / (s.im + side * side * s.ii)
        if (Math.abs(need) < FRICTION * load) { s.x += tx * need * s.im; s.y += ty * need * s.im; s.a += side * need * s.ii }
        hits.push({ s, rx, ry, nx, ny, before, load })
        if (ny === -1) { this.touching = true; if (cy > 0 && (s.part === 'rl' || s.part === 'll')) this.footing = true; this.thump = Math.max(this.thump, -before) }
        if ((s.part === 'torso' || s.part === 'head') && -before > this.impact) this.impact = -before
      }
    }
    for (const s of this.solids) { s.vx = (s.x - s.px) / h; s.vy = (s.y - s.py) / h; s.w = (s.a - s.pa) / h }
    for (const { s, rx, ry, nx, ny, before, load } of hits) {
      const tx = -ny, ty = nx
      const vx = s.vx - s.w * ry, vy = s.vy + s.w * rx
      const along = vx * tx + vy * ty, side = rx * ty - ry * tx, arm = rx * ny - ry * nx
      this.kick(s, rx, ry, tx, ty, -Math.sign(along) * Math.min((FRICTION * load) / h, Math.abs(along) / (s.im + side * side * s.ii)))
      const want = before < -0.6 ? -BOUNCE * before : 0
      this.kick(s, rx, ry, nx, ny, (want - (vx * nx + vy * ny)) / (s.im + arm * arm * s.ii))
    }
    // Зв'язки й м'язи гасять розгойдування суглобів, повітря — решту.
    for (const s of this.solids) {
      if (s !== t) { const k = ((s.w - t.w) * (1 - Math.exp(-2.6 * h))) / (s.ii + t.ii); s.w -= k * s.ii; t.w += k * t.ii }
      const air = Math.exp(-(this.touching ? 1.2 : 0.15) * h)
      s.vx *= Math.exp(-0.1 * h); s.vy *= Math.exp(-0.1 * h); s.w *= air
    }
  }

  // М'язи тягнуть кінцівку й тулуб у протилежні боки, тож самі по собі тіло не крутять; прямо його тримає лише опора.
  private strain(e: NonNullable<Ragdoll['effort']>, h: number) {
    const t = this.torso
    for (const s of this.solids) {
      const goal = s === t ? undefined : e.bend[s.part as keyof Limbs]
      if (goal === undefined) continue
      const turn = (260 * (goal - (s.a - t.a)) - 22 * (s.w - t.w)) * e.power * h
      const k = turn / (s.ii + t.ii)
      s.a += k * s.ii * h; t.a -= k * t.ii * h
    }
    if (e.upright) t.a += (-90 * Math.atan2(Math.sin(t.a), Math.cos(t.a)) - 11 * t.w) * e.upright * h * h
  }

  private kick(s: Solid, rx: number, ry: number, nx: number, ny: number, j: number) {
    s.vx += nx * j * s.im; s.vy += ny * j * s.im; s.w += (rx * ny - ry * nx) * j * s.ii
  }

  // Зводить точку b до точки a на вектор (dx, dy) відповідно до мас; a = null — нерухома точка.
  private pull(a: Solid | null, b: Solid, ax: number, ay: number, bx: number, by: number, dx: number, dy: number, soft: number) {
    const d = Math.hypot(dx, dy)
    if (d < 1e-9) return
    const nx = dx / d, ny = dy / d
    const ca = ax * ny - ay * nx, cb = bx * ny - by * nx
    const k = d / ((a ? a.im + ca * ca * a.ii : 0) + b.im + cb * cb * b.ii + soft)
    b.x += nx * k * b.im; b.y += ny * k * b.im; b.a += cb * k * b.ii
    if (a) { a.x -= nx * k * a.im; a.y -= ny * k * a.im; a.a -= ca * k * a.ii }
  }

  /** Ставить тіло в позу: кут тулуба й згин суглобів; найнижча точка торкається підлоги. */
  pose(x: number, a: number, limbs: Limbs) {
    const t = this.torso
    t.x = x; t.y = 0; t.a = a
    let low = -Infinity
    for (const s of this.solids) {
      if (s !== t) {
        s.a = a + limbs[s.part as keyof Limbs]
        const [ax, ay] = rot(s.at[0], s.at[1], a), [bx, by] = rot(s.own[0], s.own[1], s.a)
        s.x = t.x + ax - bx; s.y = t.y + ay - by
      }
      for (const cx of [-s.hw, s.hw]) for (const cy of [-s.hh, s.hh]) low = Math.max(low, s.y + rot(cx, cy, s.a)[1])
    }
    for (const s of this.solids) { s.y += this.room.floor - low; s.vx = s.vy = s.w = 0 }
  }
}
