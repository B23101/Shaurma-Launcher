export type MascotKind = 'character' | 'image' | 'model'
export type Season = 'winter' | 'spring' | 'summer' | 'autumn'

export interface MascotItem {
  id: string
  name: string
  kind: MascotKind
  file: string
  cape?: string
  slim?: boolean
  seasons?: Season[]
  anim?: string
  pose?: Record<string, number>
  yaw: number
  speed: number
  still?: boolean
  createdAt: number
}

export interface MascotSettings {
  on: boolean
  mode: 'one' | 'season' | 'day' | 'open'
  current: string
  side: 'left' | 'center' | 'right'
  size: number
  opacity: number
  offsetX: number
  offsetY: number
  flip: boolean
  roam: boolean
  roamSize: number
  talk: 'off' | 'rare' | 'normal' | 'often'
  ai: boolean
}

export interface MascotView {
  settings: MascotSettings
  items: MascotItem[]
  base: string
}

export const seasons: Season[] = ['winter', 'spring', 'summer', 'autumn']

export function seasonNow(d = new Date()): Season {
  const m = d.getMonth()
  return m < 2 || m === 11 ? 'winter' : m < 5 ? 'spring' : m < 8 ? 'summer' : 'autumn'
}

/** Який талісман показати. opened — випадкове число цього відкриття сторінки. */
export function pickMascot(v: MascotView | null, opened: number, now = new Date()): MascotItem | null {
  if (!v?.settings.on || !v.items.length) return null
  const { mode, current } = v.settings
  let pool = v.items
  if (mode === 'one') return pool.find((i) => i.id === current) ?? pool[0]
  if (mode === 'season') {
    const s = seasonNow(now)
    const here = pool.filter((i) => i.seasons?.includes(s))
    pool = here.length ? here : pool.filter((i) => !i.seasons?.length)
    if (!pool.length) return null
  }
  if (mode === 'open') return pool[Math.floor(opened * pool.length)]
  const day = Math.floor((now.getTime() - now.getTimezoneOffset() * 60000) / 86400000)
  return pool[day % pool.length]
}
