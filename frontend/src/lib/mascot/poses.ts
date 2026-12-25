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
const smooth = (k: number) => k * k * (3 - 2 * k)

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
