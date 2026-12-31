import { sitPoseAt, SIT_LOOP_SECONDS } from '../wardrobe/wardrobe3d'

/**
 * Поза персонажа: зміщення суглобів від стійки «струнко», у радіанах. h — голова, w — тулуб, ra/la — руки, rl/ll — ноги,
 * c — плащ, r — усе тіло; x — нахил уперед-назад, y — поворот, z — убік. up — висота над землею.
 */
export type Pose = Record<string, number>

export const channels = ['hx', 'hy', 'hz', 'wx', 'wy', 'wz', 'rax', 'ray', 'raz', 'lax', 'lay', 'laz', 'rlx', 'rly', 'rlz', 'llx', 'lly', 'llz', 'cx', 'rx', 'ry', 'rz', 'up'] as const

const sin = (t: number, period: number, phase = 0) => Math.sin((Math.PI * 2 * t) / period + phase)
const breathe = (t: number): Pose => ({ raz: 0.06 + 0.02 * sin(t, 4), laz: 0.06 + 0.02 * sin(t, 4, 1), wx: 0.012 * sin(t, 4), cx: -0.06 + 0.03 * sin(t, 5), hx: 0.02 * sin(t, 6) })
// Плавне блукання між −1 і 1, яке довго не повторюється.
const wander = (t: number, seed = 0) => (sin(t, 7.3, seed) + sin(t, 11.9, seed * 2 + 1) + sin(t, 17.1, seed + 3)) / 2.2

const smooth = (k: number) => k * k * (3 - 2 * k)

const moves: Record<string, (t: number) => Pose> = {
  stand: (t) => ({ ...breathe(t), hy: 0.12 * wander(t) }),
  look: (t) => ({ ...breathe(t), hy: 0.75 * wander(t), hx: 0.02 + 0.16 * wander(t, 5), wy: 0.18 * wander(t - 0.25), hz: 0.06 * wander(t, 2) }),
  sit: (t) => {
    const { wy: up, wyaw, ...p } = sitPoseAt(t % SIT_LOOP_SECONDS)
    return { ...p, wy: wyaw, up: up - 0.66 }
  },
  wave: (t) => ({ ...breathe(t), rax: 2.75, raz: 0.28 + 0.3 * sin(t, 0.75), hz: 0.1, hy: 0.08 * wander(t), wz: -0.05 }),
  think: (t) => ({ ...breathe(t), rax: 1.5, ray: 0.42, raz: -0.2, lax: 0.7, lay: 0.6, laz: -0.3, hx: 0.14 + 0.05 * wander(t), hy: 0.25 + 0.2 * wander(t, 3), hz: 0.1, wz: 0.04 }),
  crossed: (t) => ({ ...breathe(t), rax: 0.8, ray: 0.62, raz: -0.22, lax: 0.98, lay: 0.62, laz: -0.22, hy: 0.35 * wander(t), rlz: 0.07, llz: 0.07 }),
  dance: (t) => {
    const b = Math.abs(sin(t, 1.1))
    return { up: 0.07 * b, wz: 0.16 * sin(t, 1.1), wy: 0.3 * sin(t, 2.2), hz: -0.14 * sin(t, 1.1), hx: -0.08 * b, rax: 1.5 + 0.9 * sin(t, 1.1), raz: 0.5, lax: 1.5 - 0.9 * sin(t, 1.1), laz: 0.5, rlx: 0.28 * sin(t, 1.1), llx: -0.28 * sin(t, 1.1), rlz: 0.1, llz: 0.1, cx: -0.25 * b }
  },
  cheer: (t) => {
    const b = Math.abs(sin(t, 1.2))
    return { up: 0.24 * b, rax: 2.8 + 0.2 * sin(t, 0.6), raz: 0.32, lax: 2.8 - 0.2 * sin(t, 0.6), laz: 0.32, hx: 0.18, rlz: 0.05 + 0.12 * b, llz: 0.05 + 0.12 * b, cx: -0.35 * b }
  },
  walk: (t) => ({ up: 0.02 * Math.abs(sin(t, 1.2)), rax: -0.55 * sin(t, 1.2), lax: 0.55 * sin(t, 1.2), rlx: 0.6 * sin(t, 1.2), llx: -0.6 * sin(t, 1.2), raz: 0.05, laz: 0.05, hy: 0.15 * wander(t), cx: -0.18 }),
  run: (t) => ({ up: 0.07 * Math.abs(sin(t, 0.62)), wx: -0.14, rax: -1.15 * sin(t, 0.62), lax: 1.15 * sin(t, 0.62), rlx: 1.05 * sin(t, 0.62), llx: -1.05 * sin(t, 0.62), raz: 0.1, laz: 0.1, cx: -0.7 + 0.08 * sin(t, 0.31) }),
  sleep: (t) => ({ rx: Math.PI / 2, ry: 1.15, up: 0.13, raz: 0.22, laz: 0.22, rlz: 0.06, llz: 0.06, hz: 0.18, hy: 0.25, wx: 0.02 * sin(t, 5), rax: 0.04 * sin(t, 5), lax: 0.04 * sin(t, 5) }),
}

export const motions = ['life', ...Object.keys(moves)] as string[]

// Крадіжка збірки: тягнеться вгору, ховає в кишеню, стоїть і вдає, що нічого не було.
moves.reach = (t) => ({ rax: 2.9 + 0.08 * sin(t, 0.5), raz: 0.05, lax: 0.25, laz: 0.12, hx: 0.35, rlx: -0.08, llx: 0.08 })
moves.draw = (t) => ({ rax: 1.5 + 0.18 * sin(t, 0.35), ray: 0.12 * sin(t, 0.35, 1.5), raz: 0, lax: 0.1, laz: 0.08, hx: 0.05 })
moves.pocket = (t) => ({ ...breathe(t), rax: 0.12 + 0.12 * sin(t, 0.5), raz: 0.02, ray: 0.3, hx: -0.3, hy: 0.35 })
// Паркур. Крок за кроком: присідає, відштовхується, хапається за край, дереться руками й ногами, закидає коліно й випростується.
const ramp = (t: number, a: number, b: number) => smooth(Math.max(0, Math.min(1, (t - a) / (b - a))))
moves.crouch = (t) => { const k = ramp(t, 0, 0.09); return { up: -0.24 * k, wx: -0.5 * k, hx: 0.42 * k, rlx: 0.85 * k, llx: 0.55 * k, rax: -0.75 * k, lax: -0.75 * k, raz: 0.2, laz: 0.2 } }
moves.jump = (t) => { const k = ramp(t, 0.05, 0.32); return { wx: -0.22 + 0.18 * k, hx: 0.2 - 0.3 * k, rax: 2.5 - 1.1 * k, raz: 0.25 + 0.5 * k, lax: 1.7 - 0.5 * k, laz: 0.35 + 0.5 * k, rlx: 1.15 - 0.45 * k, llx: -0.6 + 0.95 * k, cx: -0.7 } }
moves.land = (t) => { const k = 1 - ramp(t, 0.05, 0.24); return { up: -0.27 * k, wx: -0.55 * k, hx: 0.4 * k, rlx: 0.95 * k, llx: 0.7 * k, rax: 0.7 * k, lax: 0.4 * k, raz: 0.1 + 0.5 * k, laz: 0.1 + 0.55 * k, cx: -0.5 * k } }
/** Одна рука тягнеться вгору, друга підтягує; протилежна нога шукає опору. Кожен бік — пів циклу. */
export const CLIMB = 0.62
moves.climb = (t) => {
  const s = sin(t, CLIMB), pull = Math.max(0, s), other = Math.max(0, -s)
  return { wx: -0.1, wz: 0.13 * s, wy: 0.16 * s, hx: 0.38, hz: -0.1 * s, rax: 2.05 + 0.95 * pull, raz: 0.16 + 0.12 * other, lax: 2.05 + 0.95 * other, laz: 0.16 + 0.12 * pull, rlx: 0.15 + 0.95 * other, rlz: 0.1 + 0.18 * other, llx: 0.15 + 0.95 * pull, llz: 0.1 + 0.18 * pull, cx: -0.15 }
}
/** Повис на краю після стрибка: ноги за інерцією відлітають і повертаються. */
moves.hang = (t) => { const k = Math.exp(-2.2 * t); return { rax: 3, raz: 0.12, lax: 3, laz: 0.12, hx: 0.35, wx: 0.1 * k, wz: 0.12 * k * Math.cos(9 * t) + 0.04 * sin(t, 1.1), rlx: 0.7 * k * Math.cos(8 * t) + 0.18 * sin(t, 0.9), llx: 0.55 * k * Math.cos(8 * t - 0.6) - 0.18 * sin(t, 0.9), cx: -0.2 } }
/** Вилазить на край: руки тиснуть донизу, коліно лягає нагорі, тоді встає. */
moves.mantle = (t) => { const k = ramp(t, 0, 0.3), knee = Math.sin(Math.PI * Math.min(1, t / 0.42)); return { wx: -0.62 * knee, hx: 0.45 * knee, rax: 2.3 * (1 - k) + 0.35 * knee, lax: 2.3 * (1 - k) + 0.5 * knee, raz: 0.22, laz: 0.22, rlx: 1.35 * knee, rlz: 0.22 * knee, llx: -0.3 * knee, wz: 0.12 * knee, cx: -0.2 } }
/** Натискає кнопку під собою: замахується, присідає на коліно й б'є долонею. Удар припадає на HIT. */
export const HIT = 0.3
moves.press = (t) => {
  const wind = ramp(t, 0, 0.17) * (1 - ramp(t, 0.19, HIT)), down = ramp(t, 0.17, HIT) * (1 - ramp(t, 0.46, 0.68)), back = 0.035 * Math.max(0, Math.sin((t - HIT) * 38)) * (t > HIT && t < 0.46 ? 1 : 0)
  return { up: 0.04 * wind - 0.36 * down + back, wx: 0.16 * wind - 0.72 * down, wy: 0.3 * wind - 0.22 * down, hx: 0.12 * wind + 0.18 * down, rax: 2.75 * wind + 0.62 * down, raz: 0.3 * wind, lax: -0.35 * wind - 0.5 * down, laz: 0.2 + 0.35 * down, rlx: -0.1 * wind - 0.55 * down, llx: 0.1 * wind + 1.25 * down, cx: -0.3 * down }
}
/** Те саме знизу: висить або підстрибнув і б'є долонею вгору. */
moves.pressup = (t) => { const pull = ramp(t, 0, 0.17) * (1 - ramp(t, 0.19, HIT)), hit = ramp(t, 0.19, HIT) * (1 - ramp(t, 0.42, 0.6)); return { rax: 3 - 1.35 * pull, raz: 0.12 + 0.25 * pull, ray: 0.2 * pull, lax: 2.6 - 0.8 * hit, laz: 0.25, hx: 0.4, wz: 0.08 * pull - 0.06 * hit, wy: -0.25 * pull + 0.1 * hit, rlx: 0.25 + 0.3 * pull, llx: -0.2 - 0.25 * hit, up: 0.05 * hit, cx: -0.25 } }
// Дрібні звички: сміється, знизує плечима, потягується, плескає, позіхає, чхає, присідає, крутиться, роздивляється в уявну трубу.
moves.laugh = (t) => ({ up: 0.03 * Math.abs(sin(t, 0.36)), wx: -0.12 + 0.06 * sin(t, 0.36), hx: 0.22 + 0.1 * sin(t, 0.36), rax: 0.75, ray: 0.6, raz: -0.2, lax: 0.75, lay: 0.6, laz: -0.2 })
moves.shrug = (t) => { const k = Math.max(0, sin(t, 2.6)); return { ...breathe(t), rax: 0.5 * k, raz: 0.1 + 0.75 * k, lax: 0.5 * k, laz: 0.1 + 0.75 * k, hz: 0.18 * k, up: 0.02 * k } }
moves.stretch = (t) => { const k = 0.5 - 0.5 * Math.cos((Math.PI * 2 * t) / 3.4); return { rax: 2.95 * k, raz: 0.1 + 0.3 * k, lax: 2.95 * k, laz: 0.1 + 0.3 * k, hx: 0.35 * k, wx: 0.12 * k, wz: 0.12 * k * sin(t, 1.7), up: 0.04 * k } }
moves.clap = (t) => { const c = 0.18 * sin(t, 0.34); return { up: 0.02 * Math.abs(sin(t, 0.68)), rax: 1.45, ray: 0.38 + c, lax: 1.45, lay: 0.38 + c, hx: 0.1, hz: 0.08 * sin(t, 1.4) } }
moves.yawn = (t) => { const k = 0.5 - 0.5 * Math.cos((Math.PI * 2 * t) / 3.2); return { ...breathe(t), rax: 2.2 * k, ray: 0.55 * k, raz: -0.1 * k, lax: 0.3 * k, laz: 0.1 + 0.4 * k, hx: 0.4 * k, wx: 0.08 * k } }
moves.sneeze = (t) => { const p = t % 1.8, k = p < 1.2 ? p / 1.2 : Math.max(0, 1 - (p - 1.2) / 0.12) * 2 - 1; return { ...breathe(t), hx: 0.35 * k, wx: 0.16 * k, rax: 1.1, ray: 0.5, raz: -0.15, up: k < 0 ? 0.03 : 0 } }
moves.squat = (t) => { const k = 0.5 - 0.5 * Math.cos((Math.PI * 2 * t) / 1.1); return { up: -0.26 * k, rlx: 0.95 * k, llx: 0.95 * k, wx: -0.35 * k, rax: 1.5 * k, lax: 1.5 * k, hx: 0.25 * k } }
moves.spin = (t) => ({ ry: (Math.PI * 2 * t) / 0.9, up: 0.05 * Math.abs(sin(t, 0.9)), raz: 1.35, laz: 1.35, rlx: 0.12, llx: -0.12, cx: -0.6 })
moves.spy = (t) => ({ ...breathe(t), rax: 1.65, ray: 0.35, raz: -0.1, lax: 1.75, lay: 0.2, laz: -0.05, hy: 0.55 * wander(t * 1.6), wy: 0.35 * wander(t * 1.6), hx: 0.08 })
moves.facepalm = (t) => ({ ...breathe(t), rax: 2.05, ray: 0.72, raz: -0.25, hx: -0.3, hz: 0.06 + 0.1 * sin(t, 1.3) })
// Удар: сахається й прикривається. Каяття: схиляється, складає руки й киває.
moves.ouch = (t) => ({ wx: 0.2, hx: 0.25, hz: 0.12 * sin(t, 0.18), rax: 1.35, raz: 0.5, lax: 1.35, laz: 0.5, rlz: 0.12, llz: 0.12, llx: 0.2 })
moves.sorry = (t) => ({ wx: -0.28, hx: -0.42 + 0.12 * sin(t, 0.7), rax: 1.15, ray: 0.62, raz: -0.22, lax: 1.15, lay: 0.62, laz: -0.22, cx: -0.1 })
moves.innocent = (t) => ({ ...breathe(t), hy: 0.8 * wander(t), hx: 0.12 + 0.1 * wander(t, 5), rax: 0.08, raz: 0.02, hz: 0.06 * wander(t, 2) })

// «Живе своїм життям»: чим займатись і скільки секунд.
const day: [string, number][] = [['stand', 7], ['look', 9], ['wave', 3.4], ['stand', 6], ['think', 8], ['sit', 18], ['look', 7], ['crossed', 9], ['dance', 5], ['stand', 6], ['sit', 14], ['cheer', 2.6]]
const total = day.reduce((a, [, s]) => a + s, 0)
const blend = 0.7

const mix = (a: Pose, b: Pose, k: number): Pose => {
  const out: Pose = {}
  for (const c of channels) out[c] = (a[c] ?? 0) + ((b[c] ?? 0) - (a[c] ?? 0)) * k
  return out
}

export function poseAt(motion: string, t: number): Pose {
  if (motion !== 'life') return (moves[motion] ?? moves.stand)(t)
  let at = (t + blend) % total
  for (let i = 0; i < day.length; i++) {
    const [name, len] = day[i]
    if (at < len) {
      const now = moves[name](t)
      if (at >= blend) return now
      return mix(moves[day[(i + day.length - 1) % day.length][0]](t), now, smooth(at / blend))
    }
    at -= len
  }
  return moves.stand(t)
}

/** Моменти, за якими видно весь розмах руху: щоб кадр нічого не обрізав. */
export function samples(motion: string): number[] {
  return motion === 'life' ? Array.from({ length: Math.ceil(total / 1.5) }, (_, i) => i * 1.5) : motion === 'sit' ? Array.from({ length: 20 }, (_, i) => i * 2) : Array.from({ length: 16 }, (_, i) => i * 0.37)
}
