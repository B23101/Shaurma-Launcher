// Фізика снігу. Координати — CSS-пікселі, час — секунди.
//
// Кожна сніжинка тягнеться опором повітря до швидкості «повітря + власне падіння»:
//   dv/dt = (vціль − v) / τ
// Повітря = повільний вітер із поривами + вихрова турбулентність із функції течії
// (u = ∂ψ/∂y, v = −∂ψ/∂x — без «дір» і скупчень). Легкі пластинки ще й погойдуються.

export interface Flake {
  x: number; y: number
  vx: number; vy: number
  /** Глибина 0.45…1: далекі дрібніші, повільніші й тьмяніші. */
  z: number
  d: number
  fall: number
  tau: number
  sway: number
  swayRate: number
  phase: number
  /** Висота (частка вікна), на якій сніжинка повністю тане. */
  melt: number
  alpha: number
}

/** Нижче цієї частки висоти вікна снігу немає. */
export const MELT_LIMIT = 0.5

export function spawn(width: number, height: number, anywhere: boolean, rnd: () => number = Math.random): Flake {
  const z = 0.45 + 0.55 * rnd()
  const d = (2 + 4.2 * rnd() * rnd()) * (0.55 + 0.55 * z)
  const melt = 0.38 + (MELT_LIMIT - 0.38) * rnd()
  // Гранична швидкість снігу росте з розміром дуже слабко.
  const fall = 34 * z * Math.pow(d / 4, 0.25) * (0.88 + 0.24 * rnd())
  return {
    x: rnd() * width,
    y: anywhere ? rnd() * height * melt : -8 - rnd() * 40,
    vx: 0, vy: fall,
    z, d, fall,
    tau: 0.12 + 0.07 * d,
    sway: (5 + 11 * rnd()) * z,
    swayRate: 2 * Math.PI * (0.25 + 0.55 * rnd()),
    phase: rnd() * 2 * Math.PI,
    melt,
    alpha: 0.45 + 0.5 * z,
  }
}

/** Горизонтальний вітер, px/с: м'який фон і рідкісні пориви. */
export function wind(t: number): number {
  const base = 8 * Math.sin(t * 0.071) + 5 * Math.sin(t * 0.173 + 1.7)
  const g = Math.max(0, Math.sin(t * 0.113 + 0.4) * Math.sin(t * 0.047 + 2))
  return base + 26 * g * g * (base < 0 ? -1 : 1)
}

// Вихори: [kx, ky, ω, фаза, амплітуда px/с]
const EDDIES: ReadonlyArray<readonly [number, number, number, number, number]> = [
  [0.0121, 0.0083, 0.31, 0.0, 7],
  [-0.0067, 0.0177, -0.47, 2.1, 5],
  [0.0233, -0.0191, 0.83, 4.4, 3],
]

export function turbulence(x: number, y: number, t: number, out: { u: number; v: number }): void {
  let u = 0, v = 0
  for (const [kx, ky, w, p, a] of EDDIES) {
    const c = (a * Math.cos(kx * x + ky * y + w * t + p)) / Math.hypot(kx, ky)
    u += ky * c
    v -= kx * c
  }
  out.u = u
  out.v = v
}

const air = { u: 0, v: 0 }

export function step(f: Flake, dt: number, t: number, windNow: number): void {
  turbulence(f.x, f.y, t, air)
  f.phase += f.swayRate * dt
  const swing = Math.sin(f.phase)
  const tx = (windNow + air.u) * f.z + f.sway * swing
  // Нахиляючись у бік, пластинка трохи пригальмовує.
  const ty = f.fall * (1 - 0.16 * Math.abs(swing)) + air.v * f.z * 0.6
  const k = 1 - Math.exp(-dt / f.tau) // стійко за будь-якого dt
  f.vx += (tx - f.vx) * k
  f.vy += (ty - f.vy) * k
  f.x += f.vx * dt
  f.y += f.vy * dt
}

/** Видимість 0…1: проявляється зверху, тане на підході до своєї межі. */
export function visibility(f: Flake, height: number): number {
  const end = height * f.melt
  const from = end * 0.6
  if (f.y >= end) return 0
  const appear = Math.min(1, Math.max(0, (f.y + 6) / 36))
  if (f.y <= from) return appear
  const k = (f.y - from) / (end - from)
  return appear * (1 - k * k * (3 - 2 * k))
}
